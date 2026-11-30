package compiler

import (
	"math"

	"github.com/siyul-park/minivm/instr"
	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/ast"
	"github.com/siyul-park/spry/builtins"
	"github.com/siyul-park/spry/interp"
	"github.com/siyul-park/spry/ssa"
)

// Signatures of the sequence host functions.
var (
	sigStrIndex  = builtins.Signature{Params: []string{"str", "int"}, Result: "str"}
	sigStrSlice  = builtins.Signature{Params: []string{"str", "int", "int", "int", "i32"}, Result: "str"}
	sigSeqSlice  = builtins.Signature{Params: []string{"any", "int", "int", "int", "i32"}, Result: "any"}
	sigStrIn     = builtins.Signature{Params: []string{"str", "str"}, Result: "i1"}
	sigSeqIn     = builtins.Signature{Params: []string{"any", "any"}, Result: "i1"}
	sigRepr      = builtins.Signature{Params: []string{"any", "str"}, Result: "str"}
	sigUnpack    = builtins.Signature{Params: []string{"any", "int"}, Result: "none"}
	sigStrChars  = builtins.Signature{Params: []string{"str"}, Result: "any"}
	sigFmtInt    = builtins.Signature{Params: []string{"int", "str"}, Result: "str"}
	sigFmtFloat  = builtins.Signature{Params: []string{"f64", "str"}, Result: "str"}
	sigFmtStr    = builtins.Signature{Params: []string{"str", "str"}, Result: "str"}
	i32Max       = int64(math.MaxInt32)
	i32Min       = int64(math.MinInt32)
	traps        = map[ssa.Kind]interp.Trap{ssa.KindList: interp.TrapListIndex, ssa.KindTuple: interp.TrapTupleIndex}
	assignTraps  = map[ssa.Kind]interp.Trap{ssa.KindList: interp.TrapListAssign}
	sliceNoneBit = map[int]int{1: builtins.SliceNoLo, 2: builtins.SliceNoHi, 3: builtins.SliceNoStep}
)

// newItems lowers newlist and newtuple: the items are pushed in order and
// gathered into an array, or into the struct of a fixed tuple.
func (l *lowerer) newItems(in *ssa.Instr) {
	for _, a := range in.Args {
		l.push(a)
	}
	t := mustVMType(in.Typ)
	if in.Op == ssa.OpNewTuple && !in.Typ.Variadic {
		l.emit(instr.STRUCT_NEW, l.typeIdx(t))
		return
	}
	l.emit(instr.I32_CONST, uint64(len(in.Args)))
	l.emit(instr.ARRAY_NEW, l.typeIdx(t))
}

func (l *lowerer) index(in *ssa.Instr) {
	c := l.container(in.Args[0])
	t := staticType(c)
	switch {
	case t.Kind == ssa.KindStr && !t.Nullable:
		l.push(c)
		l.pushInt(in.Args[1])
		l.hostCall("spry.str", "index", sigStrIndex)
	case t.Kind == ssa.KindDict && isTable(t):
		l.tableIndex(in, c, t)
	case arrayLike(t):
		l.push(c)
		l.pushIdx(in.Args[1], c, in.NonNeg)
		l.emit(instr.ARRAY_GET)
		l.setTrap(in, traps[t.Kind])
	case t.Kind == ssa.KindTuple && !t.Nullable:
		k, ok := intConst(in.Args[1])
		if !ok || k < 0 || k >= int64(len(t.Elems)) {
			l.unsupported(in, "index of a tuple by a non-constant")
		}
		l.push(c)
		l.emit(instr.I32_CONST, uint64(k))
		l.emit(instr.STRUCT_GET)
	default:
		l.unsupported(in, "index of "+t.String())
	}
}

