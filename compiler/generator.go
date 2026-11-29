package compiler

import (
	"github.com/siyul-park/minivm/instr"
	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/ssa"
)

// Generators. A generator function is a minivm coroutine function whose
// declared result is the handle (an any), and a handle is an any slot. Items,
// sent values and the returned value travel as any: a scalar keeps its kind in
// the word, and the reader casts it back as it does for a dict value.
//
// A coroutine function runs to its first YIELD when called, so the body starts
// with a YIELD that stands for the call (minivm's lowering guide, lazy start):
// the first resume enters the source. YIELD, RESUME and CORO_VALUE make
// minivm decline a whole function, so no user function holds one: a consumer
// calls the resume helper (the walk step, true when the generator yielded) and
// the value helper (what the last step produced: the item after true, the
// returned value after false). The types of the generators of a program differ
// only in what the casts around these calls do, so every signature shares the
// two helpers.
//
// StopIteration is raised by the builder's code, not here, and gen.throw() and
// gen.close() are not in the subset (TYP150), so no pending-throw slot is
// emitted.

// genPrologue is the YIELD that makes the call create a suspended coroutine.
func (l *lowerer) genPrologue() {
	if len(l.f.Blocks) > 0 && len(l.f.Blocks[0].Instrs) > 0 {
		l.cur = l.source(l.f.Blocks[0].Instrs[0])
	}
	l.emit(instr.REF_NULL)
	l.emit(instr.YIELD)
	l.emit(instr.DROP)
}

// genReturn leaves the returned value as the value of the finished coroutine.
func (l *lowerer) genReturn(in *ssa.Instr) {
	l.pushAny(l.f.Result, in)
	l.emit(instr.RETURN)
}

// yield lowers `yield v`: the sent value is the result.
func (l *lowerer) yield(in *ssa.Instr) {
	l.pushAny(l.f.Yield, in)
	l.emit(instr.YIELD)
	l.fromCoro(in.Typ)
}

// resume lowers `resume g, sent`.
func (l *lowerer) resume(in *ssa.Instr) {
	l.push(in.Args[0])
	send := staticType(in.Args[0]).Elems[1]
	if hasValue(send) {
		l.pushItem(send, in.Args[1])
	} else {
		l.emit(instr.REF_NULL)
	}
	l.callConst(l.u.genResume())
}

// genCurrent lowers `current g` after a resume.
func (l *lowerer) genCurrent(in *ssa.Instr) {
	l.push(in.Args[0])
	l.callConst(l.u.genValue())
	l.fromCoro(in.Typ)
}

// pushAny pushes what travels through a coroutine slot: v as an item of type
// t, or null for a type with no value.
func (l *lowerer) pushAny(t ssa.Type, in *ssa.Instr) {
	if len(in.Args) == 0 || !hasValue(t) {
		l.emit(instr.REF_NULL)
		return
	}
	l.pushItem(t, in.Args[len(in.Args)-1])
}

// fromCoro turns the any on the stack into a value of type t, or drops it.
func (l *lowerer) fromCoro(t ssa.Type) {
	switch {
	case !hasValue(t):
		l.emit(instr.DROP)
	case storedAsAny(t):
		l.emit(instr.REF_CAST, l.typeIdx(mustVMType(t)))
	default:
		l.fromAny(t)
	}
}

// rangeIter lowers the call of range that makes an iterator value: the stop
// and the step may be any int that fits an i64.
func (l *lowerer) rangeIter(in *ssa.Instr) {
	for _, a := range in.Args {
		if isBigConst(a) {
			l.unsupported(in, "range over a bigint")
		}
		l.pushWord(a)
	}
	l.callConst(l.u.rangeWrapper())
}

// genResume is the helper that resumes a generator with a sent value and
// tells whether it yielded. A generator that is done stays done: Python raises
// StopIteration again, where minivm traps a RESUME.
func (u *unit) genResume() *vmtypes.Function {
	typ := &vmtypes.FunctionType{Params: []vmtypes.Type{vmtypes.TypeAny(), vmtypes.TypeAny()}, Returns: []vmtypes.Type{vmtypes.TypeI1()}}
	return u.helper("spry.gen.resume", typ, func(fb *vmtypes.FunctionBuilder) {
		done := fb.Label()
		fb.Emit(instr.LOCAL_GET, 0)
		fb.Emit(instr.CORO_DONE)
		fb.BrIf(done)
		fb.Emit(instr.LOCAL_GET, 0)
		fb.Emit(instr.LOCAL_GET, 1)
		fb.Emit(instr.RESUME)
		fb.Emit(instr.CORO_DONE)
		fb.Emit(instr.I32_EQZ)
		fb.Emit(instr.RETURN)
		fb.Bind(done)
		fb.Emit(instr.I32_CONST, 1)
		fb.Emit(instr.I32_EQZ)
		fb.Emit(instr.RETURN)
	})
}

// genValue is the helper that reads the value of a generator.
func (u *unit) genValue() *vmtypes.Function {
	typ := &vmtypes.FunctionType{Params: []vmtypes.Type{vmtypes.TypeAny()}, Returns: []vmtypes.Type{vmtypes.TypeAny()}}
	return u.helper("spry.gen.value", typ, func(fb *vmtypes.FunctionBuilder) {
		fb.Emit(instr.LOCAL_GET, 0)
		fb.Emit(instr.CORO_VALUE)
		fb.Emit(instr.RETURN)
	})
}

