package optimize_test

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/ast"
	"github.com/siyul-park/spry/optimize"
	"github.com/siyul-park/spry/parser"
	"github.com/siyul-park/spry/ssa"
	"github.com/siyul-park/spry/token"
	"github.com/siyul-park/spry/types"
)

var update = flag.Bool("update", false, "rewrite the testdata/*.ssa goldens")

// errRaise stands for a Python exception in the evaluator: a zero divisor, a
// negative shift count.
var errRaise = errors.New("raises")

// overflows counts the overflow edges that evaluateBig took, so that a test can
// tell that its inputs reach the code after an overflow.
var overflows int

// errUnsupported marks a program the evaluator does not model.
var errUnsupported = errors.New("unsupported")

// evaluate runs f on int arguments with Python semantics. Every value of a
// narrowed type is checked against the range of its type, so an unsound
// narrowing fails here even when the result is right.
func evaluate(f *ssa.Function, args ...int64) (*big.Int, error) {
	bigs := make([]*big.Int, len(args))
	for i, a := range args {
		bigs[i] = big.NewInt(a)
	}
	return evaluateBig(f, bigs...)
}

// evaluateBig is evaluate on arguments of any size. A checked operation takes
// its overflow edge when the exact result does not fit an i64, which is what
// the machine instruction reports.
func evaluateBig(f *ssa.Function, args ...*big.Int) (*big.Int, error) {
	env := map[ssa.Value]*big.Int{}
	for i, p := range f.Params {
		env[p] = args[i]
	}
	b := f.Blocks[0]
	for steps := 0; steps < 100000; steps++ {
		last := b.Instrs[len(b.Instrs)-1]
		body := b.Instrs[:len(b.Instrs)-1]
		if last.Except != nil {
			body = b.Instrs
		}
		for _, in := range body {
			if in.Except != nil {
				break
			}
			v, err := step(env, in)
			if err != nil {
				return nil, err
			}
			if err := fits(in.Typ, v); err != nil {
				return nil, fmt.Errorf("%s: %w", in.Op, err)
			}
			env[in] = v
		}
		var next *ssa.Block
		var ret *big.Int
		var err error
		if last.Except != nil {
			next, err = checked(env, last)
		} else {
			next, ret, err = terminate(env, last)
		}
		if err != nil || next == nil {
			return ret, err
		}
		b = next
	}
	return nil, errUnsupported
}

// checked runs the checked operation in, which ends its block, and enters the
// normal successor with its result, or the overflow successor when the exact
// result is not an i64.
func checked(env map[ssa.Value]*big.Int, in *ssa.Instr) (*ssa.Block, error) {
	a := func(i int) *big.Int { return operand(env, in.Args[i]) }
	var v *big.Int
	switch in.Op {
	case ssa.OpAddOvf:
		v = new(big.Int).Add(a(0), a(1))
	case ssa.OpSubOvf:
		v = new(big.Int).Sub(a(0), a(1))
	case ssa.OpMulOvf:
		v = new(big.Int).Mul(a(0), a(1))
	case ssa.OpNegOvf:
		v = new(big.Int).Neg(a(0))
	case ssa.OpInt2I64Ovf:
		v = a(0)
	default:
		return nil, errUnsupported
	}
	edge := &in.Succs[0]
	if !v.IsInt64() {
		overflows++
		edge = in.Except
	} else {
		env[in] = v
	}
	return enter(env, edge)
}

func terminate(env map[ssa.Value]*big.Int, in *ssa.Instr) (*ssa.Block, *big.Int, error) {
	var edge *ssa.Edge
	switch in.Op {
	case ssa.OpRet:
		if len(in.Args) == 0 {
			return nil, nil, nil
		}
		return nil, operand(env, in.Args[0]), nil
	case ssa.OpJump:
		edge = &in.Succs[0]
	case ssa.OpBr:
		edge = &in.Succs[1]
		if operand(env, in.Args[0]).Sign() != 0 {
			edge = &in.Succs[0]
		}
	default:
		return nil, nil, errUnsupported
	}
	next, err := enter(env, edge)
	return next, nil, err
}

