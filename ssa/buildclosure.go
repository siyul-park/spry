package ssa

import (
	"slices"

	"github.com/siyul-park/spry/ast"
	"github.com/siyul-park/spry/token"
	"github.com/siyul-park/spry/types"
)

// captureSlot is one parameter of a nested function that takes a captured
// variable: its cell, or the cell that tells whether it is bound.
type captureSlot struct {
	obj  types.Object
	flag bool
}

var tyBoundCell = Type{Kind: KindCell, Elems: []Type{tyI1}}

// lambda lowers a lambda expression to a closure.
func (f *fbuild) lambda(e *ast.Lambda) Value {
	obj, ok := f.b.info.Defs[e].(*types.Func)
	if !ok {
		return f.undef(f.irType(e))
	}
	dflts := f.storeDefaults(obj, e.Args)
	return f.conv(f.makeClosure(obj, f.spec, dflts), f.irType(e))
}

// callValue calls a closure: the callee is a value of a function type, and
// the arguments are bound to the parameters of the function it holds. When it
// may hold one of several functions the arguments are positional.
func (f *fbuild) callValue(e *ast.Call, c *types.Call) Value {
	want := f.irType(e)
	ft := f.irType(e.Func)
	callee := f.conv(f.expr(e.Func), ft)
	if ft.Kind != KindFunc || ft.Nullable {
		f.b.note(f.b.fset.Position(e.Pos()), f.b.fset.Position(e.End()), "union", "the callee is one of several functions")
		return f.conv(f.dynCallOf(callee, e), want)
	}
	n := len(ft.Elems) - 1
	var args []Value
	if c.Target != nil {
		fn := c.Target.Func
		sig := fn.Signature()
		params := make([]*types.Var, sig.Params().Len())
		for i := range params {
			params[i] = sig.Params().At(i)
		}
		if len(params)+len(f.b.own[c.Target]) != n {
			return f.undef(want)
		}
		omitted := map[string]bool{}
		args = f.bindArgs(e, params, ft.Elems[:len(params)], func(i int) Value {
			return f.defaultOf(c.Target, params[i], ft.Elems[i], omitted)
		})
		args = append(args, f.ownFlags(c.Target, omitted)...)
	} else {
		if len(e.Args) != n || len(e.Keywords) > 0 {
			return f.undef(want)
		}
		for i, a := range e.Args {
			args = append(args, f.conv(f.expr(a), ft.Elems[i]))
		}
	}
	in := f.emit(OpCallClosure, ft.Elems[n], append([]Value{callee}, args...)...)
	if in == nil {
		return f.undef(want)
	}
	return f.conv(in, want)
}

// dynCallOf calls a value of any with the arguments of e.
func (f *fbuild) dynCallOf(callee Value, e *ast.Call) Value {
	args := make([]Value, 0, len(e.Args))
	for _, a := range e.Args {
		args = append(args, f.conv(f.expr(a), tyAny))
	}
	in := f.emit(OpDynCall, tyAny, append([]Value{f.register(f.conv(callee, tyAny))}, args...)...)
	if in == nil {
		return f.undef(tyAny)
	}
	return in
}

// funcName reads a name that denotes a function: a variable that holds a
// nested function, or a function of the module made into a value.
func (f *fbuild) funcName(n *ast.Name, obj *types.Func) Value {
	want := f.irType(n)
	if g := f.b.decoratedGlobal(obj); g != nil {
		return f.conv(f.load(g), want)
	}
	if !isNestedFunc(obj) {
		if m := obj.Module(); m != nil && m.Name() == "builtins" && f.b.funcs != nil && f.b.valueSpec(obj, nil) == nil {
			return f.builtinValue(obj.Name(), want)
		}
		return f.conv(f.makeClosure(obj, nil, nil), want)
	}
	if c := f.cells[obj]; c != nil {
		f.checkCaptured(n, obj)
		return f.conv(f.loadCell(c), want)
	}
	if _, ok := f.vtypes[obj]; ok {
		return f.conv(f.readVar(bkey{obj: obj}, f.cur), want)
	}
	return f.undef(want)
}

