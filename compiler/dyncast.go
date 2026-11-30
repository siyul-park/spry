package compiler

import (
	"strconv"
	"strings"

	"github.com/siyul-park/minivm/instr"
	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/builtins"
	"github.com/siyul-park/spry/ssa"
)

var sigDynCoerce = builtins.Signature{Params: []string{"any", "str"}, Result: "any"}

// checkedUnbox is unbox of a value that Python gives no promise about, as the
// result of a function called through a declared signature or a value the
// program received as an any: a value of another type is converted where
// Python accepts it and is a TypeError otherwise. A scalar is tested in line
// and the conversion is a cold path; any other type goes to the helper.
func (l *lowerer) checkedUnbox(in *ssa.Instr) {
	a := in.Args[0]
	switch in.Typ.Kind {
	case ssa.KindAny:
		l.push(a)
		return
	case ssa.KindFunc:
		l.push(a)
		l.unboxFunc(in)
		return
	case ssa.KindInt:
		l.guardedUnbox(a, vmtypes.TypeI64(), false, l.u.toIntHelper())
		return
	}
	if in.Typ.Kind == ssa.KindStr && in.Typ.Nullable {
		l.guardedUnbox(a, vmtypes.TypeString(), false, l.u.toOptionalStrHelper())
		return
	}
	t, err := vmType(in.Typ)
	if err != nil {
		gen("%s: %v", qualified(l.f), err)
	}
	switch in.Typ.Kind {
	case ssa.KindF64, ssa.KindI1, ssa.KindStr:
		l.guardedUnbox(a, t, true, l.u.toHelper(t, nil, false))
	default:
		l.push(a)
		l.callConst(l.u.toHelper(t, classOf(in.Typ), in.Typ.Nullable))
	}
}

// guardedUnbox pushes the word of a when it has the scalar type t (cast to it
// when cast is set) and the result of conv(a) otherwise, on a cold path.
func (l *lowerer) guardedUnbox(a ssa.Value, t vmtypes.Type, cast bool, conv *vmtypes.Function) {
	slow, done := l.fb.Label(), l.fb.Label()
	l.push(a)
	l.emit(instr.REF_TEST, l.typeIdx(t))
	l.emit(instr.I32_EQZ)
	l.brIf(slow)
	l.push(a)
	if cast {
		l.emit(instr.REF_CAST, l.typeIdx(t))
	}
	l.br(done)
	src := l.cur
	l.later(func() {
		l.cur = src
		l.fb.Bind(slow)
		l.push(a)
		l.callConst(conv)
		l.br(done)
	})
	l.fb.Bind(done)
}

func (l *lowerer) castFromAny(t vmtypes.Type, st ssa.Type) {
	if fn := l.u.castHelper(t, st); fn != nil {
		l.callConst(fn)
	}
}

// castFromAny is the lowerer's, for a helper under construction.
func (h *hb) castFromAny(t vmtypes.Type, st ssa.Type) {
	if fn := h.u.castHelper(t, st); fn != nil {
		h.callConst(fn)
	}
}

// castHelper is the conversion of an any to the declared type st, whose
// machine type is t; nil when there is none to do (an any).
func (u *unit) castHelper(t vmtypes.Type, st ssa.Type) *vmtypes.Function {
	switch {
	case st.Kind == ssa.KindInt:
		return u.toIntHelper()
	case t == vmtypes.TypeAny() && st.Kind != ssa.KindClass:
		return nil
	}
	return u.toHelper(t, classOf(st), st.Nullable)
}

// toIntHelper is spry.dyn.to.int(v any) -> any: an int word as it is, a bool
// as the int, and a TypeError for anything else.
func (u *unit) toIntHelper() *vmtypes.Function {
	typ := &vmtypes.FunctionType{Params: []vmtypes.Type{vmtypes.TypeAny()}, Returns: []vmtypes.Type{vmtypes.TypeAny()}}
	return u.helper("spry.dyn.to.int", typ, func(fb *vmtypes.FunctionBuilder) {
		h := &hb{u: u, fb: fb}
		slow := fb.Label()
		h.emit(instr.LOCAL_GET, 0)
		h.emit(instr.REF_TEST, h.typeIdx(vmtypes.TypeI64()))
		h.emit(instr.I32_EQZ)
		fb.BrIf(slow)
		h.emit(instr.LOCAL_GET, 0)
		h.emit(instr.RETURN)
		fb.Bind(slow)
		h.emit(instr.LOCAL_GET, 0)
		h.constGet(vmString("int"))
		h.hostCall("spry.dyn", "coerce", sigDynCoerce)
		h.emit(instr.RETURN)
	})
}