// container is the sequence an index or an unpack reads: an unpack that is
// not materialized stands for its operand.
func (l *lowerer) container(v ssa.Value) ssa.Value {
	if u, ok := resolve(v).(*ssa.Instr); ok && l.p.virtual[u] {
		return resolve(u.Args[0])
	}
	return v
}

func (l *lowerer) setIndex(in *ssa.Instr) {
	t := staticType(in.Args[0])
	if t.Kind == ssa.KindDict && isTable(t) {
		l.tableSetIndex(in, t)
		return
	}
	if !arrayLike(t) || t.Kind != ssa.KindList {
		l.unsupported(in, "setindex of "+t.String())
	}
	l.push(in.Args[0])
	l.pushIdx(in.Args[1], in.Args[0], in.NonNeg)
	l.push(in.Args[2])
	l.emit(instr.ARRAY_SET)
	l.setTrap(in, assignTraps[t.Kind])
}

// setTrap records the exception a VM trap at in stands for (ADR 0014).
func (l *lowerer) setTrap(in *ssa.Instr, t interp.Trap) {
	l.u.sources[l.source(in)-1].Trap = t
}

func (l *lowerer) appendItem(in *ssa.Instr) {
	if t := staticType(in.Args[0]); t.Kind != ssa.KindList || t.Nullable {
		l.unsupported(in, "append to "+t.String())
	}
	l.push(in.Args[0])
	l.push(in.Args[1])
	l.emit(instr.I32_CONST, 1)
	l.emit(instr.ARRAY_APPEND)
	l.emit(instr.DROP) // ARRAY_APPEND leaves the array on the stack (minivm#392)
}

func (l *lowerer) length(in *ssa.Instr) {
	t := staticType(in.Args[0])
	narrow := in.Typ.Kind == ssa.KindI32
	switch {
	case t.Kind == ssa.KindStr && !t.Nullable:
		l.push(in.Args[0])
		l.hostCall("spry.str", "len", sigStrLen)
		if narrow {
			l.emit(instr.REF_CAST, uint64(l.u.pb.Type(vmtypes.TypeI64())))
			l.emit(instr.I64_TO_I32)
		}
		return
	case isTable(t):
		l.push(in.Args[0])
		l.emit(instr.MAP_LEN)
	case arrayLike(t):
		l.push(in.Args[0])
		l.emit(instr.ARRAY_LEN)
	case t.Kind == ssa.KindTuple && !t.Nullable:
		l.emit(instr.I32_CONST, uint64(len(t.Elems)))
	default:
		l.unsupported(in, "len of "+t.String())
	}
	if !narrow {
		l.emit(instr.I32_TO_I64_S)
	}
}

// pushIdx pushes the i32 index of an array operation. A negative index is
// normalized with the length of the container, which lives in a local, by a SELECT, so the hot
// path has no branch and the VM's bounds check traps what is still out of
// range (the Source's Trap names the IndexError). An index the optimizer
// proved non-negative (ssa.Instr.NonNeg) is pushed as it is.
func (l *lowerer) pushIdx(idx ssa.Value, container ssa.Value, nonNeg bool) {
	if c, ok := l.constIndex(idx); ok {
		if c >= 0 {
			l.emit(instr.I32_CONST, uint64(uint32(c)))
			return
		}
		l.emit(instr.LOCAL_GET, uint64(l.slotOf(container)))
		l.emit(instr.ARRAY_LEN)
		l.emit(instr.I32_CONST, uint64(uint32(c)))
		l.emit(instr.I32_ADD)
		return
	}
	l.pushI32(idx)
	if nonNeg {
		return
	}
	si, ls := l.scratch(vmtypes.TypeI32()), l.slotOf(container)
	l.emit(instr.LOCAL_TEE, uint64(si))
	l.emit(instr.LOCAL_GET, uint64(ls))
	l.emit(instr.ARRAY_LEN)
	l.emit(instr.I32_ADD)
	l.emit(instr.LOCAL_GET, uint64(si))
	l.emit(instr.LOCAL_GET, uint64(si))
	l.emit(instr.I32_CONST, 0)
	l.emit(instr.I32_LT_S)
	l.emit(instr.SELECT)
}

