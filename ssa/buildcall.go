package ssa

import (
	"math/big"
	"strings"

	"github.com/siyul-park/spry/ast"
	"github.com/siyul-park/spry/types"
)

// numericOverloads names the builtins whose overloads differ by number type.
var numericOverloads = map[string]bool{"abs": true, "round": true, "divmod": true, "pow": true}

func (f *fbuild) call(e *ast.Call) Value {
	want := f.irType(e)
	if n, ok := e.Func.(*ast.Name); ok && !f.calleeBound(n) {
		return f.undef(want)
	}
	c := f.spec.Calls[e]
	switch {
	case c == nil && isNever(f.typeOf(e)):
		// An argument that never returns (it raises) ends the call: the
		// arguments before it, and it, still run.
		for _, a := range e.Args {
			f.expr(a)
		}
		for _, k := range e.Keywords {
			f.expr(k.Value)
		}
		return f.undef(want)
	case c == nil:
		if why := dynCallShape(e); why != "" {
			return f.unbuilt(want, why)
		}
		if n, ok := e.Func.(*ast.Name); ok && n.ID == "type" && len(e.Args) == 1 && !isNoneLit(e.Args[0]) {
			return f.unbuilt(want, "type() of a value is not supported yet")
		}
		return f.undef(want)
	case c.Kind == types.Dynamic:
		return f.conv(f.dynCall(e), want)
	case c.Kind == types.CallClosure:
		return f.callValue(e, c)
	case c.Slot == "__init__" && f.isUserCtor(e):
		v, _ := f.userConstruct(e, c)
		return f.conv(v, want)
	case f.isUserCall(c) && f.isMethodCall(e):
		return f.conv(f.methodCall(e, e.Func.(*ast.Attribute), c), want)
	case c.Target != nil:
		if v, ok := f.foldCall(e, c); ok {
			return f.conv(v, want)
		}
		return f.conv(f.callUser(e, c), want)
	case c.Slot == "isinstance":
		return f.isinstance(e)
	case c.Slot == "__init__" && c.Func != nil && isSuperInit(e):
		return f.conv(f.superInit(e, c), want)
	case c.Slot == "__new__" || c.Slot == "__init__":
		return f.conv(f.construct(e, c), want)
	}
	return f.conv(f.callExtern(e, c), want)
}

// calleeBound checks that the name of a callee is bound where it is called,
// and raises the error of Python if it is not.
func (f *fbuild) calleeBound(n *ast.Name) bool {
	obj := f.b.info.Uses[n]
	if obj == nil {
		if f.b.info.Defined[n] == types.Undefined {
			f.raise("NameError", "name '"+n.ID+"' is not defined")
			return false
		}
		return true
	}
	return f.guard(n, obj)
}

// dynCall calls a value of type any. A callee the builder cannot make a value
// of, such as a function name, raises the TypeError that Python would.
func (f *fbuild) dynCall(e *ast.Call) Value {
	callee := f.expr(e.Func)
	if v, ok := f.callTyped(callee, e); ok {
		return v
	}
	if why := dynCallShape(e); why != "" {
		return f.unbuilt(tyAny, why)
	}
	args := make([]Value, 0, len(e.Args))
	for _, a := range e.Args {
		args = append(args, f.conv(f.expr(a), tyAny))
	}
	if c, isConst := callee.(*Const); isConst {
		if c.Undef {
			why := c.Why
			if why == "" {
				why = "a call of a function the builder could not make a value of (a method with *args, a default or keyword-only parameter) is not supported yet"
			}
			return f.unbuilt(tyAny, why)
		}
		f.raise("TypeError", "the call does not match a signature")
		return f.undef(tyAny)
	}
	in := f.emit(OpDynCall, tyAny, append([]Value{f.conv(callee, tyAny)}, args...)...)
	if in == nil {
		return f.undef(tyAny)
	}
	return in
}

