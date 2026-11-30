package builtins

import (
	"math"
	"math/big"
	"strings"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

const (
	modInt = "spry.int"

	// maxIntBits bounds the size of a result of ** and <<; a larger one is a
	// MemoryError instead of an exhausted host.
	maxIntBits = 1 << 32

	// hashModulus is CPython's _PyHASH_MODULUS (2**61 - 1).
	hashModulus = 1<<61 - 1
)

var (
	intSig     = Signature{[]string{"int"}, "int"}
	intIntSig  = Signature{[]string{"int", "int"}, "int"}
	compareSig = Signature{[]string{"int", "int"}, "i1"}

	clampMax   = new(big.Int).Lsh(big.NewInt(1), 62)
	clampMin   = new(big.Int).Neg(clampMax)
	bigModulus = big.NewInt(hashModulus)
	bigOne     = big.NewInt(1)
)

// registerInt binds the slow path of int operations (ADR 0004). Every
// operand is an int word and a result that fits int64 is an i64 word.
func (r *Runtime) registerInt() {
	r.binary("add", func(x, y *big.Int) (*big.Int, error) { return x.Add(x, y), nil })
	r.binary("sub", func(x, y *big.Int) (*big.Int, error) { return x.Sub(x, y), nil })
	r.binary("mul", func(x, y *big.Int) (*big.Int, error) { return x.Mul(x, y), nil })
	r.binary("round", intRound)
	r.binary("floordiv", floorDiv)
	r.binary("mod", floorMod)
	r.binary("pow", pow)
	r.binary("lshift", lshift)
	r.binary("rshift", rshift)
	r.binary("and", func(x, y *big.Int) (*big.Int, error) { return x.And(x, y), nil })
	r.binary("or", func(x, y *big.Int) (*big.Int, error) { return x.Or(x, y), nil })
	r.binary("xor", func(x, y *big.Int) (*big.Int, error) { return x.Xor(x, y), nil })
	r.unary("neg", func(x *big.Int) (*big.Int, error) { return x.Neg(x), nil })
	r.unary("abs", func(x *big.Int) (*big.Int, error) { return x.Abs(x), nil })
	r.unary("invert", func(x *big.Int) (*big.Int, error) { return x.Not(x), nil })
	r.unary("clamp62", clamp62)
	r.unary("index", func(x *big.Int) (*big.Int, error) { return nil, errIndexSize })
	r.compare("eq", func(c int) bool { return c == 0 })
	r.compare("ne", func(c int) bool { return c != 0 })
	r.compare("lt", func(c int) bool { return c < 0 })
	r.compare("le", func(c int) bool { return c <= 0 })
	r.compare("gt", func(c int) bool { return c > 0 })
	r.compare("ge", func(c int) bool { return c >= 0 })
	r.register(modInt, "str", Signature{[]string{"int"}, "str"}, r.toStr)
	r.register(modInt, "parse", Signature{[]string{"str"}, "int"}, r.parse)
	r.register(modInt, "parsebase", Signature{[]string{"str", "int"}, "int"}, r.parseBase)
	r.register(modInt, "hash", intSig, r.hash)
	r.register(modInt, "tofloat", Signature{[]string{"int"}, "f64"}, r.toFloat)
	r.register(modInt, "truediv", Signature{[]string{"int", "int"}, "f64"}, r.trueDiv)
}

func (r *Runtime) binary(name string, op func(x, y *big.Int) (*big.Int, error)) {
	r.register(modInt, name, intIntSig, func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		x, y, err := intPair(vm, p)
		if err != nil {
			return nil, err
		}
		z, err := op(x, y)
		if err != nil {
			return nil, err
		}
		return r.intResult(vm, z)
	})
}

func (r *Runtime) unary(name string, op func(x *big.Int) (*big.Int, error)) {
	r.register(modInt, name, intSig, func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		x, err := Int(vm, p[0])
		if err != nil {
			return nil, err
		}
		z, err := op(x)
		if err != nil {
			return nil, err
		}
		return r.intResult(vm, z)
	})
}