// enter binds the parameters of the target of edge and returns the target.
func enter(env map[ssa.Value]*big.Int, edge *ssa.Edge) (*ssa.Block, error) {
	vals := make([]*big.Int, len(edge.Args))
	for i, a := range edge.Args {
		vals[i] = operand(env, a)
		if err := fits(edge.Block.Params[i].Typ, vals[i]); err != nil {
			return nil, fmt.Errorf("block parameter: %w", err)
		}
	}
	for i, p := range edge.Block.Params {
		env[p] = vals[i]
	}
	return edge.Block, nil
}

func step(env map[ssa.Value]*big.Int, in *ssa.Instr) (*big.Int, error) {
	a := func(i int) *big.Int { return operand(env, in.Args[i]) }
	switch in.Op {
	case ssa.OpAdd:
		return new(big.Int).Add(a(0), a(1)), nil
	case ssa.OpSub:
		return new(big.Int).Sub(a(0), a(1)), nil
	case ssa.OpMul:
		return new(big.Int).Mul(a(0), a(1)), nil
	case ssa.OpNeg:
		return new(big.Int).Neg(a(0)), nil
	case ssa.OpInvert:
		return new(big.Int).Not(a(0)), nil
	case ssa.OpAnd:
		return new(big.Int).And(a(0), a(1)), nil
	case ssa.OpOr:
		return new(big.Int).Or(a(0), a(1)), nil
	case ssa.OpXor:
		return new(big.Int).Xor(a(0), a(1)), nil
	case ssa.OpFloorDiv, ssa.OpMod:
		return floor(in.Op, a(0), a(1))
	case ssa.OpLShift, ssa.OpRShift:
		return shift(in.Op, a(0), a(1))
	case ssa.OpEq, ssa.OpNe, ssa.OpLt, ssa.OpLe, ssa.OpGt, ssa.OpGe:
		return compare(in.Op, a(0), a(1)), nil
	case ssa.OpSelect:
		if a(0).Sign() != 0 {
			return a(1), nil
		}
		return a(2), nil
	case ssa.OpInt2I32, ssa.OpI322Int, ssa.OpInt2I64, ssa.OpI642Int, ssa.OpI322I64, ssa.OpI642I32:
		return a(0), nil
	case ssa.OpClampI64:
		g := new(big.Int).Lsh(big.NewInt(1), 60)
		x := a(0)
		if x.Cmp(g) > 0 {
			return g, nil
		}
		if x.CmpAbs(g) > 0 {
			return g.Neg(g), nil
		}
		return x, nil
	}
	return nil, errUnsupported
}

func floor(op ssa.Op, x, y *big.Int) (*big.Int, error) {
	if y.Sign() == 0 {
		return nil, errRaise
	}
	q, r := new(big.Int).QuoRem(x, y, new(big.Int))
	if r.Sign() != 0 && r.Sign() != y.Sign() {
		q.Sub(q, big.NewInt(1))
		r.Add(r, y)
	}
	if op == ssa.OpMod {
		return r, nil
	}
	return q, nil
}

func shift(op ssa.Op, x, n *big.Int) (*big.Int, error) {
	if n.Sign() < 0 {
		return nil, errRaise
	}
	if !n.IsInt64() || n.Int64() > 1<<12 {
		return nil, errUnsupported
	}
	if op == ssa.OpLShift {
		return new(big.Int).Lsh(x, uint(n.Int64())), nil
	}
	return new(big.Int).Rsh(x, uint(n.Int64())), nil
}

func compare(op ssa.Op, x, y *big.Int) *big.Int {
	c := x.Cmp(y)
	ok := map[ssa.Op]bool{ssa.OpEq: c == 0, ssa.OpNe: c != 0, ssa.OpLt: c < 0, ssa.OpLe: c <= 0, ssa.OpGt: c > 0, ssa.OpGe: c >= 0}[op]
	if ok {
		return big.NewInt(1)
	}
	return big.NewInt(0)
}

func operand(env map[ssa.Value]*big.Int, v ssa.Value) *big.Int {
	if c, ok := v.(*ssa.Const); ok {
		switch n := c.Value.(type) {
		case ast.Int:
			return n.N
		case ast.Bool:
			if n {
				return big.NewInt(1)
			}
			return big.NewInt(0)
		}
		return new(big.Int)
	}
	return env[v]
}