// constIndex is an index known at compile time, saturated to i32.
func (l *lowerer) constIndex(v ssa.Value) (int32, bool) {
	if isBigConst(v) {
		c := resolve(v).(*ssa.Const)
		if c.Value.(ast.Int).N.Sign() < 0 {
			return math.MinInt32, true
		}
		return math.MaxInt32, true
	}
	c, ok := intConst(v)
	if !ok {
		return 0, false
	}
	return int32(max(i32Min, min(i32Max, c))), true
}

// pushI32 pushes an int operand as an i32 that saturates at the limits of
// i32, which no array reaches: a narrowed value is used as it is, an int word
// is tested and clamped, and a bigint takes the host function.
func (l *lowerer) pushI32(v ssa.Value) {
	if in, ok := resolve(v).(*ssa.Instr); ok {
		if src, ok := l.p.via[in]; ok {
			l.pushNarrowed(src)
			return
		}
	}
	if k := staticType(v).Kind; k == ssa.KindI32 || k == ssa.KindI64 {
		l.pushNarrowed(v)
		return
	}
	s := l.newSite()
	l.guard(s, v)
	l.pushWord(v)
	l.satI32()
	s.finish(func() {
		l.push(v)
		l.hostCall("spry.int", "index", sigInt1)
		l.emit(instr.REF_CAST, uint64(l.u.pb.Type(vmtypes.TypeI64())))
		l.satI32()
	})
}

func (l *lowerer) pushNarrowed(v ssa.Value) {
	l.push(v)
	if staticType(v).Kind == ssa.KindI64 {
		l.satI32()
	}
}

// satI32 converts the i64 on the stack to an i32, saturating.
func (l *lowerer) satI32() {
	t := l.scratch(vmtypes.TypeI64())
	l.emit(instr.LOCAL_SET, uint64(t))
	for _, limit := range []struct {
		n  int64
		op instr.Opcode
	}{{i32Max, instr.I64_GT_S}, {i32Min, instr.I64_LT_S}} {
		l.emit(instr.I64_CONST, uint64(limit.n))
		l.emit(instr.LOCAL_GET, uint64(t))
		l.emit(instr.LOCAL_GET, uint64(t))
		l.emit(instr.I64_CONST, uint64(limit.n))
		l.emit(limit.op)
		l.emit(instr.SELECT)
		l.emit(instr.LOCAL_SET, uint64(t))
	}
	l.emit(instr.LOCAL_GET, uint64(t))
	l.emit(instr.I64_TO_I32)
}

// slice lowers x[lo:hi:step] of a list, a variadic tuple or a str with one
// host call; a bound that is left out is passed as 0 and named in the mask.
func (l *lowerer) slice(in *ssa.Instr) {
	t := staticType(in.Args[0])
	module, name, sig := "spry.seq", "slice", sigSeqSlice
	switch {
	case t.Kind == ssa.KindStr && !t.Nullable:
		module, sig = "spry.str", sigStrSlice
	case !arrayLike(t):
		l.unsupported(in, "slice of "+t.String())
	}
	l.push(in.Args[0])
	mask := 0
	for i, a := range in.Args[1:] {
		if c, ok := resolve(a).(*ssa.Const); ok && c.Value == (ast.None{}) {
			mask |= sliceNoneBit[i+1]
			l.emit(instr.I64_CONST, 0)
			continue
		}
		l.pushInt(a)
	}
	l.emit(instr.I32_CONST, uint64(mask))
	l.hostCall(module, name, sig)
}