// openCells makes the cells the function owns, and takes the ones it
// captures from its parameters. A variable of a comprehension is given its
// cell where the comprehension starts.
func (f *fbuild) openCells() {
	f.cells = map[types.Object]Value{}
	f.flags = map[types.Object]Value{}
	if f.spec == nil {
		return
	}
	for i, slot := range captureSlots(f.spec) {
		if i >= len(f.fn.Captures) {
			break
		}
		if slot.flag {
			f.flags[slot.obj] = f.fn.Captures[i]
		} else {
			f.cells[slot.obj] = f.fn.Captures[i]
		}
	}
	for _, obj := range cellsOf(f.spec) {
		if p := obj.Parent(); p != nil && p.Kind() == types.ComprehensionScope {
			continue
		}
		f.newCell(obj)
	}
}

// newCell allocates the cell of obj, holding the parameter that it is when
// it is one and an undefined value otherwise. A variable that a nested
// function may read before it is bound has a second cell that tells whether
// it is.
func (f *fbuild) newCell(obj types.Object) {
	t := f.b.lower(f.spec.Cells[obj])
	var init Value = f.undef(t)
	isParam := false
	if p, ok := obj.(*types.Var); ok && p.Kind() == types.ParamVar {
		if v := f.readVar(bkey{obj: p}, f.cur); v != nil {
			init, isParam = f.conv(v, t), true
		}
	}
	f.cells[obj] = f.val(OpNewCell, Type{Kind: KindCell, Elems: []Type{t}}, init)
	if f.spec.Guarded[obj] {
		f.flags[obj] = f.val(OpNewCell, tyBoundCell, boolConst(isParam))
	}
}

// checkCaptured raises NameError where a variable of an enclosing function
// that is not bound is read.
func (f *fbuild) checkCaptured(n *ast.Name, obj types.Object) {
	flag := f.flags[obj]
	if flag == nil || f.ownsVar(obj) {
		return
	}
	ok, fail := f.newBlock(), f.newBlock()
	f.branch(f.loadCell(flag), ok, fail)
	f.seal(ok)
	f.seal(fail)
	f.start(fail)
	f.raise("NameError", "cannot access free variable '"+n.ID+"' where it is not associated with a value in enclosing scope")
	f.start(ok)
}

// loadCell reads the variable of a cell.
func (f *fbuild) loadCell(c Value) Value {
	return f.val(OpLoadCell, TypeOf(c).at(0), c)
}

// declareFuncs gives the variable of each function defined in body, which is
// a variable of the function being built, the type of its closure.
func (f *fbuild) declareFuncs(body []ast.Stmt) {
	for _, st := range body {
		ast.Inspect(st, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FunctionDef:
				if obj, ok := f.b.info.Defs[n].(*types.Func); ok && f.spec.Cells[obj] == nil {
					if len(n.DecoratorList) > 0 && f.b.info.Synth[n.DecoratorList[0]] != nil {
						f.vtypes[obj] = f.irType(f.b.info.Synth[n.DecoratorList[0]])
					} else if g := f.b.valueSpec(obj, f.spec); g != nil && f.b.funcs[g] != nil {
						f.vtypes[obj] = funcType(f.b.funcs[g])
					}
				}
				return false
			case *ast.ClassDef, *ast.Lambda:
				return false
			}
			return true
		})
	}
}

// decoratedDef lowers a def with decorators: the function object is passed
// through them, nearest the def first, and the name is bound to the result.
func (f *fbuild) decoratedDef(obj *types.Func, st *ast.FunctionDef, dflts map[string]Value) {
	var env *types.Spec
	if isNestedFunc(obj) {
		env = f.spec
	}
	v := f.makeClosure(obj, env, dflts)
	for i := len(st.DecoratorList) - 1; i >= 0; i-- {
		call := f.b.info.Synth[st.DecoratorList[i]]
		if call == nil {
			return
		}
		f.known[call.Args[0]] = v
		v = f.expr(call)
		delete(f.known, call.Args[0])
	}
	if isNestedFunc(obj) {
		f.bindFunc(obj, v)
		return
	}
	if g := f.b.decoratedGlobal(obj); g != nil {
		f.store(g, f.conv(v, g.Type))
	}
	f.markBound(obj)
}

// bindFunc binds a variable that holds a function to its closure.
func (f *fbuild) bindFunc(obj *types.Func, v Value) {
	if c := f.cells[obj]; c != nil {
		f.storeCell(c, v)
		f.setBound(obj, true)
	} else if t, ok := f.vtypes[obj]; ok {
		conv := f.conv(v, t)
		f.writeVar(bkey{obj: obj}, f.cur, conv)
	}
	f.markBound(obj)
}

