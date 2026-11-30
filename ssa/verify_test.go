package ssa_test

import (
	"os"
	"strings"
	"testing"

	"github.com/siyul-park/spry/ast"
	"github.com/siyul-park/spry/ssa"
	"github.com/stretchr/testify/require"
)

const valid = `class @C {
  field x : int
}

module m

func @f(%a: int, %o: @C, %n: @C?) -> int {
b0:
  %0 = call @g(%a) : int -> normal b1(%0), except b2
b1(%r: int):
  %1 = loadfield %o.x : int
  %2 = add %r, %1 : int
  ret %2
b2:
  %3 = landingpad : any
  raise %3
}

func @g(%x: int) -> int {
b0:
  ret %x
}

func @gen() -> none yield int send none {
b0:
  %0 = yield 1 : none
  ret
}
`

const narrowed = `class @C {
  field x : int
}

module m
global @g : int

func @f(%a: int) -> int {
b0:
  %0 = int2i32 %a : i32
  %1 = add %0, 1:i32 : i32
  %2 = i322int %1 : int
  jump b1(%1)
b1(%p: i32):
  %3 = i322int %p : int
  ret %3
}

func @h(%x: int) -> int {
b0:
  %0 = int2i32 %x : i32
  %1 = call @f(%x) : int -> normal b1(%0), except b2(%x)
b1(%r: i32):
  %2 = i322int %r : int
  ret %2
b2(%y: int):
  %3 = landingpad : any
  raise %3
}
`

func fn(p *ssa.Program, name string) *ssa.Function {
	for _, f := range p.Modules[0].Functions {
		if f.Name == name {
			return f
		}
	}
	panic(name)
}

// entry returns the first block of the named function.
func entry(p *ssa.Program, name string) *ssa.Block {
	return fn(p, name).Blocks[0]
}

