package builtins_test

import (
	"errors"
	"testing"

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
