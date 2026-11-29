package ssa

import (
	"github.com/siyul-park/spry/ast"
	"github.com/siyul-park/spry/types"
)

// ownParam is a parameter of a nested function whose default belongs to the
// function object: a default that is not a constant, evaluated each time the
// def or lambda runs. It is passed as a nullable or any parameter (None says the
// call left it out) and the closure captures a cell with the default.
type ownParam struct {
	name string
	typ  Type // the type of the variable, not nullable
}

// storeDefaults evaluates the defaults of a function where it is defined. A
// default that is a constant is inlined by the calls. One of a nested
// function that has a parameter of its own goes in a new cell, returned by
// parameter name for the closure to capture; any other goes in the global its
// calls read.
func (f *fbuild) storeDefaults(obj *types.Func, a *ast.Arguments) map[string]Value {
	positional := append(append([]*ast.Arg{}, a.PosOnlyArgs...), a.Args...)
	var defaults []ast.Expr
	var names []string
	for i, d := range a.Defaults {
		defaults, names = append(defaults, d), append(names, positional[len(positional)-len(a.Defaults)+i].Arg)
	}
	for i, d := range a.KwDefaults {
		if d != nil {
			defaults, names = append(defaults, d), append(names, a.KwOnlyArgs[i].Arg)
		}
	}
	var own []ownParam
	if hasObjectDefaults(obj) {
		if g := f.b.valueSpec(obj, f.spec); g != nil {
			own = f.b.own[g]
		}
	}
	cells := map[string]Value{}
	for i, d := range defaults {
		if _, isConst := f.constExpr(d); isConst {
			continue
		}
		p := paramNamed(obj, names[i])
		if p == nil {
			continue
		}
		v := f.expr(d)
		if o := ownNamed(own, names[i]); o != nil {
			cells[o.name] = f.val(OpNewCell, Type{Kind: KindCell, Elems: []Type{o.typ}}, f.conv(v, o.typ))
			continue
		}
		f.store(f.b.defaultGlobal(obj, p, TypeOf(v)), v)
	}
	return cells
}

// defaultOf is the argument for a parameter of the specialization s that the
// call leaves out. A parameter with a default of its own takes no value from
// the call: the flag says it is omitted and the function reads its closure.
func (f *fbuild) defaultOf(s *types.Spec, p *types.Var, t Type, omitted map[string]bool) Value {
	if ownNamed(f.b.own[s], p.Name()) != nil {
		omitted[p.Name()] = true
		return f.undef(t)
	}
	return f.defaultArg(s.Func, p, t)
}

// ownFlags binds the omitted-argument flags that follow the parameters of the
// specialization s: true for each parameter with a default of its own that
// the call left out.
func (f *fbuild) ownFlags(s *types.Spec, omitted map[string]bool) []Value {
	var out []Value
	for _, o := range f.b.own[s] {
		out = append(out, boolConst(omitted[o.name]))
	}
	return out
}

// takeOwnDefaults replaces, at the entry of a function, each parameter that
// has a default of its own by its argument, or by the default of the closure
// when the call left the argument out. first is the index of the first
// captured default.
func (f *fbuild) takeOwnDefaults(first int) {
	sig := f.spec.Func.Signature()
	n := sig.Params().Len()
	k := 0
	for i := range n {
		p := sig.Params().At(i)
		o := ownNamed(f.b.own[f.spec], p.Name())
		if o == nil {
			continue
		}
		cell, flag, arg := f.fn.Captures[first+k], f.fn.Params[n+k], f.fn.Params[i]
		k++
		omitted, given := f.newBlock(), f.newBlock()
		join := f.newBlock(o.typ)
		f.branch(flag, omitted, given)
		f.seal(omitted)
		f.seal(given)
		f.start(omitted)
		f.jump(join, f.loadCell(cell))
		f.start(given)
		f.jump(join, f.conv(arg, o.typ))
		v := f.resume(join)
		f.vtypes[p] = o.typ
		f.writeVar(bkey{obj: p}, f.cur, v)
	}
}

// ownsDefault reports whether the parameter name of fn has
// a default of its own: fn is a nested function or a lambda and the default
// is not a constant.
func ownsDefault(fn *types.Func, name string) bool {
	if !hasObjectDefaults(fn) {
		return false
	}
	e := defaultExpr(fn, name)
	return e != nil && !isConstDefault(e)
}

// hasObjectDefaults reports whether the closures of fn are made where it is
// defined, once for each time that runs: a function nested in another one or
// a lambda. A def of a module is a static function with one set of defaults.
func hasObjectDefaults(fn *types.Func) bool {
	return isNestedFunc(fn) || fn.Name() == "<lambda>"
}

// isConstDefault reports whether a call can take the default as an inline
// constant: a literal, possibly a negated number.
func isConstDefault(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.Constant:
		switch e.Value.(type) {
		case ast.Int, ast.Float, ast.Bool, ast.Str, ast.Bytes, ast.None:
			return true
		}
	case *ast.UnaryOp:
		if c, ok := e.Operand.(*ast.Constant); ok && e.Op == ast.UnaryUSub {
			switch c.Value.(type) {
			case ast.Int, ast.Float:
				return true
			}
		}
	}
	return false
}

func ownNamed(own []ownParam, name string) *ownParam {
	for i := range own {
		if own[i].name == name {
			return &own[i]
		}
	}
	return nil
}

func paramNamed(f *types.Func, name string) *types.Var {
	sig := f.Signature()
	for i := range sig.Params().Len() {
		if p := sig.Params().At(i); p.Name() == name {
			return p
		}
	}
	return nil
}