// dynCallShape names the part of a call of an unknown callee that the dynamic
// call does not carry: the empty string when it carries all of it.
func dynCallShape(e *ast.Call) string {
	for _, a := range e.Args {
		if _, ok := a.(*ast.Starred); ok {
			return "a call of a callee of unknown type with a starred argument is not supported yet"
		}
	}
	if len(e.Keywords) > 0 {
		return "a call of a callee of unknown type with keyword arguments is not supported yet"
	}
	return ""
}

func (f *fbuild) callUser(e *ast.Call, c *types.Call) Value {
	target := f.b.funcs[c.Target]
	if target == nil {
		return f.undef(tyAny)
	}
	callee := c.Target.Func
	sig := callee.Signature()
	params := make([]*types.Var, sig.Params().Len())
	ptypes := make([]Type, len(params))
	for i := range params {
		params[i] = sig.Params().At(i)
		ptypes[i] = target.Params[i].Typ
	}
	omitted := map[string]bool{}
	args := f.bindArgs(e, params, ptypes, func(i int) Value {
		return f.defaultOf(c.Target, params[i], ptypes[i], omitted)
	})
	return f.callResolved(c, append(args, f.ownFlags(c.Target, omitted)...))
}

// callExtern calls a function or method of a shipped module.
func (f *fbuild) callExtern(e *ast.Call, c *types.Call) Value {
	if c.Func == nil {
		return f.undef(tyAny)
	}
	if v, ok := f.intrinsic(e, c); ok {
		return v
	}
	if attr, ok := e.Func.(*ast.Attribute); ok && eqMethods[c.Func.Name()] && f.b.info.Selections[attr] != nil && c.Func.Module().Name() == "builtins" {
		if t := f.irType(attr.Value); f.userEq(t) {
			return f.dynContainerCall(e, attr, c.Func.Name())
		}
	}
	fn := f.b.externFunc(c.Func, c.Overload, false)
	if f.numericOfAny(e, c) {
		return f.unbuilt(fn.Result, c.Func.Name()+" of a value of unknown type is not supported yet: the overload that takes an int or a float is chosen at compile time")
	}
	sig := externSignature(c.Func, c.Overload)
	f.rawAny++
	defer func() { f.rawAny-- }()
	var recv []Value
	first := 0
	if attr, ok := e.Func.(*ast.Attribute); ok && f.b.info.Selections[attr] != nil {
		recv = []Value{f.conv(f.expr(attr.Value), fn.Params[0].Typ)}
		first = 1
	}
	params := make([]*types.Var, 0, sig.Params().Len())
	for i := first; i < sig.Params().Len(); i++ {
		params = append(params, sig.Params().At(i))
	}
	ptypes := make([]Type, len(params))
	for i := range params {
		ptypes[i] = fn.Params[i+first].Typ
	}
	if eagerConsumers[c.Func.Name()] {
		f.eager++
		defer func() { f.eager-- }()
	}
	if c.Func.Module().Name() == "math" && strings.HasPrefix(c.Func.Name(), "log") {
		f.keepInt = true
		defer func() { f.keepInt = false }()
	}
	args := f.bindArgs(e, params, ptypes, func(i int) Value {
		return f.defaultArg(c.Func, params[i], ptypes[i])
	})
	return f.callFn(fn, append(recv, args...))
}

// numericOfAny reports whether the call of a numeric builtin with overloads
// per number type has an argument of type Any, which the overload picked at
// compile time would take for its own number type.
func (f *fbuild) numericOfAny(e *ast.Call, c *types.Call) bool {
	if c.Func.Module().Name() != "builtins" || !numericOverloads[c.Func.Name()] {
		return false
	}
	for _, a := range e.Args {
		if tv, ok := f.spec.Types[a]; ok {
			if b, ok := tv.Type.(*types.Basic); ok && b.Kind() == types.Any {
				return true
			}
		}
	}
	return false
}

