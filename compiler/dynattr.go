package compiler

import (
	"math"
	"strings"

	"github.com/siyul-park/minivm/instr"
	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/builtins"
	"github.com/siyul-park/spry/ssa"
)

// Dynamic attributes (ADR 0013). `dyngetattr %v.name` and `dynsetattr` on a
// value of unknown type are a dispatch on the class ID of the receiver, as a
// virtual call is: a BR_TABLE jumps to the code of the class that has the
// attribute. A field is a STRUCT_GET (or STRUCT_SET, with the value cast to the
// storage type of the field) at the index of that class; a method is a closure
// of a bound-method function over the receiver, which is a function value of
// the dyncall dispatch. A class without the attribute, and a receiver that is
// no instance, raise AttributeError with CPython's message.
//
// The attributes of BaseException that the exceptions machinery reads on an
// exception it holds as any (`with`, `raise from`) stay a plain field access
// as long as no class of the program has an attribute of that name.

var sigDynAttrFail = builtins.Signature{Params: []string{"any", "i32", "str", "i1"}, Result: "none"}

func (l *lowerer) dynAttr(in *ssa.Instr) {
	if l.u.dynAttrFast(in.Attr) {
		l.pushBase(in.Args[0])
		l.emit(instr.I32_CONST, uint64(l.baseIndex(in.Attr)))
		if in.Op == ssa.OpDynSetAttr {
			l.push(in.Args[1])
			l.emit(instr.STRUCT_SET)
			return
		}
		l.emit(instr.STRUCT_GET)
		return
	}
	if strings.HasPrefix(in.Attr, "__") && !l.u.anyClassHas(in.Attr) {
		gen("%s on a value of unknown type: the builtin containers are not reachable through any yet", in.Attr)
	}
	if !l.u.anyClassHas(in.Attr) && builtins.IsBuiltinAttr(in.Attr) {
		gen("%s: the attribute %s of a builtin type through a value of unknown type is not supported yet", qualified(l.f), in.Attr)
	}
	set := in.Op == ssa.OpDynSetAttr
	if k, idx, f, ok := l.u.soleHolder(in.Attr); ok && !set && hasValue(f.Type) {
		l.monomorphicGet(in, k, idx)
		return
	}
	l.push(in.Args[0])
	if set {
		l.push(in.Args[1])
		l.callConst(l.u.attrHelper(in.Attr, true))
		return
	}
	l.callConst(l.u.attrHelper(in.Attr, false))
}

// soleHolder finds the one class of the program that has the field attr, when
// no class has it as a method: it has no subclass (it would have the field
// too), so its struct type is the whole test.
func (u *unit) soleHolder(attr string) (*ssa.Class, int, ssa.Field, bool) {
	var holder *ssa.Class
	var idx int
	var fld ssa.Field
	for _, k := range u.classes.list {
		i, f, ok := fieldIndex(k, attr)
		if !ok && u.attrMethod(k, attr) == nil {
			continue
		}
		if holder != nil || !ok {
			return nil, 0, ssa.Field{}, false
		}
		holder, idx, fld = k, i, f
	}
	if holder == nil {
		return nil, 0, ssa.Field{}, false
	}
	// the struct type is the whole test only when no other class has it
	st, err := classStruct(holder)
	if err != nil {
		return nil, 0, ssa.Field{}, false
	}
	for _, k := range u.classes.list {
		if k == holder {
			continue
		}
		if other, err := classStruct(k); err == nil && other.String() == st.String() {
			return nil, 0, ssa.Field{}, false
		}
	}
	return holder, idx, fld, true
}

// monomorphicGet reads a field that only one class has: the struct type of the
// class is tested in place, and the helper that tells the class IDs apart is
// left to the failing edge, which raises AttributeError.
func (l *lowerer) monomorphicGet(in *ssa.Instr, k *ssa.Class, idx int) {
	st, err := classStruct(k)
	if err != nil {
		gen("class %s: %v", k.Name, err)
	}
	slow, done := l.fb.Label(), l.fb.Label()
	l.push(in.Args[0])
	l.emit(instr.REF_TEST, l.typeIdx(st))
	l.emit(instr.I32_EQZ)
	l.brIf(slow)
	l.push(in.Args[0])
	l.emit(instr.REF_CAST, l.typeIdx(st))
	l.emit(instr.I32_CONST, uint64(idx))
	l.emit(instr.STRUCT_GET)
	l.br(done)
	src := l.cur
	l.later(func() {
		l.cur = src
		l.fb.Bind(slow)
		l.push(in.Args[0])
		l.callConst(l.u.attrHelper(in.Attr, false))
		l.br(done)
	})
	l.fb.Bind(done)
}

// dynAttrFast reports whether the attribute is one of BaseException that no
// other class of the program has, which every instance that carries it keeps
// at the same index.
func (u *unit) dynAttrFast(attr string) bool {
	if base := u.findBase(); base == nil || !hasField(base, attr) {
		return false
	}
	for _, c := range u.classes.list {
		if !isException(c) && (hasField(c, attr) || implOf(c, attr) != nil) {
			return false
		}
	}
	return true
}

