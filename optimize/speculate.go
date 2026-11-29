package optimize

import (
	"github.com/siyul-park/spry/ast"
	"github.com/siyul-park/spry/ssa"
)

// spec is the plan to version one loop (ADR 0018).
type spec struct {
	f    *ssa.Function
	l    *specLoop
	idom []int
	// defs holds the values the body defines: its block parameters and results.
	defs map[ssa.Value]bool
	// entry are the edges from outside into the header.
	entry   []*ssa.Edge
	exits   []*specExit
	inV     map[ssa.Value]bool
	sites   []*specSite
	rewrite []liveUse
}

// specLoop is a natural loop: the header dominates every block of the body.
type specLoop struct {
	header *ssa.Block
	body   map[*ssa.Block]bool
	blocks []*ssa.Block // the body in function order
}

// specExit is one edge that leaves the loop and the values defined in the loop
// that the code after it reads.
type specExit struct {
	edge *ssa.Edge
	src  *ssa.Block
	live []ssa.Value
}

// liveUse is a use outside the loop of a value the loop defines, to be read
// through the join block of exit.
type liveUse struct {
	block *ssa.Block
	v     ssa.Value
	exit  *specExit
}

// specSite is an operation of the speculated set: it gets an overflow edge.
type specSite struct {
	in    *ssa.Instr
	block *ssa.Block
	index int
	// rest are the blocks reachable from the operation inside the loop without
	// passing the header, which the overflow exit clones.
	rest []*ssa.Block
}

// Limits of ADR 0018: a loop is speculated only when it and the clones that
// the overflow exits need stay small.
const (
	// maxLoopInstrs is the largest loop body, in instructions.
	maxLoopInstrs = 64
	// maxCloneInstrs bounds what the overflow exits clone: one copy of the
	// rest of the iteration per speculated operation.
	maxCloneInstrs = 512
)

// speculate carries the unbounded ints of innermost loops as i64 with overflow
// exits (ADR 0018). It works on one function at a time and runs after
// intrange, which leaves int the values it cannot bound.
func speculate(p *ssa.Program) error {
	for _, m := range p.Modules {
		for _, f := range m.Functions {
			if len(f.Blocks) > 0 {
				speculateFunc(f)
			}
		}
	}
	return nil
}

// speculateFunc versions every loop of f that qualifies. Each pass of the loop
// reads a fresh analysis because versioning adds blocks; a header is tried
// once, which also keeps the slow loop and the fast copy from being tried
// again.
func speculateFunc(f *ssa.Function) {
	tried := map[*ssa.Block]bool{}
	for {
		f.Renumber()
		l := nextLoop(f, tried)
		if l == nil {
			return
		}
		tried[l.header] = true
		if s := planSpec(f, l); s != nil {
			s.apply()
		}
	}
}

// nextLoop returns the first innermost loop of f whose header has not been
// tried.
func nextLoop(f *ssa.Function, tried map[*ssa.Block]bool) *specLoop {
	loops := findLoops(f)
	for _, l := range loops {
		if tried[l.header] || !innermost(l, loops) {
			continue
		}
		return l
	}
	return nil
}

// findLoops finds the natural loops of f, one per header, by the back edges:
// the edges whose target dominates their source.
func findLoops(f *ssa.Function) []*specLoop {
	idom := f.Dominators()
	dominates := func(a, b int) bool {
		for b != a {
			if b == 0 || idom[b] < 0 {
				return false
			}
			b = idom[b]
		}
		return true
	}
	byHeader := map[*ssa.Block]*specLoop{}
	var loops []*specLoop
	for _, b := range f.Blocks {
		if idom[b.Index] < 0 {
			continue
		}
		for _, s := range b.Succs {
			if !dominates(s.Index, b.Index) {
				continue
			}
			l := byHeader[s]
			if l == nil {
				l = &specLoop{header: s, body: map[*ssa.Block]bool{s: true}}
				byHeader[s] = l
				loops = append(loops, l)
			}
			for stack := []*ssa.Block{b}; len(stack) > 0; {
				x := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if l.body[x] {
					continue
				}
				l.body[x] = true
				stack = append(stack, x.Preds...)
			}
		}
	}
	for _, l := range loops {
		for _, b := range f.Blocks {
			if l.body[b] {
				l.blocks = append(l.blocks, b)
			}
		}
	}
	return loops
}

