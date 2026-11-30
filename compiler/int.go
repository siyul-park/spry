package compiler

import (
	"github.com/siyul-park/minivm/instr"
	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/builtins"
	"github.com/siyul-park/spry/ssa"
)

// site is one int operation with a slow path: the branches into it and the
// label where the two paths join.
type site struct {
	l                 *lowerer
	slow, ovf, done   instr.Label
	slowUsed, ovfUsed bool
}

// Int words (ADR 0004): an int operation tests that its operands are i64
// words, runs the checked i64 operation inline and falls to the host function
// of builtins when an operand is a bigint or the result overflows. The slow
// path is emitted after the last block, so the fast path falls through.
//
// floatExact is the largest magnitude whose int converts to f64 exactly.
const floatExact = 1 << 53

var (
	intOvf   = map[ssa.Op]instr.Opcode{ssa.OpAdd: instr.I64_ADD_OVF_S, ssa.OpSub: instr.I64_SUB_OVF_S, ssa.OpMul: instr.I64_MUL_OVF_S}
	intBits  = map[ssa.Op]instr.Opcode{ssa.OpAnd: instr.I64_AND, ssa.OpOr: instr.I64_OR, ssa.OpXor: instr.I64_XOR}
	intCmp   = map[ssa.Op]instr.Opcode{ssa.OpEq: instr.I64_EQ, ssa.OpNe: instr.I64_NE, ssa.OpLt: instr.I64_LT_S, ssa.OpLe: instr.I64_LE_S, ssa.OpGt: instr.I64_GT_S, ssa.OpGe: instr.I64_GE_S}
	intNames = map[ssa.Op]string{
		ssa.OpAdd: "add", ssa.OpSub: "sub", ssa.OpMul: "mul", ssa.OpAnd: "and", ssa.OpOr: "or", ssa.OpXor: "xor",
		ssa.OpEq: "eq", ssa.OpNe: "ne", ssa.OpLt: "lt", ssa.OpLe: "le", ssa.OpGt: "gt", ssa.OpGe: "ge",
		ssa.OpFloorDiv: "floordiv", ssa.OpMod: "mod", ssa.OpLShift: "lshift", ssa.OpRShift: "rshift",
	}
)

func (l *lowerer) intArith(in *ssa.Instr) {
	l.intBinary(in, sigInt2, true, func(s *site, a, b ssa.Value) {
		l.pushWord(a)
		l.pushWord(b)
		l.emit(intOvf[in.Op])
		s.toOvf()
	})
}

func (l *lowerer) bitwise(in *ssa.Instr) {
	l.intBinary(in, sigInt2, true, func(s *site, a, b ssa.Value) {
		l.pushWord(a)
		l.pushWord(b)
		l.emit(intBits[in.Op])
	})
}

func (l *lowerer) intCompare(in *ssa.Instr) {
	l.intBinary(in, sigIntCmp, true, func(s *site, a, b ssa.Value) {
		l.pushWord(a)
		l.pushWord(b)
		l.emit(intCmp[in.Op])
	})
}

// hostInt lowers an int operation that always uses the host function.
func (l *lowerer) hostInt(in *ssa.Instr, name string) {
	l.push(in.Args[0])
	l.push(in.Args[1])
	l.hostCall("spry.int", name, sigInt2)
}

func (l *lowerer) intNeg(in *ssa.Instr) {
	l.intUnary(in, "neg", func(s *site, a ssa.Value) {
		l.emit(instr.I64_CONST, 0)
		l.pushWord(a)
		l.emit(instr.I64_SUB_OVF_S)
		s.toOvf()
	})
}

// toOvf branches when the overflow flag on the stack holds, with the wrapped
// result still below it; the slow path drops that result.
func (s *site) toOvf() {
	s.l.brIf(s.ovf)
	s.ovfUsed = true
}

func (l *lowerer) intUnary(in *ssa.Instr, name string, fast func(s *site, a ssa.Value)) {
	a := in.Args[0]
	slow := func() {
		l.push(a)
		l.hostCall("spry.int", name, sigInt1)
	}
	if !l.isWordable(a) {
		slow()
		return
	}
	s := l.newSite()
	l.guard(s, a)
	fast(s, a)
	s.finish(slow)
}