// toOptionalStrHelper is spry.dyn.to.str?(v any) -> any: None and a str as
// they are, a TypeError for another value.
func (u *unit) toOptionalStrHelper() *vmtypes.Function {
	typ := &vmtypes.FunctionType{Params: []vmtypes.Type{vmtypes.TypeAny()}, Returns: []vmtypes.Type{vmtypes.TypeAny()}}
	return u.helper("spry.dyn.to.str?", typ, func(fb *vmtypes.FunctionBuilder) {
		h := &hb{u: u, fb: fb}
		notNull := fb.Label()
		h.emit(instr.LOCAL_GET, 0)
		h.emit(instr.REF_NULL)
		h.emit(instr.REF_EQ)
		h.emit(instr.I32_EQZ)
		fb.BrIf(notNull)
		h.emit(instr.REF_NULL)
		h.emit(instr.RETURN)
		fb.Bind(notNull)
		h.emit(instr.LOCAL_GET, 0)
		h.constGet(vmString("str"))
		h.hostCall("spry.dyn", "coerce", sigDynCoerce)
		h.emit(instr.RETURN)
	})
}

// castFromAny converts the any on the stack to the type of a parameter or a
// field: a value that is not of that type is converted where Python accepts
// it (an int for a float) and is a TypeError otherwise, never a trap. k is the
// class of the parameter when it is an instance type.
// classOf is the class of an instance type, nil for any other type.
func classOf(t ssa.Type) *ssa.Class {
	if t.Kind == ssa.KindClass {
		return t.Class
	}
	return nil
}

// toHelper is spry.dyn.to.<type>(v any) -> t: the word when it has the type
// (for an instance, the class of k or one that derives from it), the
// converted word when Python converts it, and a TypeError otherwise.
func (u *unit) toHelper(t vmtypes.Type, k *ssa.Class, nullable bool) *vmtypes.Function {
	typ := &vmtypes.FunctionType{Params: []vmtypes.Type{vmtypes.TypeAny()}, Returns: []vmtypes.Type{t}}
	name := "spry.dyn.to." + t.String()
	var shape vmtypes.Type = t
	if k != nil {
		if cs, err := classStruct(k); err == nil {
			shape = cs
		}
	}
	accepted := u.acceptedClasses(shape, k)
	if len(accepted) > 0 {
		name += "@" + u.classNames(accepted)
	}
	if nullable {
		name += "?"
	}
	return u.helper(name, typ, func(fb *vmtypes.FunctionBuilder) {
		h := &hb{u: u, fb: fb}
		fb.Locals(vmtypes.TypeI32())
		fail := fb.Label()
		if nullable {
			notNull := fb.Label()
			h.emit(instr.LOCAL_GET, 0)
			h.emit(instr.REF_NULL)
			h.emit(instr.REF_EQ)
			h.emit(instr.I32_EQZ)
			fb.BrIf(notNull)
			h.emit(instr.REF_NULL)
			h.emit(instr.RETURN)
			fb.Bind(notNull)
		}
		layouts, needID := u.layoutsOf(shape, accepted)
		for _, c := range layouts {
			next := fb.Label()
			h.emit(instr.LOCAL_GET, 0)
			h.emit(instr.REF_TEST, h.typeIdx(c))
			h.emit(instr.I32_EQZ)
			fb.BrIf(next)
			if needID {
				// the struct type does not tell classes apart: the class ID does
				h.emit(instr.LOCAL_GET, 0)
				h.emit(instr.REF_CAST, h.typeIdx(c))
				h.emit(instr.I32_CONST, 0)
				h.emit(instr.STRUCT_GET)
				h.emit(instr.LOCAL_SET, 1)
				h.inRuns(1, u.classes.runsOf(accepted))
				h.emit(instr.I32_EQZ)
				fb.BrIf(fail)
			}
			h.emit(instr.LOCAL_GET, 0)
			if _, isStruct := t.(*vmtypes.StructType); isStruct || t != vmtypes.TypeAny() {
				h.emit(instr.REF_CAST, h.typeIdx(c))
			}
			h.emit(instr.RETURN)
			fb.Bind(next)
		}
		fb.Bind(fail)
		h.emit(instr.LOCAL_GET, 0)
		h.constGet(vmString(u.coerceKind(t, accepted)))
		h.hostCall("spry.dyn", "coerce", sigDynCoerce)
		if t == vmtypes.TypeI64() || t == vmtypes.TypeF64() || t == vmtypes.TypeI1() || t == vmtypes.TypeString() {
			h.emit(instr.REF_CAST, h.typeIdx(t))
		} else {
			h.emit(instr.UNREACHABLE)
		}
		h.emit(instr.RETURN)
	})
}

