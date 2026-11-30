package builtins_test

import (
	"bytes"
	"math"
	"strings"
	"syscall"
	"testing"

	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/builtins"
)

func erangeText() string {
	s := syscall.ERANGE.Error()
	return strings.ToUpper(s[:1]) + s[1:]
}

func TestFloatOps(t *testing.T) {
	rt := builtins.NewRuntime(nil)
	vm := newVM(t)

	tests := []struct {
		name string
		op   string
		x, y float64
		want float64
	}{
		{"truediv", "truediv", 7, 2, 3.5},
		{"floordiv positive", "floordiv", 5, 2, 2},
		{"floordiv negative", "floordiv", -5, 2, -3},
		{"floordiv by negative", "floordiv", 5, -2, -3},
		{"floordiv of zero keeps the sign", "floordiv", 0, -2, math.Copysign(0, -1)},
		{"mod takes the sign of the divisor", "mod", -5, 3, 1},
		{"mod by negative", "mod", 5, -3, -1},
		{"pow", "pow", 2, 10, 1024},
		{"pow of a negative base", "pow", -2, 3, -8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := call(t, rt, vm, "spry.float", tt.op, types.BoxF64(tt.x), types.BoxF64(tt.y))

			require.NoError(t, err)
			require.Equal(t, tt.want, got[0].F64())
			require.Equal(t, math.Signbit(tt.want), math.Signbit(got[0].F64()))
		})
	}

	errs := []struct {
		name string
		op   string
		x, y float64
		want string
	}{
		{"truediv by zero", "truediv", 1, 0, "ZeroDivisionError: division by zero"},
		{"floordiv by zero", "floordiv", 1, 0, "ZeroDivisionError: division by zero"},
		{"mod by zero", "mod", 1, 0, "ZeroDivisionError: division by zero"},
		{"zero to a negative power", "pow", 0, -1, "ZeroDivisionError: zero to a negative power"},
		{"overflow", "pow", 10, 400, "OverflowError: (34, '" + erangeText() + "')"},
	}
	for _, tt := range errs {
		t.Run(tt.name, func(t *testing.T) {
			_, err := call(t, rt, vm, "spry.float", tt.op, types.BoxF64(tt.x), types.BoxF64(tt.y))

			require.EqualError(t, err, tt.want)
		})
	}

	t.Run("a non-float operand", func(t *testing.T) {
		_, err := call(t, rt, vm, "spry.float", "truediv", types.BoxI64(1), types.BoxF64(1))

		require.ErrorIs(t, err, builtins.ErrOperand)
	})
}

func TestFloatToInt(t *testing.T) {
	rt := builtins.NewRuntime(nil)
	vm := newVM(t)

	tests := []struct {
		in   float64
		want string
	}{
		{3.9, "3"},
		{-3.9, "-3"},
		{0.5, "0"},
		{1e20, "100000000000000000000"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			got, err := call(t, rt, vm, "spry.float", "toint", types.BoxF64(tt.in))

			require.NoError(t, err)
			x, err := builtins.Int(vm, got[0])
			require.NoError(t, err)
			require.Equal(t, tt.want, x.String())
		})
	}

	t.Run("nan and infinity raise", func(t *testing.T) {
		_, err := call(t, rt, vm, "spry.float", "toint", types.BoxF64(math.NaN()))
		require.EqualError(t, err, "ValueError: cannot convert float NaN to integer")
		_, err = call(t, rt, vm, "spry.float", "toint", types.BoxF64(math.Inf(-1)))
		require.EqualError(t, err, "OverflowError: cannot convert float infinity to integer")
	})
}

func TestIntTrueDiv(t *testing.T) {
	rt := builtins.NewRuntime(nil)
	vm := newVM(t)

	got, err := call(t, rt, vm, "spry.int", "truediv", intWord(t, rt, vm, "1"), intWord(t, rt, vm, "3"))
	require.NoError(t, err)
	require.Equal(t, 1.0/3, got[0].F64())

	got, err = call(t, rt, vm, "spry.int", "truediv", intWord(t, rt, vm, "1180591620717411303424"), intWord(t, rt, vm, "295147905179352825856"))
	require.NoError(t, err)
	require.Equal(t, 4.0, got[0].F64())

	_, err = call(t, rt, vm, "spry.int", "truediv", intWord(t, rt, vm, "1"), intWord(t, rt, vm, "0"))
	require.EqualError(t, err, "ZeroDivisionError: division by zero")
}

func TestStrWriteAndRepr(t *testing.T) {
	var out bytes.Buffer
	rt := builtins.NewRuntime(&out)
	vm := newVM(t)

	_, err := call(t, rt, vm, "spry.str", "write", strWord(t, vm, "a"))
	require.NoError(t, err)
	_, err = call(t, rt, vm, "spry.str", "write", strWord(t, vm, "b\n"))
	require.NoError(t, err)
	require.Equal(t, "ab\n", out.String())

	got, err := call(t, rt, vm, "spry.str", "repr", strWord(t, vm, "it's"))
	require.NoError(t, err)
	require.Equal(t, `"it's"`, readStr(t, vm, got[0]))
}