// intrinsic lowers the calls that are an instruction rather than a call.
func (f *fbuild) intrinsic(e *ast.Call, c *types.Call) (Value, bool) {
	if attr, ok := e.Func.(*ast.Attribute); ok && c.Func.Name() == "append" && len(e.Args) == 1 && len(e.Keywords) == 0 && f.b.info.Selections[attr] != nil {
		if t := f.irType(attr.Value); t.Kind == KindList && !t.Nullable && c.Func.Module().Name() == "builtins" {
			recv := f.expr(attr.Value)
			f.emit(OpAppend, Type{}, recv, f.conv(f.expr(e.Args[0]), t.Elems[0]))
			return noneConst(), true
		}
	}
	if attr, ok := e.Func.(*ast.Attribute); ok && c.Func.Name() == "send" && len(e.Args) == 1 && f.b.info.Selections[attr] != nil {
		if g := f.irType(attr.Value); g.Kind == KindGen && !g.Nullable {
			return f.genSend(e, attr), true
		}
	}
	if c.Func.Name() == "next" && len(e.Args) >= 1 && len(e.Args) <= 2 && len(e.Keywords) == 0 && c.Func.Module().Name() == "builtins" {
		if g := f.typeOf(e.Args[0]); f.b.lower(g).Kind == KindGen && !f.b.lower(g).Nullable {
			return f.genNext(e, f.expr(e.Args[0])), true
		}
	}
	if c.Func.Name() == "len" && len(e.Args) == 1 && len(e.Keywords) == 0 && c.Func.Module().Name() == "builtins" {
		switch t := f.irType(e.Args[0]); {
		case t.Nullable:
		case t.Kind == KindStr || t.Kind == KindBytes || t.Kind == KindList || t.Kind == KindDict || t.Kind == KindSet || t.Kind == KindTuple:
			return f.val(OpLen, tyInt, f.expr(e.Args[0])), true
		}
	}
	return nil, false
}

// construct lowers a call of a class of the standard library.
func (f *fbuild) construct(e *ast.Call, c *types.Call) Value {
	meta, ok := f.typeOf(e.Func).(*types.Meta)
	if !ok {
		return f.undef(f.irType(e))
	}
	name := "tuple"
	if n, ok := meta.Elem().(*types.Named); ok {
		name = n.Obj().Name()
	} else if _, ok := meta.Elem().(*types.Tuple); !ok {
		return f.undef(f.irType(e))
	}
	switch name {
	case "list", "set", "tuple", "frozenset", "dict":
		return f.containerCtor(e, name)
	case "type":
		return f.unbuilt(f.irType(e), "type() of a value is not supported yet")
	}
	if len(e.Keywords) == 0 {
		switch name {
		case "range", "int", "float", "bool", "str":
			vals := make([]Value, len(e.Args))
			for i, a := range e.Args {
				vals[i] = f.expr(a)
			}
			if name == "range" {
				return f.rangeOf(vals)
			}
			if v, ok := f.scalarCtor(name, vals, e.Args); ok {
				return v
			}
			return f.externCtor(e, c, vals)
		}
	}
	return f.externCtor(e, c, nil)
}

// externCtor calls the constructor of a class of the standard library, with
// the arguments evaluated already when done is set.
func (f *fbuild) externCtor(e *ast.Call, c *types.Call, done []Value) Value {
	want := f.irType(e)
	if c.Func == nil {
		return f.undef(want)
	}
	fn := f.b.externCtor(c.Func, c.Overload, want)
	if done != nil {
		return f.callFn(fn, done)
	}
	sig := externSignature(c.Func, c.Overload)
	params := make([]*types.Var, 0, sig.Params().Len())
	for i := 1; i < sig.Params().Len(); i++ {
		params = append(params, sig.Params().At(i))
	}
	ptypes := make([]Type, len(params))
	for i := range params {
		ptypes[i] = fn.Params[i].Typ
	}
	args := f.bindArgs(e, params, ptypes, func(i int) Value {
		return f.defaultArg(c.Func, params[i], ptypes[i])
	})
	return f.callFn(fn, args)
}

