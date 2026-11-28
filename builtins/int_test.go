package builtins_test

import (
	"math"
	"math/big"
	"strings"
	"testing"

	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/builtins"
)

func TestIntArithmetic(t *testing.T) {
	rt := builtins.NewRuntime(nil)

	tests := []struct{ op, x, y, want string }{
		{"add", "9223372036854775807", "1", "9223372036854775808"},
		{"add", "-9223372036854775808", "-1", "-9223372036854775809"},
		{"add", "281474976710655", "1", "281474976710656"},
		{"add", "18446744073709551616", "-18446744073709551616", "0"},
		{"add", "1000000000000000000000000000000", "-999999999999999999999999999995", "5"},
		{"add", "0", "0", "0"},
		{"add", "-9223372036854775808", "9223372036854775808", "0"},
		{"sub", "-9223372036854775808", "1", "-9223372036854775809"},
		{"sub", "9223372036854775807", "-1", "9223372036854775808"},
		{"sub", "0", "-9223372036854775808", "9223372036854775808"},
		{"sub", "18446744073709551616", "18446744073709551613", "3"},
		{"sub", "-281474976710656", "1", "-281474976710657"},
		{"mul", "4294967296", "4294967296", "18446744073709551616"},
		{"mul", "-9223372036854775808", "-1", "9223372036854775808"},
		{"mul", "281474976710656", "281474976710656", "79228162514264337593543950336"},
		{"mul", "1000000000000000", "1000000000000000", "1000000000000000000000000000000"},
		{"mul", "0", "1000000000000000000000000000000", "0"},
		{"mul", "-1", "9223372036854775808", "-9223372036854775808"},
		{"mul", "9223372036854775807", "9223372036854775807", "85070591730234615847396907784232501249"},
		{"floordiv", "-9223372036854775808", "-1", "9223372036854775808"},
		{"floordiv", "7", "2", "3"},
		{"floordiv", "-7", "2", "-4"},
		{"floordiv", "7", "-2", "-4"},
		{"floordiv", "-7", "-2", "3"},
		{"floordiv", "18446744073709551616", "3", "6148914691236517205"},
		{"floordiv", "-18446744073709551617", "7", "-2635249153387078803"},
		{"floordiv", "1000000000000000000000000000000", "-1000000000000000", "-1000000000000000"},
		{"floordiv", "1", "0", "ZeroDivisionError"},
		{"mod", "-9223372036854775808", "-1", "0"},
		{"mod", "7", "2", "1"},
		{"mod", "-7", "2", "1"},
		{"mod", "7", "-2", "-1"},
		{"mod", "-7", "-2", "-1"},
		{"mod", "18446744073709551616", "3", "1"},
		{"mod", "-18446744073709551617", "7", "4"},
		{"mod", "1000000000000000000000000000000", "-1000000000000000", "0"},
		{"mod", "1", "0", "ZeroDivisionError"},
		{"and", "-1", "18446744073709551616", "18446744073709551616"},
		{"and", "18446744073709551621", "-9223372036854775808", "18446744073709551616"},
		{"and", "9223372036854775808", "9223372036854775807", "0"},
		{"or", "-18446744073709551617", "1", "-18446744073709551617"},
		{"or", "9223372036854775808", "9223372036854775807", "18446744073709551615"},
		{"or", "0", "18446744073709551616", "18446744073709551616"},
		{"xor", "18446744073709551616", "18446744073709551616", "0"},
		{"xor", "-1", "9223372036854775808", "-9223372036854775809"},
		{"xor", "-9223372036854775808", "9223372036854775807", "-1"},
		{"pow", "2", "63", "9223372036854775808"},
		{"pow", "2", "64", "18446744073709551616"},
		{"pow", "-2", "63", "-9223372036854775808"},
		{"pow", "10", "30", "1000000000000000000000000000000"},
		{"pow", "0", "0", "1"},
		{"pow", "-3", "3", "-27"},
		{"pow", "18446744073709551616", "0", "1"},
		{"lshift", "1", "62", "4611686018427387904"},
		{"lshift", "1", "63", "9223372036854775808"},
		{"lshift", "-1", "63", "-9223372036854775808"},
		{"lshift", "9223372036854775808", "1", "18446744073709551616"},
		{"lshift", "-9223372036854775808", "1", "-18446744073709551616"},
		{"lshift", "3", "100", "3802951800684688204490109616128"},
		{"rshift", "18446744073709551616", "1", "9223372036854775808"},
		{"rshift", "-18446744073709551617", "3", "-2305843009213693953"},
		{"rshift", "-1", "100", "-1"},
		{"rshift", "5", "100", "0"},
		{"rshift", "-5", "100", "-1"},
		{"rshift", "9223372036854775808", "63", "1"},
		{"rshift", "-9223372036854775808", "63", "-1"},
		{"pow", "2", "-1", "ValueError"},
		{"pow", "2", "100000000000", "MemoryError"},
		{"lshift", "1", "-1", "ValueError"},
		{"rshift", "1", "-1", "ValueError"},
	}
	for _, tt := range tests {
		t.Run(tt.op+" "+tt.x+" "+tt.y, func(t *testing.T) {
			vm := newVM(t)

			got, err := call(t, rt, vm, "spry.int", tt.op, intWord(t, rt, vm, tt.x), intWord(t, rt, vm, tt.y))

			want, ok := new(big.Int).SetString(tt.want, 10)
			if !ok {
				var raised *builtins.Raise
				require.ErrorAs(t, err, &raised)
				require.Equal(t, tt.want, raised.Class)
				return
			}
			require.NoError(t, err)
			require.Len(t, got, 1)
			x, err := builtins.Int(vm, got[0])
			require.NoError(t, err)
			require.Zero(t, want.Cmp(x), "got %s", x)
			require.Equal(t, !want.IsInt64(), isWide(t, vm, got[0]))
		})
	}
}

