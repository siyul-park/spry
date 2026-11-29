package compiler

import (
	"github.com/siyul-park/minivm/instr"
	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/ssa"
)

// reraise lowers `reraise %e`: the Error the instance was caught with, which
// keeps the frames of its first raise, or a new one for an instance that was
// never caught.
func (l *lowerer) reraise(in *ssa.Instr) {
	e := in.Args[0]
	fresh := l.fb.Label()
	l.pushField(e, "__traceback__")
	l.emit(instr.DUP)
	l.emit(instr.REF_IS_NULL)
	l.brIf(fresh)
	l.emit(instr.THROW)
	l.fb.Bind(fresh)
	l.emit(instr.DROP)
	l.raise(in)
}

// raise lowers `raise %e`: the instance becomes the payload of an Error whose
// code is ErrorCodeUserBase plus its class ID, which is thrown. Frames are
// recorded by minivm where the Error is caught or escapes.
func (l *lowerer) raise(in *ssa.Instr) {
	e := in.Args[0]
	l.push(e)
	l.pushClassID(e)
	l.emit(instr.I32_CONST, uint64(vmtypes.ErrorCodeUserBase))
	l.emit(instr.I32_ADD)
	l.emit(instr.ERROR_NEW)
	l.emit(instr.THROW)
}

// pushClassID pushes the class ID of the instance v.
func (l *lowerer) pushClassID(v ssa.Value) {
	l.pushBase(v)
	l.emit(instr.I32_CONST, 0)
	l.emit(instr.STRUCT_GET)
}

// pushField pushes the BaseException field name of the instance v.
func (l *lowerer) pushField(v ssa.Value, name string) {
	l.pushBase(v)
	l.emit(instr.I32_CONST, uint64(l.baseIndex(name)))
	l.emit(instr.STRUCT_GET)
}

// pushBase pushes the exception instance v typed as BaseException, whose
// fields every exception shares in prefix layout.
func (l *lowerer) pushBase(v ssa.Value) {
	l.push(v)
	if t := staticType(v); t.Kind != ssa.KindClass || t.Nullable {
		l.emit(instr.REF_CAST, l.typeIdx(mustVMType(ssa.Type{Kind: ssa.KindClass, Class: l.u.baseException()})))
	}
}

// baseIndex is the struct index of a field of BaseException.
func (l *lowerer) baseIndex(name string) int {
	idx, _, ok := fieldIndex(l.u.baseException(), name)
	if !ok {
		gen("%s: BaseException has no field %s", qualified(l.f), name)
	}
	return idx
}

// thrownJump records the frames of a raise caught in its own function as the
// traceback of its exception, as a throw caught by minivm would.
func (l *lowerer) thrownJump(in *ssa.Instr) {
	l.push(in.Succs[0].Args[0])
	l.hostCall("spry.exc", "record", sigAnyNone)
}