// acceptedClasses lists the classes a value of struct type t may be an
// instance of: the cone of k, or, when the class is not known, the cones of
// the classes whose layout is t.
func (u *unit) acceptedClasses(t vmtypes.Type, k *ssa.Class) []*ssa.Class {
	st, ok := t.(*vmtypes.StructType)
	if !ok {
		return nil
	}
	if k != nil && !k.Extern {
		if cone := u.classes.cone(k); len(cone) > 0 {
			return cone
		}
	}
	// the class is not known: the classes whose layout starts with t
	var out []*ssa.Class
	for _, c := range u.classes.list {
		cs, err := classStruct(c)
		if err != nil || len(cs.Fields) < len(st.Fields) {
			continue
		}
		prefix := true
		for i, f := range st.Fields {
			if f.Type != cs.Fields[i].Type {
				prefix = false
				break
			}
		}
		if prefix {
			out = append(out, c)
		}
	}
	return out
}

func (u *unit) classNames(cs []*ssa.Class) string {
	ids := make([]string, len(cs))
	for i, c := range cs {
		ids[i] = strconv.Itoa(u.classes.ids[c])
	}
	return strings.Join(ids, ",")
}

// coerceKind names the type t for the host function that converts a word to
// it or says why it cannot: a scalar by its type, an instance by the name of
// its class.
func (u *unit) coerceKind(t vmtypes.Type, accepted []*ssa.Class) string {
	switch t {
	case vmtypes.TypeI64():
		return "int"
	case vmtypes.TypeF64():
		return "float"
	case vmtypes.TypeI1():
		return "bool"
	case vmtypes.TypeString():
		return "str"
	}
	if len(accepted) > 0 {
		return "class:" + accepted[0].Name[strings.LastIndex(accepted[0].Name, ".")+1:]
	}
	switch t.(type) {
	case *vmtypes.ArrayType:
		return "list"
	case *vmtypes.MapType:
		return "dict"
	case *vmtypes.StructType:
		return "tuple"
	}
	return "object"
}

// layoutsOf lists the struct types of the accepted classes, and whether a
// class outside them has one of those types too, so that the type alone does
// not say that the value is accepted.
func (u *unit) layoutsOf(t vmtypes.Type, accepted []*ssa.Class) ([]vmtypes.Type, bool) {
	if len(accepted) == 0 {
		return []vmtypes.Type{t}, false
	}
	var out []vmtypes.Type
	seen := map[string]bool{}
	for _, c := range accepted {
		if st, err := classStruct(c); err == nil && !seen[st.String()] {
			seen[st.String()] = true
			out = append(out, st)
		}
	}
	needID := false
	for _, c := range u.classes.list {
		if containsClass(accepted, c) {
			continue
		}
		if st, err := classStruct(c); err == nil && seen[st.String()] {
			needID = true
		}
	}
	return out, needID
}

func containsClass(list []*ssa.Class, c *ssa.Class) bool {
	for _, k := range list {
		if k == c {
			return true
		}
	}
	return false
}

// inRuns leaves on the stack whether the i32 local is in one of the runs.
func (h *hb) inRuns(local uint64, runs [][2]int) {
	for i, r := range runs {
		h.emit(instr.LOCAL_GET, local)
		if r[0] == r[1] {
			h.emit(instr.I32_CONST, uint64(r[0]))
			h.emit(instr.I32_EQ)
		} else {
			h.emit(instr.I32_CONST, uint64(r[0]))
			h.emit(instr.I32_SUB)
			h.emit(instr.I32_CONST, uint64(r[1]-r[0]+1))
			h.emit(instr.I32_LT_U)
		}
		if i > 0 {
			h.emit(instr.I32_OR)
		}
	}
}