// fits checks that v is a value of the machine type t, if it is one.
func fits(t ssa.Type, v *big.Int) error {
	bits := map[ssa.Kind]int{ssa.KindI32: 31, ssa.KindI64: 63}[t.Kind]
	if bits == 0 {
		return nil
	}
	limit := new(big.Int).Lsh(big.NewInt(1), uint(bits))
	if v.CmpAbs(limit) > 0 || v.Cmp(limit) == 0 {
		return fmt.Errorf("%s does not fit %s", v, t)
	}
	return nil
}

func TestRun(t *testing.T) {
	t.Run("narrows the integers of each program to its golden", func(t *testing.T) {
		files, err := filepath.Glob("testdata/*.py")
		require.NoError(t, err)
		require.NotEmpty(t, files)
		for _, file := range files {
			src, err := os.ReadFile(file)
			require.NoError(t, err)
			p := build(t, filepath.Base(file), string(src))

			require.NoError(t, optimize.Run(p, optimize.O2, optimize.WithVerify()), file)

			golden := strings.TrimSuffix(file, ".py") + ".ssa"
			got := printed(t, p)
			if *update {
				require.NoError(t, os.WriteFile(golden, []byte(got), 0o644))
			}
			want, err := os.ReadFile(golden)
			require.NoError(t, err)
			require.Equal(t, string(want), got, file)
		}
	})

	t.Run("leaves the program unchanged at O0", func(t *testing.T) {
		src := "def f(n):\n    for i in range(n):\n        n += i\n    return n\n\nf(3)\n"
		p := build(t, "m.py", src)
		before := printed(t, p)

		require.NoError(t, optimize.Run(p, optimize.O0, optimize.WithVerify()))

		require.Equal(t, before, printed(t, p))
	})

	t.Run("reads a branch fact from the operands it was learned on", func(t *testing.T) {
		src := `def order_of(items, reverse):
    n = len(items)
    order = []
    for i in range(n):
        order.append(i)
    width = 1
    while width < n:
        merged = []
        start = 0
        while start < n:
            mid = start + width
            if mid > n:
                mid = n
            end = start + 2 * width
            if end > n:
                end = n
            i = start
            j = mid
            while i < mid and j < end:
                if reverse:
                    right = items[order[i]] < items[order[j]]
                else:
                    right = items[order[j]] < items[order[i]]
                if right:
                    merged.append(order[j])
                    j += 1
                else:
                    merged.append(order[i])
                    i += 1
            while i < mid:
                merged.append(order[i])
                i += 1
            while j < end:
                merged.append(order[j])
                j += 1
            start += 2 * width
        order = merged
        width *= 2
    return order


print(order_of([3.0, 1.0, 2.0], False))
`
		p := build(t, "m.py", src)

		require.NoError(t, optimize.Run(p, optimize.O2, optimize.WithVerify()))
	})

	t.Run("runs intrange from O1 and is idempotent", func(t *testing.T) {
		src := "def f():\n    s = 0\n    for i in range(10):\n        s += i\n    return s\n\nf()\n"
		p := build(t, "m.py", src)
		require.NoError(t, optimize.Run(p, optimize.O1, optimize.WithVerify()))
		once := printed(t, p)

		require.NoError(t, optimize.Run(p, optimize.O1, optimize.WithVerify()))

		require.Contains(t, once, "i32")
		require.Equal(t, once, printed(t, p))
	})

	t.Run("round-trips the optimized program through text", func(t *testing.T) {
		src := "def f(n):\n    s = 0\n    for i in range(n):\n        s += i * 3\n    return s\n\nf(4)\n"
		p := build(t, "m.py", src)
		require.NoError(t, optimize.Run(p, optimize.O2))

		q, err := ssa.Parse(strings.NewReader(printed(t, p)))

		require.NoError(t, err)
		require.NoError(t, ssa.Verify(q))
		require.Equal(t, printed(t, p), printed(t, q))
	})

	t.Run("computes what the unoptimized program computes without leaving the narrowed range", func(t *testing.T) {
		masks := []string{"1", "7", "255", "65535", "2147483647", "1099511627775"}
		offsets := []string{"0", "-4", "3", "-2147483648"}
		ops := []string{"add", "sub", "mul", "floordiv", "mod", "and", "or", "xor", "lshift", "rshift"}
		inputs := []int64{0, 1, 2, 3, 7, 8, 100, 255, 1000, 65535, 1 << 31, 1<<40 + 12345, -1, -5, -2147483648}
		for _, op := range ops {
			for _, ma := range masks {
				for _, mb := range masks {
					for _, off := range offsets {
						src := fmt.Sprintf("module m\n\nfunc @f(%%x: int, %%y: int) -> int {\nb0:\n  %%0 = and %%x, %s : int\n  %%1 = add %%0, %s : int\n  %%2 = and %%y, %s : int\n  %%3 = %s %%1, %%2 : int\n  %%4 = neg %%3 : int\n  %%5 = add %%4, %%1 : int\n  ret %%5\n}\n", ma, off, mb, op)
						p, err := ssa.Parse(strings.NewReader(src))
						require.NoError(t, err)
						want := p.Modules[0].Functions[0]
						q, err := ssa.Parse(strings.NewReader(src))
						require.NoError(t, err)
						require.NoError(t, optimize.Run(q, optimize.O2, optimize.WithVerify()))
						got := q.Modules[0].Functions[0]
						for _, x := range inputs {
							for _, y := range inputs {
								w, werr := evaluate(want, x, y)
								g, gerr := evaluate(got, x, y)
								require.Equal(t, werr, gerr, "%s %s %s %s on %d %d", op, ma, mb, off, x, y)
								if werr == nil {
									require.Zero(t, w.Cmp(g), "%s %s %s %s on %d %d", op, ma, mb, off, x, y)
								}
							}
						}
					}
				}
			}
		}
	})

	t.Run("computes what the unoptimized loops compute", func(t *testing.T) {
		src, err := os.ReadFile("testdata/loop_param.py")
		require.NoError(t, err)
		src = append(src, "\ndef f(n):\n    return indexed(n) + strided(0, n) + backwards(n)\n"...)
		for _, name := range []string{"indexed", "strided", "backwards"} {
			for _, n := range []int64{0, 1, 2, 7, 50, -3} {
				want := funcNamed(t, build(t, "loop_param.py", string(src)), name)
				p := build(t, "loop_param.py", string(src))
				require.NoError(t, optimize.Run(p, optimize.O2, optimize.WithVerify()))
				args := []int64{n}
				if name == "strided" {
					args = []int64{0, n}
				}

				w, werr := evaluate(want, args...)
				g, gerr := evaluate(funcNamed(t, p, name), args...)

				require.Equal(t, werr, gerr, "%s(%d)", name, n)
				if werr == nil {
					require.Zero(t, w.Cmp(g), "%s(%d)", name, n)
				}
			}
		}
	})

	t.Run("keeps a loop with a large step and an unbounded stop as int, like CPython", func(t *testing.T) {
		src, err := os.ReadFile("testdata/large_step.py")
		require.NoError(t, err)
		p := build(t, "large_step.py", string(src))
		require.NoError(t, optimize.Run(p, optimize.O2, optimize.WithVerify()))
		for _, n := range []int64{0, 1, 4294967297, 12884901888, 3<<32 + 1} {
			want := funcNamed(t, build(t, "large_step.py", string(src)), "wide")

			w, werr := evaluate(want, n)
			g, gerr := evaluate(funcNamed(t, p, "wide"), n)

			require.Equal(t, werr, gerr)
			require.Zero(t, w.Cmp(g), "wide(%d)", n)
		}

		wide := printed(t, p)
		wide = wide[strings.Index(wide, "func @wide"):strings.Index(wide, "func @small")]
		require.NotContains(t, wide, "clampi64")
		require.NotContains(t, wide, "int2i32")
		require.Contains(t, wide, "add.ovf", "the index and the count are speculated, and overflow into the int loop")
	})

	t.Run("keeps len narrowed and marks the indices a loop proves non-negative", func(t *testing.T) {
		src, err := os.ReadFile("testdata/len_index.py")
		require.NoError(t, err)
		p := build(t, "len_index.py", string(src))
		require.NoError(t, optimize.Run(p, optimize.O2, optimize.WithVerify()))
		text := printed(t, p)
		fn := func(name, next string) string {
			from := strings.Index(text, "func @"+name)
			return text[from : from+strings.Index(text[from:], next)]
		}

		dot := fn("dot", "func @fill")
		require.Contains(t, dot, "len %xs : i32")
		require.NotContains(t, dot, "int2i32", "no conversion of the length in the loop")
		require.Equal(t, 2, strings.Count(dot, "!nonneg"))
		require.Equal(t, 1, strings.Count(fn("fill", "func @last"), "!nonneg"))
		require.NotContains(t, fn("last", "func @at"), "!nonneg", "a negative constant index is normalized")
		require.NotContains(t, fn("at", "module builtins"), "!nonneg", "an unbounded index is normalized")

		q := build(t, "len_index.py", string(src))
		require.NoError(t, optimize.Run(q, optimize.O0))
		require.NotContains(t, printed(t, q), "!nonneg")
	})

	t.Run("keeps an exported function and its int signature at every level", func(t *testing.T) {
		src := "def total(n: int, step: int) -> int:\n    s = 0\n    for i in range(n):\n        s += i * step\n    return s\n"
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "m.py", strings.NewReader(src))
		require.NoError(t, err)
		mod, info, err := types.Check(fset, "m.py", file, types.WithExports())
		require.NoError(t, err)
		for _, level := range []int{optimize.O0, optimize.O1, optimize.O2, optimize.O3} {
			p, err := ssa.Build(fset, mod, info)
			require.NoError(t, err)

			require.NoError(t, optimize.Run(p, level, optimize.WithVerify()))

			f := funcNamed(t, p, "total")
			require.True(t, f.Export, "level %d", level)
			require.Equal(t, "int", f.Params[0].Typ.String())
			require.Equal(t, "int", f.Params[1].Typ.String())
			require.Equal(t, "int", f.Result.String())
		}
	})

	t.Run("rejects a level outside O0 to O3", func(t *testing.T) {
		p := build(t, "m.py", "x = 1\n")

		require.ErrorIs(t, optimize.Run(p, 4), optimize.ErrLevel)
		require.ErrorIs(t, optimize.Run(p, -1), optimize.ErrLevel)
	})

	t.Run("verifies the corpus of the builder at every level", func(t *testing.T) {
		files, err := filepath.Glob("../ssa/testdata/*.py")
		require.NoError(t, err)
		for _, file := range files {
			src, err := os.ReadFile(file)
			require.NoError(t, err)
			for level := optimize.O0; level <= optimize.O3; level++ {
				p := buildAt(t, "../ssa/testdata", filepath.Base(file), string(src))

				require.NoError(t, optimize.Run(p, level, optimize.WithVerify()), "%s at O%d", file, level)
			}
		}
	})
}

