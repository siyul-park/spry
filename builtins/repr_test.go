package builtins_test

import (
	"testing"

	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/builtins"
)

func TestRepr(t *testing.T) {
	rt := builtins.NewRuntime(nil)

	tests := []struct {
		name string
		desc string
		word func(t *testing.T, vm interface {
			Alloc(types.Value) (int, error)
		}) types.Boxed
		want string
	}{
		{"floats", "list<f64>", func(t *testing.T, vm interface {
			Alloc(types.Value) (int, error)
		}) types.Boxed {
			return f64s(t, vm, 1, 2.5)
		}, "[1.0, 2.5]"},
		{"empty list", "list<none>", func(t *testing.T, vm interface {
			Alloc(types.Value) (int, error)
		}) types.Boxed {
			return f64s(t, vm)
		}, "[]"},
		{"strings are quoted", "list<str>", func(t *testing.T, vm interface {
			Alloc(types.Value) (int, error)
		}) types.Boxed {
			return strList(t, rt, vm, "a", "it's")
		}, `['a', "it's"]`},
		{"a variadic tuple", "tuple<str...>", func(t *testing.T, vm interface {
			Alloc(types.Value) (int, error)
		}) types.Boxed {
			return strList(t, rt, vm, "a")
		}, "('a',)"},
		{"a variadic tuple of two", "tuple<str...>", func(t *testing.T, vm interface {
			Alloc(types.Value) (int, error)
		}) types.Boxed {
			return strList(t, rt, vm, "a", "b")
		}, "('a', 'b')"},
		{"an unknown element is read from its word", "list<any>", func(t *testing.T, vm interface {
			Alloc(types.Value) (int, error)
		}) types.Boxed {
			return strList(t, rt, vm, "x")
		}, "['x']"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vm := newVM(t)

			got, err := call(t, rt, vm, "spry.repr", "value", tt.word(t, vm), strWord(t, vm, tt.desc))

			require.NoError(t, err)
			require.Equal(t, tt.want, readStr(t, vm, got[0]))
		})
	}

	t.Run("a fixed tuple is a struct", func(t *testing.T) {
		vm := newVM(t)
		typ := types.NewStructType(types.NewStructField(types.TypeAny()), types.NewStructField(types.TypeString()), types.NewStructField(types.TypeF64()))
		s := strWord(t, vm, "k")
		addr, err := vm.Alloc(types.NewStruct(nil, typ, types.BoxI64(7), s, types.BoxF64(0.5)))
		require.NoError(t, err)

		got, err := call(t, rt, vm, "spry.repr", "value", types.BoxRef(addr), strWord(t, vm, "tuple<int,str,f64>"))

		require.NoError(t, err)
		require.Equal(t, "(7, 'k', 0.5)", readStr(t, vm, got[0]))
	})

	t.Run("a null reference is None", func(t *testing.T) {
		vm := newVM(t)
		arr := types.NewArray(nil, types.NewArrayType(types.TypeAny()), 0)
		arr.Append(types.BoxedNull)
		addr, err := vm.Alloc(arr)
		require.NoError(t, err)

		got, err := call(t, rt, vm, "spry.repr", "value", types.BoxRef(addr), strWord(t, vm, "list<none>"))

		require.NoError(t, err)
		require.Equal(t, "[None]", readStr(t, vm, got[0]))
	})
}