// An iterator that leaves its function (a generator expression takes the
// iterator of its first iterable as a parameter) is a coroutine handle with
// the protocol of a generator: next is the resume helper, current the value
// helper. The coroutine functions below produce it.

// iterWrapper is the coroutine function that yields the items of the array an
// iteration walks, as chr() of the code points for a str.
func (u *unit) iterWrapper(arr vmtypes.Type, chars bool) *vmtypes.Function {
	name, ret := "spry.iter.array."+arr.String(), vmtypes.TypeAny()
	if chars {
		name = "spry.iter.str"
	}
	typ := &vmtypes.FunctionType{Params: []vmtypes.Type{arr}, Returns: []vmtypes.Type{ret}}
	return u.helper(name, typ, func(fb *vmtypes.FunctionBuilder) {
		const array, pos = 0, 1
		head, end := fb.Label(), fb.Label()
		fb.Locals(vmtypes.TypeI32())
		fb.Emit(instr.REF_NULL)
		fb.Emit(instr.YIELD)
		fb.Emit(instr.DROP)
		fb.Bind(head)
		fb.Emit(instr.LOCAL_GET, pos)
		fb.Emit(instr.LOCAL_GET, array)
		fb.Emit(instr.ARRAY_LEN)
		fb.Emit(instr.I32_LT_S)
		fb.Emit(instr.I32_EQZ)
		fb.BrIf(end)
		fb.Emit(instr.LOCAL_GET, array)
		fb.Emit(instr.LOCAL_GET, pos)
		fb.Emit(instr.ARRAY_GET)
		if chars {
			fb.Emit(instr.CONST_GET, uint64(u.pb.Const(u.importOf("spry.str", "chr", sigChrFn))))
			fb.Emit(instr.CALL)
		}
		fb.Emit(instr.YIELD)
		fb.Emit(instr.DROP)
		fb.Emit(instr.LOCAL_GET, pos)
		fb.Emit(instr.I32_CONST, 1)
		fb.Emit(instr.I32_ADD)
		fb.Emit(instr.LOCAL_SET, pos)
		fb.Br(head)
		fb.Bind(end)
		fb.Emit(instr.REF_NULL)
		fb.Emit(instr.RETURN)
	})
}

// rangeWrapper is the coroutine function behind range(start, stop, step) as
// a value, on i64 words. A zero step raises ValueError when the first item is
// asked for, where CPython raises it when range is called.
func (u *unit) rangeWrapper() *vmtypes.Function {
	i64 := vmtypes.TypeI64()
	typ := &vmtypes.FunctionType{Params: []vmtypes.Type{i64, i64, i64}, Returns: []vmtypes.Type{vmtypes.TypeAny()}}
	return u.helper("spry.iter.range", typ, func(fb *vmtypes.FunctionBuilder) {
		const stop, step, cur = 1, 2, 3
		head, up, body, end := fb.Label(), fb.Label(), fb.Label(), fb.Label()
		fb.Locals(i64)
		fb.Emit(instr.REF_NULL)
		fb.Emit(instr.YIELD)
		fb.Emit(instr.DROP)
		fb.Emit(instr.LOCAL_GET, step)
		fb.Emit(instr.I64_CONST, 0)
		fb.Emit(instr.I64_EQ)
		zero := fb.Label()
		fb.BrIf(zero)
		fb.Emit(instr.LOCAL_GET, 0)
		fb.Emit(instr.LOCAL_SET, cur)
		fb.Bind(head)
		fb.Emit(instr.LOCAL_GET, step)
		fb.Emit(instr.I64_CONST, 0)
		fb.Emit(instr.I64_GT_S)
		fb.BrIf(up)
		fb.Emit(instr.LOCAL_GET, cur)
		fb.Emit(instr.LOCAL_GET, stop)
		fb.Emit(instr.I64_GT_S)
		fb.BrIf(body)
		fb.Br(end)
		fb.Bind(up)
		fb.Emit(instr.LOCAL_GET, cur)
		fb.Emit(instr.LOCAL_GET, stop)
		fb.Emit(instr.I64_LT_S)
		fb.BrIf(body)
		fb.Br(end)
		fb.Bind(body)
		fb.Emit(instr.LOCAL_GET, cur)
		fb.Emit(instr.YIELD)
		fb.Emit(instr.DROP)
		fb.Emit(instr.LOCAL_GET, cur)
		fb.Emit(instr.LOCAL_GET, step)
		fb.Emit(instr.I64_ADD)
		fb.Emit(instr.LOCAL_SET, cur)
		fb.Br(head)
		fb.Bind(zero)
		fb.Emit(instr.CONST_GET, uint64(u.pb.Const(vmString("ValueError"))))
		fb.Emit(instr.CONST_GET, uint64(u.pb.Const(vmString("range() arg 3 must not be zero"))))
		fb.Emit(instr.CONST_GET, uint64(u.pb.Const(u.importOf("spry.object", "raise", sigStrStrNone))))
		fb.Emit(instr.CALL)
		fb.Emit(instr.UNREACHABLE)
		fb.Bind(end)
		fb.Emit(instr.REF_NULL)
		fb.Emit(instr.RETURN)
	})
}
