package builtins_test

import (
	"math"
	"testing"

	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/builtins"
)

func TestBigint(t *testing.T) {
	rt := builtins.NewRuntime(nil)
	vm := newVM(t)
	w := intWord(t, rt, vm, "-18446744073709551617")

	v, err := vm.Load(w.Ref())
	require.NoError(t, err)

	b, ok := v.(*builtins.Bigint)
	require.True(t, ok)
	require.Equal(t, "-18446744073709551617", b.Value().String())
	require.Equal(t, "-18446744073709551617", b.String())
}

func TestNewInt(t *testing.T) {
	rt := builtins.NewRuntime(nil)

	t.Run("a value that fits is an i64 word", func(t *testing.T) {
		vm := newVM(t)
		inline := intWord(t, rt, vm, "-281474976710656")
		wide := intWord(t, rt, vm, "9223372036854775807")

		require.Equal(t, types.KindI64, inline.Kind())
		require.False(t, isWide(t, vm, wide))
		v, err := vm.Load(wide.Ref())
		require.NoError(t, err)
		require.Equal(t, types.I64(math.MaxInt64), v)
	})

	t.Run("an int64 is the word NewInt makes of it", func(t *testing.T) {
		vm := newVM(t)

		for _, x := range []int64{0, -1, 1 << 47, -1 << 48, math.MaxInt64, math.MinInt64} {
			w, err := rt.NewInt64(vm, x)
			require.NoError(t, err)
			got, err := builtins.Int(vm, w)
			require.NoError(t, err)
			require.Equal(t, x, got.Int64())
			require.Equal(t, w.Kind(), intWord(t, rt, vm, got.String()).Kind())
		}
	})

	t.Run("equal bigints are one object", func(t *testing.T) {
		vm := newVM(t)
		a := intWord(t, rt, vm, "18446744073709551616")
		b := intWord(t, rt, vm, "18446744073709551616")
		sum, err := call(t, rt, vm, "spry.int", "add", intWord(t, rt, vm, "9223372036854775807"), intWord(t, rt, vm, "9223372036854775809"))
		require.NoError(t, err)

		require.True(t, isWide(t, vm, a))
		require.Equal(t, a, b)
		require.Equal(t, a, sum[0])
		n, err := vm.RefCount(a.Ref())
		require.NoError(t, err)
		require.Equal(t, 3, n)
	})

	t.Run("a freed bigint leaves the table", func(t *testing.T) {
		vm := newVM(t)
		a := intWord(t, rt, vm, "-18446744073709551617")
		require.NoError(t, vm.Release(a.Ref()))
		_, err := vm.RefCount(a.Ref())
		require.Error(t, err)

		b := intWord(t, rt, vm, "-18446744073709551617")

		x, err := builtins.Int(vm, b)
		require.NoError(t, err)
		require.Equal(t, "-18446744073709551617", x.String())
	})
}

func TestInt(t *testing.T) {
	rt := builtins.NewRuntime(nil)
	vm := newVM(t)

	_, err := builtins.Int(vm, types.BoxF64(1.5))
	require.ErrorIs(t, err, builtins.ErrOperand)

	_, err = builtins.Int(vm, strWord(t, vm, "1"))
	require.ErrorIs(t, err, builtins.ErrOperand)

	x, err := builtins.Int(vm, intWord(t, rt, vm, "-9223372036854775808"))
	require.NoError(t, err)
	require.Equal(t, int64(math.MinInt64), x.Int64())
}
