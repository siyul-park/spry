package compiler

import (
	"fmt"

	"github.com/siyul-park/minivm/instr"
	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/ssa"
)

// Closures. A function value is a minivm function ref when it captures
// nothing and a closure (CLOSURE_NEW) when it does. A variable that a nested
// function reads or writes lives in a cell (docs/ssa.md): a struct with one
// field of the variable's storage type (fieldStorage), so that a cell holds
// any type, which REF_NEW cells cannot (REF_SET rewrites scalars only). The
// builder passes the cells as the captures of the nested function, which
// reads them with UPVAL_GET: a capture is the closure's upvalue and a use of
// it is the UPVAL_GET, never a local.

// funcType maps func(P..., R) to the minivm function type; a func without a
// signature is any.
func funcType(t ssa.Type) (vmtypes.Type, error) {
	if len(t.Elems) == 0 {
		return vmtypes.TypeAny(), nil
	}
	n := len(t.Elems) - 1
	typ := &vmtypes.FunctionType{}
	for _, p := range t.Elems[:n] {
		pt, err := vmType(p)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", t, err)
		}
		typ.Params = append(typ.Params, pt)
	}
	if res := t.Elems[n]; hasValue(res) {
		rt, err := vmType(res)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", t, err)
		}
		typ.Returns = []vmtypes.Type{rt}
	}
	return typ, nil
}

// captureTypes lists the minivm types of the captures of f.
func captureTypes(f *ssa.Function) ([]vmtypes.Type, error) {
	var out []vmtypes.Type
	for _, c := range f.Captures {
		t, err := vmType(c.Typ)
		if err != nil {
			return nil, fmt.Errorf("capture %s: %w", c.Name, err)
		}
		out = append(out, t)
	}
	return out, nil
}

// captureIndex is the position of v among the captures of the function.
func (l *lowerer) captureIndex(v *ssa.Param) (int, bool) {
	for i, c := range l.f.Captures {
		if c == v {
			return i, true
		}
	}
	return 0, false
}

// makeClosure lowers makeclosure: the captured cells, the function constant
// and CLOSURE_NEW; a closure that captures nothing is the constant.
func (l *lowerer) makeClosure(in *ssa.Instr) {
	if in.Callee != nil && in.Callee.Blocks == nil {
		fn, ok := l.u.valueFunc(in.Callee)
		if !ok {
			l.unsupported(in, "builtin "+in.Callee.Source+" used as a value: no host function takes exactly its parameters")
		}
		l.constGet(fn)
		return
	}
	if in.Callee == nil {
		l.unsupported(in, "a closure over nothing")
	}
	target, ok := l.u.byFunc[in.Callee]
	if !ok {
		l.unsupported(in, "a closure over "+in.Callee.Name)
	}
	for _, c := range in.Args {
		l.push(c)
	}
	l.constGet(target.shell)
	if len(in.Args) > 0 {
		l.emit(instr.CLOSURE_NEW)
	}
}

// callClosure lowers callclosure: a callee that is a function constant is a
// static call; any other is called through its ref.
func (l *lowerer) callClosure(in *ssa.Instr) {
	for _, a := range in.Args[1:] {
		l.push(a)
	}
	if mk, ok := bareClosure(in.Args[0]); ok {
		l.constGet(l.u.byFunc[mk.Callee].shell)
	} else {
		l.push(in.Args[0])
	}
	l.emit(instr.CALL)
}

// newCell lowers newcell: a struct whose one field is the initial value.
func (l *lowerer) newCell(in *ssa.Instr) {
	et := in.Typ.Elems[0]
	if hasValue(et) {
		l.pushItem(et, in.Args[0])
	} else {
		l.emit(instr.REF_NULL)
	}
	st, err := cellType(et)
	if err != nil {
		gen("%s: %v", qualified(l.f), err)
	}
	l.emit(instr.STRUCT_NEW, l.typeIdx(st))
}

// loadCell lowers loadcell: the field, cast back to its type when the cell
// stores it as any.
func (l *lowerer) loadCell(in *ssa.Instr) {
	if !hasValue(in.Typ) {
		return
	}
	l.push(in.Args[0])
	l.emit(instr.I32_CONST, 0)
	l.emit(instr.STRUCT_GET)
	if storedAsAny(in.Typ) {
		l.emit(instr.REF_CAST, l.typeIdx(mustVMType(in.Typ)))
	}
}

// storeCell lowers storecell.
func (l *lowerer) storeCell(in *ssa.Instr) {
	et := staticType(in.Args[0]).Elems[0]
	if !hasValue(et) {
		return
	}
	l.push(in.Args[0])
	l.emit(instr.I32_CONST, 0)
	l.pushItem(et, in.Args[1])
	l.emit(instr.STRUCT_SET)
}

// bareClosure reports whether v is a closure over a function that captures
// nothing: its value is the function constant, so it needs no slot and a call
// of it is a static call.
func bareClosure(v ssa.Value) (*ssa.Instr, bool) {
	in, ok := resolve(v).(*ssa.Instr)
	if !ok || in.Op != ssa.OpMakeClosure || len(in.Args) != 0 || in.Callee == nil || in.Callee.Blocks == nil {
		return nil, false
	}
	return in, true
}

// cellType is the struct that holds one variable of type t.
func cellType(t ssa.Type) (vmtypes.Type, error) {
	st, err := fieldStorage(t)
	if err != nil {
		return nil, fmt.Errorf("cell<%s>: %w", t, err)
	}
	return vmtypes.NewStructType(vmtypes.NewStructField(st)), nil
}

// unboxFunc lowers the unbox of an any to a function type with a known
// signature: REF_TEST tests that the callee has exactly that signature, so a
// call through the result is a plain CALL on a typed function ref after the
// REF_CAST. A callee of another signature (or one that is not callable) fails
// the test and spry.dyn.callfail raises the TypeError CPython raises, on a
// cold path.
func (l *lowerer) unboxFunc(in *ssa.Instr) {
	t, err := vmType(in.Typ)
	if err != nil {
		gen("%s: %v", qualified(l.f), err)
	}
	if t == vmtypes.TypeAny() {
		return // a Callable without a signature stays an any
	}
	ft, ok := t.(*vmtypes.FunctionType)
	if !ok {
		l.emit(instr.REF_CAST, l.typeIdx(t))
		return
	}
	// The word is on the stack. A callee that is not a function of this
	// signature is a TypeError, raised on a cold path.
	fail, done := l.fb.Label(), l.fb.Label()
	l.push(in.Args[0])
	l.emit(instr.REF_TEST, l.typeIdx(t))
	l.emit(instr.I32_EQZ)
	l.brIf(fail)
	l.emit(instr.REF_CAST, l.typeIdx(t))
	l.br(done)
	src := l.cur
	l.later(func() {
		l.cur = src
		l.fb.Bind(fail)
		l.emit(instr.DROP)
		l.push(in.Args[0])
		l.emit(instr.I32_CONST, uint64(len(ft.Params)))
		l.hostCall("spry.dyn", "callfail", sigDynCallFail)
		l.emit(instr.UNREACHABLE)
	})
	l.fb.Bind(done)
}
