package builtins_test

import (
	"errors"
	"testing"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/builtins"
)

func TestRaise(t *testing.T) {
	require.EqualError(t, &builtins.Raise{Class: "ValueError", Message: "bad"}, "ValueError: bad")
	require.EqualError(t, &builtins.Raise{Class: "MemoryError"}, "MemoryError")

	var raised *builtins.Raise
	require.True(t, errors.As(errors.Join(errors.New("x"), &builtins.Raise{Class: "KeyError"}), &raised))
	require.Equal(t, "KeyError", raised.Class)
}

func TestExceptionArgs(t *testing.T) {
	vm := newVM(t)
	a, err := builtins.NewStr(vm, "a")
	require.NoError(t, err)

	args, err := builtins.ExceptionArgs(vm, a)

	require.NoError(t, err)
	require.Equal(t, types.KindRef, args.Kind())
}

func TestNewStr(t *testing.T) {
	vm := newVM(t)

	w, err := builtins.NewStr(vm, "hi")

	require.NoError(t, err)
	require.Equal(t, "hi", readStr(t, vm, w))
}

func TestNewException(t *testing.T) {
	vm := newVM(t)
	addr, err := vm.Alloc(types.NewStruct(vm.Heap(), types.NewStructType(types.StructField{Type: types.TypeI32()}), types.BoxI32(1)))
	require.NoError(t, err)

	exc, err := builtins.NewException(vm, types.BoxRef(addr))
	require.NoError(t, err)
	n, err := vm.RefCount(addr)
	require.NoError(t, err)
	require.Equal(t, 2, n)

	var found *builtins.Exception
	require.ErrorAs(t, error(exc), &found)
	require.NoError(t, found.Release(vm))
	n, err = vm.RefCount(addr)
	require.NoError(t, err)
	require.Equal(t, 1, n)

	_, err = builtins.NewException(vm, types.BoxI32(1))
	require.ErrorIs(t, err, builtins.ErrOperand)
}

func TestRuntime_ExceptionStr(t *testing.T) {
	vm := newVM(t)
	rt := builtins.NewRuntime(nil)
	tests := []struct {
		name     string
		items    []string
		keyError bool
		want     string
	}{
		{"no arguments", nil, false, ""},
		{"one argument is its str", []string{"bad"}, false, "bad"},
		{"several arguments are the tuple", []string{"a", "b"}, false, "('a', 'b')"},
		{"a KeyError shows the repr of its key", []string{"k"}, true, "'k'"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := argsOf(t, vm, tt.items...)

			got, err := rt.ExceptionStr(vm, args, tt.keyError)

			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestRuntime_ExceptionRepr(t *testing.T) {
	vm := newVM(t)
	rt := builtins.NewRuntime(nil)

	got, err := rt.ExceptionRepr(vm, "ValueError", argsOf(t, vm, "a", "b"))

	require.NoError(t, err)
	require.Equal(t, "ValueError('a', 'b')", got)
}

func argsOf(t *testing.T, vm *interp.Interpreter, items ...string) types.Boxed {
	t.Helper()
	words := make([]types.Boxed, len(items))
	for i, s := range items {
		w, err := builtins.NewStr(vm, s)
		require.NoError(t, err)
		words[i] = w
	}
	args, err := builtins.ExceptionArgs(vm, words...)
	require.NoError(t, err)
	return args
}