// makeClosure creates the closure of a function defined in env, capturing
// the cells it uses.
func (f *fbuild) makeClosure(fn *types.Func, env *types.Spec, dflts map[string]Value) Value {
	g := f.b.valueSpec(fn, env)
	target := f.b.funcs[g]
	if g == nil || target == nil {
		return f.undef(tyAny)
	}
	var caps []Value
	for _, slot := range captureSlots(g) {
		c := f.cells[slot.obj]
		if slot.flag {
			c = f.flags[slot.obj]
		}
		if c == nil {
			c = f.undef(target.Captures[len(caps)].Typ)
		}
		caps = append(caps, c)
	}
	for _, o := range f.b.own[g] {
		c := dflts[o.name]
		if c == nil {
			c = f.undef(target.Captures[len(caps)].Typ)
		}
		caps = append(caps, c)
	}
	in := f.emit(OpMakeClosure, funcType(target), caps...)
	if in == nil {
		return f.undef(funcType(target))
	}
	in.Callee = target
	return in
}

// setBound records in the flag cell of obj, if it has one, whether the
// variable is bound.
func (f *fbuild) setBound(obj types.Object, bound bool) {
	if c := f.flags[obj]; c != nil {
		f.emit(OpStoreCell, Type{}, c, boolConst(bound))
	}
}

// storeCell writes the variable of a cell.
func (f *fbuild) storeCell(c, v Value) {
	f.emit(OpStoreCell, Type{}, c, f.conv(v, TypeOf(c).at(0)))
}

// note records a fallback the checker could not foresee: an operation the
// lowering made dynamic because a type has no IR form.
func (b *builder) note(pos, end token.Position, reason, msg string) {
	b.info.Fallbacks = append(b.info.Fallbacks, types.Fallback{Pos: pos, End: end, Reason: reason, Msg: msg})
}

// lowerFuncUnion lowers a union of closures: the function type they share,
// or any.
func (b *builder) lowerFuncUnion(t *types.Union) (Type, bool) {
	var out Type
	for i := range t.Len() {
		cl, ok := t.Term(i).(*types.FuncValue)
		if !ok {
			return Type{}, false
		}
		ft := b.lowerClosure(cl)
		if i > 0 && !ft.same(out) {
			return tyAny, true
		}
		out = ft
	}
	return out, true
}

// lowerClosure is the function type of a closure. A closure whose version is
// being lowered, as the parameter of that version is, is any: the type would
// contain itself.
func (b *builder) lowerClosure(cl *types.FuncValue) Type {
	g := b.valueSpec(cl.Func(), cl.Env())
	if g == nil || b.lowering[g] {
		return tyAny
	}
	b.lowering[g] = true
	defer delete(b.lowering, g)
	ps := b.params(g)
	elems := make([]Type, 0, len(ps)+1)
	for _, p := range ps {
		elems = append(elems, p.Typ)
	}
	return Type{Kind: KindFunc, Elems: append(elems, b.lower(resultOf(g)))}
}

// captures lists the cells a specialization of a nested function takes.
func (b *builder) captures(s *types.Spec) []*Param {
	var out []*Param
	for _, slot := range captureSlots(s) {
		if slot.flag {
			out = append(out, &Param{Name: paramName(slot.obj.Name()) + "$bound", Typ: tyBoundCell})
			continue
		}
		t := b.lower(ownerCell(s, slot.obj))
		out = append(out, &Param{Name: paramName(slot.obj.Name()), Typ: Type{Kind: KindCell, Elems: []Type{t}}})
	}
	for _, o := range b.own[s] {
		out = append(out, &Param{Name: paramName(o.name) + "$default", Typ: Type{Kind: KindCell, Elems: []Type{o.typ}}})
	}
	return out
}

// ownerCell is the type of the variable obj in the function that owns it.
func ownerCell(s *types.Spec, obj types.Object) types.Type {
	for e := s.Outer; e != nil; e = e.Outer {
		if t, ok := e.Cells[obj]; ok {
			return t
		}
	}
	return types.Typ[types.Any]
}