// shift lowers << and >>: the count must be in 0..63 (0..62 for <<, whose
// result is checked by shifting back), anything else is the host's.
func (l *lowerer) shift(in *ssa.Instr) {
	left := in.Op == ssa.OpLShift
	limit := int64(63)
	if left {
		limit = 62
	}
	c, isConst := intConst(in.Args[1])
	ok := !isConst || c >= 0 && c <= limit
	l.intBinary(in, sigInt2, ok, func(s *site, a, b ssa.Value) {
		if !isConst {
			l.pushWord(b)
			l.emit(instr.I64_CONST, uint64(limit))
			l.emit(instr.I64_GT_U)
			s.toSlow()
		}
		if !left {
			l.pushWord(a)
			l.pushWord(b)
			l.emit(instr.I64_SHR_S)
			return
		}
		r := l.temp()
		l.pushWord(a)
		l.pushWord(b)
		l.emit(instr.I64_SHL)
		l.emit(instr.LOCAL_SET, uint64(r))
		l.emit(instr.LOCAL_GET, uint64(r))
		l.pushWord(b)
		l.emit(instr.I64_SHR_S)
		l.pushWord(a)
		l.emit(instr.I64_EQ)
		l.emit(instr.I32_EQZ)
		s.toSlow()
		l.emit(instr.LOCAL_GET, uint64(r))
	})
}

// intFloorDivMod lowers // and %. A divisor of 0 or -1 (the one quotient that
// overflows) takes the host function, which also raises ZeroDivisionError.
func (l *lowerer) intFloorDivMod(in *ssa.Instr) {
	c, isConst := intConst(in.Args[1])
	ok := !isConst || c != 0 && c != -1
	l.intBinary(in, sigInt2, ok, func(s *site, a, b ssa.Value) {
		if !isConst {
			l.pushWord(b)
			l.emit(instr.I64_CONST, 1)
			l.emit(instr.I64_ADD)
			l.emit(instr.I64_CONST, 1)
			l.emit(instr.I64_LE_U)
			s.toSlow()
		}
		r := l.temp()
		if in.Op == ssa.OpMod {
			l.pushWord(a)
			l.pushWord(b)
			l.emit(instr.I64_REM_S)
			l.emit(instr.LOCAL_SET, uint64(r))
			l.emit(instr.LOCAL_GET, uint64(r))
			l.pushWord(b)
			l.emit(instr.I64_ADD)
			l.emit(instr.LOCAL_GET, uint64(r))
		} else {
			q := l.temp()
			l.pushWord(a)
			l.pushWord(b)
			l.emit(instr.I64_DIV_S)
			l.emit(instr.LOCAL_SET, uint64(q))
			l.pushWord(a)
			l.pushWord(b)
			l.emit(instr.I64_REM_S)
			l.emit(instr.LOCAL_SET, uint64(r))
			l.emit(instr.LOCAL_GET, uint64(q))
			l.emit(instr.I64_CONST, 1)
			l.emit(instr.I64_SUB)
			l.emit(instr.LOCAL_GET, uint64(q))
		}
		l.floorTest(r, b, c, isConst)
		l.emit(instr.SELECT)
	})
}

// intBinary emits a binary int operation: fast, when ok, behind the word
// guard, and the host function of builtins as the slow path.
func (l *lowerer) intBinary(in *ssa.Instr, sig builtins.Signature, ok bool, fast func(s *site, a, b ssa.Value)) {
	a, b := in.Args[0], in.Args[1]
	slow := func() {
		l.push(a)
		l.push(b)
		l.hostCall("spry.int", intNames[in.Op], sig)
	}
	if !ok || !l.isWordable(a) || !l.isWordable(b) {
		slow()
		return
	}
	s := l.newSite()
	l.guard(s, a, b)
	fast(s, a, b)
	s.finish(slow)
}

// floorTest pushes whether the truncated remainder r must move toward the
// divisor b: it is nonzero and its sign differs from b's.
func (l *lowerer) floorTest(r int, b ssa.Value, c int64, isConst bool) {
	l.emit(instr.LOCAL_GET, uint64(r))
	l.emit(instr.I64_CONST, 0)
	switch {
	case isConst && c > 0:
		l.emit(instr.I64_LT_S)
	case isConst:
		l.emit(instr.I64_GT_S)
	default:
		l.emit(instr.I64_NE)
		l.emit(instr.LOCAL_GET, uint64(r))
		l.pushWord(b)
		l.emit(instr.I64_XOR)
		l.emit(instr.I64_CONST, 0)
		l.emit(instr.I64_LT_S)
		l.emit(instr.I32_AND)
	}
}

