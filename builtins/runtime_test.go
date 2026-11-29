package builtins_test

import (
	"context"
	"math/big"
	"testing"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/builtins"
)

func TestFunctionType(t *testing.T) {
	tests := []struct {
		name string
		sig  builtins.Signature
		want *types.FunctionType
		err  bool
	}{
		{"scalars", builtins.Signature{Params: []string{"int", "f64", "i1", "str"}, Result: "int"},
			&types.FunctionType{Params: []types.Type{types.TypeAny(), types.TypeF64(), types.TypeI1(), types.TypeString()}, Returns: []types.Type{types.TypeAny()}}, false},
		{"i32 and any", builtins.Signature{Params: []string{"i32", "any"}, Result: "any"},
			&types.FunctionType{Params: []types.Type{types.TypeI32(), types.TypeAny()}, Returns: []types.Type{types.TypeAny()}}, false},
		{"none result", builtins.Signature{Params: []string{"str"}, Result: "none"},
			&types.FunctionType{Params: []types.Type{types.TypeString()}}, false},
		{"unmapped parameter", builtins.Signature{Params: []string{"list<str>"}, Result: "none"}, nil, true},
		{"unmapped result", builtins.Signature{Result: "list<str>"}, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := builtins.FunctionType(tt.sig)

			if tt.err {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.True(t, tt.want.Equals(got))
		})
	}
}

func TestRuntime_Lookup(t *testing.T) {
	rt := builtins.NewRuntime(nil)

	tests := []struct {
		module, name string
		sig          builtins.Signature
		params       []types.Type
		returns      []types.Type
	}{
		{"spry.int", "add", builtins.Signature{Params: []string{"int", "int"}, Result: "int"}, []types.Type{types.TypeAny(), types.TypeAny()}, []types.Type{types.TypeAny()}},
		{"spry.int", "lt", builtins.Signature{Params: []string{"int", "int"}, Result: "i1"}, []types.Type{types.TypeAny(), types.TypeAny()}, []types.Type{types.TypeI1()}},
		{"spry.int", "str", builtins.Signature{Params: []string{"int"}, Result: "str"}, []types.Type{types.TypeAny()}, []types.Type{types.TypeString()}},
		{"spry.int", "tofloat", builtins.Signature{Params: []string{"int"}, Result: "f64"}, []types.Type{types.TypeAny()}, []types.Type{types.TypeF64()}},
		{"spry.str", "len", builtins.Signature{Params: []string{"str"}, Result: "int"}, []types.Type{types.TypeString()}, []types.Type{types.TypeAny()}},
		{"spry.str", "print", builtins.Signature{Params: []string{"str"}, Result: "none"}, []types.Type{types.TypeString()}, nil},
		{"spry.none", "str", builtins.Signature{Result: "str"}, nil, []types.Type{types.TypeString()}},
	}
	for _, tt := range tests {
		t.Run(tt.module+"."+tt.name, func(t *testing.T) {
			e, ok := rt.Lookup(tt.module, tt.name)
			require.True(t, ok)
			require.True(t, tt.sig.Equal(e.Signature), e.Signature.String())
			require.Equal(t, tt.params, e.Func.Typ.Params)
			require.Equal(t, tt.returns, e.Func.Typ.Returns)
		})
	}

	_, ok := rt.Lookup("spry.int", "missing")
	require.False(t, ok)
}

func TestLinkedCall(t *testing.T) {
	rt := builtins.NewRuntime(nil)
	div, ok := rt.Lookup("spry.int", "floordiv")
	require.True(t, ok)
	prog := program.NewBuilder().
		Globals(div.Func.Typ).
		Emit(instr.I64_CONST, 7).
		Emit(instr.I64_CONST, 0).
		Emit(instr.GLOBAL_GET, 0).
		Emit(instr.CALL).
		MustBuild()
	vm, err := interp.New(prog)
	require.NoError(t, err)
	defer vm.Close()
	addr, err := vm.Alloc(div.Func)
	require.NoError(t, err)
	require.NoError(t, vm.SetGlobal(0, types.BoxRef(addr)))

	err = vm.Run(context.Background())

	var raised *builtins.Raise
	require.ErrorAs(t, err, &raised)
	require.Equal(t, "ZeroDivisionError", raised.Class)
}

func TestRuntime_SetFuncNames(t *testing.T) {
	t.Run("the repr of a function shows its qualified name and a fixed address", func(t *testing.T) {
		vm := newVM(t)
		fnAddr, err := vm.Alloc(types.NewFunction(&types.FunctionType{}, nil, nil))
		require.NoError(t, err)
		clAddr, err := vm.Alloc(types.NewClosure(&types.FunctionType{}, types.Ref(fnAddr), nil))
		require.NoError(t, err)
		rt := builtins.NewRuntime(nil)
		rt.SetFuncNames(map[int]string{fnAddr: "outer.<locals>.inner"})

		for _, addr := range []int{fnAddr, clAddr} {
			got, err := call(t, rt, vm, "spry.repr", "any", types.BoxRef(addr))

			require.NoError(t, err)
			require.Equal(t, "<function outer.<locals>.inner at 0x7f0000000000>", readStr(t, vm, got[0]))
		}
	})
}

func newVM(t *testing.T) *interp.Interpreter {
	t.Helper()
	vm, err := interp.New(program.New(nil))
	require.NoError(t, err)
	t.Cleanup(func() { _ = vm.Close() })
	return vm
}

func intWord(t *testing.T, rt *builtins.Runtime, vm *interp.Interpreter, dec string) types.Boxed {
	t.Helper()
	x, ok := new(big.Int).SetString(dec, 10)
	require.True(t, ok, dec)
	w, err := rt.NewInt(vm, x)
	require.NoError(t, err)
	return w
}

func strWord(t *testing.T, vm *interp.Interpreter, s string) types.Boxed {
	t.Helper()
	addr, err := vm.Alloc(types.String(s))
	require.NoError(t, err)
	return types.BoxRef(addr)
}

func readStr(t *testing.T, vm *interp.Interpreter, w types.Boxed) string {
	t.Helper()
	v, err := vm.Load(w.Ref())
	require.NoError(t, err)
	return string(v.(types.String))
}

func call(t *testing.T, rt *builtins.Runtime, vm *interp.Interpreter, module, name string, args ...types.Boxed) ([]types.Boxed, error) {
	t.Helper()
	e, ok := rt.Lookup(module, name)
	require.True(t, ok, "%s.%s", module, name)
	return e.Func.Fn(vm, args)
}

// isWide reports whether the int word w is a bigint object.
func isWide(t *testing.T, vm *interp.Interpreter, w types.Boxed) bool {
	t.Helper()
	if w.Kind() != types.KindRef {
		return false
	}
	v, err := vm.Load(w.Ref())
	require.NoError(t, err)
	_, ok := v.(*builtins.Bigint)
	return ok
}
