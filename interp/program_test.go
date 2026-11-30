package interp_test

import (
	"bytes"
	"testing"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/builtins"
	"github.com/siyul-park/spry/interp"
	"github.com/siyul-park/spry/token"
)

var (
	sigIntInt = builtins.Signature{Params: []string{"int", "int"}, Result: "int"}
	sigStr    = builtins.Signature{Params: []string{"str"}, Result: "none"}
)

// stub is the placeholder of an import: the function type of its signature
// with an UNREACHABLE body.
func stub(name string, params []types.Type, results ...types.Type) *types.Function {
	return &types.Function{
		Typ:  &types.FunctionType{Params: params, Returns: results},
		Code: instr.Marshal([]instr.Instruction{instr.MustNew(instr.UNREACHABLE)}),
		Name: name,
	}
}

// at returns the ip of instrs[n].
func at(instrs []instr.Instruction, n int) int {
	ip := 0
	for _, in := range instrs[:n] {
		ip += len(in)
	}
	return ip
}

func TestNewProgram(t *testing.T) {
	anyT := types.TypeAny()
	main := interp.Func{Const: -1, QualName: "<module>", Module: "__main__", File: "m.py"}
	add := func() *types.Function { return stub("spry.int.add", []types.Type{anyT, anyT}, anyT) }

	tests := []struct {
		name    string
		code    *program.Program
		funcs   []interp.Func
		sources []interp.Source
		imports []interp.Import
		exports []interp.Export
		ok      bool
	}{
		{
			name:    "import and export of the declared type",
			code:    program.New(nil, program.WithConstants(add())),
			funcs:   []interp.Func{main, {Const: 0, QualName: "add"}},
			imports: []interp.Import{{Const: 0, Module: "spry.int", Name: "add", Type: sigIntInt}},
			exports: []interp.Export{{Const: 0, Module: "__main__", Name: "add", Params: []string{"a", "b"}, Type: sigIntInt}},
			ok:      true,
		},
		{
			name:  "func names a constant that is not a function",
			code:  program.New(nil, program.WithConstants(types.String("x"))),
			funcs: []interp.Func{main, {Const: 0}},
		},
		{
			name:  "constant described by two funcs",
			code:  program.New(nil, program.WithConstants(add())),
			funcs: []interp.Func{{Const: 0}, {Const: 0}},
		},
		{
			name:    "import of a constant that is not a function",
			code:    program.New(nil, program.WithConstants(types.String("x"))),
			imports: []interp.Import{{Const: 0, Module: "spry.int", Name: "add", Type: sigIntInt}},
		},
		{
			name:    "import of another function type",
			code:    program.New(nil, program.WithConstants(add())),
			imports: []interp.Import{{Const: 0, Module: "spry.int", Name: "add", Type: builtins.Signature{Params: []string{"int", "int"}, Result: "i1"}}},
		},
		{
			name:    "export of another function type",
			code:    program.New(nil, program.WithConstants(add())),
			exports: []interp.Export{{Const: 0, Module: "__main__", Name: "add", Type: sigStr}},
		},
		{
			name:    "export with a name missing for a parameter",
			code:    program.New(nil, program.WithConstants(add())),
			exports: []interp.Export{{Const: 0, Module: "__main__", Name: "add", Params: []string{"a"}, Type: sigIntInt}},
		},
		{
			name:    "import of a constant out of the pool",
			code:    program.New(nil),
			imports: []interp.Import{{Const: 3, Module: "spry.int", Name: "add", Type: sigIntInt}},
		},
		{
			name:  "source ID of the top-level code beyond the source map",
			code:  program.New(nil, program.WithPositions(instr.Position{IP: 0, Source: 1})),
			funcs: []interp.Func{main},
		},
		{
			name: "source ID of a function beyond the source map",
			code: program.New(nil, program.WithConstants(&types.Function{
				Typ:       &types.FunctionType{},
				Positions: []instr.Position{{IP: 0, Source: 2}},
			})),
			funcs:   []interp.Func{main, {Const: 0}},
			sources: []interp.Source{{Func: 0}},
		},
		{
			name:    "source of a func that does not exist",
			code:    program.New(nil),
			funcs:   []interp.Func{main},
			sources: []interp.Source{{Func: 1}},
		},
		{
			name:    "source IDs inside the source map",
			code:    program.New(nil, program.WithPositions(instr.Position{IP: 0, Source: 1})),
			funcs:   []interp.Func{main},
			sources: []interp.Source{{Func: 0, Pos: token.Position{Line: 1, Column: 1}}},
			ok:      true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := interp.NewProgram(tt.code, tt.funcs, tt.sources, nil, tt.imports, tt.exports)

			if tt.ok {
				require.NoError(t, err)
				require.NotNil(t, p)
				return
			}
			require.ErrorIs(t, err, interp.ErrProgram)
			require.Nil(t, p)
		})
	}

	_, err := interp.NewProgram(nil, nil, nil, nil, nil, nil)
	require.ErrorIs(t, err, interp.ErrProgram)
}

