package builtins_test

import (
	"testing"

	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/builtins"
)

func TestSliceIndices(t *testing.T) {
	tests := []struct {
		name         string
		n            int
		lo, hi, step int64
		mask         int
		want         []int
		err          bool
	}{
		{"whole", 4, 0, 0, 0, builtins.SliceNoLo | builtins.SliceNoHi | builtins.SliceNoStep, []int{0, 1, 2, 3}, false},
		{"middle", 5, 1, 3, 1, 0, []int{1, 2}, false},
		{"negative bounds", 5, -3, -1, 1, 0, []int{2, 3}, false},
		{"clamped", 3, -10, 10, 1, 0, []int{0, 1, 2}, false},
		{"reversed", 4, 0, 0, -1, builtins.SliceNoLo | builtins.SliceNoHi, []int{3, 2, 1, 0}, false},
		{"stride", 6, 0, 0, 2, builtins.SliceNoLo | builtins.SliceNoHi, []int{0, 2, 4}, false},
		{"backwards range", 5, 3, 0, -2, 0, []int{3, 1}, false},
		{"empty", 3, 2, 1, 1, 0, nil, false},
		{"zero step", 3, 0, 0, 0, builtins.SliceNoLo, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := builtins.SliceIndices(tt.n, tt.lo, tt.hi, tt.step, tt.mask)

			if tt.err {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestSeq(t *testing.T) {
	rt := builtins.NewRuntime(nil)

	t.Run("slice keeps the representation of the source", func(t *testing.T) {
		vm := newVM(t)
		xs := f64s(t, vm, 1, 2, 3, 4)

		got, err := call(t, rt, vm, "spry.seq", "slice", xs, types.BoxI64(1), types.BoxI64(0), types.BoxI64(0), types.BoxI32(builtins.SliceNoHi|builtins.SliceNoStep))

		require.NoError(t, err)
		v, err := vm.Load(got[0].Ref())
		require.NoError(t, err)
		require.Equal(t, types.TypedArray[float64]{2, 3, 4}, v)
	})

	t.Run("slice of a ref array retains the items", func(t *testing.T) {
		vm := newVM(t)
		xs := strList(t, rt, vm, "a", "b", "c")

		got, err := call(t, rt, vm, "spry.seq", "slice", xs, types.BoxI64(0), types.BoxI64(0), types.BoxI64(-1), types.BoxI32(builtins.SliceNoLo|builtins.SliceNoHi))

		require.NoError(t, err)
		v, err := vm.Load(got[0].Ref())
		require.NoError(t, err)
		arr := v.(*types.Array)
		require.Equal(t, 3, arr.Len())
		require.Equal(t, "c", readStr(t, vm, arr.Index(0)))
		require.Equal(t, "a", readStr(t, vm, arr.Index(2)))
	})

	t.Run("add and mul", func(t *testing.T) {
		vm := newVM(t)
		a, b := f64s(t, vm, 1), f64s(t, vm, 2, 3)

		sum, err := call(t, rt, vm, "spry.seq", "add", a, b)
		require.NoError(t, err)
		rep, err := call(t, rt, vm, "spry.seq", "mul", a, types.BoxI64(3))
		require.NoError(t, err)

		v, _ := vm.Load(sum[0].Ref())
		require.Equal(t, types.TypedArray[float64]{1, 2, 3}, v)
		v, _ = vm.Load(rep[0].Ref())
		require.Equal(t, types.TypedArray[float64]{1, 1, 1}, v)
	})

	t.Run("eq compares by value", func(t *testing.T) {
		vm := newVM(t)
		tests := []struct {
			a, b types.Boxed
			want bool
		}{
			{f64s(t, vm, 1, 2), f64s(t, vm, 1, 2), true},
			{f64s(t, vm, 1, 2), f64s(t, vm, 1, 3), false},
			{f64s(t, vm, 1), f64s(t, vm, 1, 2), false},
			{strList(t, rt, vm, "a", "b"), strList(t, rt, vm, "a", "b"), true},
			{strList(t, rt, vm, "a"), strList(t, rt, vm, "b"), false},
		}
		for _, tt := range tests {
			got, err := call(t, rt, vm, "spry.seq", "eq", tt.a, tt.b)

			require.NoError(t, err)
			require.Equal(t, tt.want, got[0].Bool())
		}
	})

	t.Run("contains and count", func(t *testing.T) {
		vm := newVM(t)
		xs := strList(t, rt, vm, "a", "b", "a")

		has, err := call(t, rt, vm, "spry.seq", "contains", xs, strWord(t, vm, "b"))
		require.NoError(t, err)
		n, err := call(t, rt, vm, "spry.seq", "count", xs, strWord(t, vm, "a"))
		require.NoError(t, err)

		require.True(t, has[0].Bool())
		require.Equal(t, types.BoxI64(2), n[0])
	})

	t.Run("pop insert extend reverse on a ref array", func(t *testing.T) {
		vm := newVM(t)
		xs := strList(t, rt, vm, "a", "b")

		_, err := call(t, rt, vm, "spry.seq", "insert", xs, types.BoxI64(1), strWord(t, vm, "x"))
		require.NoError(t, err)
		_, err = call(t, rt, vm, "spry.seq", "extend", xs, strList(t, rt, vm, "y"))
		require.NoError(t, err)
		_, err = call(t, rt, vm, "spry.seq", "reverse", xs)
		require.NoError(t, err)
		last, err := call(t, rt, vm, "spry.seq", "pop", xs, types.BoxI64(-1))
		require.NoError(t, err)

		require.Equal(t, "a", readStr(t, vm, last[0]))
		v, _ := vm.Load(xs.Ref())
		arr := v.(*types.Array)
		var got []string
		for i := 0; i < arr.Len(); i++ {
			got = append(got, readStr(t, vm, arr.Index(i)))
		}
		require.Equal(t, []string{"y", "b", "x"}, got)
	})

	t.Run("pop insert reverse on a typed array", func(t *testing.T) {
		vm := newVM(t)
		xs := f64s(t, vm, 1, 2, 3)

		_, err := call(t, rt, vm, "spry.seq", "insert", xs, types.BoxI64(0), types.BoxF64(9))
		require.NoError(t, err)
		_, err = call(t, rt, vm, "spry.seq", "reverse", xs)
		require.NoError(t, err)
		first, err := call(t, rt, vm, "spry.seq", "pop", xs, types.BoxI64(0))
		require.NoError(t, err)

		require.Equal(t, 3.0, first[0].F64())
		v, _ := vm.Load(xs.Ref())
		require.Equal(t, types.TypedArray[float64]{2, 1, 9}, v)
	})

	t.Run("pop of an empty list or out of range raises IndexError", func(t *testing.T) {
		vm := newVM(t)

		_, err := call(t, rt, vm, "spry.seq", "pop", f64s(t, vm), types.BoxI64(-1))
		var raised *builtins.Raise
		require.ErrorAs(t, err, &raised)
		require.Equal(t, "pop from empty list", raised.Message)
		_, err = call(t, rt, vm, "spry.seq", "pop", f64s(t, vm, 1), types.BoxI64(5))
		require.ErrorAs(t, err, &raised)
		require.Equal(t, "pop index out of range", raised.Message)
	})

	t.Run("unpack raises the ValueError of the length", func(t *testing.T) {
		vm := newVM(t)
		tests := []struct {
			xs   types.Boxed
			n    int64
			want string
		}{
			{f64s(t, vm, 1), 2, "not enough values to unpack (expected 2, got 1)"},
			{f64s(t, vm, 1, 2, 3), 2, "too many values to unpack (expected 2, got 3)"},
		}
		for _, tt := range tests {
			_, err := call(t, rt, vm, "spry.seq", "unpack", tt.xs, types.BoxI64(tt.n))

			var raised *builtins.Raise
			require.ErrorAs(t, err, &raised)
			require.Equal(t, "ValueError", raised.Class)
			require.Equal(t, tt.want, raised.Message)
		}
	})

	t.Run("a non sequence is an operand error", func(t *testing.T) {
		vm := newVM(t)

		_, err := call(t, rt, vm, "spry.seq", "eq", strWord(t, vm, "x"), types.BoxI64(1))
		require.NoError(t, err)
		_, err = call(t, rt, vm, "spry.seq", "reverse", types.BoxI64(1))
		require.ErrorIs(t, err, builtins.ErrOperand)
	})
}

func f64s(t *testing.T, vm interface {
	Alloc(types.Value) (int, error)
}, xs ...float64) types.Boxed {
	t.Helper()
	addr, err := vm.Alloc(types.TypedArray[float64](xs))
	require.NoError(t, err)
	return types.BoxRef(addr)
}

func strList(t *testing.T, rt *builtins.Runtime, vm interface {
	Alloc(types.Value) (int, error)
}, parts ...string) types.Boxed {
	t.Helper()
	arr := types.NewArray(nil, types.NewArrayType(types.TypeString()), 0)
	for _, p := range parts {
		addr, err := vm.Alloc(types.String(p))
		require.NoError(t, err)
		arr.Append(types.BoxRef(addr))
	}
	addr, err := vm.Alloc(arr)
	require.NoError(t, err)
	return types.BoxRef(addr)
}
