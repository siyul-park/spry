package builtins_test

import (
	"testing"

	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/builtins"
)

func TestDynBinary(t *testing.T) {
	rt := builtins.NewRuntime(nil)
	vm := newVM(t)
	i := func(s string) types.Boxed { return intWord(t, rt, vm, s) }
	none := types.BoxRef(0)

	t.Run("promotes an int overflow to a bigint", func(t *testing.T) {
		got, err := call(t, rt, vm, "spry.dyn", "__add__", i("9223372036854775807"), i("1"), types.BoxI32(-1), types.BoxI32(-1))

		require.NoError(t, err)
		require.True(t, isWide(t, vm, got[0]))
	})

	t.Run("adds a float to an int", func(t *testing.T) {
		got, err := call(t, rt, vm, "spry.dyn", "__add__", i("1"), types.BoxF64(2.5), types.BoxI32(-1), types.BoxI32(-1))

		require.NoError(t, err)
		require.Equal(t, 3.5, got[0].F64())
	})

	t.Run("concatenates two strings", func(t *testing.T) {
		got, err := call(t, rt, vm, "spry.dyn", "__add__", strWord(t, vm, "a"), strWord(t, vm, "b"), types.BoxI32(-1), types.BoxI32(-1))

		require.NoError(t, err)
		require.Equal(t, "ab", readStr(t, vm, got[0]))
	})

	t.Run("compares an int with a float exactly", func(t *testing.T) {
		got, err := call(t, rt, vm, "spry.dyn", "__lt__", i("9007199254740993"), types.BoxF64(9007199254740992), types.BoxI32(-1), types.BoxI32(-1))

		require.NoError(t, err)
		require.False(t, got[0].Bool())
	})

	t.Run("repeats a str", func(t *testing.T) {
		got, err := call(t, rt, vm, "spry.dyn", "__mul__", strWord(t, vm, "ab"), i("3"), types.BoxI32(-1), types.BoxI32(-1))

		require.NoError(t, err)
		require.Equal(t, "ababab", readStr(t, vm, got[0]))
	})

	t.Run("tests a substring", func(t *testing.T) {
		got, err := call(t, rt, vm, "spry.dyn", "__contains__", strWord(t, vm, "abc"), strWord(t, vm, "bc"), types.BoxI32(-1), types.BoxI32(-1))

		require.NoError(t, err)
		require.True(t, got[0].Bool())
	})

	errs := []struct {
		name string
		attr string
		a, b types.Boxed
		want string
	}{
		{"str times a huge int", "__mul__", strWord(t, vm, "a"), i("1180591620717411303424"), "OverflowError: cannot fit 'int' into an index-sized integer"},
		{"int in an int", "__contains__", i("1"), i("1"), "TypeError: argument of type 'int' is not a container or iterable"},
		{"int in a str", "__contains__", strWord(t, vm, "a"), i("1"), "TypeError: 'in <string>' requires string as left operand, not int"},
		{"subscript of None", "__getitem__", none, i("1"), "TypeError: 'NoneType' object is not subscriptable"},
		{"str subscripted by a str", "__getitem__", strWord(t, vm, "a"), strWord(t, vm, "b"), "TypeError: string indices must be integers or slices, not str"},
		{"int plus str", "__add__", i("1"), strWord(t, vm, "a"), "TypeError: unsupported operand type(s) for +: 'int' and 'str'"},
		{"str plus int", "__add__", strWord(t, vm, "a"), i("1"), `TypeError: can only concatenate str (not "int") to str`},
		{"str minus str", "__sub__", strWord(t, vm, "a"), strWord(t, vm, "b"), "TypeError: unsupported operand type(s) for -: 'str' and 'str'"},
		{"int less than str", "__lt__", i("1"), strWord(t, vm, "a"), "TypeError: '<' not supported between instances of 'int' and 'str'"},
		{"None less than None", "__lt__", none, none, "TypeError: '<' not supported between instances of 'NoneType' and 'NoneType'"},
		{"None plus int", "__add__", none, i("1"), "TypeError: unsupported operand type(s) for +: 'NoneType' and 'int'"},
	}
	for _, tt := range errs {
		t.Run(tt.name, func(t *testing.T) {
			_, err := call(t, rt, vm, "spry.dyn", tt.attr, tt.a, tt.b, types.BoxI32(-1), types.BoxI32(-1))

			require.EqualError(t, err, tt.want)
		})
	}
}

