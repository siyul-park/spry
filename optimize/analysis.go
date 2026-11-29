package optimize

import (
	"slices"

	"github.com/siyul-park/spry/ast"
	"github.com/siyul-park/spry/ssa"
)

// analysis is the interval of every int value of one function. A value that
// carries a fact (a branch on i < n) is read through the facts of the block
// that uses it.
type analysis struct {
	fn    *ssa.Function
	idom  []int
	facts [][]fact
	in    [][]arrival
	rpo   []*ssa.Block
	val   map[ssa.Value]interval
	grew  map[ssa.Value]int
	// def is the block that defines each block parameter and instruction.
	def map[ssa.Value]int
}

// fact says that cond is truth wherever the block that owns it runs: a
// block with one predecessor ending in br learns the branch it was taken by.
type fact struct {
	cond  *ssa.Instr
	truth bool
	// x and y are the operands of cond when the fact was learned. The rewrite
	// replaces the operands of an instruction with conversions while it
	// still reads the facts of the blocks it has not reached, so a fact must
	// not read them from cond.
	x, y ssa.Value
}

// arrival is an edge into a block, taken from block from.
type arrival struct {
	from int
	edge *ssa.Edge
}

// loop is a counted loop as the builder lowers range(): header holds the
// induction variable and compares it with stop, and the preheader jumps to it
// with the start value.
type loop struct {
	pre   *ssa.Block
	cmp   *ssa.Instr
	start ssa.Value
}

const (
	// widenAfter is the number of times an interval may grow before its
	// moving bounds jump to unbounded.
	widenAfter = 3
	// descendRounds bounds the passes that tighten widened intervals.
	descendRounds = 8
)

// analyze solves the intervals of the int values of f: ascending with
// widening at the values that keep growing (loop headers), then descending to
// tighten what the widening gave up, then ascending once more so that the
// result is a fixed point whatever the descent did.
func analyze(f *ssa.Function) *analysis {
	a := &analysis{
		fn:    f,
		idom:  f.Dominators(),
		facts: make([][]fact, len(f.Blocks)),
		in:    make([][]arrival, len(f.Blocks)),
		val:   map[ssa.Value]interval{},
		grew:  map[ssa.Value]int{},
		def:   map[ssa.Value]int{},
	}
	a.order()
	for _, b := range f.Blocks {
		for _, e := range edgesOf(b) {
			a.in[e.Block.Index] = append(a.in[e.Block.Index], arrival{from: b.Index, edge: e})
		}
		for _, p := range b.Params {
			a.def[p] = b.Index
			if isInt(p.Typ) {
				a.val[p] = bottom
			}
		}
		for _, in := range b.Instrs {
			a.def[in] = b.Index
			if isInt(in.Typ) {
				a.val[in] = bottom
			}
		}
	}
	done := make([]bool, len(f.Blocks))
	for i := range f.Blocks {
		a.learn(i, done)
	}
	a.ascend()
	for range descendRounds {
		if !a.descend() {
			break
		}
	}
	a.ascend()
	return a
}

// order sets rpo to the blocks of the function in reverse postorder.
func (a *analysis) order() {
	seen := make([]bool, len(a.fn.Blocks))
	var post []*ssa.Block
	var visit func(*ssa.Block)
	visit = func(b *ssa.Block) {
		seen[b.Index] = true
		for _, s := range b.Succs {
			if !seen[s.Index] {
				visit(s)
			}
		}
		post = append(post, b)
	}
	visit(a.fn.Blocks[0])
	slices.Reverse(post)
	a.rpo = post
}

// learn records the facts of block i: those of its immediate dominator, and
// the branch that led to it when that branch is its only way in.
func (a *analysis) learn(i int, done []bool) {
	if done[i] {
		return
	}
	done[i] = true
	if i == 0 || a.idom[i] < 0 {
		return
	}
	a.learn(a.idom[i], done)
	a.facts[i] = slices.Clone(a.facts[a.idom[i]])
	if f, ok := a.branchFact(a.fn.Blocks[i]); ok {
		a.facts[i] = append(a.facts[i], f)
	}
}

func (a *analysis) branchFact(b *ssa.Block) (fact, bool) {
	if len(b.Preds) != 1 {
		return fact{}, false
	}
	p := b.Preds[0]
	br := p.Instrs[len(p.Instrs)-1]
	if br.Op != ssa.OpBr || br.Succs[0].Block == br.Succs[1].Block {
		return fact{}, false
	}
	cond, ok := br.Args[0].(*ssa.Instr)
	truth := br.Succs[0].Block == b
	for ok && cond.Op == ssa.OpNot {
		cond, ok = cond.Args[0].(*ssa.Instr)
		truth = !truth
	}
	if !ok {
		return fact{}, false
	}
	f := fact{cond: cond, truth: truth}
	if len(cond.Args) == 2 {
		f.x, f.y = cond.Args[0], cond.Args[1]
	}
	return f, true
}