// intTrueDiv divides two ints that convert to f64 exactly (|x| <= 2**53), for
// which the f64 quotient is the correctly rounded one.
func (l *lowerer) intTrueDiv(in *ssa.Instr) {
	a, b := in.Args[0], in.Args[1]
	slow := func() {
		l.push(a)
		l.push(b)
		l.hostCall("spry.int", "truediv", sigIntDivF64)
	}
	exact := func(v ssa.Value) bool {
		c, ok := intConst(v)
		return !isBigConst(v) && (!ok || c >= -floatExact && c <= floatExact)
	}
	if c, ok := intConst(b); !exact(a) || !exact(b) || ok && c == 0 {
		slow()
		return
	}
	s := l.newSite()
	l.guard(s, a, b)
	for _, v := range []ssa.Value{a, b} {
		if _, ok := intConst(v); !ok {
			l.pushWord(v)
			l.emit(instr.I64_CONST, floatExact)
			l.emit(instr.I64_ADD)
			l.emit(instr.I64_CONST, 2*floatExact)
			l.emit(instr.I64_GT_U)
			s.toSlow()
		}
	}
	if _, ok := intConst(b); !ok {
		l.pushWord(b)
		l.emit(instr.I64_EQZ)
		s.toSlow()
	}
	l.pushWord(a)
	l.emit(instr.I64_TO_F64_S)
	l.pushWord(b)
	l.emit(instr.I64_TO_F64_S)
	l.emit(instr.F64_DIV)
	s.finish(slow)
}

func (l *lowerer) newSite() *site {
	return &site{l: l, slow: l.fb.Label(), ovf: l.fb.Label(), done: l.fb.Label()}
}

// guard branches to the slow path unless every operand is an i64 word. A
// constant that fits and the conversion of a narrowed value are known to be
// one.
func (l *lowerer) guard(s *site, vs ...ssa.Value) {
	n := 0
	for _, v := range vs {
		if _, ok := intConst(v); ok || isWord(v) {
			continue
		}
		l.push(v)
		l.emit(instr.REF_TEST, uint64(l.u.pb.Type(vmtypes.TypeI64())))
		if n++; n == 2 {
			l.emit(instr.I32_AND)
			n = 1
		}
	}
	if n > 0 {
		l.emit(instr.I32_EQZ)
		s.toSlow()
	}
}

// finish ends the fast path and defers the slow path, which leaves the same
// result on the stack and returns to the join.
func (s *site) finish(slow func()) {
	s.finishWith(slow, nil)
}

// finishWith is finish with a path of its own for the overflow edge, which
// the failed guard does not share: the result of an overflow is the same
// operation on the same operands, so it goes straight to ovf.
func (s *site) finishWith(slow, ovf func()) {
	l := s.l
	l.fb.Bind(s.done)
	if !s.slowUsed && !s.ovfUsed {
		return
	}
	src := l.cur
	l.later(func() {
		l.cur = src
		if s.ovfUsed {
			l.fb.Bind(s.ovf)
			l.emit(instr.DROP)
			if ovf != nil {
				ovf()
				l.br(s.done)
			}
		}
		if ovf == nil || s.slowUsed {
			l.fb.Bind(s.slow)
			slow()
			l.br(s.done)
		}
	})
}

// toSlow branches to the slow path when the condition on the stack holds.
func (s *site) toSlow() {
	s.l.brIf(s.slow)
	s.slowUsed = true
}

// pushWord pushes an int operand the guard proved to be an i64 word, as a
// value the verifier accepts as an i64 operand: minivm types a local of type
// any as a reference, and REF_CAST widens it to the unknown kind.
func (l *lowerer) pushWord(v ssa.Value) {
	l.push(v)
	if _, ok := intConst(v); !ok {
		l.emit(instr.REF_CAST, uint64(l.u.pb.Type(vmtypes.TypeI64())))
	}
}

// isWordable reports whether v may take the inline i64 path. The slow loop of
// a speculated loop (ADR 0018) never does: it only runs after an overflow, and
// the host functions keep REF_TEST and REF_CAST out of the function, which is
// what lets minivm's JIT compile the fast loop.
func (l *lowerer) isWordable(v ssa.Value) bool {
	return !l.inSlow && !isBigConst(v)
}

// isWord reports whether v is the int of a narrowed value, which is an i64
// word whatever its magnitude.
func isWord(v ssa.Value) bool {
	in, ok := resolve(v).(*ssa.Instr)
	return ok && (in.Op == ssa.OpI322Int || in.Op == ssa.OpI642Int)
}
