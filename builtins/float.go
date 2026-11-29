package builtins

import (
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

var (
	floatFloatSig = Signature{[]string{"f64", "f64"}, "f64"}
	zeroDivision  = &Raise{"ZeroDivisionError", "division by zero"}
)

// registerFloat binds the float operations that raise, which compiled code
// reaches after its own zero test, and the conversion float to int.
func (r *Runtime) registerFloat() {
	r.floatBinary("truediv", func(x, y float64) (float64, error) {
		if y == 0 {
			return 0, zeroDivision
		}
		return x / y, nil
	})
	r.floatBinary("floordiv", floatFloorDiv)
	r.floatBinary("mod", floatMod)
	r.floatBinary("pow", floatPow)
	r.register(modFloat, "parse", Signature{[]string{"str"}, "f64"}, r.floatParse)
	r.register(modFloat, "toint", Signature{[]string{"f64"}, "int"}, r.floatToInt)
}

func (r *Runtime) floatBinary(name string, op func(x, y float64) (float64, error)) {
	r.register(modFloat, name, floatFloatSig, func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		if p[0].Kind() != types.KindF64 || p[1].Kind() != types.KindF64 {
			return nil, ErrOperand
		}
		z, err := op(p[0].F64(), p[1].F64())
		if err != nil {
			return nil, err
		}
		return []types.Boxed{types.BoxF64(z)}, nil
	})
}

func (r *Runtime) floatToInt(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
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
	x, _ := new(big.Float).SetFloat64(math.Trunc(f)).Int(nil)
	return r.intResult(vm, x)
}

func (r *Runtime) floatParse(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	s, err := strOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	f, ok := parseFloat(s)
	if !ok {
		return nil, &Raise{"ValueError", "could not convert string to float: " + reprStr(s)}
	}
	return []types.Boxed{types.BoxF64(f)}, nil
}

// floatMod is Python's float %: the result takes the sign of y.
func floatMod(x, y float64) (float64, error) {
	if y == 0 {
		return 0, zeroDivision
	}
	m := math.Mod(x, y)
	if m != 0 && (m < 0) != (y < 0) {
		m += y
	} else if m == 0 {
		m = math.Copysign(0, y)
	}
	return m, nil
}

// floatFloorDiv is Python's float //, as float_floor_div in floatobject.c.
func floatFloorDiv(x, y float64) (float64, error) {
	if y == 0 {
		return 0, zeroDivision
	}
	mod := math.Mod(x, y)
	div := (x - mod) / y
	if mod != 0 && (y < 0) != (mod < 0) {
		div--
	}
	if div == 0 {
		return math.Copysign(0, x/y), nil
	}
	floor := math.Floor(div)
	if div-floor > 0.5 {
		floor++
	}
	return floor, nil
}

func floatPow(x, y float64) (float64, error) {
	if x == 0 && y < 0 {
		return 0, &Raise{"ZeroDivisionError", "zero to a negative power"}
	}
	if x < 0 && y != math.Floor(y) && !math.IsInf(y, 0) {
		return 0, &Raise{"ValueError", "negative number cannot be raised to a fractional power"}
	}
	z := math.Pow(x, y)
	if math.IsInf(z, 0) && !math.IsInf(x, 0) && !math.IsInf(y, 0) {
		return 0, &Raise{"OverflowError", "(34, 'Numerical result out of range')"}
	}
	return z, nil
}

// parseFloat is float(s): whitespace, a sign, decimal digits with single
// underscores between them, a fraction and exponent, inf, infinity and nan in
// any case. A hexadecimal float is not accepted, as in Python.
func parseFloat(s string) (float64, bool) {
	t := strings.TrimSpace(s)
	sign := 1.0
	body := t
	if body != "" && (body[0] == '+' || body[0] == '-') {
		if body[0] == '-' {
			sign = -1
		}
		body = body[1:]
	}
	switch strings.ToLower(body) {
	case "nan":
		return math.NaN(), true
	case "inf", "infinity":
		return math.Inf(int(sign)), true
	}
	if body == "" || strings.ContainsAny(body, "xXpPnNiI") || body[0] == '_' || body[len(body)-1] == '_' {
		return 0, false
	}
	for i := 1; i < len(body); i++ {
		if body[i] == '_' && (!isDigit(body[i-1]) || i+1 >= len(body) || !isDigit(body[i+1])) {
			return 0, false
		}
	}
	f, err := strconv.ParseFloat(strings.ReplaceAll(body, "_", ""), 64)
	if err != nil && !math.IsInf(f, 0) {
		return 0, false
	}
	return sign * f, true
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}