// contains lowers in and notin.
func (l *lowerer) contains(in *ssa.Instr) {
	t := staticType(in.Args[1])
	switch {
	case t.Kind == ssa.KindStr && !t.Nullable && staticType(in.Args[0]).Kind == ssa.KindStr:
		l.push(in.Args[1])
		l.push(in.Args[0])
		l.hostCall("spry.str", "contains", sigStrIn)
	case isTable(t):
		l.tableContains(in, t)
	case arrayLike(t):
		l.push(in.Args[1])
		l.push(in.Args[0])
		l.hostCall("spry.seq", "contains", sigSeqIn)
	default:
		l.unsupported(in, "membership in "+t.String())
	}
	if in.Op == ssa.OpNotIn {
		l.emit(instr.I32_EQZ)
	}
}

// unpack checks the length of the sequence that an unpack splits into
// variables; the items are read by the index operations that follow.
func (l *lowerer) unpack(in *ssa.Instr) {
	if !l.p.virtual[in] {
		l.unsupported(in, "unpack as a value")
	}
	n := len(in.Typ.Elems)
	ls := l.slotOf(in.Args[0])
	l.emit(instr.LOCAL_GET, uint64(ls))
	l.emit(instr.ARRAY_LEN)
	l.emit(instr.I32_CONST, uint64(n))
	l.emit(instr.I32_NE)
	target := l.fb.Label()
	l.brIf(target)
	src := l.cur
	l.later(func() {
		l.cur = src
		l.fb.Bind(target)
		l.emit(instr.LOCAL_GET, uint64(ls))
		l.emit(instr.I64_CONST, uint64(n))
		l.hostCall("spry.seq", "unpack", sigUnpack)
		l.emit(instr.UNREACHABLE)
	})
}

// slotOf is the local that holds the container v.
func (l *lowerer) slotOf(v ssa.Value) int {
	if s, ok := l.p.slots[resolve(v)]; ok {
		return s
	}
	gen("%s: container operand has no storage", qualified(l.f))
	return 0
}

// reprContainer leaves repr(v) of a list or tuple on the stack.
func (l *lowerer) reprContainer(v ssa.Value) {
	if t := staticType(v); holdsClass(t) {
		gen("%s: repr of %s is not supported yet (the host cannot call the __repr__ of an instance)", qualified(l.f), t)
	}
	l.push(v)
	l.constGet(vmString(staticType(v).String()))
	l.hostCall("spry.repr", "value", sigRepr)
}

// formatSpec lowers format(v, spec) for a spec that is a constant.
func (l *lowerer) formatSpec(in *ssa.Instr, spec string) {
	v := in.Args[0]
	var name string
	var sig builtins.Signature
	switch staticType(v).Kind {
	case ssa.KindInt:
		name, sig = "int", sigFmtInt
	case ssa.KindF64:
		name, sig = "float", sigFmtFloat
	case ssa.KindStr:
		name, sig = "str", sigFmtStr
	default:
		l.unsupported(in, "format spec of "+staticType(v).String())
	}
	l.push(v)
	l.constGet(vmString(spec))
	l.hostCall("spry.fmt", name, sig)
}

// toSeq lowers list(x) and tuple(x): a copy of a list or tuple, and the code
// points of a str for list.
func (l *lowerer) toSeq(in *ssa.Instr) {
	if len(in.Args) != 1 {
		l.unsupported(in, "builtin "+in.Callee.Name+" without an argument")
	}
	a := in.Args[0]
	t := staticType(a)
	if src, ok := viewOf(a); ok && in.Callee.Source == "list" && src.view == viewKeys {
		l.tableKeys(src)
		return
	}
	switch {
	case arrayLike(t):
		l.push(a)
		for range 3 {
			l.emit(instr.I64_CONST, 0)
		}
		l.emit(instr.I32_CONST, uint64(builtins.SliceNoLo|builtins.SliceNoHi|builtins.SliceNoStep))
		l.hostCall("spry.seq", "slice", sigSeqSlice)
	case t.Kind == ssa.KindStr && !t.Nullable && in.Callee.Source == "list":
		l.push(a)
		l.hostCall("spry.str", "chars", sigStrChars)
	default:
		l.unsupported(in, "builtin "+in.Callee.Name+" of "+t.String())
	}
}