// bindArgs evaluates the arguments of e in source order and arranges them as
// the parameters take them: extra positionals in the *args tuple, extra
// keywords in the **kwargs dict, missing arguments from their defaults.
func (f *fbuild) bindArgs(e *ast.Call, params []*types.Var, ptypes []Type, dflt func(i int) Value) []Value {
	vals := make([]Value, len(params))
	var extra []Value
	var kwNames []string
	var kwVals []Value
	var spread Value
	next := 0
	for _, a := range e.Args {
		if st, ok := a.(*ast.Starred); ok && (next >= len(params) || params[next].ParamKind() > types.PositionalOrKeyword) {
			if spread == nil {
				spread = f.val(OpNewList, Type{Kind: KindList, Elems: []Type{tyAny}}, f.convAll(extra, tyAny)...)
			}
			f.spreadInto(spread, st)
			continue
		}
		v := f.expr(a)
		if next < len(params) && params[next].ParamKind() <= types.PositionalOrKeyword {
			vals[next] = f.conv(v, ptypes[next])
			next++
			continue
		}
		if spread != nil {
			f.emit(OpAppend, Type{}, spread, f.conv(v, tyAny))
			continue
		}
		extra = append(extra, v)
	}
	for _, k := range e.Keywords {
		v := f.expr(k.Value)
		i := keywordParam(params, *k.Arg)
		if i < 0 {
			kwNames, kwVals = append(kwNames, *k.Arg), append(kwVals, v)
			continue
		}
		vals[i] = f.conv(v, ptypes[i])
	}
	for i, p := range params {
		switch {
		case p.ParamKind() == types.VarPositional && spread != nil:
			vals[i] = f.callFn(f.b.helper("tuple", []Type{tyAny}, ptypes[i]), []Value{spread})
		case p.ParamKind() == types.VarPositional:
			vals[i] = f.packTuple(extra, ptypes[i])
		case p.ParamKind() == types.VarKeyword:
			vals[i] = f.packDict(kwNames, kwVals, ptypes[i])
		case vals[i] == nil:
			vals[i] = dflt(i)
		}
	}
	return vals
}

// spreadInto appends the items of the operand of a starred argument to the
// list of the variadic arguments, boxed.
func (f *fbuild) spreadInto(acc Value, st *ast.Starred) {
	v := f.expr(st.Value)
	t := TypeOf(v)
	item := tyAny
	switch {
	case t.Nullable:
		return
	case t.Kind == KindStr:
		item = tyStr
	case t.Kind == KindTuple && !t.Variadic:
		for i, el := range t.Elems {
			f.emit(OpAppend, Type{}, acc, f.conv(f.val(OpIndex, el, v, intConst(int64(i))), tyAny))
		}
		return
	case len(t.Elems) == 1 && (t.Kind == KindList || t.Kind == KindSet || t.Kind == KindTuple || t.Kind == KindIter || t.Kind == KindGen):
		item = t.Elems[0]
	case t.Kind == KindDict:
		item = t.Elems[0]
	default:
		return
	}
	f.forEach(types.Site{Node: st, Kind: types.SiteIter}, types.Site{Node: st, Kind: types.SiteNext}, v, item, func(cur Value) {
		f.emit(OpAppend, Type{}, acc, f.conv(cur, tyAny))
	})
}

func keywordParam(params []*types.Var, name string) int {
	for i, p := range params {
		if p.Name() == name && (p.ParamKind() == types.PositionalOrKeyword || p.ParamKind() == types.KeywordOnly) {
			return i
		}
	}
	return -1
}

func (f *fbuild) packTuple(vals []Value, t Type) Value {
	if t.Kind != KindTuple {
		return f.conv(f.val(OpNewTuple, Type{Kind: KindTuple, Elems: []Type{tyAny}, Variadic: true}, f.convAll(vals, tyAny)...), t)
	}
	args := make([]Value, len(vals))
	for i, v := range vals {
		args[i] = f.conv(v, t.Elems[min(i, len(t.Elems)-1)])
	}
	return f.val(OpNewTuple, t, args...)
}

