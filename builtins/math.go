package builtins

import (
	"math"
	"math/big"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

const (
	modMath = "spry.math"
)

var (
	mathDomain  = &Raise{"ValueError", "math domain error"}
	mathRange   = &Raise{"OverflowError", "math range error"}
	errPositive = &Raise{"ValueError", "expected a positive input"}

	f64Sig    = Signature{[]string{"f64"}, "f64"}
	f64F64Sig = Signature{[]string{"f64", "f64"}, "f64"}
)

// registerMath binds the functions of math that have no minivm instruction,
// and the slow paths of those that have one: the compiler tests the domain
// inline and falls to these only to raise (sqrt) or to leave the i64 range
// (floor, ceil). Errors are CPython 3.14's: ValueError "expected a positive
// input, got -1.0", OverflowError "math range error", and "math domain error"
// for pow.
func (r *Runtime) registerMath() {
	r.mathUnary("sqrt", func(x float64) (float64, error) {
		if x < 0 {
			return 0, inputError("nonnegative", x)
		}
		return math.Sqrt(x), nil
	})
	r.mathUnary("sin", trig(math.Sin))
	r.mathUnary("cos", trig(math.Cos))
	r.mathUnary("tan", trig(math.Tan))
	r.mathUnary("atan", func(x float64) (float64, error) { return math.Atan(x), nil })
	r.mathUnary("exp", func(x float64) (float64, error) {
		z := math.Exp(x)
		if math.IsInf(z, 1) && !math.IsInf(x, 1) {
			return 0, mathRange
		}
		return z, nil
	})
	r.mathUnary("log", logOf(math.Log, false))
	r.mathUnary("log2", logOf(math.Log2, false))
	r.mathUnary("log10", logOf(math.Log10, false))
	r.register(modMath, "logdiv", f64F64Sig, func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		if p[1].F64() == 0 {
			return nil, &Raise{"ZeroDivisionError", "division by zero"}
		}
		return []types.Boxed{types.BoxF64(p[0].F64() / p[1].F64())}, nil
	})
	r.logInt("logi", math.Log, math.Ln2)
	r.logInt("log2i", math.Log2, 1)
	r.logInt("log10i", math.Log10, math.Log10(2))
	r.register(modMath, "atan2", f64F64Sig, func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		return []types.Boxed{types.BoxF64(math.Atan2(p[0].F64(), p[1].F64()))}, nil
	})
	r.register(modMath, "pow", f64F64Sig, func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		x, y := p[0].F64(), p[1].F64()
		z := math.Pow(x, y)
		switch {
		case x == 0 && y < 0 && !math.IsInf(y, 0), x < 0 && y != math.Floor(y) && !math.IsInf(y, 0):
			return nil, mathDomain
		case math.IsInf(z, 0) && !math.IsInf(x, 0) && !math.IsInf(y, 0):
			return nil, mathRange
		}
		return []types.Boxed{types.BoxF64(z)}, nil
	})
	r.register(modMath, "floor", Signature{[]string{"f64"}, "int"}, r.mathRound(math.Floor))
	r.register(modMath, "ceil", Signature{[]string{"f64"}, "int"}, r.mathRound(math.Ceil))
	r.register(modMath, "isqrt", intSig, func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		x, err := Int(vm, p[0])
		if err != nil {
			return nil, err
		}
		if x.Sign() < 0 {
			return nil, &Raise{"ValueError", "isqrt() argument must be nonnegative"}
		}
		return r.intResult(vm, new(big.Int).Sqrt(x))
	})
}

func trig(f func(float64) float64) func(float64) (float64, error) {
	return func(x float64) (float64, error) {
		if math.IsInf(x, 0) {
			return 0, inputError("finite", x)
		}
		return f(x), nil
	}
}

func logOf(f func(float64) float64, fromInt bool) func(float64) (float64, error) {
	return func(x float64) (float64, error) {
		if x <= 0 && fromInt {
			return 0, errPositive
		}
		if x <= 0 {
			return 0, inputError("positive", x)
		}
		return f(x), nil
	}
}

// inputError is the ValueError of CPython 3.14 for an argument out of the
// domain: "expected a positive input, got -1.0".
func inputError(want string, x float64) *Raise {
	return &Raise{"ValueError", "expected a " + want + " input, got " + FormatFloat(x)}
}

func (r *Runtime) mathUnary(name string, op func(x float64) (float64, error)) {
	r.register(modMath, name, f64Sig, func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		if p[0].Kind() != types.KindF64 {
			return nil, ErrOperand
		}
		z, err := op(p[0].F64())
		if err != nil {
			return nil, err
		}
		return []types.Boxed{types.BoxF64(z)}, nil
	})
}

// mathRound is floor or ceil of a float as an int, for the values the inline
// path does not convert: a magnitude of 2**62 or more, infinity and NaN.
func (r *Runtime) mathRound(round func(float64) float64) hostFunc {
	return func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		if p[0].Kind() != types.KindF64 {
			return nil, ErrOperand
		}
		f := p[0].F64()
		switch {
		case math.IsNaN(f):
			return nil, &Raise{"ValueError", "cannot convert float NaN to integer"}
		case math.IsInf(f, 0):
			return nil, &Raise{"OverflowError", "cannot convert float infinity to integer"}
		}
		x, _ := new(big.Float).SetFloat64(round(f)).Int(nil)
		return r.intResult(vm, x)
	}
}

// logInt is the logarithm of an int of any size: a value beyond float range
// is the logarithm of its top 53 bits plus the weight of the bits below.
func (r *Runtime) logInt(name string, f func(float64) float64, perBit float64) {
	r.register(modMath, name, Signature{[]string{"int"}, "f64"}, func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		x, err := Int(vm, p[0])
		if err != nil {
			return nil, err
		}
		if x.Sign() <= 0 {
			return nil, errPositive
		}
		const keep = 53
		bits := x.BitLen()
		if bits <= keep {
			v, _ := new(big.Float).SetInt(x).Float64()
			return []types.Boxed{types.BoxF64(f(v))}, nil
		}
		top, _ := new(big.Float).SetInt(new(big.Int).Rsh(x, uint(bits-keep))).Float64()
		return []types.Boxed{types.BoxF64(f(top) + float64(bits-keep)*perBit)}, nil
	})
}
