package builtins_test

import (
	"math"
	"testing"

	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/builtins"
)

type allocator = interface {
	Alloc(types.Value) (int, error)
}

func intArg(n int64) func(*testing.T, allocator) types.Boxed {
	return func(*testing.T, allocator) types.Boxed { return types.BoxI64(n) }
}

func floatArg(f float64) func(*testing.T, allocator) types.Boxed {
	return func(*testing.T, allocator) types.Boxed { return types.BoxF64(f) }
}

func strArg(s string) func(*testing.T, allocator) types.Boxed {
	return func(t *testing.T, vm allocator) types.Boxed {
		addr, err := vm.Alloc(types.String(s))
		require.NoError(t, err)
		return types.BoxRef(addr)
	}
}

func TestFormat(t *testing.T) {
	rt := builtins.NewRuntime(nil)

	tests := []struct {
		name string
		fn   string
		arg  func(t *testing.T, vm interface {
			Alloc(types.Value) (int, error)
		}) types.Boxed
		spec string
		want string
	}{
		{"int width", "int", intArg(255), ">6", "   255"},
		{"int left", "int", intArg(255), "<6", "255   "},
		{"int center", "int", intArg(7), "^5", "  7  "},
		{"int zero pad", "int", intArg(-42), "06", "-00042"},
		{"int sign", "int", intArg(5), "+d", "+5"},
		{"int hex", "int", intArg(255), "x", "ff"},
		{"int HEX alt", "int", intArg(255), "#X", "0XFF"},
		{"int binary alt", "int", intArg(5), "#b", "0b101"},
		{"int octal", "int", intArg(8), "o", "10"},
		{"int grouping", "int", intArg(1234567), ",", "1,234,567"},
		{"int fill", "int", intArg(1), "*>3", "**1"},
		{"int as float", "int", intArg(2), ".1f", "2.0"},
		{"float fixed", "float", floatArg(3.14159), ".2f", "3.14"},
		{"float width", "float", floatArg(2.5), "8.1f", "     2.5"},
		{"float exp", "float", floatArg(12345.678), "e", "1.234568e+04"},
		{"float general", "float", floatArg(1e-7), "g", "1e-07"},
		{"float percent", "float", floatArg(0.5), "%", "50.000000%"},
		{"float default", "float", floatArg(1), "", "1.0"},
		{"float precision only", "float", floatArg(1234.5678), ".3", "1.23e+03"},
		{"float inf", "float", floatArg(math.Inf(1)), "f", "inf"},
		{"str width", "str", strArg("s"), ">3", "  s"},
		{"str precision", "str", strArg("abcdef"), ".2", "ab"},
		{"str center fill", "str", strArg("ab"), "-^6", "--ab--"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vm := newVM(t)

			got, err := call(t, rt, vm, "spry.fmt", tt.fn, tt.arg(t, vm), strWord(t, vm, tt.spec))

			require.NoError(t, err)
			require.Equal(t, tt.want, readStr(t, vm, got[0]))
		})
	}

	errs := []struct {
		name string
		fn   string
		arg  func(t *testing.T, vm interface {
			Alloc(types.Value) (int, error)
		}) types.Boxed
		spec string
		want string
	}{
		{"unknown int code", "int", intArg(1), "z", "Unknown format code 'z' for object of type 'int'"},
		{"unknown str code", "str", strArg("a"), "d", "Unknown format code 'd' for object of type 'str'"},
		{"int precision", "int", intArg(1), ".2", "Precision not allowed in integer format specifier"},
		{"missing precision", "float", floatArg(1), ".", "Format specifier missing precision"},
		{"junk", "int", intArg(1), "xyz", "Invalid format specifier 'xyz'"},
	}
	for _, tt := range errs {
		t.Run(tt.name, func(t *testing.T) {
			vm := newVM(t)

			_, err := call(t, rt, vm, "spry.fmt", tt.fn, tt.arg(t, vm), strWord(t, vm, tt.spec))

			var raised *builtins.Raise
			require.ErrorAs(t, err, &raised)
			require.Equal(t, "ValueError", raised.Class)
			require.Contains(t, raised.Message, tt.want)
		})
	}
}