func (f *fbuild) packDict(names []string, vals []Value, t Type) Value {
	if t.Kind != KindDict {
		return f.undef(t)
	}
	var args []Value
	for i, n := range names {
		args = append(args, &Const{Value: ast.Str(n), Typ: tyStr}, f.conv(vals[i], t.Elems[1]))
	}
	return f.val(OpNewDict, t, args...)
}

func (f *fbuild) convAll(vals []Value, t Type) []Value {
	out := make([]Value, len(vals))
	for i, v := range vals {
		out[i] = f.conv(v, t)
	}
	return out
}

// defaultArg is the value of a parameter the call leaves out: a constant
// default inline, any other one from the global where the definition stored
// it.
func (f *fbuild) defaultArg(callee *types.Func, p *types.Var, t Type) Value {
	e := defaultExpr(callee, p.Name())
	if e == nil {
		return f.undef(t)
	}
	if v, ok := f.constExpr(e); ok {
		return f.conv(v, t)
	}
	if callee.Module() == nil || f.b.mods[callee.Module()] == nil {
		return f.undef(t)
	}
	return f.conv(f.load(f.b.defaultGlobal(callee, p, t)), t)
}

// constExpr evaluates a literal constant, possibly negated.
func (f *fbuild) constExpr(e ast.Expr) (Value, bool) {
	switch e := e.(type) {
	case *ast.Constant:
		if _, ok := f.constant(e).(*Const); ok && !f.constant(e).(*Const).Undef {
			return f.constant(e), true
		}
	case *ast.UnaryOp:
		c, ok := e.Operand.(*ast.Constant)
		if !ok || e.Op != ast.UnaryUSub {
			return nil, false
		}
		switch v := c.Value.(type) {
		case ast.Int:
			return &Const{Value: ast.Int{N: new(big.Int).Neg(v.N)}, Typ: tyInt}, true
		case ast.Float:
			return &Const{Value: ast.Float(-float64(v)), Typ: tyF64}, true
		}
	}
	return nil, false
}

// containerCtor lowers list(...), set(...), tuple(...), frozenset(...) and
// dict(...): the empty container, a copy of a list, a dict of keywords, and
// otherwise a call that converts its argument.
func (f *fbuild) containerCtor(e *ast.Call, name string) Value {
	want := f.irType(e)
	if len(e.Keywords) > 0 {
		return f.dictOfKeywords(e, want)
	}
	if len(e.Args) == 1 {
		if fname, fargs, ok := f.fusedCall(e.Args[0]); ok {
			pair := f.irType(e.Args[0]).Elems[0]
			list := f.val(OpNewList, Type{Kind: KindList, Elems: []Type{pair}})
			done := f.fusedLoop(e.Args[0], fname, fargs, func(items []Value, _ Type, cont *Block) {
				f.emit(OpAppend, Type{}, list, f.val(OpNewTuple, pair, items...))
			})
			f.start(done)
			return f.fromItems(name, list, want)
		}
	}
	vals := make([]Value, len(e.Args))
	for i, a := range e.Args {
		vals[i] = f.expr(a)
	}
	if len(vals) == 1 && isStream(TypeOf(vals[0])) {
		return f.fromGenerator(name, vals[0], want)
	}
	if name == "dict" && len(vals) == 1 && want.Kind == KindDict && !isStream(TypeOf(vals[0])) {
		if d, ok := f.dictOfPairs(vals[0], want); ok {
			return d
		}
	}
	empty := map[string]Op{"list": OpNewList, "set": OpNewSet, "dict": OpNewDict, "tuple": OpNewTuple}
	switch {
	case len(vals) == 0 && empty[name] != 0 && want.Kind != KindAny:
		return f.val(empty[name], want)
	case len(vals) == 1 && name == "list" && TypeOf(vals[0]).same(want):
		return f.val(OpSlice, want, vals[0], noneConst(), noneConst(), noneConst())
	case len(vals) == 1:
		fn := f.b.helper(name, []Type{tyAny}, want)
		return f.callFn(fn, vals)
	}
	return f.undef(want)
}