func (a *analysis) ascend() {
	for changed := true; changed; {
		changed = false
		for _, b := range a.rpo {
			for k, p := range b.Params {
				if _, ok := a.val[p]; ok {
					changed = a.raise(p, a.arrivals(b, k)) || changed
				}
			}
			for _, in := range b.Instrs {
				if _, ok := a.val[in]; ok {
					changed = a.raise(in, a.eval(in, b.Index)) || changed
				}
			}
		}
	}
}

// descend recomputes every interval from the current ones and keeps the
// smaller; it reports whether anything shrank.
func (a *analysis) descend() bool {
	changed := false
	for _, b := range a.rpo {
		for k, p := range b.Params {
			if old, ok := a.val[p]; ok {
				changed = a.lower(p, old, a.arrivals(b, k)) || changed
			}
		}
		for _, in := range b.Instrs {
			if old, ok := a.val[in]; ok {
				changed = a.lower(in, old, a.eval(in, b.Index)) || changed
			}
		}
	}
	return changed
}

// raise joins n into the interval of v and reports whether it grew.
func (a *analysis) raise(v ssa.Value, n interval) bool {
	old := a.val[v]
	merged := old.join(n)
	if merged.equal(old) {
		return false
	}
	if a.grew[v]++; a.grew[v] > widenAfter {
		merged = old.widen(merged)
	}
	a.val[v] = merged
	return true
}

func (a *analysis) lower(v ssa.Value, old, n interval) bool {
	next := old.meet(n)
	if next.equal(old) {
		return false
	}
	a.val[v] = next
	return true
}

// arrivals joins what the incoming edges pass for parameter k of b.
func (a *analysis) arrivals(b *ssa.Block, k int) interval {
	out := bottom
	for _, e := range a.in[b.Index] {
		out = out.join(a.at(e.edge.Args[k], e.from))
	}
	return out
}

// eval is the interval of the result of in, an instruction of block b, over
// the intervals of its operands.
func (a *analysis) eval(in *ssa.Instr, b int) interval {
	arg := func(i int) interval { return a.at(in.Args[i], b) }
	switch in.Op {
	case ssa.OpAdd:
		return arg(0).add(arg(1))
	case ssa.OpSub:
		return arg(0).sub(arg(1))
	case ssa.OpMul:
		return arg(0).mul(arg(1))
	case ssa.OpFloorDiv:
		return arg(0).floorDiv(arg(1))
	case ssa.OpMod:
		return arg(0).mod(arg(1))
	case ssa.OpAnd:
		return arg(0).and(arg(1))
	case ssa.OpOr:
		return arg(0).or(arg(1))
	case ssa.OpXor:
		return arg(0).xor(arg(1))
	case ssa.OpLShift:
		return arg(0).shl(arg(1))
	case ssa.OpRShift:
		return arg(0).shr(arg(1))
	case ssa.OpNeg:
		return arg(0).neg()
	case ssa.OpInvert:
		return arg(0).invert()
	case ssa.OpClampI64:
		return arg(0).clamp()
	case ssa.OpSelect:
		return arg(1).join(arg(2))
	case ssa.OpLen:
		return lenRange()
	case ssa.OpCall:
		if isOrd(in.Callee) {
			return runeRange()
		}
	}
	return interval{}
}

// at is the interval of v where block b uses it.
func (a *analysis) at(v ssa.Value, b int) interval {
	iv := a.base(v)
	for _, f := range a.facts[b] {
		iv = iv.meet(a.refine(v, f))
	}
	return iv
}

// refine is what fact f says about v.
func (a *analysis) refine(v ssa.Value, f fact) interval {
	c := f.cond
	if !comparison(c.Op) || f.x == nil || !isInt(ssa.TypeOf(f.x)) || !isInt(ssa.TypeOf(f.y)) {
		return interval{}
	}
	op, x, y := c.Op, f.x, f.y
	if v == y && v != x {
		op, x, y = swapped(op), y, x
	}
	if v != x {
		return interval{}
	}
	o := a.base(y)
	if o.none {
		return interval{}
	}
	switch {
	case op == ssa.OpLt && f.truth, op == ssa.OpGe && !f.truth:
		return o.below()
	case op == ssa.OpLe && f.truth, op == ssa.OpGt && !f.truth:
		return o.atMost()
	case op == ssa.OpGt && f.truth, op == ssa.OpLe && !f.truth:
		return o.above()
	case op == ssa.OpGe && f.truth, op == ssa.OpLt && !f.truth:
		return o.atLeast()
	case op == ssa.OpEq && f.truth, op == ssa.OpNe && !f.truth:
		return o
	}
	return interval{}
}

