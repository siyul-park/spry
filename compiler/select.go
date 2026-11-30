package compiler

import (
	"math"

	"github.com/siyul-park/minivm/instr"
	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/ast"
	"github.com/siyul-park/spry/builtins"
	"github.com/siyul-park/spry/ssa"
)

// Signatures of the host functions the compiler binds (builtins, doc.go).
var (
	sigStrInt     = builtins.Signature{Params: []string{"str"}, Result: "int"}
	sigInt1       = builtins.Signature{Params: []string{"int"}, Result: "int"}
	sigInt2       = builtins.Signature{Params: []string{"int", "int"}, Result: "int"}
	sigIntCmp     = builtins.Signature{Params: []string{"int", "int"}, Result: "i1"}
	sigIntStr     = builtins.Signature{Params: []string{"int"}, Result: "str"}
	sigIntF64     = builtins.Signature{Params: []string{"int"}, Result: "f64"}
	sigIntDivF64  = builtins.Signature{Params: []string{"int", "int"}, Result: "f64"}
	sigF64Op      = builtins.Signature{Params: []string{"f64", "f64"}, Result: "f64"}
	sigF64Str     = builtins.Signature{Params: []string{"f64"}, Result: "str"}
	sigBoolStr    = builtins.Signature{Params: []string{"i1"}, Result: "str"}
	sigNoneStr    = builtins.Signature{Result: "str"}
	sigStrNone    = builtins.Signature{Params: []string{"str"}, Result: "none"}
	sigAnyStrCmp  = builtins.Signature{Params: []string{"any", "str"}, Result: "i1"}
	sigF64Int     = builtins.Signature{Params: []string{"f64"}, Result: "int"}
	sigF64IntF64  = builtins.Signature{Params: []string{"f64", "int"}, Result: "f64"}
	sigStrStr     = builtins.Signature{Params: []string{"str"}, Result: "str"}
	sigAnyStr     = builtins.Signature{Params: []string{"any"}, Result: "str"}
	sigAnyStrStr  = builtins.Signature{Params: []string{"any", "str"}, Result: "str"}
	sigStrStrNone = builtins.Signature{Params: []string{"str", "str"}, Result: "none"}
	sigStrLen     = builtins.Signature{Params: []string{"str"}, Result: "int"}
	f64Arith      = map[ssa.Op]instr.Opcode{ssa.OpAdd: instr.F64_ADD, ssa.OpSub: instr.F64_SUB, ssa.OpMul: instr.F64_MUL}
	f64Compare    = map[ssa.Op]instr.Opcode{ssa.OpEq: instr.F64_EQ, ssa.OpNe: instr.F64_NE, ssa.OpLt: instr.F64_LT, ssa.OpLe: instr.F64_LE, ssa.OpGt: instr.F64_GT, ssa.OpGe: instr.F64_GE}
	strCompare    = map[ssa.Op]instr.Opcode{ssa.OpEq: instr.STRING_EQ, ssa.OpNe: instr.STRING_NE, ssa.OpLt: instr.STRING_LT, ssa.OpLe: instr.STRING_LE, ssa.OpGt: instr.STRING_GT, ssa.OpGe: instr.STRING_GE}
	boolCompare   = map[ssa.Op]instr.Opcode{ssa.OpEq: instr.I32_EQ, ssa.OpNe: instr.I32_NE, ssa.OpLt: instr.I32_LT_S, ssa.OpLe: instr.I32_LE_S, ssa.OpGt: instr.I32_GT_S, ssa.OpGe: instr.I32_GE_S}
	hostFloatName = map[ssa.Op]string{ssa.OpTrueDiv: "truediv", ssa.OpFloorDiv: "floordiv", ssa.OpMod: "mod", ssa.OpPow: "pow"}
)