// innermost reports whether no other loop has its header inside l, which
// leaves the body acyclic once the back edges to the header are cut.
func innermost(l *specLoop, loops []*specLoop) bool {
	for _, m := range loops {
		if m != l && l.body[m.header] {
			return false
		}
	}
	return true
}

// planSpec decides whether l is worth versioning and returns the plan, or nil.
func planSpec(f *ssa.Function, l *specLoop) *spec {
	s := &spec{f: f, l: l, idom: f.Dominators(), defs: map[ssa.Value]bool{}, inV: map[ssa.Value]bool{}}
	if !s.shape() || !s.exitsOK() || !s.chooseSet() || !s.sizeOK() {
		return nil
	}
	return s
}

// shape checks the structure the transformation relies on and collects the
// values the body defines and the edges that enter the loop.
func (s *spec) shape() bool {
	n := 0
	for _, b := range s.l.blocks {
		n += len(b.Instrs)
		for _, p := range b.Params {
			s.defs[p] = true
		}
		for _, in := range b.Instrs {
			if in.Except != nil {
				return false
			}
			if in.Op == ssa.OpLandingPad {
				return false
			}
			s.defs[in] = true
		}
		if b != s.l.header {
			for _, p := range b.Preds {
				if !s.l.body[p] {
					return false
				}
			}
		}
	}
	if n > maxLoopInstrs || s.l.header.Index == 0 {
		return false
	}
	hot := s.reachedHot()
	enteredHot := false
	for _, p := range s.l.header.Preds {
		if s.l.body[p] {
			continue
		}
		for _, e := range edgesOf(p) {
			if e.Block != s.l.header {
				continue
			}
			if last := p.Instrs[len(p.Instrs)-1]; last.Except == e && isChecked(last.Op) {
				continue // the slow loop of an earlier versioning is entered from a check
			}
			s.entry = append(s.entry, e)
			enteredHot = enteredHot || hot[p]
		}
	}
	if !enteredHot {
		return false // entered only through overflow edges: it is the slow loop of one already versioned
	}
	return len(s.entry) > 0
}

// reachedHot returns the blocks the entry block reaches without crossing an
// overflow edge.
func (s *spec) reachedHot() map[*ssa.Block]bool {
	hot := map[*ssa.Block]bool{s.f.Blocks[0]: true}
	for work := []*ssa.Block{s.f.Blocks[0]}; len(work) > 0; {
		b := work[len(work)-1]
		work = work[:len(work)-1]
		last := b.Instrs[len(b.Instrs)-1]
		for _, e := range edgesOf(b) {
			if last.Except == e && isChecked(last.Op) || hot[e.Block] {
				continue
			}
			hot[e.Block] = true
			work = append(work, e.Block)
		}
	}
	return hot
}