func TestIntUnary(t *testing.T) {
	rt := builtins.NewRuntime(nil)

	tests := []struct{ op, x, want string }{
		{"neg", "-9223372036854775808", "9223372036854775808"},
		{"neg", "9223372036854775808", "-9223372036854775808"},
		{"neg", "0", "0"},
		{"abs", "-9223372036854775808", "9223372036854775808"},
		{"abs", "-18446744073709551616", "18446744073709551616"},
		{"abs", "-5", "5"},
		{"invert", "0", "-1"},
		{"invert", "9223372036854775807", "-9223372036854775808"},
		{"invert", "-9223372036854775809", "9223372036854775808"},
		{"invert", "18446744073709551616", "-18446744073709551617"},
	}
	for _, tt := range tests {
		t.Run(tt.op+" "+tt.x, func(t *testing.T) {
			vm := newVM(t)

			got, err := call(t, rt, vm, "spry.int", tt.op, intWord(t, rt, vm, tt.x))

			require.NoError(t, err)
			x, err := builtins.Int(vm, got[0])
			require.NoError(t, err)
			require.Equal(t, tt.want, x.String())
			want, _ := new(big.Int).SetString(tt.want, 10)
			require.Equal(t, !want.IsInt64(), isWide(t, vm, got[0]))
		})
	}
}

func TestIntClamp62(t *testing.T) {
	rt := builtins.NewRuntime(nil)

	tests := []struct{ x, want string }{
		{"0", "0"},
		{"-5", "-5"},
		{"4611686018427387904", "4611686018427387904"},
		{"4611686018427387905", "4611686018427387904"},
		{"9223372036854775807", "4611686018427387904"},
		{"-4611686018427387904", "-4611686018427387904"},
		{"-4611686018427387905", "-4611686018427387904"},
		{"-9223372036854775808", "-4611686018427387904"},
		{"18446744073709551616", "4611686018427387904"},
		{"-18446744073709551616", "-4611686018427387904"},
		{"1000000000000000000000000000000", "4611686018427387904"},
	}
	for _, tt := range tests {
		t.Run(tt.x, func(t *testing.T) {
			vm := newVM(t)

			got, err := call(t, rt, vm, "spry.int", "clamp62", intWord(t, rt, vm, tt.x))

			require.NoError(t, err)
			x, err := builtins.Int(vm, got[0])
			require.NoError(t, err)
			require.Equal(t, tt.want, x.String())
			require.False(t, isWide(t, vm, got[0]), "the result fits int64")
		})
	}
}

func TestIntCompare(t *testing.T) {
	rt := builtins.NewRuntime(nil)

	tests := []struct {
		x, y                   string
		eq, ne, lt, le, gt, ge bool
	}{
		{"0", "0", true, false, false, true, false, true},
		{"-1", "1", false, true, true, true, false, false},
		{"281474976710656", "281474976710655", false, true, false, false, true, true},
		{"9223372036854775807", "9223372036854775808", false, true, true, true, false, false},
		{"-9223372036854775808", "-9223372036854775809", false, true, false, false, true, true},
		{"18446744073709551616", "18446744073709551616", true, false, false, true, false, true},
		{"-18446744073709551616", "9223372036854775808", false, true, true, true, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.x+" "+tt.y, func(t *testing.T) {
			vm := newVM(t)
			x, y := intWord(t, rt, vm, tt.x), intWord(t, rt, vm, tt.y)

			for op, want := range map[string]bool{"eq": tt.eq, "ne": tt.ne, "lt": tt.lt, "le": tt.le, "gt": tt.gt, "ge": tt.ge} {
				got, err := call(t, rt, vm, "spry.int", op, x, y)
				require.NoError(t, err, op)
				require.Equal(t, types.KindI1, got[0].Kind(), op)
				require.Equal(t, want, got[0].Bool(), op)
			}
		})
	}
}

