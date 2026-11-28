package builtins_test

import (
	"bytes"
	"math"
	"testing"

	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/builtins"
)

func TestStrLen(t *testing.T) {
	rt := builtins.NewRuntime(nil)

	tests := []struct {
		in   string
		want int64
	}{
		{"", 0},
		{"abc", 3},
		{"héllo", 5},
		{"한글", 2},
		{"a😀b", 3},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			vm := newVM(t)

			got, err := call(t, rt, vm, "spry.str", "len", strWord(t, vm, tt.in))

			require.NoError(t, err)
			require.Equal(t, types.BoxI64(tt.want), got[0])
		})
	}
}

func TestStrPrint(t *testing.T) {
	var out bytes.Buffer
	rt := builtins.NewRuntime(&out)
	vm := newVM(t)

	got, err := call(t, rt, vm, "spry.str", "print", strWord(t, vm, "héllo"))
	require.NoError(t, err)
	require.Empty(t, got)
	_, err = call(t, rt, vm, "spry.str", "print", strWord(t, vm, ""))
	require.NoError(t, err)

	require.Equal(t, "héllo\n\n", out.String())

	_, err = call(t, rt, vm, "spry.str", "print", types.BoxI64(1))
	require.ErrorIs(t, err, builtins.ErrOperand)
}

func TestScalarStr(t *testing.T) {
	rt := builtins.NewRuntime(nil)
	vm := newVM(t)

	tests := []struct {
		module string
		args   []types.Boxed
		want   string
	}{
		{"spry.bool", []types.Boxed{types.BoxI1(true)}, "True"},
		{"spry.bool", []types.Boxed{types.BoxI1(false)}, "False"},
		{"spry.none", nil, "None"},
		{"spry.float", []types.Boxed{types.BoxF64(1)}, "1.0"},
		{"spry.float", []types.Boxed{types.BoxF64(-0.5)}, "-0.5"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			got, err := call(t, rt, vm, tt.module, "str", tt.args...)

			require.NoError(t, err)
			require.Equal(t, tt.want, readStr(t, vm, got[0]))
		})
	}
}

func TestFormatFloat(t *testing.T) {
	tests := []struct {
		in   float64
		want string
	}{
		{1, "1.0"},
		{math.Copysign(0, -1), "-0.0"},
		{0.1, "0.1"},
		{1.5, "1.5"},
		{100, "100.0"},
		{1e15, "1000000000000000.0"},
		{1e16, "1e+16"},
		{1.5e16, "1.5e+16"},
		{123456789012345678, "1.2345678901234568e+17"},
		{0.0001, "0.0001"},
		{0.00001, "1e-05"},
		{1.5e-7, "1.5e-07"},
		{1e100, "1e+100"},
		{1e22, "1e+22"},
		{math.Nextafter(0.3, 1), "0.30000000000000004"},
		{5e-324, "5e-324"},
		{math.MaxFloat64, "1.7976931348623157e+308"},
		{math.Inf(1), "inf"},
		{math.Inf(-1), "-inf"},
		{math.NaN(), "nan"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			require.Equal(t, tt.want, builtins.FormatFloat(tt.in))
		})
	}
}