// captureSlots lists the captures of a specialization: for each variable of
// an enclosing function that it reads or writes the cell, and after it the
// flag cell if a read may find the variable unbound.
func captureSlots(s *types.Spec) []captureSlot {
	var out []captureSlot
	for _, obj := range s.Captures {
		out = append(out, captureSlot{obj: obj})
		if guarded(s, obj) {
			out = append(out, captureSlot{obj: obj, flag: true})
		}
	}
	return out
}

// guarded reports whether the owner of obj marked it as one that may be read
// unbound.
func guarded(s *types.Spec, obj types.Object) bool {
	for e := s; e != nil; e = e.Outer {
		if _, ok := e.Cells[obj]; ok {
			return e.Guarded[obj]
		}
	}
	return false
}

// valueSpec finds the specialization that serves the closures of fn made in
// env.
func (b *builder) valueSpec(fn *types.Func, env *types.Spec) *types.Spec {
	for _, s := range b.info.Specs[fn] {
		if s.Generalized && s.Outer == env {
			return s
		}
	}
	return nil
}

// decoratedGlobal is the global that holds what the decorators of a function
// of a module returned, or nil when it has none.
func (b *builder) decoratedGlobal(obj *types.Func) *Global {
	if isNestedFunc(obj) {
		return nil
	}
	def, ok := obj.Decl().(*ast.FunctionDef)
	if !ok || len(def.DecoratorList) == 0 || b.info.Synth[def.DecoratorList[0]] == nil {
		return nil
	}
	k := defaultKey{obj, nil}
	if g := b.defaults[k]; g != nil {
		return g
	}
	t := b.decoratedType(obj, def)
	mod := b.mods[obj.Module()]
	g := &Global{Name: obj.FullName() + "$decorated", Type: t, Module: mod}
	mod.Globals = append(mod.Globals, g)
	b.defaults[k] = g
	return g
}

func isNestedFunc(fn *types.Func) bool {
	p := fn.Parent()
	return p != nil && (p.Kind() == types.FunctionScope || p.Kind() == types.ComprehensionScope)
}

// decoratedType is the type of the value the decorators of def return.
func (b *builder) decoratedType(obj *types.Func, def *ast.FunctionDef) Type {
	call := b.info.Synth[def.DecoratorList[0]]
	for _, s := range b.info.Specs[obj.Module().Init()] {
		if tv, ok := s.Types[call]; ok {
			return b.lower(tv.Type)
		}
	}
	return tyAny
}

// cellsOf lists the variables of a specialization that closures capture, in
// the order of their declaration.
func cellsOf(s *types.Spec) []types.Object {
	var out []types.Object
	for obj := range s.Cells {
		out = append(out, obj)
	}
	slices.SortFunc(out, func(x, y types.Object) int { return int(x.Pos()) - int(y.Pos()) })
	return out
}

// adaptFunc converts a function value to a function type that differs from
// its own in the types of its parameters or result, as a def whose
// parameters are any is passed where Callable[[float], float] is declared: a
// closure of the function type to, which holds v and calls it with the
// arguments converted to the parameters of from and the result converted
// back. The same two types share one adapter.
func (f *fbuild) adaptFunc(v Value, from, to Type) Value {
	if why := adaptable(from, to); why != "" {
		return f.unbuilt(to, why)
	}
	key := "adapt|" + from.String() + "|" + to.String()
	fn := f.b.helpers[key]
	if fn == nil {
		n := len(to.Elems) - 1
		mod := f.b.builtins()
		fn = &Function{Name: f.b.unique(mod, "adapt"), Source: "adapt", Module: mod, Result: to.Elems[n]}
		for i, t := range to.Elems[:n] {
			fn.Params = append(fn.Params, &Param{Name: "a" + itoa(i), Typ: t})
		}
		fn.Captures = []*Param{{Name: "f", Typ: from}}
		g := newFbuild(f.b, fn, nil)
		args := []Value{fn.Captures[0]}
		for i, p := range fn.Params {
			args = append(args, g.checkedConv(p, from.Elems[i]))
		}
		call := g.emit(OpCallClosure, from.Elems[n], args...)
		if to.Elems[n].same(tyNone) || call == nil {
			g.end(OpRet)
		} else {
			g.end(OpRet, g.checkedConv(call, to.Elems[n]))
		}
		g.finish()
		mod.Functions = append(mod.Functions, fn)
		f.b.helpers[key] = fn
	}
	in := f.emit(OpMakeClosure, to, v)
	if in == nil {
		return f.undef(to)
	}
	in.Callee = fn
	return in
}

