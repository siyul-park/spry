package compiler

import (
	"github.com/siyul-park/minivm/instr"
	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/ssa"
)

// machine is the instruction set of one narrowed integer type (ADR 0015).
type machine struct {
	kind                        ssa.Kind
	konst, div, rem, shl, shr   instr.Opcode
	add, sub, mul, and, or, xor instr.Opcode
	eq, ne, lt, le, gt, ge      instr.Opcode
	arith, cmp                  map[ssa.Op]instr.Opcode
	typ                         func() vmtypes.Type
}

// clampLimit is 2^62, where clampi64 saturates.
const clampLimit = 1 << 62

var (
	machine32 = newMachine(ssa.KindI32, instr.I32_CONST, instr.I32_DIV_S, instr.I32_REM_S, instr.I32_SHL, instr.I32_SHR_S,
		[]instr.Opcode{instr.I32_ADD, instr.I32_SUB, instr.I32_MUL, instr.I32_AND, instr.I32_OR, instr.I32_XOR},
		[]instr.Opcode{instr.I32_EQ, instr.I32_NE, instr.I32_LT_S, instr.I32_LE_S, instr.I32_GT_S, instr.I32_GE_S}, vmtypes.TypeI32)
	machine64 = newMachine(ssa.KindI64, instr.I64_CONST, instr.I64_DIV_S, instr.I64_REM_S, instr.I64_SHL, instr.I64_SHR_S,
		[]instr.Opcode{instr.I64_ADD, instr.I64_SUB, instr.I64_MUL, instr.I64_AND, instr.I64_OR, instr.I64_XOR},
		[]instr.Opcode{instr.I64_EQ, instr.I64_NE, instr.I64_LT_S, instr.I64_LE_S, instr.I64_GT_S, instr.I64_GE_S}, vmtypes.TypeI64)
)

func newMachine(k ssa.Kind, konst, div, rem, shl, shr instr.Opcode, arith, cmp []instr.Opcode, typ func() vmtypes.Type) *machine {
	m := &machine{kind: k, konst: konst, div: div, rem: rem, shl: shl, shr: shr, typ: typ,
		add: arith[0], sub: arith[1], mul: arith[2], and: arith[3], or: arith[4], xor: arith[5],
		eq: cmp[0], ne: cmp[1], lt: cmp[2], le: cmp[3], gt: cmp[4], ge: cmp[5]}
	m.arith = map[ssa.Op]instr.Opcode{ssa.OpAdd: m.add, ssa.OpSub: m.sub, ssa.OpMul: m.mul, ssa.OpAnd: m.and, ssa.OpOr: m.or, ssa.OpXor: m.xor}
	m.cmp = map[ssa.Op]instr.Opcode{ssa.OpEq: m.eq, ssa.OpNe: m.ne, ssa.OpLt: m.lt, ssa.OpLe: m.le, ssa.OpGt: m.gt, ssa.OpGe: m.ge}
	return m
}

// isNarrow reports whether k is a narrowed integer type.
func isNarrow(k ssa.Kind) bool {
	return k == ssa.KindI32 || k == ssa.KindI64
}

// Narrowed integers are bare machine operations: no kind test, no overflow
// test, no boxing. The optimizer proved that every result fits its type.

// narrowed returns the instruction set of in when its operands are narrowed
// integers. select takes any type of value and is lowered like the others.
func (l *lowerer) narrowed(in *ssa.Instr) (*machine, bool) {
	if len(in.Args) == 0 || in.Op == ssa.OpSelect {
		return nil, false
	}
	return machineOf(staticType(in.Args[0]).Kind)
}

// machineOf returns the instruction set of k when it is i32 or i64.
func machineOf(k ssa.Kind) (*machine, bool) {
	switch k {
	case ssa.KindI32:
		return machine32, true
	case ssa.KindI64:
		return machine64, true
	}
	return nil, false
}

// narrow lowers an operation whose operands are narrowed integers.
func (l *lowerer) narrow(in *ssa.Instr, m *machine) {
	switch in.Op {
	case ssa.OpAdd, ssa.OpSub, ssa.OpMul, ssa.OpAnd, ssa.OpOr, ssa.OpXor:
		l.push(in.Args[0])
		l.push(in.Args[1])
		l.emit(m.arith[in.Op])
	case ssa.OpEq, ssa.OpNe, ssa.OpLt, ssa.OpLe, ssa.OpGt, ssa.OpGe:
		l.push(in.Args[0])
		l.push(in.Args[1])
		l.emit(m.cmp[in.Op])
	case ssa.OpNeg:
		m.konstOf(l, 0)
		l.push(in.Args[0])
		l.emit(m.sub)
	case ssa.OpInvert:
		l.push(in.Args[0])
		m.konstOf(l, -1)
		l.emit(m.xor)
	case ssa.OpLShift, ssa.OpRShift:
		l.narrowShift(in, m)
	case ssa.OpFloorDiv, ssa.OpMod:
		l.narrowFloorDivMod(in, m)
	default:
		l.unsupported(in, "operation on "+(ssa.Type{Kind: m.kind}).String())
	}
}

// narrowShift lowers << and >>: a negative count raises ValueError, which
// the host function does; the optimizer proved that the count is below the
// width, so the machine shift is Python's.
func (l *lowerer) narrowShift(in *ssa.Instr, m *machine) {
	if c, ok := intConst(in.Args[1]); !ok || c < 0 {
		l.push(in.Args[1])
		m.konstOf(l, 0)
		l.emit(m.lt)
		l.raiseIf(in)
	}
	l.push(in.Args[0])
	l.push(in.Args[1])
	if in.Op == ssa.OpLShift {
		l.emit(m.shl)
	} else {
		l.emit(m.shr)
	}
}

