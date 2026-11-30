package compiler

import (
	"fmt"
	"sort"
	"strings"

	"github.com/siyul-park/minivm/instr"
	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/builtins"
	"github.com/siyul-park/spry/ssa"
)

// Classes (ADR 0013): an instance is a minivm struct whose field 0 is the
// class ID (i32) and whose other fields follow ssa.Class.Fields, so a
// subclass struct extends the struct of its base and a base-typed local holds
// either. A field that is not a scalar, a str or an int word is stored as
// any, which keeps struct types from naming each other, and loaded with a
// REF_CAST to its type.
//
// Class IDs are the preorder numbers of the tree of first bases, so the
// instances of a class and its subclasses have the IDs of one run and
// isinstance is a range test (a class reached through a second base adds a
// run). A virtual call is a BR_TABLE on the class ID (callMethod).

// classTable numbers the classes of a program.
type classTable struct {
	list []*ssa.Class // by class ID
	ids  map[*ssa.Class]int
}

func newClassTable(classes []*ssa.Class) *classTable {
	t := &classTable{ids: map[*ssa.Class]int{}}
	children := map[*ssa.Class][]*ssa.Class{}
	var roots []*ssa.Class
	for _, c := range classes {
		if len(c.Bases) == 0 {
			roots = append(roots, c)
		} else {
			children[c.Bases[0]] = append(children[c.Bases[0]], c)
		}
	}
	var visit func(c *ssa.Class)
	visit = func(c *ssa.Class) {
		t.ids[c] = len(t.list)
		t.list = append(t.list, c)
		for _, k := range children[c] {
			visit(k)
		}
	}
	for _, c := range roots {
		visit(c)
	}
	return t
}

// alloc lowers alloc @C: a default struct whose header holds the class ID.
func (l *lowerer) alloc(in *ssa.Instr) {
	if in.Class.Extern {
		l.unsupported(in, "an instance of the builtin class "+in.Class.Name)
	}
	st, err := classStruct(in.Class)
	if err != nil {
		gen("%s: %v", qualified(l.f), err)
	}
	l.emit(instr.STRUCT_NEW_DEFAULT, l.typeIdx(st))
	l.emit(instr.DUP)
	l.emit(instr.I32_CONST, 0)
	l.emit(instr.I32_CONST, uint64(l.classIDOf(in.Class)))
	l.emit(instr.STRUCT_SET)
}

func (l *lowerer) loadField(in *ssa.Instr) {
	idx, f, ok := fieldIndex(l.receiver(in, in.Args[0]), in.Attr)
	if !ok {
		l.unsupported(in, "unknown field "+in.Attr)
	}
	if !hasValue(f.Type) {
		return
	}
	l.push(in.Args[0])
	l.emit(instr.I32_CONST, uint64(idx))
	l.emit(instr.STRUCT_GET)
	if storedAsAny(f.Type) {
		l.emit(instr.REF_CAST, l.typeIdx(mustVMType(f.Type)))
	}
}

func (l *lowerer) storeField(in *ssa.Instr) {
	idx, f, ok := fieldIndex(l.receiver(in, in.Args[0]), in.Attr)
	if !ok {
		l.unsupported(in, "unknown field "+in.Attr)
	}
	if !hasValue(f.Type) {
		return
	}
	l.push(in.Args[0])
	l.emit(instr.I32_CONST, uint64(idx))
	l.pushItem(f.Type, in.Args[1])
	l.emit(instr.STRUCT_SET)
}

// nonNull lowers nonnull: None raises AttributeError in the host, any other
// value is the instance.
func (l *lowerer) nonNull(in *ssa.Instr) {
	attr := in.Attr
	target := l.fb.Label()
	src := l.cur
	l.later(func() {
		l.cur = src
		l.fb.Bind(target)
		l.constGet(vmtypes.String(attr))
		l.hostCall("spry.object", "noattr", sigStrNone)
		l.emit(instr.UNREACHABLE)
	})
	l.push(in.Args[0])
	l.emit(instr.REF_IS_NULL)
	l.brIf(target)
	l.push(in.Args[0])
	if in.Typ.Kind == ssa.KindClass {
		l.emit(instr.REF_CAST, l.typeIdx(mustVMType(in.Typ)))
	}
}

