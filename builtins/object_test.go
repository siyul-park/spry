package builtins_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/builtins"
)

func TestRuntime_Object(t *testing.T) {
	rt := builtins.NewRuntime(nil)

	t.Run("noattr raises the AttributeError of an attribute of None", func(t *testing.T) {
		vm := newVM(t)

		_, err := call(t, rt, vm, "spry.object", "noattr", strWord(t, vm, "x"))

		require.EqualError(t, err, "AttributeError: 'NoneType' object has no attribute 'x'")
	})

	t.Run("repr shows the class name and a fixed address", func(t *testing.T) {
		vm := newVM(t)

		got, err := call(t, rt, vm, "spry.object", "repr", strWord(t, vm, "__main__.C"))

		require.NoError(t, err)
		require.Equal(t, "<__main__.C object at 0x7f0000000000>", readStr(t, vm, got[0]))
	})

	t.Run("raise raises the named exception with the message", func(t *testing.T) {
		vm := newVM(t)

		_, err := call(t, rt, vm, "spry.object", "raise", strWord(t, vm, "NameError"), strWord(t, vm, "free variable 'f'"))

		require.EqualError(t, err, "NameError: free variable 'f'")
	})
}