// isStream reports whether t is a generator or an iterator, whose items only
// a loop of compiled code can read.
func isStream(t Type) bool {
	return (t.Kind == KindGen || t.Kind == KindIter) && !t.Nullable
}

// fromGenerator lowers list(g), set(g), tuple(g) and frozenset(g): the items
// of the generator are collected in a list first.
func (f *fbuild) fromGenerator(name string, g Value, want Type) Value {
	return f.fromItems(name, f.drain(g), want)
}

// fromItems builds the container name of the items in a list.
func (f *fbuild) fromItems(name string, items Value, want Type) Value {
	switch {
	case name == "list":
		return f.conv(items, want)
	case name == "set" && want.Kind == KindSet:
		set := f.val(OpNewSet, want)
		f.forEach(nil, nil, items, want.Elems[0], func(cur Value) {
			f.callFn(f.b.setAdd(want), []Value{set, cur})
		})
		return set
	}
	if name == "dict" && want.Kind == KindDict {
		if d, ok := f.dictOfPairs(items, want); ok {
			return d
		}
	}
	return f.callFn(f.b.helper(name, []Type{tyAny}, want), []Value{items})
}

// dictOfPairs lowers dict(pairs) for a list or tuple of pairs as a loop that
// stores each pair; a later pair replaces the value of an earlier key.
func (f *fbuild) dictOfPairs(pairs Value, want Type) (Value, bool) {
	t := TypeOf(pairs)
	if t.Nullable || (t.Kind != KindList && !(t.Kind == KindTuple && t.Variadic)) || len(t.Elems) != 1 {
		return nil, false
	}
	pair := t.Elems[0]
	if pair.Kind != KindTuple || pair.Nullable || pair.Variadic || len(pair.Elems) != 2 {
		return nil, false
	}
	d := f.val(OpNewDict, want)
	f.forEach(nil, nil, pairs, pair, func(cur Value) {
		k := f.conv(f.val(OpIndex, pair.Elems[0], cur, intConst(0)), want.Elems[0])
		v := f.conv(f.val(OpIndex, pair.Elems[1], cur, intConst(1)), want.Elems[1])
		f.emit(OpSetIndex, Type{}, d, k, v)
	})
	return d, true
}

// dictOfKeywords lowers dict(a=1, b=2).
func (f *fbuild) dictOfKeywords(e *ast.Call, want Type) Value {
	if want.Kind != KindDict || len(e.Args) > 0 {
		return f.undef(want)
	}
	var vals []Value
	for _, k := range e.Keywords {
		if k.Arg == nil {
			return f.undef(want)
		}
		vals = append(vals, &Const{Value: ast.Str(*k.Arg), Typ: tyStr}, f.conv(f.expr(k.Value), want.Elems[1]))
	}
	return f.val(OpNewDict, want, vals...)
}

// scalarCtor lowers int(x), float(x), bool(x) and str(x) on the scalar types
// that convert by an instruction.
func (f *fbuild) scalarCtor(name string, vals []Value, args []ast.Expr) (Value, bool) {
	if len(vals) == 0 {
		return map[string]Value{
			"int": intConst(0), "float": &Const{Value: ast.Float(0), Typ: tyF64},
			"bool": boolConst(false), "str": &Const{Value: ast.Str(""), Typ: tyStr},
		}[name], true
	}
	if len(vals) != 1 {
		return nil, false
	}
	v := vals[0]
	t := TypeOf(v)
	scalar := t.same(tyI1) || t.same(tyInt) || t.same(tyF64)
	switch {
	case name == "int" && t.same(tyF64):
		return f.val(OpF642Int, tyInt, v), true
	case name == "int" && scalar:
		return f.conv(v, tyInt), true
	case name == "float" && scalar:
		return f.conv(v, tyF64), true
	case name == "bool":
		return f.truth(args[0], v), true
	case name == "str" && t.same(tyStr):
		return v, true
	case name == "str" && scalar:
		return f.val(OpFormat, tyStr, v, &Const{Value: ast.Str(""), Typ: tyStr}), true
	}
	return nil, false
}