// callMethod lowers callmethod. When every class that can be the receiver
// resolves the slot to one function (always so for an exact receiver), the
// call is static. Otherwise the arguments are pushed and a BR_TABLE on the
// class ID in the receiver's header jumps to a block that calls the
// implementation of that class: a method table whose entries are code, so the
// callee of each call stays a function constant, which minivm's optimizer
// keeps and its JIT can lend (minivm moves a function that only a constant
// array names out of the constant pool's top level, where interp's function
// table cannot find it).
func (l *lowerer) callMethod(in *ssa.Instr) {
	static := l.receiver(in, in.Args[0])
	cone := l.u.classes.cone(static)
	if k := exactClass(in.Args[0]); k != nil {
		cone = []*ssa.Class{k}
	}
	var impls []*ssa.Function
	seen := map[*ssa.Function]bool{}
	for _, k := range cone {
		if f := implOf(k, in.Attr); f != nil && !seen[f] {
			seen[f] = true
			impls = append(impls, f)
		}
	}
	if len(impls) == 0 {
		l.unsupported(in, "method "+in.Attr+" has no implementation")
	}
	for _, f := range impls {
		if f.Blocks == nil {
			l.unsupported(in, "method "+in.Attr+" of a builtin class")
		}
	}
	for _, a := range in.Args {
		l.push(a)
	}
	if len(impls) == 1 {
		l.callConst(l.u.byFunc[impls[0]].shell)
		return
	}
	l.push(in.Args[0])
	l.emit(instr.I32_CONST, 0)
	l.emit(instr.STRUCT_GET)
	blocks := map[*ssa.Function]instr.Label{}
	for _, f := range impls {
		blocks[f] = l.fb.Label()
	}
	targets := make([]instr.Label, len(l.u.classes.list))
	for id, k := range l.u.classes.list {
		targets[id] = blocks[impls[0]]
		if f := implOf(k, in.Attr); f != nil && seen[f] {
			targets[id] = blocks[f]
		}
	}
	l.fb.BrTable(blocks[impls[0]], targets...)
	l.srcs = append(l.srcs, l.cur)
	done := l.fb.Label()
	for i, f := range impls {
		l.fb.Bind(blocks[f])
		l.callConst(l.u.byFunc[f].shell)
		if i < len(impls)-1 {
			l.br(done)
		}
	}
	l.fb.Bind(done)
}

// isInstance lowers isinstance %v, @C: the class ID of the value, if it is an
// instance at all, tested against the ID ranges of the classes under C.
func (l *lowerer) isInstance(in *ssa.Instr) {
	c := in.Class
	v := in.Args[0]
	runs := l.u.classes.runs(c)
	t := staticType(v)
	if t.Kind == ssa.KindClass && !t.Nullable && t.Class != nil {
		if derives(t.Class, c) {
			l.push(v)
			l.emit(instr.DROP)
			l.pushBool(true)
			return
		}
		l.push(v)
		l.emit(instr.I32_CONST, 0)
		l.emit(instr.STRUCT_GET)
		l.idInRuns(runs)
		return
	}
	l.isInstanceOfAny(c, v, runs)
}

// isInstanceOfAny tests a value of unknown type. It may not be an instance at
// all, and REF_TEST compares types exactly: the struct types of the classes
// under c are tested one by one (classes of one layout share a type, so the
// class ID is checked too).
func (l *lowerer) isInstanceOfAny(c *ssa.Class, v ssa.Value, runs [][2]int) {
	if name := builtinClass(c); c.Extern && builtins.DynInstanceClasses[name] {
		l.isBuiltinInstance(name, v)
		return
	}
	done := l.fb.Label()
	seen := map[string]bool{}
	for _, k := range l.u.classes.cone(c) {
		st, err := classStruct(k)
		if err != nil {
			gen("%s: %v", qualified(l.f), err)
		}
		if seen[st.String()] {
			continue
		}
		seen[st.String()] = true
		idx := l.typeIdx(st)
		next := l.fb.Label()
		l.push(v)
		l.emit(instr.REF_TEST, idx)
		l.emit(instr.I32_EQZ)
		l.brIf(next)
		l.push(v)
		l.emit(instr.REF_CAST, idx)
		l.emit(instr.I32_CONST, 0)
		l.emit(instr.STRUCT_GET)
		l.idInRuns(runs)
		l.br(done)
		l.fb.Bind(next)
	}
	l.pushBool(false)
	l.fb.Bind(done)
}

// defaultRepr leaves the text `<module.C object at 0x...>` of an instance
// that has no __str__ or __repr__ on the stack.
func (l *lowerer) defaultRepr(v ssa.Value) {
	t := staticType(v)
	l.push(v)
	l.emit(instr.DROP)
	l.constGet(vmtypes.String(t.Class.Name))
	l.hostCall("spry.object", "repr", sigStrStr)
}

