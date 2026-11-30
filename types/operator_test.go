package types_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/builtins"
	"github.com/siyul-park/spry/types"
)

// TestDynamicOperators keeps the checker's table of operator methods in step
// with the host and the compiler: the dunders that spry.dyn implements.
func TestDynamicOperators(t *testing.T) {
	ops := types.DynamicOperators()

	t.Run("covers every operator the host dispatches", func(t *testing.T) {
		for _, name := range builtins.DynBinary {
			if name == "__contains__" || name == "__getitem__" || name == "__eq__" {
				continue
			}
			_, ok := ops[name]
			require.True(t, ok, "%s is dispatched by spry.dyn but not escaped by the checker", name)
		}
		for _, name := range []string{"__neg__", "__pos__", "__invert__", "__bool__"} {
			_, ok := ops[name]
			require.True(t, ok, name)
		}
	})

	t.Run("names the reflected methods of the host", func(t *testing.T) {
		for name, reflected := range builtins.DynReflected {
			if name == reflected {
				continue
			}
			require.Contains(t, ops[name], reflected, "%s", name)
		}
	})

	t.Run("names only methods the host dispatches", func(t *testing.T) {
		known := append(slices.Clone(builtins.DynBinary), builtins.DynUnary...)
		for _, r := range builtins.DynReflected {
			known = append(known, r)
		}
		for name, reflected := range ops {
			for _, n := range append([]string{name}, reflected...) {
				if _, ok := builtins.InPlace[n]; ok {
					continue
				}
				require.Contains(t, append(known, "__matmul__", "__rmatmul__", "__setitem__", "__delitem__", "__len__"), n)
			}
		}
	})
}