// rangeOf builds the iterator of range(...): the extern @builtins:range takes
// start, stop and step.
func (f *fbuild) rangeOf(vals []Value) Value {
	var start, stop, step Value = intConst(0), nil, intConst(1)
	switch len(vals) {
	case 1:
		stop = vals[0]
	case 2:
		start, stop = vals[0], vals[1]
	case 3:
		start, stop, step = vals[0], vals[1], vals[2]
	default:
		return f.undef(tyIntIt)
	}
	return f.callFn(f.b.rangeFunc(), []Value{start, stop, step})
}

func (b *builder) rangeFunc() *Function {
	if b.rng == nil {
		mod := b.builtins()
		ps := []*Param{{Name: "start", Typ: tyInt}, {Name: "stop", Typ: tyInt}, {Name: "step", Typ: tyInt}}
		b.rng = &Function{Name: "range", Source: "range", Module: mod, Params: ps, Result: tyIntIt}
		mod.Functions = append(mod.Functions, b.rng)
	}
	return b.rng
}

// isUserCtor reports whether e calls a class of the program.
func (f *fbuild) isUserCtor(e *ast.Call) bool {
	meta, ok := f.typeOf(e.Func).(*types.Meta)
	if !ok {
		return false
	}
	n, ok := meta.Elem().(*types.Named)
	return ok && isUserClass(n)
}

// isMethodCall reports whether e calls an attribute the checker resolved to a
// method or a super method.
func (f *fbuild) isMethodCall(e *ast.Call) bool {
	attr, ok := e.Func.(*ast.Attribute)
	return ok && f.b.info.Selections[attr] != nil && f.b.info.Selections[attr].Kind() != types.MethodExpr
}

// defaultExpr finds the default value of the parameter named name in the
// definition of f.
func defaultExpr(f *types.Func, name string) ast.Expr {
	def, ok := f.Decl().(*ast.FunctionDef)
	if !ok {
		return nil
	}
	a := def.Args
	positional := append(append([]*ast.Arg{}, a.PosOnlyArgs...), a.Args...)
	for i, d := range a.Defaults {
		if positional[len(positional)-len(a.Defaults)+i].Arg == name {
			return d
		}
	}
	for i, d := range a.KwDefaults {
		if d != nil && a.KwOnlyArgs[i].Arg == name {
			return d
		}
	}
	return nil
}

// callTyped calls a value whose type is a function type with a known
// signature (a Callable annotation) with positional arguments: the arguments
// take the parameter types, so nothing is boxed. A call that binds by keyword
// or unpacks, or has the wrong number of arguments, stays dynamic.
func (f *fbuild) callTyped(callee Value, e *ast.Call) (Value, bool) {
	ft := TypeOf(callee)
	if ft.Kind != KindFunc || ft.Nullable || len(ft.Elems) == 0 || len(e.Keywords) > 0 || len(e.Args) != len(ft.Elems)-1 {
		return nil, false
	}
	for _, a := range e.Args {
		if _, starred := a.(*ast.Starred); starred {
			return nil, false
		}
	}
	n := len(ft.Elems) - 1
	args := make([]Value, 0, n+1)
	args = append(args, callee)
	for i, a := range e.Args {
		args = append(args, f.conv(f.expr(a), ft.Elems[i]))
	}
	in := f.emit(OpCallClosure, ft.Elems[n], args...)
	if in == nil {
		return f.undef(ft.Elems[n]), true
	}
	return in, true
}

// isNoneLit reports whether e is the literal None.
func isNoneLit(e ast.Expr) bool {
	c, ok := e.(*ast.Constant)
	if !ok {
		return false
	}
	_, none := c.Value.(ast.None)
	return none
}