// refIdentity lowers is and is not when an operand is an instance, or None
// beside one: a test of the reference. It reports whether it did.
func (l *lowerer) refIdentity(in *ssa.Instr) bool {
	a, b := staticType(in.Args[0]), staticType(in.Args[1])
	if a.Kind != ssa.KindClass && b.Kind != ssa.KindClass && a.Kind != ssa.KindFunc && b.Kind != ssa.KindFunc {
		return false
	}
	switch {
	case b.Kind == ssa.KindNone:
		l.push(in.Args[0])
		l.emit(instr.REF_IS_NULL)
	case a.Kind == ssa.KindNone:
		l.push(in.Args[1])
		l.emit(instr.REF_IS_NULL)
	default:
		l.refCompare(in)
		return true
	}
	if in.Op == ssa.OpIsNot {
		l.emit(instr.I32_EQZ)
	}
	return true
}

// refCompare compares two references by identity.
func (l *lowerer) refCompare(in *ssa.Instr) {
	op := instr.REF_EQ
	if in.Op == ssa.OpNe || in.Op == ssa.OpIsNot {
		op = instr.REF_NE
	}
	l.operands(in, op)
}

// receiver returns the class of an instance operand.
func (l *lowerer) receiver(in *ssa.Instr, v ssa.Value) *ssa.Class {
	t := staticType(v)
	if t.Kind != ssa.KindClass || t.Nullable || t.Class == nil {
		l.unsupported(in, "a receiver of type "+t.String())
	}
	return t.Class
}

func (l *lowerer) classIDOf(c *ssa.Class) int {
	id, ok := l.u.classes.ids[c]
	if !ok {
		gen("%s: class %s is not in the program", qualified(l.f), c.Name)
	}
	return id
}

// idInRuns replaces the class ID on the stack by whether it is in one of the
// ranges.
func (l *lowerer) idInRuns(runs [][2]int) {
	var id int
	if len(runs) > 1 {
		id = l.scratch(vmtypes.TypeI32())
		l.emit(instr.LOCAL_SET, uint64(id))
	}
	for i, r := range runs {
		if len(runs) > 1 {
			l.emit(instr.LOCAL_GET, uint64(id))
		}
		if r[0] == r[1] {
			l.emit(instr.I32_CONST, uint64(r[0]))
			l.emit(instr.I32_EQ)
		} else {
			l.emit(instr.I32_CONST, uint64(r[0]))
			l.emit(instr.I32_SUB)
			l.emit(instr.I32_CONST, uint64(r[1]-r[0]+1))
			l.emit(instr.I32_LT_U)
		}
		if i > 0 {
			l.emit(instr.I32_OR)
		}
	}
}

// exactClass is the class of v when the value is known to be an instance of
// exactly that class: an allocation, possibly viewed as a base.
func exactClass(v ssa.Value) *ssa.Class {
	for {
		in, ok := resolve(v).(*ssa.Instr)
		if !ok {
			return nil
		}
		switch in.Op {
		case ssa.OpAlloc:
			return in.Class
		case ssa.OpCast:
			v = in.Args[0]
		default:
			return nil
		}
	}
}

// descriptors returns the class table of the artifact; modules are the names
// of the program's modules, which split a class name into module and name.
func (t *classTable) descriptors(modules []string) []builtins.Class {
	out := make([]builtins.Class, len(t.list))
	for id, c := range t.list {
		d := builtins.Class{ID: id, Module: "builtins", Name: c.Name}
		if !c.Extern {
			d.Module, d.Name = splitClass(c.Name, modules)
			for _, m := range c.Methods {
				if m.Name == "__str__" || m.Name == "__repr__" {
					d.Text = true
				}
				if m.Name == "__eq__" {
					d.Eq = true
				}
			}
		}
		d.Eq = d.Eq || c.Eq
		for _, b := range c.Bases {
			d.Bases = append(d.Bases, t.ids[b])
		}
		for _, f := range c.Fields {
			d.Fields = append(d.Fields, builtins.Field{Name: f.Name, Type: f.Type.String()})
		}
		out[id] = d
	}
	return out
}

// splitClass splits a module-qualified class name at the longest module name
// that prefixes it.
func splitClass(name string, modules []string) (module, class string) {
	for _, m := range modules {
		if len(m) > len(module) && strings.HasPrefix(name, m+".") {
			module = m
		}
	}
	if module == "" {
		return "", name
	}
	return module, name[len(module)+1:]
}

// runs returns the class IDs of the cone of c as inclusive ranges.
func (t *classTable) runs(c *ssa.Class) [][2]int {
	return t.runsOf(t.cone(c))
}

// runsOf returns the class IDs of cs as inclusive ranges.
func (t *classTable) runsOf(cs []*ssa.Class) [][2]int {
	var ids []int
	for _, k := range cs {
		ids = append(ids, t.ids[k])
	}
	sort.Ints(ids)
	var out [][2]int
	for _, id := range ids {
		if n := len(out); n > 0 && out[n-1][1] == id-1 {
			out[n-1][1] = id
		} else {
			out = append(out, [2]int{id, id})
		}
	}
	return out
}