// value emits in and leaves its result, if it has one, on the operand stack.
func (l *lowerer) value(in *ssa.Instr) {
	switch in.Op {
	case ssa.OpInt2I32, ssa.OpInt2I64, ssa.OpI322Int, ssa.OpI642Int, ssa.OpI322I64, ssa.OpI642I32, ssa.OpClampI64:
		l.convert(in)
		return
	}
	if m, ok := l.narrowed(in); ok {
		l.narrow(in, m)
		return
	}
	switch in.Op {
	case ssa.OpAdd, ssa.OpSub, ssa.OpMul:
		l.arith(in)
	case ssa.OpTrueDiv, ssa.OpFloorDiv, ssa.OpMod, ssa.OpPow:
		l.divide(in)
	case ssa.OpLShift, ssa.OpRShift:
		l.shift(in)
	case ssa.OpAnd, ssa.OpOr, ssa.OpXor:
		l.bitwise(in)
	case ssa.OpNeg:
		l.neg(in)
	case ssa.OpInvert:
		l.intUnary(in, "invert", func(s *site, a ssa.Value) {
			l.pushWord(a)
			l.emit(instr.I64_CONST, ^uint64(0))
			l.emit(instr.I64_XOR)
		})
	case ssa.OpNot:
		l.push(in.Args[0])
		l.emit(instr.I32_EQZ)
	case ssa.OpEq, ssa.OpNe, ssa.OpLt, ssa.OpLe, ssa.OpGt, ssa.OpGe:
		l.compare(in)
	case ssa.OpIs, ssa.OpIsNot:
		l.identity(in)
	case ssa.OpInt2F64:
		l.intToFloat(in)
	case ssa.OpF642Int:
		l.push(in.Args[0])
		l.hostCall("spry.float", "toint", sigF64Int)
	case ssa.OpSelect:
		l.push(in.Args[1])
		l.push(in.Args[2])
		l.push(in.Args[0])
		l.emit(instr.SELECT)
	case ssa.OpConcat:
		l.push(in.Args[0])
		l.push(in.Args[1])
		l.emit(instr.STRING_CONCAT)
	case ssa.OpLen:
		l.length(in)
	case ssa.OpFormat:
		s, ok := resolve(in.Args[1]).(*ssa.Const)
		if !ok || !isStrConst(s) {
			l.unsupported(in, "format with a computed spec")
		}
		if spec := string(s.Value.(ast.Str)); spec != "" {
			l.formatSpec(in, spec)
		} else {
			l.toStr(in.Args[0])
		}
	case ssa.OpNewList, ssa.OpNewTuple:
		l.newItems(in)
	case ssa.OpNewDict, ssa.OpNewSet:
		l.newTable(in)
	case ssa.OpDelIndex:
		l.delIndex(in)
	case ssa.OpIndex:
		l.index(in)
	case ssa.OpSetIndex:
		l.setIndex(in)
	case ssa.OpAppend:
		l.appendItem(in)
	case ssa.OpSlice:
		l.slice(in)
	case ssa.OpIn, ssa.OpNotIn:
		l.contains(in)
	case ssa.OpCast:
		l.cast(in)
	case ssa.OpUnbox, ssa.OpUnboxChecked:
		l.unbox(in)
	case ssa.OpIter:
		l.iter(in)
	case ssa.OpNext:
		l.next(in)
	case ssa.OpCurrent:
		l.current(in)
	case ssa.OpCall, ssa.OpMakeGen:
		l.call(in)
	case ssa.OpYield:
		l.yield(in)
	case ssa.OpResume:
		l.resume(in)
	case ssa.OpMakeClosure:
		l.makeClosure(in)
	case ssa.OpCallClosure:
		l.callClosure(in)
	case ssa.OpNewCell:
		l.newCell(in)
	case ssa.OpLoadCell:
		l.loadCell(in)
	case ssa.OpStoreCell:
		l.storeCell(in)
	case ssa.OpAlloc:
		l.alloc(in)
	case ssa.OpLoadField:
		l.loadField(in)
	case ssa.OpStoreField:
		l.storeField(in)
	case ssa.OpNonNull:
		l.nonNull(in)
	case ssa.OpCallMethod:
		l.callMethod(in)
	case ssa.OpIsInstance:
		l.isInstance(in)
	case ssa.OpClassObj:
		l.emit(instr.I32_CONST, uint64(l.classIDOf(in.Class)))
	case ssa.OpDelGlobal:
		// The global keeps its value until it is set again: the builder guards
		// the reads of a name that may be unbound with a flag.
	case ssa.OpTypeOf:
		l.typeOf(in)
	case ssa.OpDynGetAttr, ssa.OpDynSetAttr:
		l.dynAttr(in)
	case ssa.OpDynCall:
		l.dynCall(in)
	case ssa.OpDynBinOp:
		l.dynBinOp(in)
	case ssa.OpLoadGlobal:
		if in.Global.Module.Name == "builtins" && in.Global.Name == "NotImplemented" {
			l.constGet(l.u.notImplemented())
			return
		}
		if c, ok := mathConsts[in.Global.Name]; ok && in.Global.Module.Name == "math" {
			l.emit(instr.F64_CONST, math.Float64bits(c))
			return
		}
		l.emit(instr.GLOBAL_GET, uint64(l.u.globals[in.Global]))
	case ssa.OpStoreGlobal:
		l.push(in.Args[0])
		l.emit(instr.GLOBAL_SET, uint64(l.u.globals[in.Global]))
	default:
		l.unsupported(in, "operation")
	}
}