func TestDynIsInstance(t *testing.T) {
	rt := builtins.NewRuntime(nil)
	vm := newVM(t)

	tests := []struct {
		name  string
		w     types.Boxed
		class string
		want  bool
	}{
		{"int is an int", intWord(t, rt, vm, "5"), "int", true},
		{"bool is an int", types.BoxI1(true), "int", true},
		{"int is not a bool", intWord(t, rt, vm, "1"), "bool", false},
		{"float is a float", types.BoxF64(1), "float", true},
		{"int is not a float", intWord(t, rt, vm, "1"), "float", false},
		{"str is a str", strWord(t, vm, "a"), "str", true},
		{"None is not a str", types.BoxRef(0), "str", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := call(t, rt, vm, "spry.dyn", "isinstance", tt.w, strWord(t, vm, tt.class))

			require.NoError(t, err)
			require.Equal(t, tt.want, got[0].Bool())
		})
	}
}

func TestDynCallFail(t *testing.T) {
	rt := builtins.NewRuntime(nil)
	vm := newVM(t)

	_, err := call(t, rt, vm, "spry.dyn", "callfail", intWord(t, rt, vm, "5"), types.BoxI32(1))

	require.EqualError(t, err, "TypeError: 'int' object is not callable")
}

func TestFloatRound(t *testing.T) {
	rt := builtins.NewRuntime(nil)
	vm := newVM(t)

	tests := []struct {
		x      float64
		digits string
		want   float64
	}{
		{2.675, "2", 2.67},
		{1234.5678, "2", 1234.57},
		{1234.5678, "-2", 1200},
		{0.5, "0", 0},
		{1.5, "0", 2},
		{-0.25, "1", -0.2},
	}
	for _, tt := range tests {
		got, err := call(t, rt, vm, "spry.float", "round", types.BoxF64(tt.x), intWord(t, rt, vm, tt.digits))

		require.NoError(t, err)
		require.Equal(t, tt.want, got[0].F64(), "round(%v, %s)", tt.x, tt.digits)
	}
}

func TestDynCoerce(t *testing.T) {
	rt := builtins.NewRuntime(nil)
	vm := newVM(t)
	i := func(s string) types.Boxed { return intWord(t, rt, vm, s) }

	t.Run("converts an int to a float", func(t *testing.T) {
		got, err := call(t, rt, vm, "spry.dyn", "coerce", i("3"), strWord(t, vm, "float"))

		require.NoError(t, err)
		require.Equal(t, 3.0, got[0].F64())
	})

	t.Run("converts a bool to an int", func(t *testing.T) {
		got, err := call(t, rt, vm, "spry.dyn", "coerce", types.BoxI1(true), strWord(t, vm, "int"))

		require.NoError(t, err)
		require.Equal(t, int64(1), got[0].I64())
	})

	errs := []struct {
		name string
		w    types.Boxed
		kind string
		want string
	}{
		{"a str for an int", strWord(t, vm, "s"), "int", "TypeError: expected int, got 'str'"},
		{"an int for a bool", i("1"), "bool", "TypeError: expected bool, got 'int'"},
		{"None for a class", types.BoxRef(0), "class:P", "TypeError: expected P, got 'NoneType'"},
		{"a huge int for a float", i("1" + "0000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000"), "float", "OverflowError: int too large to convert to float"},
		{"a float for a len", types.BoxF64(1.5), "len", "TypeError: 'float' object cannot be interpreted as an integer"},
		{"a negative len", i("-1"), "len", "ValueError: __len__() should return >= 0"},
		{"an int for __bool__", i("0"), "ret:__bool__", "TypeError: __bool__ should return bool, returned int"},
		{"an int for __str__", i("5"), "ret:__str__", "TypeError: __str__ returned non-string (type int)"},
	}
	for _, tt := range errs {
		t.Run(tt.name, func(t *testing.T) {
			_, err := call(t, rt, vm, "spry.dyn", "coerce", tt.w, strWord(t, vm, tt.kind))

			require.EqualError(t, err, tt.want)
		})
	}
}

