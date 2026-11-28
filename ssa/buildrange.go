package ssa

import (
	"math/big"

	"github.com/siyul-park/spry/ast"
	"github.com/siyul-park/spry/types"
)

// counter is a counted loop over range(...): the header block takes the
// induction variable, tests it against stop, and the latch adds the step.
type counter struct {
	// cur is the induction variable, the item of the current iteration.
	cur Value
	// next is the latch, where an iteration ends and continue goes.
	next *Block
	// done is where the loop ends when the test fails.
	done *Block

	head *Block
	step Value
}

// rangeLoop lowers the iterable of a loop as a counted loop if it is a call of
// the builtin range with one to three int arguments, and starts its body. The
// arguments are evaluated once, in order, before the loop. A step of 0 raises
// ValueError where range is called, and the loop is not built.
func (f *fbuild) rangeLoop(iter ast.Expr) (*counter, bool) {
	args, ok := f.rangeArgs(iter)
	if !ok {
		return nil, false
	}
	start, stop, step := f.rangeOperands(args)
	if !f.alive() {
		return &counter{done: f.newBlock()}, true
	}
	dir := stepDirection(step)
	if dir == 0 {
		if _, isConst := step.(*Const); isConst {
			f.raise("ValueError", "range() arg 3 must not be zero")
			return &counter{done: f.newBlock()}, true
		}
		f.rejectZeroStep(step)
	}
	c := &counter{head: f.newBlock(tyInt), step: step}
	body := f.newBlock()
	c.next, c.done = f.newBlock(), f.newBlock()
	c.cur = c.head.Params[0]
	test := f.rangeTest(c, dir, start, stop)
	f.branch(test, body, c.done)
	f.seal(body)
	f.seal(c.done)
	f.start(body)
	return c, true
}

// rangeTest jumps to the header of c with start and builds its condition: the
// induction variable is below stop for a positive step, above it for a
// negative one, and either as the sign of a step known at run time says.
func (f *fbuild) rangeTest(c *counter, dir int, start, stop Value) Value {
	var up Value
	if dir == 0 {
		up = f.val(OpGt, tyI1, c.step, intConst(0))
	}
	f.jump(c.head, start)
	f.start(c.head)
	switch {
	case dir > 0:
		return f.val(OpLt, tyI1, c.cur, stop)
	case dir < 0:
		return f.val(OpGt, tyI1, c.cur, stop)
	}
	lt, gt := f.val(OpLt, tyI1, c.cur, stop), f.val(OpGt, tyI1, c.cur, stop)
	return f.val(OpSelect, tyI1, up, lt, gt)
}

// rangeOperands evaluates start, stop and step in source order; the omitted
// ones are 0 and 1. A constant step is not an instruction.
func (f *fbuild) rangeOperands(args []ast.Expr) (start, stop, step Value) {
	start, step = intConst(0), intConst(1)
	if len(args) == 1 {
		return start, f.expr(args[0]), step
	}
	start, stop = f.expr(args[0]), f.expr(args[1])
	if len(args) == 3 {
		if c, ok := f.constExpr(args[2]); ok {
			return start, stop, c
		}
		step = f.expr(args[2])
	}
	return start, stop, step
}

// rejectZeroStep raises ValueError if a step known only at run time is 0.
func (f *fbuild) rejectZeroStep(step Value) {
	bad, ok := f.newBlock(), f.newBlock()
	f.branch(f.val(OpEq, tyI1, step, intConst(0)), bad, ok)
	f.seal(bad)
	f.seal(ok)
	f.start(bad)
	f.raise("ValueError", "range() arg 3 must not be zero")
	f.start(ok)
}

// rangeArgs returns the arguments of iter if it calls the builtin range with
// one to three arguments of type int.
func (f *fbuild) rangeArgs(iter ast.Expr) ([]ast.Expr, bool) {
	e, ok := iter.(*ast.Call)
	if !ok || len(e.Keywords) > 0 || len(e.Args) < 1 || len(e.Args) > 3 {
		return nil, false
	}
	if n, ok := e.Func.(*ast.Name); !ok || n.ID != "range" || f.b.info.Defined[n] == types.Undefined || f.b.info.Defined[n] == types.MaybeDefined {
		return nil, false
	}
	c := f.spec.Calls[e]
	if c == nil || c.Target != nil || c.Func == nil || c.Func.Module().Name() != "builtins" || (c.Slot != "__new__" && c.Slot != "__init__") {
		return nil, false
	}
	if f.irType(e).Kind != KindIter {
		return nil, false
	}
	for _, a := range e.Args {
		if _, star := a.(*ast.Starred); star || !f.irType(a).same(tyInt) {
			return nil, false
		}
	}
	return e.Args, true
}

// finish ends the body of a counted loop: the iteration goes on at the latch,
// which adds the step and tests again.
func (c *counter) finish(f *fbuild) {
	if c.head == nil {
		return
	}
	f.jump(c.next)
	f.merge(c.next)
	if f.alive() {
		f.jump(c.head, f.val(OpAdd, tyInt, c.cur, c.step))
	}
	f.seal(c.head)
}

// stepDirection is the sign of a constant step, or 0 if it is not constant.
func stepDirection(step Value) int {
	if c, ok := step.(*Const); ok {
		if n, ok := c.Value.(ast.Int); ok && n.N != nil {
			return n.N.Cmp(big.NewInt(0))
		}
	}
	return 0
}
