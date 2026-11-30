package ssa

import (
	"github.com/siyul-park/spry/ast"
	"github.com/siyul-park/spry/types"
)

// verdict is what the static type of a value says about isinstance.
type verdict uint8

const (
	verdictNo    verdict = iota // no value of the type is an instance
	verdictYes                  // every value of the type is an instance
	verdictMaybe                // the dynamic class decides
)

// isinstance folds the test where the static type of the value decides it
// and emits an instruction where the dynamic class does. A tuple of classes
// is the disjunction of its classes, short-circuited.
func (f *fbuild) isinstance(e *ast.Call) Value {
	v := f.expr(e.Args[0])
	f.classArgs++
	f.expr(e.Args[1])
	f.classArgs--
	at := f.typeOf(e.Args[0])
	classes, known := isinstanceClasses(f.typeOf(e.Args[1]))
	if !known {
		// The classes are not known statically: the test is made at run time
		// and never folded.
		fn := f.b.helper("isinstance", []Type{tyAny, tyAny}, tyI1)
		f.classArgs++
		cls := f.expr(e.Args[1])
		f.classArgs--
		return f.callFn(fn, []Value{f.conv(v, tyAny), f.conv(cls, tyAny)})
	}
	var open []types.Type
	for _, c := range classes {
		switch f.b.instanceVerdict(at, c) {
		case verdictYes:
			return boolConst(true)
		case verdictMaybe:
			open = append(open, c)
		}
	}
	if len(open) == 0 {
		return boolConst(false)
	}
	return f.isinstanceAny(v, open)
}

// isinstanceAny emits the tests of v against each class, stopping at the
// first that holds.
func (f *fbuild) isinstanceAny(v Value, open []types.Type) Value {
	boxed := f.conv(v, tyAny)
	join := f.newBlock(tyI1)
	for i, c := range open {
		var in Value
		if n, ok := c.(*types.Named); ok && isNoneClass(n) {
			// None is the only instance of NoneType.
			in = f.val(OpIs, tyI1, boxed, f.conv(noneConst(), tyAny))
		} else if oi := f.emit(OpIsInstance, tyI1, boxed); oi != nil {
			oi.Class = f.b.class(types.TypeString(c, nil))
			in = oi
		} else {
			return boolConst(false)
		}
		if i == len(open)-1 {
			f.jump(join, in)
			break
		}
		next := f.newBlock()
		f.branchArgs(in, join, []Value{in}, next, nil)
		f.seal(next)
		f.start(next)
	}
	return f.resume(join)
}

// isinstanceClasses lists the classes the second argument of isinstance
// names: a class, a union of classes or a tuple of those.
//
// It reports false when the type does not say which classes: a value of any
// other type (a class chosen at run time) decides at run time.
func isinstanceClasses(t types.Type) ([]types.Type, bool) {
	switch t := t.(type) {
	case *types.Meta:
		if u, ok := t.Elem().(*types.Union); ok {
			var out []types.Type
			for i := range u.Len() {
				out = append(out, u.Term(i))
			}
			return out, true
		}
		return []types.Type{t.Elem()}, true
	case *types.Tuple:
		var out []types.Type
		for i := range t.Len() {
			cs, ok := isinstanceClasses(t.At(i).Type())
			if !ok {
				return nil, false
			}
			out = append(out, cs...)
		}
		return out, true
	}
	return nil, false
}

// isNoneClass reports whether n is NoneType.
func isNoneClass(n *types.Named) bool {
	return n.Obj().Name() == "NoneType" && !isUserClass(n)
}

// instanceVerdict decides isinstance(x, c) for x of static type at: yes where
// the class of every value is c or a subclass of it, no where no class of the
// program can be both, and maybe otherwise.
func (b *builder) instanceVerdict(at, c types.Type) verdict {
	target, ok := c.(*types.Named)
	if !ok {
		return verdictMaybe
	}
	at = types.Default(at)
	switch t := at.(type) {
	case *types.Union:
		out := verdictMaybe
		for i := range t.Len() {
			r := b.instanceVerdict(t.Term(i), c)
			if i == 0 {
				out = r
			} else if out != r {
				return verdictMaybe
			}
		}
		return out
	case *types.Named:
		return b.namedVerdict(t, target)
	case *types.Tuple:
		switch {
		case target.Origin().Obj().Name() == "object" && !isUserClass(target),
			target.Origin().Obj().Name() == "tuple" && !isUserClass(target):
			return verdictYes
		case isUserClass(target):
			return verdictMaybe
		}
		return verdictNo
	}
	return verdictMaybe
}

// namedVerdict decides isinstance for a value of class at.
func (b *builder) namedVerdict(at, target *types.Named) verdict {
	if inMRO(at, target) {
		return verdictYes
	}
	if inMRO(target, at) {
		return verdictMaybe
	}
	for _, n := range b.origins {
		if inMRO(n, at) && inMRO(n, target) {
			return verdictMaybe
		}
	}
	return verdictNo
}

// inMRO reports whether base is n or one of its ancestors.
func inMRO(n, base *types.Named) bool {
	cls, ok := n.Underlying().(*types.Class)
	if !ok {
		return n.Origin() == base.Origin()
	}
	for _, e := range cls.MRO() {
		if e.Origin() == base.Origin() {
			return true
		}
	}
	return false
}