func FuzzOptimize(f *testing.F) {
	seeds, err := filepath.Glob("testdata/*.py")
	require.NoError(f, err)
	more, err := filepath.Glob("../ssa/testdata/*.py")
	require.NoError(f, err)
	for _, seed := range append(seeds, more...) {
		src, err := os.ReadFile(seed)
		require.NoError(f, err)
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		fset := token.NewFileSet()
		mod, err := parser.ParseFile(fset, "f.py", bytes.NewReader(src))
		if err != nil {
			return
		}
		checked, info, err := types.Check(fset, "f.py", mod)
		if err != nil {
			return
		}
		p, err := ssa.Build(fset, checked, info)
		require.NoError(t, err, "%q", src)

		require.NoError(t, optimize.Run(p, optimize.O3, optimize.WithVerify()), "%q", src)

		var text bytes.Buffer
		require.NoError(t, ssa.Print(&text, p), "%q", src)
		q, err := ssa.Parse(bytes.NewReader(text.Bytes()))
		require.NoError(t, err, "%q\n%s", src, text.String())
		require.NoError(t, ssa.Verify(q), "%q", src)
	})
}

func build(t *testing.T, name, src string) *ssa.Program {
	t.Helper()
	return buildAt(t, "testdata", name, src)
}

func buildAt(t *testing.T, dir, name, src string) *ssa.Program {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, strings.NewReader(src))
	require.NoError(t, err)
	mod, info, err := types.Check(fset, name, file, types.WithFS(os.DirFS(dir), "/app"))
	require.NoError(t, err)
	p, err := ssa.Build(fset, mod, info)
	require.NoError(t, err)
	return p
}

func printed(t *testing.T, p *ssa.Program) string {
	t.Helper()
	var out bytes.Buffer
	require.NoError(t, ssa.Print(&out, p))
	return out.String()
}

func funcNamed(t *testing.T, p *ssa.Program, name string) *ssa.Function {
	t.Helper()
	for _, f := range p.Modules[0].Functions {
		if f.Name == name {
			return f
		}
	}
	require.FailNow(t, "no function "+name)
	return nil
}