// cone lists the classes that are c or derive from it.
func (t *classTable) cone(c *ssa.Class) []*ssa.Class {
	var out []*ssa.Class
	for _, k := range t.list {
		if derives(k, c) {
			out = append(out, k)
		}
	}
	return out
}

// derives reports whether c is anc or has it among its bases.
func derives(c, anc *ssa.Class) bool {
	if c == anc {
		return true
	}
	for _, b := range c.Bases {
		if derives(b, anc) {
			return true
		}
	}
	return false
}

// implOf finds the implementation of a method slot for c, searching c and
// then its bases depth first, as ssa does.
func implOf(c *ssa.Class, slot string) *ssa.Function {
	for _, m := range c.Methods {
		if m.Name == slot {
			return m.Func
		}
	}
	for _, b := range c.Bases {
		if f := implOf(b, slot); f != nil {
			return f
		}
	}
	return nil
}

// classStruct is the struct type of the instances of c.
func classStruct(c *ssa.Class) (*vmtypes.StructType, error) {
	fields := []vmtypes.StructField{vmtypes.NewStructField(vmtypes.TypeI32())}
	for _, f := range c.Fields {
		st, err := fieldStorage(f.Type)
		if err != nil {
			return nil, fmt.Errorf("class %s field %s: %w", c.Name, f.Name, err)
		}
		fields = append(fields, vmtypes.NewStructField(st))
	}
	return vmtypes.NewStructType(fields...), nil
}

// fieldStorage is the minivm type of the struct field that holds a value of
// type t.
func fieldStorage(t ssa.Type) (vmtypes.Type, error) {
	if t.Nullable || t.Kind == ssa.KindNone {
		return vmtypes.TypeAny(), nil
	}
	switch t.Kind {
	case ssa.KindI1, ssa.KindF64, ssa.KindStr, ssa.KindInt, ssa.KindAny:
		return vmType(t)
	case ssa.KindClass, ssa.KindList, ssa.KindTuple, ssa.KindDict, ssa.KindSet, ssa.KindFunc:
		if _, err := vmType(t); err != nil {
			return nil, err
		}
		return vmtypes.TypeAny(), nil
	}
	return nil, fmt.Errorf("type %s is not supported yet", t)
}

// storedAsAny reports whether a field of type t is read back with a REF_CAST.
func storedAsAny(t ssa.Type) bool {
	if t.Nullable || t.Kind == ssa.KindNone {
		return false
	}
	switch t.Kind {
	case ssa.KindClass, ssa.KindList, ssa.KindTuple, ssa.KindDict, ssa.KindSet, ssa.KindFunc:
		return true
	}
	return false
}

// fieldIndex is the struct index of the field name of c.
func fieldIndex(c *ssa.Class, name string) (int, ssa.Field, bool) {
	for i, f := range c.Fields {
		if f.Name == name {
			return i + 1, f, true
		}
	}
	return 0, ssa.Field{}, false
}

// builtinClass is the name of a builtin class without its type arguments:
// list[typing.Any] is list.
func builtinClass(c *ssa.Class) string {
	name := c.Name
	if i := strings.IndexByte(name, '['); i >= 0 {
		name = name[:i]
	}
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		name = name[i+1:]
	}
	return name
}

// isBuiltinInstance tests a value of unknown type against a builtin class.
// The scalars have a word of their own and are tested in place (an int that
// is not an inline word, and a bool, are the host's to tell); the containers
// are told apart by the host.
func (l *lowerer) isBuiltinInstance(name string, v ssa.Value) {
	var t vmtypes.Type
	switch name {
	case "int":
		t = vmtypes.TypeI64()
	case "float":
		t = vmtypes.TypeF64()
	case "bool":
		t = vmtypes.TypeI1()
	case "str":
		t = vmtypes.TypeString()
	}
	if t == nil {
		l.push(v)
		l.constGet(vmtypes.String(name))
		l.hostCall("spry.dyn", "isinstance", sigAnyStrCmp)
		return
	}
	slow, done := l.fb.Label(), l.fb.Label()
	l.push(v)
	l.emit(instr.REF_TEST, l.typeIdx(t))
	l.emit(instr.I32_EQZ)
	l.brIf(slow)
	l.pushBool(true)
	l.br(done)
	l.fb.Bind(slow)
	if name == "int" {
		l.push(v)
		l.constGet(vmtypes.String(name))
		l.hostCall("spry.dyn", "isinstance", sigAnyStrCmp)
	} else {
		l.pushBool(false)
	}
	l.fb.Bind(done)
}
