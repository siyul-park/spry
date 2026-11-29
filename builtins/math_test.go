package builtins_test

import (
	"math"
	"math/big"
	"testing"

	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/builtins"
)

func TestMathFunctions(t *testing.T) {
	rt := builtins.NewRuntime(nil)
	vm := newVM(t)

	values := []struct {
		name string
		fn   string
		args []float64
		want float64
	}{
		{"sqrt", "sqrt", []float64{2.25}, 1.5},
		{"sin of zero", "sin", []float64{0}, 0},
		{"cos of zero", "cos", []float64{0}, 1},
		{"exp of zero", "exp", []float64{0}, 1},
		{"natural log", "log", []float64{math.E}, 1},
		{"log2", "log2", []float64{8}, 3},
		{"log10", "log10", []float64{1000}, 3},

		{"atan2", "atan2", []float64{1, 1}, math.Pi / 4},
		{"pow", "pow", []float64{2, 10}, 1024},
	}
	for _, tt := range values {
		t.Run(tt.name, func(t *testing.T) {
			args := make([]types.Boxed, len(tt.args))
			for i, a := range tt.args {
				args[i] = types.BoxF64(a)
			}

			got, err := call(t, rt, vm, "spry.math", tt.fn, args...)

			require.NoError(t, err)
			require.InDelta(t, tt.want, got[0].F64(), 1e-15)
		})
	}

	errs := []struct {
		name string
		fn   string
		args []float64
		want string
	}{
		{"sqrt of a negative", "sqrt", []float64{-1}, "ValueError: expected a nonnegative input, got -1.0"},
		{"log of zero", "log", []float64{0}, "ValueError: expected a positive input, got 0.0"},
		{"log10 of a negative", "log10", []float64{-2}, "ValueError: expected a positive input, got -2.0"},
		{"sin of infinity", "sin", []float64{math.Inf(1)}, "ValueError: expected a finite input, got inf"},
		{"exp overflow", "exp", []float64{1000}, "OverflowError: math range error"},
		{"pow of a negative to a fraction", "pow", []float64{-8, 0.5}, "ValueError: math domain error"},
		{"pow overflow", "pow", []float64{10, 400}, "OverflowError: math range error"},
		{"floor of infinity", "floor", []float64{math.Inf(1)}, "OverflowError: cannot convert float infinity to integer"},
		{"ceil of NaN", "ceil", []float64{math.NaN()}, "ValueError: cannot convert float NaN to integer"},
	}
	for _, tt := range errs {
		t.Run(tt.name, func(t *testing.T) {
			args := make([]types.Boxed, len(tt.args))
			for i, a := range tt.args {
				args[i] = types.BoxF64(a)
			}

			_, err := call(t, rt, vm, "spry.math", tt.fn, args...)

			require.EqualError(t, err, tt.want)
		})
	}

	t.Run("logdiv divides two logarithms", func(t *testing.T) {
		got, err := call(t, rt, vm, "spry.math", "logdiv", types.BoxF64(math.Log(8)), types.BoxF64(math.Log(2)))

		require.NoError(t, err)
		require.InDelta(t, 3.0, got[0].F64(), 1e-15)
	})

	t.Run("logdiv by the log of one is ZeroDivisionError", func(t *testing.T) {
		_, err := call(t, rt, vm, "spry.math", "logdiv", types.BoxF64(math.Log(8)), types.BoxF64(0))

		require.EqualError(t, err, "ZeroDivisionError: division by zero")
	})

	t.Run("pow of zero to minus infinity is infinity", func(t *testing.T) {
		for _, x := range []float64{0, math.Copysign(0, -1)} {
			got, err := call(t, rt, vm, "spry.math", "pow", types.BoxF64(x), types.BoxF64(math.Inf(-1)))

			require.NoError(t, err)
			require.True(t, math.IsInf(got[0].F64(), 1))
		}
	})

	t.Run("the log of an int beyond float range is computed from its top bits", func(t *testing.T) {
		huge := new(big.Int).Exp(big.NewInt(10), big.NewInt(400), nil)
		w, err := rt.NewInt(vm, huge)
		require.NoError(t, err)
		for fn, want := range map[string]float64{"logi": 921.0340371976182, "log2i": 1328.771237954945, "log10i": 400} {
			got, err := call(t, rt, vm, "spry.math", fn, w)

			require.NoError(t, err)
			require.InDelta(t, want, got[0].F64(), 1e-12, fn)
		}
	})

	t.Run("floor and ceil leave the i64 range as bigints", func(t *testing.T) {
		got, err := call(t, rt, vm, "spry.math", "floor", types.BoxF64(1e30))

		require.NoError(t, err)
		x, err := builtins.Int(vm, got[0])
		require.NoError(t, err)
		require.Equal(t, "1000000000000000019884624838656", x.String())
	})
}