func TestDynAttrFail(t *testing.T) {
	rt := builtins.NewRuntime(nil)
	vm := newVM(t)

	tests := []struct {
		name string
		w    types.Boxed
		attr string
		set  bool
		want string
	}{
		{"a missing attribute of an int", intWord(t, rt, vm, "1"), "foo", false, "AttributeError: 'int' object has no attribute 'foo'"},
		{"a new attribute of a str", strWord(t, vm, "s"), "foo", true, "AttributeError: 'str' object has no attribute 'foo' and no __dict__ for setting new attributes"},
		{"a method of a str", strWord(t, vm, "s"), "upper", false, "RuntimeError: the attribute upper of a str read through a value of unknown type is not supported yet"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := call(t, rt, vm, "spry.dyn", "attrfail", tt.w, types.BoxI32(-1), strWord(t, vm, tt.attr), types.BoxI1(tt.set))

			require.EqualError(t, err, tt.want)
		})
	}
}

func TestDynValues(t *testing.T) {
	rt := builtins.NewRuntime(nil)
	vm := newVM(t)
	i := func(s string) types.Boxed { return intWord(t, rt, vm, s) }

	t.Run("len of a str", func(t *testing.T) {
		got, err := call(t, rt, vm, "spry.dyn", "len", strWord(t, vm, "abc"))

		require.NoError(t, err)
		require.Equal(t, int64(3), got[0].I64())
	})

	t.Run("abs of a float", func(t *testing.T) {
		got, err := call(t, rt, vm, "spry.dyn", "abs", types.BoxF64(-2.5))

		require.NoError(t, err)
		require.Equal(t, 2.5, got[0].F64())
	})

	t.Run("str of an int", func(t *testing.T) {
		got, err := call(t, rt, vm, "spry.dyn", "str", i("42"))

		require.NoError(t, err)
		require.Equal(t, "42", readStr(t, vm, got[0]))
	})

	t.Run("repr of a str and of None", func(t *testing.T) {
		got, err := call(t, rt, vm, "spry.dyn", "repr", strWord(t, vm, "a"))
		require.NoError(t, err)
		require.Equal(t, "'a'", readStr(t, vm, got[0]))

		got, err = call(t, rt, vm, "spry.dyn", "repr", types.BoxRef(0))
		require.NoError(t, err)
		require.Equal(t, "None", readStr(t, vm, got[0]))
	})

	t.Run("int of a str", func(t *testing.T) {
		got, err := call(t, rt, vm, "spry.dyn", "int", strWord(t, vm, "12"))

		require.NoError(t, err)
		require.Equal(t, int64(12), got[0].I64())
	})

	t.Run("float of an int", func(t *testing.T) {
		got, err := call(t, rt, vm, "spry.dyn", "float", i("2"))

		require.NoError(t, err)
		require.Equal(t, 2.0, got[0].F64())
	})

	t.Run("bool of None", func(t *testing.T) {
		got, err := call(t, rt, vm, "spry.dyn", "bool", types.BoxRef(0))

		require.NoError(t, err)
		require.False(t, got[0].Bool())
	})

	t.Run("ord and chr", func(t *testing.T) {
		got, err := call(t, rt, vm, "spry.dyn", "ord", strWord(t, vm, "A"))
		require.NoError(t, err)
		require.Equal(t, int64(65), got[0].I64())

		got, err = call(t, rt, vm, "spry.dyn", "chr", i("66"))
		require.NoError(t, err)
		require.Equal(t, "B", readStr(t, vm, got[0]))
	})

	t.Run("len of an int", func(t *testing.T) {
		_, err := call(t, rt, vm, "spry.dyn", "len", i("1"))

		require.EqualError(t, err, "TypeError: object of type 'int' has no len()")
	})
}