func (r *Runtime) compare(name string, ok func(c int) bool) {
	r.register(modInt, name, compareSig, func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		x, y, err := intPair(vm, p)
		if err != nil {
			return nil, err
		}
		return []types.Boxed{types.BoxI1(ok(x.Cmp(y)))}, nil
	})
}

func (r *Runtime) toStr(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	x, err := Int(vm, p[0])
	if err != nil {
		return nil, err
	}
	return strResult(vm, x.String())
}

func (r *Runtime) parse(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	s, err := strOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	x, ok := parseInt(s)
	if !ok {
		return nil, &Raise{"ValueError", "invalid literal for int() with base 10: " + reprStr(s)}
	}
	return r.intResult(vm, x)
}

func (r *Runtime) parseBase(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	s, err := strOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	b, err := Int(vm, p[1])
	if err != nil {
		return nil, err
	}
	if !b.IsInt64() || b.Int64() != 0 && (b.Int64() < 2 || b.Int64() > 36) {
		return nil, &Raise{"ValueError", "int() base must be >= 2 and <= 36, or 0"}
	}
	x, ok := parseIntBase(s, int(b.Int64()))
	if !ok {
		return nil, &Raise{"ValueError", "invalid literal for int() with base " + b.String() + ": " + reprStr(s)}
	}
	return r.intResult(vm, x)
}

func (r *Runtime) hash(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	x, err := Int(vm, p[0])
	if err != nil {
		return nil, err
	}
	h := new(big.Int).Mod(new(big.Int).Abs(x), bigModulus).Int64()
	if x.Sign() < 0 {
		h = -h
	}
	if h == -1 {
		h = -2
	}
	return r.intResult(vm, big.NewInt(h))
}

func (r *Runtime) toFloat(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	x, err := Int(vm, p[0])
	if err != nil {
		return nil, err
	}
	f, _ := new(big.Float).SetInt(x).Float64()
	if math.IsInf(f, 0) {
		return nil, &Raise{"OverflowError", "int too large to convert to float"}
	}
	return []types.Boxed{types.BoxF64(f)}, nil
}

func (r *Runtime) trueDiv(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	x, y, err := intPair(vm, p)
	if err != nil {
		return nil, err
	}
	if y.Sign() == 0 {
		return nil, zeroDivision
	}
	f, _ := new(big.Rat).SetFrac(x, y).Float64()
	if math.IsInf(f, 0) {
		return nil, &Raise{"OverflowError", "integer division result too large for a float"}
	}
	return []types.Boxed{types.BoxF64(f)}, nil
}

func (r *Runtime) intResult(vm *interp.Interpreter, z *big.Int) ([]types.Boxed, error) {
	w, err := r.NewInt(vm, z)
	if err != nil {
		return nil, err
	}
	return []types.Boxed{w}, nil
}

func intPair(vm *interp.Interpreter, p []types.Boxed) (x, y *big.Int, err error) {
	if x, err = Int(vm, p[0]); err != nil {
		return nil, nil, err
	}
	y, err = Int(vm, p[1])
	return x, y, err
}

// clamp62 saturates x at plus or minus 2^62: the stop of a counted loop that
// the compiler narrowed to i64 (ADR 0015).
func clamp62(x *big.Int) (*big.Int, error) {
	switch {
	case x.Cmp(clampMax) > 0:
		return new(big.Int).Set(clampMax), nil
	case x.Cmp(clampMin) < 0:
		return new(big.Int).Set(clampMin), nil
	}
	return x, nil
}

func floorDiv(x, y *big.Int) (*big.Int, error) {
	q, _, err := floorDivMod(x, y)
	return q, err
}

func floorMod(x, y *big.Int) (*big.Int, error) {
	_, m, err := floorDivMod(x, y)
	return m, err
}

// floorDivMod rounds the quotient toward negative infinity, so the remainder
// takes the sign of y, as Python does.
func floorDivMod(x, y *big.Int) (q, m *big.Int, err error) {
	if y.Sign() == 0 {
		return nil, nil, &Raise{"ZeroDivisionError", "division by zero"}
	}
	q, m = new(big.Int).QuoRem(x, y, new(big.Int))
	if m.Sign() != 0 && m.Sign() != y.Sign() {
		q.Sub(q, bigOne)
		m.Add(m, y)
	}
	return q, m, nil
}

