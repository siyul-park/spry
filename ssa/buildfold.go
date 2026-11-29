package ssa

import (
	"github.com/siyul-park/spry/ast"
	"github.com/siyul-park/spry/types"
)

// accumulator is a variable of the lowering that no Python name stands for.
type accumulator struct {
	key bkey
}

// foldCall lowers a call of sum, min, max, any or all whose only argument is a
// generator expression as the loops of the expression with the accumulation in
// their body, so that no list and no generator is made: the call site becomes
// the loop of the prelude function it resolved to. Anything else (a start, key=
// or default=, a container operand, items of a type the accumulation is not
// written for) keeps the call of the prelude function.
func (f *fbuild) foldCall(e *ast.Call, c *types.Call) (Value, bool) {
	if c.Func == nil || len(e.Args) != 1 || len(e.Keywords) != 0 || c.Func.Module() == nil || c.Func.Module().Name() != "builtins" {
		return nil, false
	}
	gen, ok := e.Args[0].(*ast.GeneratorExp)
	if !ok || f.irType(gen).Kind == KindGen && c.Func.Name() != "__any__" && c.Func.Name() != "__all__" {
		return nil, false
	}
	item, res := f.irType(gen.Elt), f.irType(e)
	switch name := c.Func.Name(); {
	case name == "__sum__" && res.same(tyInt) && (item.same(tyInt) || item.same(tyI1)):
		return f.foldSum(gen), true
	case name == "__sumf__" && res.same(tyF64) && (item.same(tyF64) || item.same(tyInt) || item.same(tyI1)):
		return f.foldSumFloat(gen), true
	case (name == "__min__" || name == "__max__") && res.same(item) && (item.same(tyInt) || item.same(tyF64) || item.same(tyStr)):
		return f.foldExtremum(gen, item, name == "__min__"), true
	case (name == "__any__" || name == "__all__") && res.same(tyI1):
		return f.foldTest(gen, name == "__any__"), true
	}
	return nil, false
}

func (f *fbuild) foldSum(gen *ast.GeneratorExp) Value {
	total := f.accumulate("total", tyInt, intConst(0))
	f.loop(gen, func() {
		f.assignAcc(total, f.val(OpAdd, tyInt, f.readAcc(total), f.conv(f.expr(gen.Elt), tyInt)))
	})
	return f.readAcc(total)
}

// foldSumFloat adds floats as sum() does in CPython 3.12 and later, with
// Neumaier's compensation (bltinmodule.c).
func (f *fbuild) foldSumFloat(gen *ast.GeneratorExp) Value {
	zero := &Const{Value: ast.Float(0), Typ: tyF64}
	total := f.accumulate("total", tyF64, zero)
	comp := f.accumulate("compensation", tyF64, zero)
	f.loop(gen, func() {
		x, sum := f.conv(f.expr(gen.Elt), tyF64), f.readAcc(total)
		t := f.val(OpAdd, tyF64, sum, x)
		larger := f.val(OpGe, tyI1, f.fabs(sum), f.fabs(x))
		high := f.val(OpAdd, tyF64, f.val(OpSub, tyF64, sum, t), x)
		low := f.val(OpAdd, tyF64, f.val(OpSub, tyF64, x, t), sum)
		f.assignAcc(comp, f.val(OpAdd, tyF64, f.readAcc(comp), f.val(OpSelect, tyF64, larger, high, low)))
		f.assignAcc(total, t)
	})
	c, sum := f.readAcc(comp), f.readAcc(total)
	finite := f.val(OpEq, tyI1, f.val(OpSub, tyF64, c, c), zero)
	apply := f.val(OpSelect, tyI1, f.val(OpNe, tyI1, c, zero), finite, boolConst(false))
	return f.val(OpSelect, tyF64, apply, f.val(OpAdd, tyF64, sum, c), sum)
}

// fabs is the absolute value of a float, with the sign test of CPython's fabs.
func (f *fbuild) fabs(x Value) Value {
	neg := f.val(OpLt, tyI1, x, &Const{Value: ast.Float(0), Typ: tyF64})
	return f.val(OpSelect, tyF64, neg, f.val(OpNeg, tyF64, x), x)
}

// foldExtremum is min or max: the first item is taken, a later one replaces
// the best when it compares below (min) or above (max), and an empty iterable
// raises ValueError.
func (f *fbuild) foldExtremum(gen *ast.GeneratorExp, item Type, isMin bool) Value {
	best := f.accumulate("best", item, f.undef(item))
	first := f.accumulate("first", tyI1, boolConst(true))
	op, name := OpGt, "max"
	if isMin {
		op, name = OpLt, "min"
	}
	f.loop(gen, func() {
		x, cur := f.expr(gen.Elt), f.readAcc(best)
		better := f.val(op, tyI1, x, cur)
		take := f.val(OpSelect, tyI1, f.readAcc(first), boolConst(true), better)
		f.assignAcc(best, f.val(OpSelect, item, take, x, cur))
		f.assignAcc(first, boolConst(false))
	})
	empty, ok := f.newBlock(), f.newBlock()
	f.branch(f.readAcc(first), empty, ok)
	f.seal(empty)
	f.seal(ok)
	f.start(empty)
	f.raise("ValueError", name+"() iterable argument is empty")
	f.start(ok)
	return f.readAcc(best)
}

func (f *fbuild) accumulate(name string, t Type, init Value) accumulator {
	obj := types.NewVar(0, name, nil, types.LocalVar)
	f.vtypes[obj] = t
	a := accumulator{bkey{obj: obj}}
	f.writeVar(a.key, f.cur, init)
	return a
}

func (f *fbuild) readAcc(a accumulator) Value {
	return f.readVar(a.key, f.cur)
}

func (f *fbuild) assignAcc(a accumulator, v Value) {
	f.writeVar(a.key, f.cur, v)
}

// foldTest is any or all: the loop ends at the first item that decides the
// answer, so the items after it are not computed.
func (f *fbuild) foldTest(gen *ast.GeneratorExp, isAny bool) Value {
	exit := f.newBlock(tyI1)
	f.loop(gen, func() {
		hit, next := f.newBlock(), f.newBlock()
		if isAny {
			f.cond(gen.Elt, hit, next)
		} else {
			f.cond(gen.Elt, next, hit)
		}
		f.seal(hit)
		f.seal(next)
		f.start(hit)
		f.jump(exit, boolConst(isAny))
		f.start(next)
	})
	f.jump(exit, boolConst(!isAny))
	f.merge(exit)
	return exit.Params[0]
}

// loop runs the loops of the generator expression, with body in the innermost
// one; the body evaluates the item.
func (f *fbuild) loop(gen *ast.GeneratorExp, body func()) {
	if sc := f.b.info.Scopes[gen]; sc != nil {
		for _, obj := range cellsOf(f.spec) {
			if obj.Parent() == sc {
				f.newCell(obj)
			}
		}
	}
	f.compLoop(gen.Generators, 0, body)
}