func TestIntStr(t *testing.T) {
	rt := builtins.NewRuntime(nil)

	tests := []struct{ dec string }{
		{"0"}, {"-1"}, {"281474976710656"}, {"9223372036854775807"},
		{"-9223372036854775808"}, {"18446744073709551616"}, {"-1000000000000000000000000000000"},
	}
	for _, tt := range tests {
		t.Run(tt.dec, func(t *testing.T) {
			vm := newVM(t)

			got, err := call(t, rt, vm, "spry.int", "str", intWord(t, rt, vm, tt.dec))

			require.NoError(t, err)
			require.Equal(t, tt.dec, readStr(t, vm, got[0]))
		})
	}
}

func TestIntParse(t *testing.T) {
	rt := builtins.NewRuntime(nil)

	tests := []struct{ in, want string }{
		{"0", "0"},
		{"-9223372036854775808", "-9223372036854775808"},
		{"+7", "7"},
		{"  42\n", "42"},
		{"1_000_000", "1000000"},
		{"007", "7"},
		{"18446744073709551616", "18446744073709551616"},
		{"", "ValueError"},
		{"  ", "ValueError"},
		{"1__0", "ValueError"},
		{"_1", "ValueError"},
		{"1_", "ValueError"},
		{"1.5", "ValueError"},
		{"--1", "ValueError"},
		{"0x10", "ValueError"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			vm := newVM(t)

			got, err := call(t, rt, vm, "spry.int", "parse", strWord(t, vm, tt.in))

			if tt.want == "ValueError" {
				var raised *builtins.Raise
				require.ErrorAs(t, err, &raised)
				require.Equal(t, "ValueError", raised.Class)
				return
			}
			require.NoError(t, err)
			x, err := builtins.Int(vm, got[0])
			require.NoError(t, err)
			require.Equal(t, tt.want, x.String())
		})
	}

	vm := newVM(t)
	_, err := call(t, rt, vm, "spry.int", "parse", strWord(t, vm, "it's"))
	require.EqualError(t, err, `ValueError: invalid literal for int() with base 10: "it's"`)
}

func TestIntHash(t *testing.T) {
	rt := builtins.NewRuntime(nil)

	tests := []struct{ dec, want string }{
		{"0", "0"},
		{"1", "1"},
		{"-1", "-2"},
		{"-2", "-2"},
		{"2305843009213693951", "0"},
		{"2305843009213693952", "1"},
		{"-2305843009213693951", "0"},
		{"18446744073709551616", "8"},
		{"-18446744073709551617", "-9"},
		{"1000000000000000000000000000000", "465258685558744706"},
		{"281474976710656", "281474976710656"},
		{"9223372036854775807", "3"},
		{"-9223372036854775808", "-4"},
	}
	for _, tt := range tests {
		t.Run(tt.dec, func(t *testing.T) {
			vm := newVM(t)

			got, err := call(t, rt, vm, "spry.int", "hash", intWord(t, rt, vm, tt.dec))

			require.NoError(t, err)
			x, err := builtins.Int(vm, got[0])
			require.NoError(t, err)
			require.Equal(t, tt.want, x.String())
		})
	}
}

func TestIntToFloat(t *testing.T) {
	rt := builtins.NewRuntime(nil)

	tests := []struct {
		dec  string
		want float64
	}{
		{"0", 0},
		{"9007199254740993", 9007199254740992},
		{"9223372036854775808", 9.223372036854776e+18},
		{"-9223372036854775809", -9.223372036854776e+18},
		{"1000000000000000000000000000000", 1e+30},
		{"1" + strings.Repeat("0", 400), math.NaN()},
	}
	for _, tt := range tests {
		t.Run(tt.dec, func(t *testing.T) {
			vm := newVM(t)

			got, err := call(t, rt, vm, "spry.int", "tofloat", intWord(t, rt, vm, tt.dec))

			if math.IsNaN(tt.want) {
				var raised *builtins.Raise
				require.ErrorAs(t, err, &raised)
				require.Equal(t, "OverflowError", raised.Class)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got[0].F64())
		})
	}
}