func (a *analysis) base(v ssa.Value) interval {
	if c, ok := v.(*ssa.Const); ok {
		return constInterval(c)
	}
	if iv, ok := a.val[v]; ok {
		return iv
	}
	return interval{}
}

// countedLoop recognizes the loop that h heads: two predecessors, the one
// dominated by h stepping the first parameter by a constant, and a header of
// one comparison and a branch on it.
func (a *analysis) countedLoop(h *ssa.Block) (loop, bool) {
	if len(h.Params) == 0 || len(h.Preds) != 2 || len(h.Instrs) != 2 || !isInt(h.Params[0].Typ) {
		return loop{}, false
	}
	pre, back := h.Preds[0], h.Preds[1]
	if a.dominates(h.Index, pre.Index) {
		pre, back = back, pre
	}
	cmp, br := h.Instrs[0], h.Instrs[1]
	jumpIn, jumpBack := pre.Instrs[len(pre.Instrs)-1], back.Instrs[len(back.Instrs)-1]
	switch {
	case !a.dominates(h.Index, back.Index) || a.dominates(h.Index, pre.Index),
		jumpIn.Op != ssa.OpJump || jumpBack.Op != ssa.OpJump,
		cmp.Op != ssa.OpLt && cmp.Op != ssa.OpGt || cmp.Args[0] != ssa.Value(h.Params[0]),
		br.Op != ssa.OpBr || br.Args[0] != ssa.Value(cmp):
		return loop{}, false
	}
	next, ok := jumpBack.Succs[0].Args[0].(*ssa.Instr)
	if !ok || next.Op != ssa.OpAdd || next.Args[0] != ssa.Value(h.Params[0]) || !stepFits(next.Args[1], cmp.Op) {
		return loop{}, false
	}
	return loop{pre: pre, cmp: cmp, start: jumpIn.Succs[0].Args[0]}, true
}

// available reports whether v has its value before block b runs at all: a
// constant, a parameter of the function, or a value defined in a block that
// dominates b.
func (a *analysis) available(v ssa.Value, b int) bool {
	d, ok := a.def[v]
	return !ok || a.dominates(d, b)
}

// dominates reports whether block x dominates block y.
func (a *analysis) dominates(x, y int) bool {
	for y != x {
		if y == 0 || a.idom[y] < 0 {
			return false
		}
		y = a.idom[y]
	}
	return true
}

func constInterval(c *ssa.Const) interval {
	if c.Undef {
		return bottom
	}
	if n, ok := c.Value.(ast.Int); ok && n.N != nil {
		return point(n.N)
	}
	return interval{}
}

func isOrd(f *ssa.Function) bool {
	return f != nil && f.Name == "ord" && f.Module != nil && f.Module.Name == "builtins"
}

// stepFits reports whether v is a constant step of the direction that cmp
// loops in (positive for lt, negative for gt) and at most maxStep (4) in size.
func stepFits(v ssa.Value, cmp ssa.Op) bool {
	c, ok := v.(*ssa.Const)
	if !ok || c.Undef {
		return false
	}
	n, ok := c.Value.(ast.Int)
	if !ok || n.N == nil || !stepOK(n.N) {
		return false
	}
	return n.N.Sign() == map[ssa.Op]int{ssa.OpLt: 1, ssa.OpGt: -1}[cmp]
}

// edgesOf returns the edges that leave b.
func edgesOf(b *ssa.Block) []*ssa.Edge {
	return instrEdges(b.Instrs[len(b.Instrs)-1])
}

// instrEdges returns the edges of the instruction in, which ends its block.
func instrEdges(in *ssa.Instr) []*ssa.Edge {
	var out []*ssa.Edge
	for i := range in.Succs {
		out = append(out, &in.Succs[i])
	}
	if in.Except != nil {
		out = append(out, in.Except)
	}
	return out
}

func isInt(t ssa.Type) bool {
	return !t.Nullable && (t.Kind == ssa.KindInt || t.Kind == ssa.KindI32 || t.Kind == ssa.KindI64)
}

func comparison(op ssa.Op) bool {
	switch op {
	case ssa.OpEq, ssa.OpNe, ssa.OpLt, ssa.OpLe, ssa.OpGt, ssa.OpGe:
		return true
	}
	return false
}

// swapped is the comparison that holds with its operands exchanged.
func swapped(op ssa.Op) ssa.Op {
	switch op {
	case ssa.OpLt:
		return ssa.OpGt
	case ssa.OpLe:
		return ssa.OpGe
	case ssa.OpGt:
		return ssa.OpLt
	case ssa.OpGe:
		return ssa.OpLe
	}
	return op
}