// attrHelper is spry.dyn.getattr.<name>(v any) -> any, or
// spry.dyn.setattr.<name>(v, x any).
func (u *unit) attrHelper(name string, set bool) *vmtypes.Function {
	kind := "getattr"
	typ := &vmtypes.FunctionType{Params: []vmtypes.Type{vmtypes.TypeAny()}, Returns: []vmtypes.Type{vmtypes.TypeAny()}}
	if set {
		kind = "setattr"
		typ = &vmtypes.FunctionType{Params: []vmtypes.Type{vmtypes.TypeAny(), vmtypes.TypeAny()}}
	}
	return u.helper("spry.dyn."+kind+"."+name, typ, func(fb *vmtypes.FunctionBuilder) {
		h := &hb{u: u, fb: fb}
		fb.Locals(vmtypes.TypeI32())
		idSlot := uint64(len(typ.Params)) // the first local follows the parameters
		fail := fb.Label()
		h.emit(instr.LOCAL_GET, 0)
		if len(u.classes.list) > 0 {
			h.callConst(u.classIDHelper())
		} else {
			h.emit(instr.I32_CONST, uint64(math.MaxUint32))
		}
		h.emit(instr.LOCAL_SET, idSlot)
		if len(u.classes.list) > 0 {
			blocks := map[int]instr.Label{}
			targets := make([]instr.Label, len(u.classes.list))
			for cid, k := range u.classes.list {
				targets[cid] = fail
				if _, _, ok := fieldIndex(k, name); ok || (!set && u.attrMethod(k, name) != nil) {
					blocks[cid] = fb.Label()
					targets[cid] = blocks[cid]
				}
			}
			h.emit(instr.LOCAL_GET, idSlot)
			fb.BrTable(fail, targets...)
			for cid, k := range u.classes.list {
				lbl, ok := blocks[cid]
				if !ok {
					continue
				}
				fb.Bind(lbl)
				h.attrBlock(k, name, set)
			}
		} else {
			h.emit(instr.UNREACHABLE)
			fb.Bind(fail)
			h.attrFail(name, set, idSlot)
			return
		}
		fb.Bind(fail)
		h.attrFail(name, set, idSlot)
	})
}

func (h *hb) attrFail(name string, set bool, idSlot uint64) {
	h.emit(instr.LOCAL_GET, 0)
	h.emit(instr.LOCAL_GET, idSlot)
	h.constGet(vmString(name))
	if set {
		h.emit(instr.I32_CONST, 1)
	} else {
		h.emit(instr.I32_CONST, 0)
	}
	h.emit(instr.I32_EQZ)
	h.emit(instr.I32_EQZ)
	h.hostCall("spry.dyn", "attrfail", sigDynAttrFail)
	h.emit(instr.UNREACHABLE)
}

// attrBlock emits the access of the attribute of class k: the receiver is
// local 0, and for a store the value is local 1.
func (h *hb) attrBlock(k *ssa.Class, name string, set bool) {
	st, err := classStruct(k)
	if err != nil {
		gen("class %s: %v", k.Name, err)
	}
	if idx, f, ok := fieldIndex(k, name); ok {
		h.emit(instr.LOCAL_GET, 0)
		h.emit(instr.REF_CAST, h.typeIdx(st))
		h.emit(instr.I32_CONST, uint64(idx))
		if !set {
			if hasValue(f.Type) {
				h.emit(instr.STRUCT_GET)
			} else {
				h.emit(instr.DROP)
				h.emit(instr.DROP)
				h.emit(instr.REF_NULL)
			}
			h.emit(instr.RETURN)
			return
		}
		storage, err := fieldStorage(f.Type)
		if err != nil {
			gen("class %s field %s: %v", k.Name, name, err)
		}
		h.emit(instr.LOCAL_GET, 1)
		h.castFromAny(storage, f.Type)
		h.emit(instr.STRUCT_SET)
		h.emit(instr.RETURN)
		return
	}
	impl := h.u.attrMethod(k, name)
	bound := h.u.boundMethod(impl)
	h.emit(instr.LOCAL_GET, 0)
	h.emit(instr.REF_CAST, h.typeIdx(mustVMType(impl.Params[0].Typ)))
	h.constGet(bound)
	h.emit(instr.CLOSURE_NEW)
	h.emit(instr.RETURN)
}

// boundMethod is the function of the closure that a read of a method makes:
// it captures the receiver and takes the other parameters of the method.
func (u *unit) boundMethod(f *ssa.Function) *vmtypes.Function {
	name := "spry.dyn.bound." + qualified(f)
	if fn, ok := u.helpers[name]; ok {
		return fn
	}
	target := u.byFunc[f].shell
	typ := &vmtypes.FunctionType{Params: append([]vmtypes.Type(nil), target.Typ.Params[1:]...), Returns: target.Typ.Returns}
	fb := vmtypes.NewFunctionBuilder(typ)
	fb.Captures(target.Typ.Params[0])
	fb.Emit(instr.UPVAL_GET, 0)
	for i := range typ.Params {
		fb.Emit(instr.LOCAL_GET, uint64(i))
	}
	fb.Emit(instr.CONST_GET, uint64(u.pb.Const(target)))
	fb.Emit(instr.CALL)
	fb.Emit(instr.RETURN)
	built, err := fb.Build()
	if err != nil {
		gen("%s: %v", name, err)
	}
	fn := &vmtypes.Function{Name: name, Typ: typ, Code: built.Code, Locals: built.Locals, Captures: built.Captures}
	u.helpers[name] = fn
	return fn
}

// anyClassHas reports whether some class of the program has the attribute as
// a field or a method.
func (u *unit) anyClassHas(name string) bool {
	for _, k := range u.classes.list {
		if _, _, ok := fieldIndex(k, name); ok || u.attrMethod(k, name) != nil {
			return true
		}
	}
	return false
}

// attrMethod is the method name of class k that a read of the attribute
// binds, or nil.
func (u *unit) attrMethod(k *ssa.Class, name string) *ssa.Function {
	f := implOf(k, name)
	if f == nil || f.Blocks == nil || len(f.Params) == 0 || f.Params[0].Typ.Kind != ssa.KindClass || f.Generator {
		return nil
	}
	return f
}