func (l *lowerer) arith(in *ssa.Instr) {
	switch in.Typ.Kind {
	case ssa.KindInt:
		l.intArith(in)
	case ssa.KindF64:
		l.push(in.Args[0])
		l.push(in.Args[1])
		l.emit(f64Arith[in.Op])
	default:
		l.unsupported(in, "operands of type "+in.Typ.String())
	}
}

func (l *lowerer) neg(in *ssa.Instr) {
	switch in.Typ.Kind {
	case ssa.KindInt:
		l.intNeg(in)
	case ssa.KindF64:
		l.push(in.Args[0])
		l.emit(instr.F64_NEG)
	default:
		l.unsupported(in, "operand of type "+in.Typ.String())
	}
}

func (l *lowerer) compare(in *ssa.Instr) {
	switch staticType(in.Args[0]).Kind {
	case ssa.KindInt:
		l.intCompare(in)
		return
	case ssa.KindF64:
		l.operands(in, f64Compare[in.Op])
	case ssa.KindStr:
		l.operands(in, strCompare[in.Op])
	case ssa.KindI1:
		l.operands(in, boolCompare[in.Op])
	case ssa.KindClass, ssa.KindFunc:
		if in.Op != ssa.OpEq && in.Op != ssa.OpNe {
			l.unsupported(in, "ordering of "+staticType(in.Args[0]).String())
		}
		l.refCompare(in)
	default:
		l.unsupported(in, "operands of type "+staticType(in.Args[0]).String())
	}
}

func (l *lowerer) identity(in *ssa.Instr) {
	if l.refIdentity(in) {
		return
	}
	if l.anyNullIdentity(in) {
		return
	}
	if l.anyIdentity(in) {
		return
	}
	if staticType(in.Args[0]).Kind != ssa.KindI1 || staticType(in.Args[1]).Kind != ssa.KindI1 {
		l.unsupported(in, "identity of "+staticType(in.Args[0]).String()+" and "+staticType(in.Args[1]).String()+": only references, any words and bools have one")
	}
	op := instr.I32_EQ
	if in.Op == ssa.OpIsNot {
		op = instr.I32_NE
	}
	l.operands(in, op)
}

// anyIdentity lowers is and is not between two operands that both live in an
// any slot (int, any, None-or-reference types) as REF_EQ, which compares the
// words: references by identity, scalars by kind and value. CPython's `is` on
// ints, floats and strings is implementation defined; the word comparison is
// what a CPython that interned every int and float would answer, and it
// cannot call a bool, an instance or None identical to something else, so the
// results that CPython guarantees (`x is x`, `True is 1` false, `None is
// None`) hold. It reports whether it did.
func (l *lowerer) anyIdentity(in *ssa.Instr) bool {
	for _, a := range in.Args {
		st := staticType(a)
		if (isContainerKind(st.Kind) || st.Kind == ssa.KindI1) && !st.Nullable {
			continue // a container is a reference: its word is its identity
		}
		if t, err := vmType(st); err != nil || t != vmtypes.TypeAny() {
			return false
		}
	}
	op := instr.REF_EQ
	if in.Op == ssa.OpIsNot {
		op = instr.REF_NE
	}
	for _, a := range in.Args {
		l.push(a)
		if staticType(a).Kind == ssa.KindI1 {
			// an i1 is not a reference: through an any slot it is its word
			slot := l.scratch(vmtypes.TypeAny())
			l.emit(instr.LOCAL_SET, uint64(slot))
			l.emit(instr.LOCAL_GET, uint64(slot))
		}
	}
	l.emit(op)
	return true
}

// isContainerKind reports whether k is a list, tuple, dict, set or str, which
// are references to an array, struct, map or string.
func isContainerKind(k ssa.Kind) bool {
	return k == ssa.KindList || k == ssa.KindTuple || k == ssa.KindDict || k == ssa.KindSet || k == ssa.KindStr
}

// anyNullIdentity lowers is and is not against None when the other operand is
// an any: REF_IS_NULL is true exactly for the null word, so a boxed int, float
// or bool is never None. It reports whether it did. Two non-None any operands are anyIdentity's.
func (l *lowerer) anyNullIdentity(in *ssa.Instr) bool {
	a, b := staticType(in.Args[0]), staticType(in.Args[1])
	var other ssa.Value
	switch {
	case b.Kind == ssa.KindNone && a.Kind != ssa.KindNone:
		other = in.Args[0]
	case a.Kind == ssa.KindNone && b.Kind != ssa.KindNone:
		other = in.Args[1]
	default:
		return false
	}
	if t, err := vmType(staticType(other)); err != nil || t != vmtypes.TypeAny() {
		return false
	}
	l.push(other)
	l.emit(instr.REF_IS_NULL)
	if in.Op == ssa.OpIsNot {
		l.emit(instr.I32_EQZ)
	}
	return true
}