// unbox recovers the value of an any. The value of an any that the checker
// types is trusted; the value of an any of unknown type (OpUnboxChecked) is
// checked: a value of another type is converted where Python accepts it and
// is a TypeError otherwise (docs/typing.md), never a trap.
func (l *lowerer) unbox(in *ssa.Instr) {
	if in.Op == ssa.OpUnboxChecked {
		l.checkedUnbox(in)
		return
	}
	l.push(in.Args[0])
	switch in.Typ.Kind {
	case ssa.KindInt, ssa.KindAny, ssa.KindList, ssa.KindTuple:
	case ssa.KindF64, ssa.KindI1, ssa.KindStr:
		l.emit(instr.REF_CAST, uint64(l.u.pb.Type(mustVMType(in.Typ))))
	case ssa.KindClass:
		if !in.Typ.Nullable {
			l.emit(instr.REF_CAST, l.typeIdx(mustVMType(in.Typ)))
		}
	case ssa.KindFunc:
		l.unboxFunc(in)
	default:
		l.unsupported(in, "unbox to "+in.Typ.String())
	}
}

// cast lowers a cast between reference types. The representation is the same
// except for a fixed tuple viewed as a variadic one: its struct fields are
// gathered into an array.
func (l *lowerer) cast(in *ssa.Instr) {
	if l.castEmpty(in) {
		return
	}
	from := staticType(in.Args[0])
	if from.Kind != ssa.KindTuple || from.Variadic || !in.Typ.Variadic || in.Typ.Kind != ssa.KindTuple {
		l.push(in.Args[0])
		return
	}
	l.gatherTuple(in.Args[0], from, in.Typ)
}

// gatherTuple pushes the fields of the fixed tuple v as the array of the
// variadic tuple type to.
func (l *lowerer) gatherTuple(v ssa.Value, from, to ssa.Type) {
	for i := range from.Elems {
		l.push(v)
		l.emit(instr.I32_CONST, uint64(i))
		l.emit(instr.STRUCT_GET)
	}
	l.emit(instr.I32_CONST, uint64(len(from.Elems)))
	l.emit(instr.ARRAY_NEW, l.typeIdx(mustVMType(to)))
}

// castEmpty lowers the cast of an empty list, dict or set literal, whose
// elements the checker left as None, to the container type it is used as: the
// new container has the target's minivm type, so that a REF_CAST to that type
// (the load of a class field) accepts it.
func (l *lowerer) castEmpty(in *ssa.Instr) bool {
	lit, ok := resolve(in.Args[0]).(*ssa.Instr)
	if !ok || len(lit.Args) != 0 || in.Typ.Nullable || in.Typ.Kind != lit.Typ.Kind {
		return false
	}
	switch lit.Op {
	case ssa.OpNewList:
		l.emit(instr.I32_CONST, 0)
		l.emit(instr.ARRAY_NEW, l.typeIdx(mustVMType(in.Typ)))
	case ssa.OpNewDict, ssa.OpNewSet:
		l.emptyTable(in.Typ)
	default:
		return false
	}
	return true
}

// typeIdx declares t in the program's type table and returns its index.
func (l *lowerer) typeIdx(t vmtypes.Type) uint64 {
	idx := l.u.pb.Type(t)
	if idx < 0 || idx > math.MaxUint16 {
		gen("%s: type table overflow", qualified(l.f))
	}
	return uint64(idx)
}

// holdsClass reports whether t, or an item or key type inside it, is a class.
func holdsClass(t ssa.Type) bool {
	if t.Kind == ssa.KindClass {
		return true
	}
	for _, e := range t.Elems {
		if holdsClass(e) {
			return true
		}
	}
	return false
}