func TestProgram_Position(t *testing.T) {
	body := []instr.Instruction{
		instr.MustNew(instr.I32_CONST, 1),
		instr.MustNew(instr.I32_CONST, 2),
		instr.MustNew(instr.I32_ADD),
		instr.MustNew(instr.RETURN),
	}
	fn := &types.Function{
		Typ:       &types.FunctionType{Returns: []types.Type{types.TypeI32()}},
		Code:      instr.Marshal(body),
		Positions: []instr.Position{{IP: 0, Source: 1}, {IP: at(body, 2), Source: 2}},
	}
	code := program.New(nil, program.WithConstants(fn))
	funcs := []interp.Func{{Const: -1, QualName: "<module>"}, {Const: 0, QualName: "f", Module: "m", File: "m.py", Line: 3}}
	sources := []interp.Source{
		{Func: 1, Pos: token.Position{Line: 4, Column: 5}, End: token.Position{Line: 4, Column: 6}},
		{Func: 1, Pos: token.Position{Line: 4, Column: 9}, End: token.Position{Line: 4, Column: 14}, Trap: interp.TrapZeroDivision},
	}
	p, err := interp.NewProgram(code, funcs, sources, nil, nil, nil)
	require.NoError(t, err)

	tests := []struct {
		name   string
		fn, ip int
		want   interp.Source
		ok     bool
	}{
		{"first instruction", 1, 0, sources[0], true},
		{"inside the first range", 1, at(body, 1), sources[0], true},
		{"start of the second range", 1, at(body, 2), sources[1], true},
		{"last instruction", 1, at(body, 3), sources[1], true},
		{"function without positions", 0, 0, interp.Source{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, src, ok := p.Position(tt.fn, tt.ip)

			require.Equal(t, tt.ok, ok)
			require.Equal(t, tt.want, src)
			require.Equal(t, funcs[tt.fn], f)
		})
	}

	_, _, ok := p.Position(5, 0)
	require.False(t, ok)
	_, _, ok = p.Position(-1, 0)
	require.False(t, ok)
}

func TestProgram_Print(t *testing.T) {
	body := []instr.Instruction{
		instr.MustNew(instr.I32_CONST, 1),
		instr.MustNew(instr.I32_CONST, 2),
		instr.MustNew(instr.I32_ADD),
		instr.MustNew(instr.RETURN),
	}
	fn := &types.Function{
		Name:      "m.f",
		Typ:       &types.FunctionType{Returns: []types.Type{types.TypeI32()}},
		Code:      instr.Marshal(body),
		Positions: []instr.Position{{IP: 0, Source: 1}, {IP: at(body, 1), Source: 1}, {IP: at(body, 2), Source: 2}},
	}
	top := []instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}
	code := program.New(top, program.WithConstants(fn), program.WithPositions(instr.Position{IP: 0, Source: 3}))
	funcs := []interp.Func{
		{Const: -1, QualName: "<module>", Module: "m", File: "m.py"},
		{
			Const: 0, QualName: "f", Module: "m", File: "m.py", Line: 1,
			Locals: []interp.Local{{Name: "x", Slot: 0}},
			Labels: []interp.Label{{Name: "entry", IP: 0}},
		},
	}
	sources := []interp.Source{
		{Func: 1, Pos: token.Position{Line: 2, Column: 5}},
		{Func: 1, Pos: token.Position{Line: 3, Column: 5}},
		{Func: 0, Pos: token.Position{Line: 5, Column: 1}},
	}
	p, err := interp.NewProgram(code, funcs, sources, nil, nil, nil)
	require.NoError(t, err)

	var out bytes.Buffer
	require.NoError(t, p.Print(&out))

	require.Equal(t, `; func m.<module>
.code
; m.py:5
0000:	const.get 0x0000
0003:	call
.constants
0000:	func() i32
	name "m.f"
	position ip=0 source=1
	position ip=5 source=1
	position ip=10 source=2
	; local 0 x
	; @entry
	; m.py:2
	0000:	i32.const 0x00000001
	0005:	i32.const 0x00000002
	; m.py:3
	0010:	i32.add
	0011:	return
.positions
0000:	ip=0 source=3
`, out.String())
}
