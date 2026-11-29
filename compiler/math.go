package compiler

import (
	"math"
	"strings"

	"github.com/siyul-park/minivm/instr"
	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/builtins"
	"github.com/siyul-park/spry/ssa"
)

var (
	sigF64Un = builtins.Signature{Params: []string{"f64"}, Result: "f64"}

	// mathConsts are the float constants of math, which compile to F64_CONST.
	mathConsts = map[string]float64{"pi": math.Pi, "e": math.E, "tau": 2 * math.Pi, "inf": math.Inf(1), "nan": math.NaN()}

	// mathHost lists the unary functions that the host implements.
	mathHost = map[string]bool{"sin": true, "cos": true, "tan": true, "atan": true, "exp": true}

	// roundLimit is the magnitude from which floor and ceil leave the i64 range.
	roundLimit = math.Ldexp(1, 62)
)

// mathCall lowers a call of a function of math. sqrt, fabs, floor, ceil,
// isnan and isinf are minivm instructions with the CPython error edge in line;
// the others call the host function of spry.math, which raises CPython's
// ValueError and OverflowError.
func (l *lowerer) mathCall(in *ssa.Instr) {
	name := strings.TrimPrefix(in.Callee.Source, "math.")
	x := in.Args[0]
	switch {
	case name == "sqrt":
		l.mathSqrt(x)
	case name == "fabs":
		l.push(x)
		l.emit(instr.F64_ABS)
	case name == "floor" || name == "ceil":
		l.mathRound(name, x)
	case name == "isnan":
		l.mathF64(x, func(v int) {
			l.emit(instr.LOCAL_GET, uint64(v))
			l.emit(instr.LOCAL_GET, uint64(v))
			l.emit(instr.F64_NE)
		})
	case name == "isinf":
		l.push(x)
		l.emit(instr.F64_ABS)
		l.emit(instr.F64_CONST, math.Float64bits(math.Inf(1)))
		l.emit(instr.F64_EQ)
	case name == "log" && (len(in.Args) == 1 || isDefault(in.Args[1])):
		l.logOf("logi", "log", x)
	case name == "log2" || name == "log10":
		l.logOf(name+"i", name, x)
	case name == "log":
		l.logOf("logi", "log", x)
		l.logOf("logi", "log", in.Args[1])
		l.hostCall("spry.math", "logdiv", sigF64Op)
	case name == "pow" || name == "atan2":
		l.push(x)
		l.push(in.Args[1])
		l.hostCall("spry.math", name, sigF64Op)
	case name == "isqrt":
		l.pushInt(x)
		l.hostCall("spry.math", "isqrt", sigInt1)
	case mathHost[name]:
		l.push(x)
		l.hostCall("spry.math", name, sigF64Un)
	default:
		l.unsupported(in, "call of math."+name)
	}
}

// logOf is a logarithm of x: the int function when x was an int, which may be
// beyond the range of float, and the float function otherwise.
func (l *lowerer) logOf(intFn, floatFn string, x ssa.Value) {
	if n, ok := intOperand(x); ok {
		l.pushInt(n)
		l.hostCall("spry.math", intFn, sigIntF64)
		return
	}
	l.push(x)
	l.hostCall("spry.math", floatFn, sigF64Un)
}

// intOperand is the int a float argument was converted from: math.log takes
// an int of any size, and its domain error depends on the type.
func intOperand(v ssa.Value) (ssa.Value, bool) {
	in, ok := resolve(v).(*ssa.Instr)
	if !ok || in.Op != ssa.OpInt2F64 {
		return nil, false
	}
	return in.Args[0], true
}

// isDefault reports whether v is the value the stub gives an omitted
// parameter: a read of its `$default$` global.
func isDefault(v ssa.Value) bool {
	in, ok := resolve(v).(*ssa.Instr)
	return ok && in.Op == ssa.OpLoadGlobal && strings.Contains(in.Global.Name, "$default$")
}

// mathSqrt is F64_SQRT, which gives NaN for a negative operand; a NaN result
// of a non-NaN operand is the domain error, which the host raises.
func (l *lowerer) mathSqrt(x ssa.Value) {
	s := l.newSite()
	l.mathF64(x, func(v int) {
		l.emit(instr.LOCAL_GET, uint64(v))
		l.emit(instr.F64_SQRT)
		l.emit(instr.LOCAL_SET, uint64(v))
		l.emit(instr.LOCAL_GET, uint64(v))
		l.emit(instr.LOCAL_GET, uint64(v))
		l.emit(instr.F64_NE)
		s.toSlow()
		l.emit(instr.LOCAL_GET, uint64(v))
	})
	s.finish(func() {
		l.push(x)
		l.hostCall("spry.math", "sqrt", sigF64Un)
	})
}

// mathRound is floor or ceil: the rounded value converts to an i64 word when
// its magnitude is below 2**62, and the host function builds the bigint or
// raises for infinity and NaN otherwise.
func (l *lowerer) mathRound(name string, x ssa.Value) {
	op := instr.F64_FLOOR
	if name == "ceil" {
		op = instr.F64_CEIL
	}
	s := l.newSite()
	l.mathF64(x, func(v int) {
		l.emit(instr.LOCAL_GET, uint64(v))
		l.emit(op)
		l.emit(instr.LOCAL_SET, uint64(v))
		l.emit(instr.LOCAL_GET, uint64(v))
		l.emit(instr.F64_ABS)
		l.emit(instr.F64_CONST, math.Float64bits(roundLimit))
		l.emit(instr.F64_LT)
		l.emit(instr.I32_EQZ)
		s.toSlow()
		l.emit(instr.LOCAL_GET, uint64(v))
		l.emit(instr.F64_TO_I64_S)
	})
	s.finish(func() {
		l.push(x)
		l.hostCall("spry.math", name, sigF64Int)
	})
}

// mathF64 evaluates x once into a scratch slot and runs body with it.
func (l *lowerer) mathF64(x ssa.Value, body func(slot int)) {
	v := l.scratch(vmtypes.TypeF64())
	l.push(x)
	l.emit(instr.LOCAL_SET, uint64(v))
	body(v)
}