// narrowFloorDivMod lowers // and %: the truncating machine operation, then
// the sign correction, as a SELECT so that no branch is added. A divisor that
// is not a nonzero constant is tested and raises ZeroDivisionError through
// the host function.
func (l *lowerer) narrowFloorDivMod(in *ssa.Instr, m *machine) {
	c, isConst := intConst(in.Args[1])
	if !isConst || c == 0 {
		l.push(in.Args[1])
		m.konstOf(l, 0)
		l.emit(m.eq)
		l.raiseIf(in)
	}
	r := l.scratch(m.typ())
	l.push(in.Args[0])
	l.push(in.Args[1])
	l.emit(m.rem)
	l.emit(instr.LOCAL_SET, uint64(r))
	if in.Op == ssa.OpMod {
		l.emit(instr.LOCAL_GET, uint64(r))
		l.push(in.Args[1])
		l.emit(m.add)
		l.emit(instr.LOCAL_GET, uint64(r))
	} else {
		q := l.scratch(m.typ())
		l.push(in.Args[0])
		l.push(in.Args[1])
		l.emit(m.div)
		l.emit(instr.LOCAL_SET, uint64(q))
		l.emit(instr.LOCAL_GET, uint64(q))
		m.konstOf(l, 1)
		l.emit(m.sub)
		l.emit(instr.LOCAL_GET, uint64(q))
	}
	l.narrowFloorTest(m, r, in.Args[1], c, isConst)
	l.emit(instr.SELECT)
}

// narrowFloorTest pushes whether the truncated remainder r must move toward
// the divisor b: it is nonzero and its sign differs from b's.
func (l *lowerer) narrowFloorTest(m *machine, r int, b ssa.Value, c int64, isConst bool) {
	l.emit(instr.LOCAL_GET, uint64(r))
	m.konstOf(l, 0)
	switch {
	case isConst && c > 0:
		l.emit(m.lt)
	case isConst:
		l.emit(m.gt)
	default:
		l.emit(m.ne)
		l.emit(instr.LOCAL_GET, uint64(r))
		l.push(b)
		l.emit(m.xor)
		m.konstOf(l, 0)
		l.emit(m.lt)
		l.emit(instr.I32_AND)
	}
}

// konstOf emits the constant n of the machine type.
func (m *machine) konstOf(l *lowerer, n int64) {
	if m.kind == ssa.KindI32 {
		l.emit(m.konst, uint64(uint32(n)))
		return
	}
	l.emit(m.konst, uint64(n))
}

// raiseIf branches to a cold block when the condition on the stack holds. The
// block calls the host function of in with its operands as int words, which
// raises: the divisor is zero or the shift count is negative.
func (l *lowerer) raiseIf(in *ssa.Instr) {
	target := l.fb.Label()
	l.brIf(target)
	src := l.cur
	l.cold = append(l.cold, func() {
		l.cur = src
		l.fb.Bind(target)
		l.pushInt(in.Args[0])
		l.pushInt(in.Args[1])
		l.hostCall("spry.int", intNames[in.Op], sigInt2)
		l.emit(instr.DROP)
		l.emit(instr.UNREACHABLE)
	})
}

// pushInt pushes a value of any integer type as an int word: a narrowed
// value is already the word of its i64, and an i32 is widened.
func (l *lowerer) pushInt(v ssa.Value) {
	l.push(v)
	if staticType(v).Kind == ssa.KindI32 {
		l.emit(instr.I32_TO_I64_S)
	}
}

// convert lowers the conversions between int and the narrowed types. The
// word of an i64 is the int word (ADR 0004), so i642int emits nothing beyond
// the store into an any slot: minivm boxes an i64 on the heap when it does
// not fit 49 bits, at the operation that computes it, not at the conversion.
func (l *lowerer) convert(in *ssa.Instr) {
	a := in.Args[0]
	switch in.Op {
	case ssa.OpInt2I64, ssa.OpInt2I32:
		l.pushWord(a)
		if in.Op == ssa.OpInt2I32 {
			l.emit(instr.I64_TO_I32)
		}
	case ssa.OpI642Int:
		l.push(a)
	case ssa.OpI322Int, ssa.OpI322I64:
		l.push(a)
		l.emit(instr.I32_TO_I64_S)
	case ssa.OpI642I32:
		l.push(a)
		l.emit(instr.I64_TO_I32)
	case ssa.OpClampI64:
		l.clamp(in)
	}
}

// clamp lowers clampi64: an int word that is an i64 is clamped with two
// compares and selects; a bigint takes the host function, which returns the
// limit of its sign.
func (l *lowerer) clamp(in *ssa.Instr) {
	a := in.Args[0]
	slow := func() {
		l.push(a)
		l.hostCall("spry.int", "clamp62", sigInt1)
		l.emit(instr.REF_CAST, uint64(l.u.pb.Type(vmtypes.TypeI64())))
	}
	if !l.isWordable(a) {
		slow()
		return
	}
	s := l.newSite()
	l.guard(s, a)
	v := l.scratch(vmtypes.TypeI64())
	l.pushWord(a)
	l.emit(instr.LOCAL_SET, uint64(v))
	for _, limit := range []struct {
		n  int64
		op instr.Opcode
	}{{clampLimit, instr.I64_GT_S}, {-clampLimit, instr.I64_LT_S}} {
		l.emit(instr.I64_CONST, uint64(limit.n))
		l.emit(instr.LOCAL_GET, uint64(v))
		l.emit(instr.LOCAL_GET, uint64(v))
		l.emit(instr.I64_CONST, uint64(limit.n))
		l.emit(limit.op)
		l.emit(instr.SELECT)
		l.emit(instr.LOCAL_SET, uint64(v))
	}
	l.emit(instr.LOCAL_GET, uint64(v))
	s.finish(slow)
}
