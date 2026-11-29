package compiler

import (
	"github.com/siyul-park/minivm/instr"
	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/builtins"
	"github.com/siyul-park/spry/ssa"
)

var sigChrFn = builtins.Signature{Params: []string{"i32"}, Result: "str"}

func (l *lowerer) iter(in *ssa.Instr) {
	if _, ok := viewOf(in.Args[0]); ok {
		if l.p.handle[in] {
			l.unsupported(in, "an iterator over a dict view that leaves the function")
		}
		l.mapIter(in, viewSrc(in))
		return
	}
	t := iterable(in)
	if !iterOK(t) {
		l.unsupported(in, "iteration over "+t.String())
	}
	if slot, ok := l.p.idx[in]; ok {
		l.emit(instr.I32_CONST, uint64(0xFFFFFFFF))
		l.emit(instr.LOCAL_SET, uint64(slot))
	}
	switch {
	case t.Kind == ssa.KindStr:
		l.push(in.Args[0])
		l.emit(instr.STRING_ENCODE_UTF32)
	case uniform(t):
		for i := range t.Elems {
			l.push(in.Args[0])
			l.emit(instr.I32_CONST, uint64(i))
			l.emit(instr.STRUCT_GET)
		}
		l.emit(instr.I32_CONST, uint64(len(t.Elems)))
		l.emit(instr.ARRAY_NEW, l.typeIdx(slotType(in)))
	default:
		l.push(in.Args[0])
	}
	if l.p.handle[in] {
		l.callConst(l.u.iterWrapper(walkType(in), iterable(in).Kind == ssa.KindStr))
	}
}

func viewSrc(in *ssa.Instr) tableSrc {
	src, _ := viewOf(in.Args[0])
	return src
}

func iterOK(t ssa.Type) bool {
	return arrayLike(t) || t.Kind == ssa.KindStr && !t.Nullable || uniform(t)
}

// slotType is the minivm type of the local that holds v.
func slotType(v ssa.Value) vmtypes.Type {
	if in, ok := v.(*ssa.Instr); ok && in.Op == ssa.OpIter {
		if src, ok := viewOf(in.Args[0]); ok {
			return iteratorType(src)
		}
		return walkType(in)
	}
	return mustVMType(ssa.TypeOf(v))
}

// walkType is the type of the array an iteration over a list, a tuple or a
// str walks.
func walkType(in *ssa.Instr) vmtypes.Type {
	t := iterable(in)
	switch {
	case t.Kind == ssa.KindStr && !t.Nullable:
		return vmtypes.NewArrayType(vmtypes.TypeI32())
	case arrayLike(t):
		return mustVMType(t)
	case uniform(t):
		return mustVMType(ssa.Type{Kind: ssa.KindList, Elems: t.Elems[:1]})
	}
	gen("iter over %s is not supported yet", t)
	return nil
}

// uniform reports whether t is a fixed tuple whose items all have one type,
// which iteration gathers into an array.
func uniform(t ssa.Type) bool {
	if t.Kind != ssa.KindTuple || t.Nullable || t.Variadic || len(t.Elems) == 0 {
		return false
	}
	for _, e := range t.Elems[1:] {
		if e.String() != t.Elems[0].String() {
			return false
		}
	}
	return true
}

// next advances the position and tests it against the length, which is read
// again each time as Python does for a list that grows.
func (l *lowerer) next(in *ssa.Instr) {
	it, ok := resolve(in.Args[0]).(*ssa.Instr)
	if l.isHandle(in.Args[0]) {
		l.push(in.Args[0])
		l.emit(instr.REF_NULL)
		l.callConst(l.u.genResume())
		return
	}
	if !ok || it.Op != ssa.OpIter {
		l.unsupported(in, "next of "+staticType(in.Args[0]).String())
	}
	if src, ok := viewOf(it.Args[0]); ok {
		l.mapNext(it, src)
		return
	}
	pos, arr := l.p.idx[it], l.slotOf(it)
	l.emit(instr.LOCAL_GET, uint64(pos))
	l.emit(instr.I32_CONST, 1)
	l.emit(instr.I32_ADD)
	l.emit(instr.LOCAL_TEE, uint64(pos))
	l.emit(instr.LOCAL_GET, uint64(arr))
	l.emit(instr.ARRAY_LEN)
	l.emit(instr.I32_LT_S)
}

// current reads the item at the position.
func (l *lowerer) current(in *ssa.Instr) {
	if staticType(in.Args[0]).Kind == ssa.KindGen || l.isHandle(in.Args[0]) {
		l.genCurrent(in)
		return
	}
	it, ok := resolve(in.Args[0]).(*ssa.Instr)
	if !ok || it.Op != ssa.OpIter {
		l.unsupported(in, "current of "+staticType(in.Args[0]).String())
	}
	if src, ok := viewOf(it.Args[0]); ok {
		l.mapCurrent(in, it, src)
		return
	}
	l.emit(instr.LOCAL_GET, uint64(l.slotOf(it)))
	l.emit(instr.LOCAL_GET, uint64(l.p.idx[it]))
	l.emit(instr.ARRAY_GET)
	if iterable(it).Kind == ssa.KindStr {
		l.hostCall("spry.str", "chr", sigChrFn)
	}
}

// An iterator over a list, a variadic tuple or a str is two locals and no
// allocation: the array of the items (the list itself, or for a str the array
// of its code points) and the position of the current item, which starts at
// -1. The iterator value `iter` defines is the first local; the plan gives it
// the second (plan.idx).

// iterable is the type of what an iter instruction walks.
func iterable(in *ssa.Instr) ssa.Type {
	return staticType(in.Args[0])
}

// isHandle reports whether the iterator v is a coroutine handle: an iterator
// that leaves the function that made it, or that a call or a parameter gave.
func (l *lowerer) isHandle(v ssa.Value) bool {
	if staticType(v).Kind != ssa.KindIter {
		return false
	}
	it, ok := resolve(v).(*ssa.Instr)
	return !ok || it.Op != ssa.OpIter || l.p.handle[it]
}