func (l *lowerer) operands(in *ssa.Instr, op instr.Opcode) {
	l.push(in.Args[0])
	l.push(in.Args[1])
	l.emit(op)
}

// divide lowers truediv, floordiv, mod and pow.
func (l *lowerer) divide(in *ssa.Instr) {
	switch t := staticType(in.Args[0]).Kind; {
	case t == ssa.KindF64:
		l.floatDivide(in)
	case t == ssa.KindInt && in.Op == ssa.OpTrueDiv:
		l.intTrueDiv(in)
	case t == ssa.KindInt && in.Op == ssa.OpPow:
		l.hostInt(in, "pow")
	case t == ssa.KindInt:
		l.intFloorDivMod(in)
	default:
		l.unsupported(in, "operands of type "+staticType(in.Args[0]).String())
	}
}

// floatDivide divides with a zero test whose slow path raises in the host.
func (l *lowerer) floatDivide(in *ssa.Instr) {
	name := hostFloatName[in.Op]
	if in.Op != ssa.OpTrueDiv {
		l.push(in.Args[0])
		l.push(in.Args[1])
		l.hostCall("spry.float", name, sigF64Op)
		return
	}
	s := l.newSite()
	l.push(in.Args[1])
	l.emit(instr.F64_CONST, 0)
	l.emit(instr.F64_EQ)
	s.toSlow()
	l.push(in.Args[0])
	l.push(in.Args[1])
	l.emit(instr.F64_DIV)
	s.finish(func() {
		l.push(in.Args[0])
		l.push(in.Args[1])
		l.hostCall("spry.float", name, sigF64Op)
	})
}

func (l *lowerer) intToFloat(in *ssa.Instr) {
	a := in.Args[0]
	slow := func() {
		l.push(a)
		l.hostCall("spry.int", "tofloat", sigIntF64)
	}
	if !l.isWordable(a) {
		slow()
		return
	}
	s := l.newSite()
	l.guard(s, a)
	l.pushWord(a)
	l.emit(instr.I64_TO_F64_S)
	s.finish(slow)
}

// toStr leaves str(v) on the stack, for a value of a scalar type.
func (l *lowerer) toStr(v ssa.Value) {
	if c, ok := resolve(v).(*ssa.Const); ok {
		if s, ok := constText(c); ok {
			l.constGet(vmString(s))
			return
		}
	}
	switch staticType(v).Kind {
	case ssa.KindStr:
		l.push(v)
		if staticType(v).Nullable {
			l.hostCall("spry.repr", "any", sigAnyStr)
		}
	case ssa.KindInt:
		l.push(v)
		l.hostCall("spry.int", "str", sigIntStr)
	case ssa.KindF64:
		l.push(v)
		l.hostCall("spry.float", "str", sigF64Str)
	case ssa.KindI1:
		l.push(v)
		l.hostCall("spry.bool", "str", sigBoolStr)
	case ssa.KindNone:
		l.hostCall("spry.none", "str", sigNoneStr)
	case ssa.KindClass:
		t := staticType(v)
		if isException(t.Class) {
			l.push(v)
			l.hostCall("spry.repr", "any", sigAnyStr)
			return
		}
		if t.Nullable {
			gen("%s: str() of %s is not supported yet", qualified(l.f), t)
		}
		l.defaultRepr(v)
	case ssa.KindList, ssa.KindTuple, ssa.KindDict, ssa.KindSet:
		if t := staticType(v); t.Nullable {
			gen("%s: str() of %s is not supported yet", qualified(l.f), t)
		}
		l.reprContainer(v)
	case ssa.KindAny, ssa.KindFunc:
		l.push(v)
		if staticType(v).Kind == ssa.KindAny && l.u.hasText() {
			l.dynText("__str__")
			return
		}
		l.hostCall("spry.repr", "any", sigAnyStr)
	default:
		gen("%s: str() of %s is not supported yet", qualified(l.f), staticType(v))
	}
}

func (l *lowerer) hostCall(module, name string, sig builtins.Signature) {
	l.callConst(l.u.importOf(module, name, sig))
}

func (l *lowerer) call(in *ssa.Instr) {
	callee := in.Callee
	if callee.Blocks == nil {
		l.extern(in)
		return
	}
	for _, a := range in.Args {
		l.push(a)
	}
	l.callConst(l.u.byFunc[callee].shell)
}

func isStrConst(c *ssa.Const) bool {
	_, ok := c.Value.(ast.Str)
	return ok
}