// exitsOK collects the exit edges and the values each of them carries out of
// the loop. Code after the loop may read a value the loop defines only through
// an exit whose target has no other way in, where a join block can stand for
// the loop.
func (s *spec) exitsOK() bool {
	for _, b := range s.l.blocks {
		for _, e := range edgesOf(b) {
			if !s.l.body[e.Block] {
				s.exits = append(s.exits, &specExit{edge: e, src: b})
			}
		}
	}
	for _, x := range s.exits {
		if s.dominatesAny(x.edge.Block.Index) {
			return false
		}
	}
	for _, b := range s.f.Blocks {
		if s.l.body[b] {
			continue
		}
		ok := true
		visit := func(v ssa.Value) {
			if s.defs[v] && !s.attribute(b, v) {
				ok = false
			}
		}
		for _, in := range b.Instrs {
			for _, a := range in.Args {
				visit(a)
			}
		}
		for _, e := range edgesOf(b) {
			for _, a := range e.Args {
				visit(a)
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

// dominatesAny reports whether block d dominates a block of the loop.
func (s *spec) dominatesAny(d int) bool {
	for _, b := range s.l.blocks {
		if s.dom(d, b.Index) {
			return true
		}
	}
	return false
}

// attribute records that block b outside the loop reads v, which the loop
// defines, and assigns the read to the exit it comes through: one whose target
// has a single predecessor and dominates b, and whose source the definition of
// v dominates. It reports false when there is none.
func (s *spec) attribute(b *ssa.Block, v ssa.Value) bool {
	def := s.defBlock(v)
	for _, x := range s.exits {
		t := x.edge.Block
		if len(t.Preds) != 1 || !s.dom(t.Index, b.Index) || !s.dom(def.Index, x.src.Index) {
			continue
		}
		for _, w := range x.live {
			if w == v {
				s.rewrite = append(s.rewrite, liveUse{b, v, x})
				return true
			}
		}
		x.live = append(x.live, v)
		s.rewrite = append(s.rewrite, liveUse{b, v, x})
		return true
	}
	return false
}

func (s *spec) dom(a, b int) bool {
	for b != a {
		if b == 0 || s.idom[b] < 0 {
			return false
		}
		b = s.idom[b]
	}
	return true
}

// defBlock is the block of the loop that defines v.
func (s *spec) defBlock(v ssa.Value) *ssa.Block {
	for _, b := range s.l.blocks {
		for _, p := range b.Params {
			if ssa.Value(p) == v {
				return b
			}
		}
		for _, in := range b.Instrs {
			if ssa.Value(in) == v {
				return b
			}
		}
	}
	return nil
}

// chooseSet computes the speculated set V: the greatest set of int block
// parameters and add, sub, mul and neg results of the loop that stay closed
// under one rule: an operand, or an argument of a parameter, is in V or a leaf.
// Only what flows into a loop-carried parameter is kept. It reports whether
// anything worth versioning is left.
func (s *spec) chooseSet() bool {
	var cands []ssa.Value
	for _, b := range s.l.blocks {
		for _, p := range b.Params {
			if isWord(p.Typ) {
				cands = append(cands, p)
				s.inV[p] = true
			}
		}
		for _, in := range b.Instrs {
			if checkable(in.Op) && isWord(in.Typ) {
				cands = append(cands, in)
				s.inV[in] = true
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for _, c := range cands {
			if s.inV[c] && !s.closed(c) {
				delete(s.inV, c)
				changed = true
			}
		}
	}
	s.keepFlowing()
	hasParam, hasOp := false, false
	for _, c := range cands {
		if !s.inV[c] {
			continue
		}
		if _, ok := c.(*ssa.Param); ok {
			hasParam = true
		} else {
			hasOp = true
		}
	}
	return hasParam && hasOp
}

// closed reports whether every operand of c, or argument bound to it, is in V
// or a leaf.
func (s *spec) closed(c ssa.Value) bool {
	switch c := c.(type) {
	case *ssa.Instr:
		for _, a := range c.Args {
			if !s.inV[a] && !s.leaf(a) {
				return false
			}
		}
	case *ssa.Param:
		b := s.blockOf(c)
		k := paramIndex(b, c)
		for _, p := range b.Preds {
			for _, e := range edgesOf(p) {
				if e.Block != b {
					continue
				}
				a := e.Args[k]
				if s.l.body[p] && !s.inV[a] && !s.leaf(a) || !s.l.body[p] && !s.entryOK(a) {
					return false
				}
			}
		}
	}
	return true
}

// keepFlowing narrows V to the values that flow into a parameter of V, through
// operations of V: an operation nothing loop-carried depends on stays an int
// operation, which is as cheap as it was.
func (s *spec) keepFlowing() {
	keep := map[ssa.Value]bool{}
	var mark func(v ssa.Value)
	mark = func(v ssa.Value) {
		if !s.inV[v] || keep[v] {
			return
		}
		keep[v] = true
		switch v := v.(type) {
		case *ssa.Instr:
			for _, a := range v.Args {
				mark(a)
			}
		case *ssa.Param:
			b := s.blockOf(v)
			k := paramIndex(b, v)
			for _, p := range b.Preds {
				if !s.l.body[p] {
					continue
				}
				for _, e := range edgesOf(p) {
					if e.Block == b {
						mark(e.Args[k])
					}
				}
			}
		}
	}
	for v := range s.inV {
		if _, ok := v.(*ssa.Param); ok {
			mark(v)
		}
	}
	for v := range s.inV {
		if !keep[v] {
			delete(s.inV, v)
		}
	}
}

// leaf reports whether v is an int that is an i64 without a test inside the
// loop: a constant that fits, the int of a narrowed value, or an int defined
// before the loop, which the preheader checks once.
func (s *spec) leaf(v ssa.Value) bool {
	switch v := v.(type) {
	case *ssa.Const:
		return fitsI64(v)
	case *ssa.Instr:
		if v.Op == ssa.OpI642Int || v.Op == ssa.OpI322Int {
			return true
		}
	}
	return isWord(ssa.TypeOf(v)) && !s.defs[v]
}

// entryOK reports whether v may enter a loop-carried parameter of V from
// outside the loop.
func (s *spec) entryOK(v ssa.Value) bool {
	if c, ok := v.(*ssa.Const); ok {
		return fitsI64(c)
	}
	return isWord(ssa.TypeOf(v))
}

func fitsI64(c *ssa.Const) bool {
	if c.Undef {
		return true
	}
	n, ok := c.Value.(ast.Int)
	return ok && n.N != nil && n.N.IsInt64() && isWord(c.Typ)
}

// isWord reports whether t is int, the representation that speculation
// replaces.
func isWord(t ssa.Type) bool {
	return t.Kind == ssa.KindInt && !t.Nullable
}

// blockOf returns the loop block whose parameter p is.
func (s *spec) blockOf(p *ssa.Param) *ssa.Block {
	for _, b := range s.l.blocks {
		for _, q := range b.Params {
			if q == p {
				return b
			}
		}
	}
	return nil
}

// sizeOK collects the operations of V in program order, the part of the
// iteration after each, and checks the budget for what is cloned.
func (s *spec) sizeOK() bool {
	cost := 0
	for _, b := range s.l.blocks {
		for i, in := range b.Instrs {
			if !s.inV[in] {
				continue
			}
			site := &specSite{in: in, block: b, index: i}
			rest, ok := s.restOf(site)
			if !ok {
				return false
			}
			site.rest = rest
			cost += len(b.Instrs) - i - 1
			for _, r := range rest {
				cost += len(r.Instrs)
			}
			s.sites = append(s.sites, site)
		}
	}
	return cost <= maxCloneInstrs
}

// restOf returns the blocks of the loop reachable from the end of site's block
// without passing the header. The loop body is acyclic, so site's block is not
// among them.
func (s *spec) restOf(site *specSite) ([]*ssa.Block, bool) {
	seen := map[*ssa.Block]bool{}
	var out []*ssa.Block
	var visit func(b *ssa.Block) bool
	visit = func(b *ssa.Block) bool {
		if b == site.block {
			return false
		}
		if seen[b] || b == s.l.header || !s.l.body[b] {
			return true
		}
		seen[b] = true
		out = append(out, b)
		for _, e := range edgesOf(b) {
			if !visit(e.Block) {
				return false
			}
		}
		return true
	}
	for _, e := range edgesOf(site.block) {
		if !visit(e.Block) {
			return nil, false
		}
	}
	// function order keeps the clones in the order of the originals.
	var ordered []*ssa.Block
	for _, b := range s.l.blocks {
		if seen[b] {
			ordered = append(ordered, b)
		}
	}
	return ordered, true
}

// checkable reports whether op has a checked form on i64.
func checkable(op ssa.Op) bool {
	switch op {
	case ssa.OpAdd, ssa.OpSub, ssa.OpMul, ssa.OpNeg:
		return true
	}
	return false
}

func paramIndex(b *ssa.Block, p *ssa.Param) int {
	for i, q := range b.Params {
		if q == p {
			return i
		}
	}
	return -1
}