// checkedConv is conv, except that the unbox of a value of type any is
// checked: the value comes from a caller or a callee that Python does not hold
// to the declared types.
func (f *fbuild) checkedConv(v Value, to Type) Value {
	r := f.conv(v, to)
	if in, ok := r.(*Instr); ok && in.Op == OpUnbox && len(in.Args) == 1 && in.Args[0] == v && TypeOf(v).Kind == KindAny {
		in.Op = OpUnboxChecked
	}
	return r
}

// adaptable explains why a function value of type from cannot stand for one
// of type to: the empty string when it can. The two take the same number of
// parameters (a default, *args or a keyword-only parameter changes it: the
// call would fill them in, and the adapter does not), and each value they
// pass or return keeps its meaning through the conversion.
func adaptable(from, to Type) string {
	switch {
	case from.Nullable || to.Nullable:
		return "an optional function used as a function value is not supported yet"
	case len(from.Elems) != len(to.Elems) || len(to.Elems) == 0:
		return "a function of " + itoa(len(from.Elems)-1) + " parameters (defaults, *args and keyword-only parameters count as parameters) used where a function of " + itoa(len(to.Elems)-1) + " is declared is not supported yet"
	}
	n := len(to.Elems) - 1
	for i := 0; i < n; i++ {
		if !keepsValue(to.Elems[i], from.Elems[i]) {
			return "a function that takes " + from.Elems[i].String() + " used where it is declared to take " + to.Elems[i].String() + " is not supported yet"
		}
	}
	if !keepsValue(from.Elems[n], to.Elems[n]) {
		return "a function that returns " + from.Elems[n].String() + " used where it is declared to return " + to.Elems[n].String() + " is not supported yet"
	}
	return ""
}

// keepsValue reports whether a value of type a can be converted to b without
// changing what Python would do with it: the same type, any on either side
// (checked when it narrows), and the promotions of the numeric tower.
func keepsValue(a, b Type) bool {
	switch {
	case a.same(b), a.Kind == KindAny, b.Kind == KindAny:
		return true
	case a.same(tyI1) && (b.same(tyInt) || b.same(tyF64)), a.same(tyInt) && b.same(tyF64):
		return true
	}
	return false
}

// methodValue reads x.name, a method of a builtin class named through the
// class (str.lower), as a function value: a closure over the host function.
// A method of a class of the program, bound or not, is read by dynAttribute.
func (f *fbuild) methodValue(e *ast.Attribute, want Type) (Value, bool) {
	meta, ok := f.typeOf(e.Value).(*types.Meta)
	if !ok {
		return nil, false
	}
	named, ok := types.Unalias(meta.Elem()).(*types.Named)
	if !ok || isUserClass(named) {
		return nil, false
	}
	sel := types.LookupAttr(named, e.Attr)
	if sel == nil {
		return nil, false
	}
	fn, ok := sel.Obj().(*types.Func)
	if !ok || fn.Module() == nil || fn.Module().Name() != "builtins" {
		return nil, false
	}
	idx := -1
	if _, over := fn.Type().(*types.Overload); over {
		idx = 0
	}
	ext := f.b.externFunc(fn, idx, false)
	in := f.emit(OpMakeClosure, funcType(ext))
	if in == nil {
		return f.undef(want), true
	}
	in.Callee = ext
	return f.conv(in, want), true
}

// builtinValue reads a builtin function or class (len, abs, str, ...) as a
// function value: a closure over an extern that takes and returns any, which
// the compiler binds to the host function of the same name when it has one.
func (f *fbuild) builtinValue(source string, want Type) Value {
	fn := f.b.helper(source, []Type{tyAny}, tyAny)
	in := f.emit(OpMakeClosure, funcType(fn))
	if in == nil {
		return f.undef(want)
	}
	in.Callee = fn
	return f.conv(in, want)
}

// funcType is the type of a closure of the version fn of a function.
func funcType(fn *Function) Type {
	elems := make([]Type, 0, len(fn.Params)+1)
	for _, p := range fn.Params {
		elems = append(elems, p.Typ)
	}
	return Type{Kind: KindFunc, Elems: append(elems, fn.callResult())}
}
