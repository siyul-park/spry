package types

import (
	"strings"

	"github.com/siyul-park/spry/ast"
)

// preludeOf returns the function of the prelude that implements a call of a
// builtin function that loops over its operands: sum, min, max, any, all and
// sorted run as compiled code, specialized for the operand types at the call
// site, because a host function can neither resume a generator nor call back
// into Python (key=, __lt__ of an instance). It returns nil for any other
// call.
func (s *spec) preludeOf(cal callee, args []argv) *Func {
	f := cal.f
	if cal.sel != nil || f.module == nil || f.module.name != "builtins" || len(args) == 0 {
		return nil
	}
	positional, keyed, defaulted := 0, false, false
	for _, a := range args {
		if a.name == "" {
			positional++
		}
		keyed = keyed || a.name == "key"
		defaulted = defaulted || a.name == "default"
	}
	name := ""
	switch f.name {
	case "any", "all":
		name = "__" + f.name + "__"
	case "sorted":
		name = "__sorted__"
		switch {
		case keyed:
			name = "__sortedkey__"
		default:
			if kind := s.hostSortKind(args[0].t); kind != "" {
				name = "__sorted" + kind + "__"
			}
		}
	case "min", "max":
		name = "__" + f.name + preludeExtremum(positional, keyed, defaulted)
	case "sum":
		name = "__sum__"
		switch {
		case s.sumsFloats(args):
			name = "__sumf__"
		case s.startIs(args, "str"):
			name = "__sumstr__"
		}
	}
	if name == "" {
		return nil
	}
	p, _ := Universe.Lookup(name).(*Func)
	if f.name == "sum" {
		s.joinStart(args)
	}
	return p
}

// hostSortKind is "floats", "ints" or "strs" when sorted over t orders items of
// that type, which the host compares itself, and "" otherwise.
func (s *spec) hostSortKind(t Type) string {
	item, ok := s.itemOf(t)
	if !ok {
		return ""
	}
	n, ok := Unalias(Default(item)).(*Named)
	if !ok || n.Obj().Module() == nil || n.Obj().Module().name != "builtins" {
		return ""
	}
	return map[string]string{"float": "floats", "int": "ints", "str": "strs"}[n.Obj().Name()]
}

// joinStart types the empty list literal that is the start of a sum with the
// items it adds to, as in sum(lists, []): the literal has no items of its own
// to type it, so it takes the type it meets.
func (s *spec) joinStart(args []argv) {
	for i, a := range args {
		if a.name == "start" || a.name == "" && i == 1 {
			if item, ok := s.itemOf(args[0].t); ok {
				if n, isNamed := Unalias(Default(item)).(*Named); isNamed && n.Obj().Name() == "list" {
					s.openEmpty(a.e, itemArg(n))
				}
			}
		}
	}
}

// itemArg is the type argument of a list type.
func itemArg(n *Named) Type {
	return n.targs.At(0)
}

// openEmpty gives the empty list literal e, which has no item to type it, the
// item type item. Any other expression is left alone.
func (s *spec) openEmpty(e ast.Expr, item Type) {
	if l, ok := e.(*ast.List); ok && len(l.Elts) == 0 {
		s.cellAt(l, 0).store(item)
	}
}

// preludeExtremum is the suffix of the prelude function of min or max: the
// forms with two operands, with more, and over an iterable with or without
// key= and default=.
func preludeExtremum(positional int, keyed, defaulted bool) string {
	switch {
	case positional == 2 && keyed:
		return "2key__"
	case positional == 2:
		return "2__"
	case positional > 2 && keyed:
		return "nkey__"
	case positional > 2:
		return "n__"
	case keyed && defaulted:
		return "kd__"
	case keyed:
		return "key__"
	case defaulted:
		return "d__"
	}
	return "__"
}

// sumsFloats reports whether a call of sum adds floats, which CPython sums
// with compensation: the items or the start are float.
func (s *spec) sumsFloats(args []argv) bool {
	isFloat := func(t Type) bool {
		n, ok := Unalias(Default(t)).(*Named)
		return ok && n.Obj().Name() == "float" && n.Obj().Module() != nil && n.Obj().Module().name == "builtins"
	}
	for i, a := range args {
		if a.name == "start" || a.name == "" && i == 1 {
			if isFloat(a.t) {
				return true
			}
		}
	}
	item, ok := s.itemOf(args[0].t)
	return ok && isFloat(item)
}

// startIs reports whether the start of a call of sum is of the builtin class
// name.
func (s *spec) startIs(args []argv, name string) bool {
	for i, a := range args {
		if a.name == "start" || a.name == "" && i == 1 {
			n, ok := Unalias(Default(a.t)).(*Named)
			return ok && n.Obj().Name() == name && n.Obj().Module() != nil && n.Obj().Module().name == "builtins"
		}
	}
	return false
}

// itemOf is the type of the items of an iterable of the standard library,
// without recording the protocol calls.
func (s *spec) itemOf(t Type) (Type, bool) {
	if isAny(t) || isNever(t) || len(unionTerms(t)) > 1 {
		return nil, false
	}
	sel := LookupAttr(Default(t), "__iter__")
	if sel == nil {
		return nil, false
	}
	it, _, ok := matchType(sel.typ, nil)
	if !ok {
		return nil, false
	}
	next := LookupAttr(it, "__next__")
	if next == nil {
		return nil, false
	}
	item, _, ok := matchType(next.typ, nil)
	if !ok {
		return nil, false
	}
	return norm(item), true
}

// preludeSource is the source that stands for the module of the prelude.
func (c *solver) preludeSource(f *Func) *source {
	if f.module == nil || f.module.name != "builtins" || f.Parent() != Universe || !strings.HasPrefix(f.name, "__") || len(f.defs) != 1 || !hasBody(f.defs[0]) {
		return nil
	}
	if c.prelude == nil {
		c.prelude = &source{mod: f.module, stub: true}
	}
	return c.prelude
}

// adopt copies what the declarations of the prelude recorded about the nodes of
// a function into the facts of the program, so that its body is analyzed like
// the code of the program.
func (c *solver) adopt(def *ast.FunctionDef) {
	from := stubs.prog.info
	ast.Inspect(def, func(n ast.Node) bool {
		if obj := from.Defs[n]; obj != nil {
			c.info.Defs[n] = obj
		}
		if e, ok := n.(ast.Expr); ok {
			if obj := from.Uses[e]; obj != nil {
				c.info.Uses[e] = obj
			}
		}
		if sc := from.Scopes[n]; sc != nil {
			c.info.Scopes[n] = sc
		}
		if obj := from.Implicits[n]; obj != nil {
			c.info.Implicits[n] = obj
		}
		return true
	})
}

// presetDefaults gives the parameters of a function that is never defined by
// running code the types of their constant defaults.
func (f *fn) presetDefaults(def *ast.FunctionDef) {
	a := def.Args
	byName := map[string]*Var{}
	for _, p := range f.sig.params.slice() {
		byName[p.name] = p
	}
	positional := append(append([]*ast.Arg{}, a.PosOnlyArgs...), a.Args...)
	set := func(arg *ast.Arg, d ast.Expr) {
		var t Type = Typ[Any]
		if c, ok := d.(*ast.Constant); ok {
			t = Default(constantType(c.Value))
		}
		f.defaults[byName[arg.Arg]] = t
	}
	for i, d := range a.Defaults {
		set(positional[len(positional)-len(a.Defaults)+i], d)
	}
	for i, d := range a.KwDefaults {
		if d != nil {
			set(a.KwOnlyArgs[i], d)
		}
	}
}