// pow raises x to a non-negative power. A negative exponent yields a float in
// Python; the float result is not implemented.
// TODO: dispatch int ** negative int to the float path.
func pow(x, y *big.Int) (*big.Int, error) {
	if y.Sign() < 0 {
		return nil, &Raise{"ValueError", "negative exponent is not supported"}
	}
	if x.CmpAbs(bigOne) > 0 && (!y.IsInt64() || y.Int64() > maxIntBits || y.Int64()*int64(x.BitLen()) > maxIntBits) {
		return nil, &Raise{"MemoryError", ""}
	}
	return new(big.Int).Exp(x, y, nil), nil
}

func lshift(x, y *big.Int) (*big.Int, error) {
	if y.Sign() < 0 {
		return nil, &Raise{"ValueError", "negative shift count"}
	}
	if x.Sign() == 0 {
		return x, nil
	}
	if !y.IsInt64() || y.Int64() > maxIntBits {
		return nil, &Raise{"MemoryError", ""}
	}
	return x.Lsh(x, uint(y.Int64())), nil
}

func rshift(x, y *big.Int) (*big.Int, error) {
	if y.Sign() < 0 {
		return nil, &Raise{"ValueError", "negative shift count"}
	}
	if !y.IsInt64() || y.Int64() > int64(x.BitLen()) {
		if x.Sign() < 0 {
			return big.NewInt(-1), nil
		}
		return new(big.Int), nil
	}
	return x.Rsh(x, uint(y.Int64())), nil
}

// parseInt reads the decimal literal int(str) accepts: surrounding
// whitespace, an optional sign, and ASCII digits with single underscores
// between them.
func parseInt(s string) (*big.Int, bool) {
	t := strings.TrimSpace(s)
	sign := ""
	if t != "" && (t[0] == '+' || t[0] == '-') {
		sign, t = t[:1], t[1:]
	}
	if t == "" || t[0] == '_' || t[len(t)-1] == '_' || strings.Contains(t, "__") {
		return nil, false
	}
	t = strings.ReplaceAll(t, "_", "")
	for i := 0; i < len(t); i++ {
		if t[i] < '0' || t[i] > '9' {
			return nil, false
		}
	}
	return new(big.Int).SetString(sign+t, 10)
}

// parseIntBase is int(s, base) for a base of 2 to 36, or 0 to read the base
// from a 0b, 0o or 0x prefix; a prefix that matches base is allowed.
func parseIntBase(s string, base int) (*big.Int, bool) {
	t := strings.TrimSpace(s)
	neg := false
	if t != "" && (t[0] == '+' || t[0] == '-') {
		neg, t = t[0] == '-', t[1:]
	}
	if len(t) > 1 && t[0] == '0' {
		prefix := map[byte]int{'b': 2, 'o': 8, 'x': 16}[t[1]|0x20]
		if prefix != 0 && (base == 0 || base == prefix) {
			base, t = prefix, t[2:]
			if t != "" && t[0] == '_' {
				t = t[1:]
			}
		}
	}
	if base == 0 {
		base = 10
		if len(t) > 1 && t[0] == '0' && strings.Trim(t, "0_") != "" {
			return nil, false
		}
	}
	if t == "" || t[0] == '_' || t[len(t)-1] == '_' || strings.Contains(t, "__") {
		return nil, false
	}
	x, ok := new(big.Int).SetString(strings.ReplaceAll(t, "_", ""), base)
	if !ok {
		return nil, false
	}
	if neg {
		x.Neg(x)
	}
	return x, true
}

// intRound is round(x, n) of an int: a negative n rounds to a multiple of
// 10**-n, ties to even; a non-negative n leaves x as it is.
func intRound(x, n *big.Int) (*big.Int, error) {
	if n.Sign() >= 0 {
		return x, nil
	}
	if !n.IsInt64() || n.Int64() < -100000 {
		return new(big.Int), nil
	}
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(-n.Int64()), nil)
	q := ratHalfEven(new(big.Rat).SetFrac(x, scale))
	return q.Mul(q, scale), nil
}