func TestVerify(t *testing.T) {
	t.Run("accepts every testdata program", func(t *testing.T) {
		for _, file := range irFiles(t) {
			src, err := os.ReadFile(file)
			require.NoError(t, err)

			require.NoError(t, ssa.Verify(mustParse(t, string(src))), file)
		}
	})

	t.Run("accepts the valid program", func(t *testing.T) {
		require.NoError(t, ssa.Verify(mustParse(t, valid)))
	})

	t.Run("reports each violation of the text form with its code", func(t *testing.T) {
		cases := []struct {
			name, old, new, code string
		}{
			{"block without terminator", "  ret %2\n", "  %9 = add %2, 1 : int\n", "SSA002"},
			{"terminator before the end", "  ret %2\n", "  ret %2\n  ret %2\n", "SSA002"},
			{"unreachable block", "b2:\n", "b9:\n  ret 0\nb2:\n", "SSA003"},
			{"use does not dominate", "raise %3", "raise %1", "SSA005"},
			{"edge argument type", "b1(%0),", "b1(1.5),", "SSA006"},
			{"operand type", "add %r, %1 : int", "add %r, %1 : f64", "SSA007"},
			{"call argument type", "call @g(%a)", "call @g(1.5)", "SSA008"},
			{"exception edge to a plain block", "except b2", "except b1(%0)", "SSA009"},
			{"normal successor with two predecessors", "raise %3", "jump b1(1)", "SSA010"},
			{"result on the exception edge", "b2:\n  %3", "b2(%q: int):\n  %3", "SSA010"},
			{"yield outside a generator", "  ret %x", "  %5 = yield 1 : none\n  ret %x", "SSA011"},
			{"constant of the wrong type", "add %r, %1", "add %r, 'x':int", "SSA015"},
			{"loadfield on a nullable class", "loadfield %o.x", "loadfield %n.x", "SSA016"},
			{"export with an object parameter", "-> int {\nb0:\n  %0 = call", "-> int !export {\nb0:\n  %0 = call", "SSA018"},
			{"export of a generator", "send none {\nb0:\n  %0 = yield", "send none !export {\nb0:\n  %0 = yield", "SSA018"},
		}
		for _, c := range cases {
			src := strings.Replace(valid, c.old, c.new, 1)
			if c.name == "result on the exception edge" {
				src = strings.Replace(src, "except b2", "except b2(%0)", 1)
			}
			require.NotEqual(t, valid, src, c.name)

			err := ssa.Verify(mustParse(t, src))

			require.ErrorIs(t, err, ssa.ErrInvalid, c.name)
			require.ErrorContains(t, err, c.code, c.name)
		}
	})

	t.Run("accepts narrowed integers where machine arithmetic is allowed", func(t *testing.T) {
		require.NoError(t, ssa.Verify(mustParse(t, narrowed)))
	})

	t.Run("reports narrowed integers where the representation rules are broken", func(t *testing.T) {
		cases := []struct {
			name string
			edit [][2]string
			code string
		}{
			{"narrowed global", [][2]string{{"global @g : int", "global @g : i32"}}, "SSA017"},
			{"narrowed field", [][2]string{{"field x : int", "field x : i64"}}, "SSA017"},
			{"narrowed result", [][2]string{{"func @f(%a: int) -> int", "func @f(%a: int) -> i32"}}, "SSA017"},
			{"narrowed parameter", [][2]string{{"func @h(%x: int)", "func @h(%x: i32)"}}, "SSA017"},
			{"narrowed container element", [][2]string{{"%2 = i322int %1 : int\n", "%2 = newlist %1 : list<i32>\n"}}, "SSA017"},
			{"narrowed call argument", [][2]string{{"call @f(%x)", "call @f(%0)"}}, "SSA008"},
			{"narrowed exception-edge argument", [][2]string{{"except b2(%x)", "except b2(%0)"}, {"b2(%y: int)", "b2(%y: i32)"}}, "SSA017"},
			{"mixed representations", [][2]string{{"add %0, 1:i32 : i32", "add %0, 1 : i32"}}, "SSA007"},
			{"conversion from the wrong type", [][2]string{{"int2i32 %a : i32", "int2i32 %0 : i32"}}, "SSA007"},
			{"narrowed value boxed", [][2]string{{"%2 = i322int %1 : int\n", "%2 = box %1 : any\n"}}, "SSA017"},
			{"narrowed value compared with is", [][2]string{{"%2 = i322int %1 : int\n", "%2 = is %1, %1 : i1\n"}}, "SSA017"},
			{"constant outside i32", [][2]string{{"add %0, 1:i32", "add %0, 2147483648:i32"}}, "SSA015"},
		}
		for _, c := range cases {
			src := narrowed
			for _, e := range c.edit {
				require.Contains(t, src, e[0], c.name)
				src = strings.Replace(src, e[0], e[1], 1)
			}

			err := ssa.Verify(mustParse(t, src))

			require.ErrorIs(t, err, ssa.ErrInvalid, c.name)
			require.ErrorContains(t, err, c.code, c.name)
		}
	})

	t.Run("accepts checked operations with an overflow edge and prints them back", func(t *testing.T) {
		src, err := os.ReadFile("testdata/ir/ovf.ssa")
		require.NoError(t, err)
		p := mustParse(t, string(src))

		require.NoError(t, ssa.Verify(p))
		var out strings.Builder
		require.NoError(t, ssa.Print(&out, p))
		require.Equal(t, string(src), out.String())
		in := entry(p, "sum").Instrs[0]
		require.Equal(t, ssa.OpInt2I64Ovf, in.Op)
		require.NotNil(t, in.Except)
		require.Same(t, fn(p, "sum").Blocks[1], in.Succs[0].Block)
	})

	t.Run("reports each violation of the checked operations with its code", func(t *testing.T) {
		src, err := os.ReadFile("testdata/ir/ovf.ssa")
		require.NoError(t, err)
		cases := []struct {
			name, old, new, code string
		}{
			{"operands that are int", "add.ovf %x, %b : i64", "add.ovf %a, %b : i64", "SSA007"},
			{"operands that are i32", "mul.ovf %y, 3:i64 : i64", "mul.ovf %y, 3:i32 : i64", "SSA007"},
			{"result that is int", "sub.ovf 0:i64, %z : i64 ->", "sub.ovf 0:i64, %z : int ->", "SSA007"},
			{"result on the overflow edge", "add.ovf %x, %b : i64 -> normal b2(%1), ovf b4(%a)", "add.ovf %x, %b : i64 -> normal b2(%1), ovf b4(%1)", "SSA010"},
			{"overflow edge with the wrong arguments", "mul.ovf %y, 3:i64 : i64 -> normal b3(%2), ovf b4(%a)", "mul.ovf %y, 3:i64 : i64 -> normal b3(%2), ovf b4(%y)", "SSA006"},
			{"normal successor with two predecessors", "neg.ovf %r : i64 -> normal b6(%4), ovf b4(%a)", "neg.ovf %r : i64 -> normal b5(%r), ovf b4(%a)", "SSA010"},
		}
		for _, c := range cases {
			text := strings.Replace(string(src), c.old, c.new, 1)
			require.NotEqual(t, string(src), text, c.name)

			err := ssa.Verify(mustParse(t, text))

			require.ErrorIs(t, err, ssa.ErrInvalid, c.name)
			require.ErrorContains(t, err, c.code, c.name)
		}
	})

	t.Run("rejects an overflow edge that targets a handler and a handler that an overflow edge targets", func(t *testing.T) {
		const src = "module m\n\nfunc @f(%a: i64, %b: i64) -> int {\nb0:\n  %0 = add.ovf %a, %b : i64 -> normal b1(%0), ovf b2\nb1(%r: i64):\n  %2 = i642int %r : int\n  ret %2\nb2:\n  %1 = landingpad : any\n  ret 0\n}\n"

		err := ssa.Verify(mustParse(t, src))

		require.ErrorIs(t, err, ssa.ErrInvalid)
		require.ErrorContains(t, err, "SSA009")
	})

	t.Run("rejects a checked operation that lost its overflow edge", func(t *testing.T) {
		p := mustParse(t, "module m\n\nfunc @f(%a: i64) -> int {\nb0:\n  %0 = neg.ovf %a : i64 -> normal b1(%0), ovf b2\nb1(%r: i64):\n  %1 = i642int %r : int\n  ret %1\nb2:\n  ret 0\n}\n")
		require.NoError(t, ssa.Verify(p))
		in := entry(p, "f").Instrs[0]
		in.Except = nil
		in.Succs = in.Succs[:1]

		err := ssa.Verify(p)

		require.ErrorIs(t, err, ssa.ErrInvalid)
		require.ErrorContains(t, err, "SSA001")
		require.ErrorContains(t, err, "needs an overflow edge")
	})

	t.Run("checks the nonneg mark of an index and prints it back", func(t *testing.T) {
		const src = "module m\n\nfunc @f(%xs: list<int>, %i: int, %d: dict<int, int>) -> int {\nb0:\n  %0 = index %xs, %i : int !nonneg\n  %1 = index %d, %i : int\n  setindex %xs, 0, %0 !nonneg\n  ret %0\n}\n"
		p := mustParse(t, src)
		require.NoError(t, ssa.Verify(p))
		var out strings.Builder
		require.NoError(t, ssa.Print(&out, p))
		require.Contains(t, out.String(), "index %xs, %i : int !nonneg")
		require.Contains(t, out.String(), "setindex %xs, 0, %0 !nonneg")

		for name, edit := range map[string][2]string{
			"on a dict":              {"%1 = index %d, %i : int", "%1 = index %d, %i : int !nonneg"},
			"on a negative constant": {"setindex %xs, 0, %0 !nonneg", "setindex %xs, -1, %0 !nonneg"},
		} {
			err := ssa.Verify(mustParse(t, strings.Replace(src, edit[0], edit[1], 1)))
			require.ErrorIs(t, err, ssa.ErrInvalid, name)
		}
		_, err := ssa.Parse(strings.NewReader(strings.Replace(src, "ret %0", "ret %0 !nonneg", 1)))
		require.Error(t, err, "ret cannot be marked nonneg")
	})

	t.Run("reports each violation built in memory with its code", func(t *testing.T) {
		cases := []struct {
			name   string
			mutate func(p *ssa.Program)
			code   string
		}{
			{"wrong operand count", func(p *ssa.Program) { fn(p, "f").Blocks[1].Instrs[1].Args = nil }, "SSA001"},
			{"operand from another function", func(p *ssa.Program) {
				entry(p, "g").Instrs[0].Args = []ssa.Value{&ssa.Param{Name: "z", Typ: ssa.Type{Kind: ssa.KindInt}}}
			}, "SSA004"},
			{"duplicate parameter name", func(p *ssa.Program) { fn(p, "f").Params[1].Name = "a" }, "SSA004"},
			{"stale Preds", func(p *ssa.Program) { fn(p, "f").Blocks[1].Preds = nil }, "SSA012"},
			{"wrong block index", func(p *ssa.Program) { fn(p, "f").Blocks[1].Index = 5 }, "SSA012"},
			{"nullable int", func(p *ssa.Program) { fn(p, "f").Params[0].Typ.Nullable = true }, "SSA013"},
			{"callee outside the program", func(p *ssa.Program) { entry(p, "f").Instrs[0].Callee = &ssa.Function{Name: "z"} }, "SSA014"},
			{"entry outside the program", func(p *ssa.Program) { p.Entry = &ssa.Function{Name: "z"} }, "SSA014"},
			{"repeated class", func(p *ssa.Program) { p.Classes = append(p.Classes, p.Classes[0]) }, "SSA014"},
			{"undef with a value", func(p *ssa.Program) {
				fn(p, "g").Blocks[0].Instrs[0].Args = []ssa.Value{&ssa.Const{Undef: true, Value: ast.None{}, Typ: ssa.Type{Kind: ssa.KindInt}}}
			}, "SSA015"},
			{"generator types on a plain function", func(p *ssa.Program) { fn(p, "g").Yield = ssa.Type{Kind: ssa.KindInt} }, "SSA011"},
		}
		for _, c := range cases {
			p := mustParse(t, valid)
			c.mutate(p)

			err := ssa.Verify(p)

			require.ErrorIs(t, err, ssa.ErrInvalid, c.name)
			require.ErrorContains(t, err, c.code, c.name)
		}
	})
}
