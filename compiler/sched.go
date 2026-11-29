package compiler

import (
	"slices"

	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/ssa"
)

// plan is the result of scheduling one function: which instructions emit no
// code of their own, which values stay on the operand stack, and which local
// each of the others lives in.
type plan struct {
	f      *ssa.Function
	folded map[*ssa.Instr]*ssa.Instr // newtuple of a print call → the call
	sunk   map[*ssa.Instr]bool       // emitted where its only user is, never stored
	uses   map[ssa.Value]int
	user   map[ssa.Value]*ssa.Instr
	slots  map[ssa.Value]int // block parameters and stored results
	types  []vmtypes.Type    // types of the slots after the parameters

	via     map[*ssa.Instr]ssa.Value  // int conversions only used as container indices → the narrowed value
	virtual map[*ssa.Instr]bool       // unpack whose items are read straight from the sequence
	thrown  map[*ssa.Instr]bool       // jump to a handler that stands for a raise caught in the same function
	views   map[*ssa.Instr]bool       // dict.keys, values and items calls that only an iteration or list() reads
	cursor  map[*ssa.Instr]*ssa.Param // iter → the i32 position it advances
	idx     map[*ssa.Instr]int        // iter → the slot of that position
	handle  map[*ssa.Instr]bool       // iter that is read outside next and current: a coroutine handle, not a pair of locals
}

// sinkable ops cannot raise and have no side effects, so emitting them at the
// use does not reorder anything observable.
var sinkable = map[ssa.Op]bool{
	ssa.OpAdd: true, ssa.OpSub: true, ssa.OpMul: true, ssa.OpNeg: true, ssa.OpNot: true,
	ssa.OpEq: true, ssa.OpNe: true, ssa.OpLt: true, ssa.OpLe: true, ssa.OpGt: true, ssa.OpGe: true,
	ssa.OpSelect: true, ssa.OpConcat: true, ssa.OpI322I64: true, ssa.OpI642I32: true,
	ssa.OpAnd: true, ssa.OpOr: true, ssa.OpXor: true,
}

// readsOnce lists the ops that read each operand exactly once, in operand
// order, so a value left on the stack can feed them.
var readsOnce = map[ssa.Op]bool{
	ssa.OpAdd: true, ssa.OpSub: true, ssa.OpMul: true, ssa.OpNeg: true, ssa.OpNot: true,
	ssa.OpEq: true, ssa.OpNe: true, ssa.OpLt: true, ssa.OpLe: true, ssa.OpGt: true, ssa.OpGe: true,
	ssa.OpSelect: true, ssa.OpConcat: true, ssa.OpFormat: true, ssa.OpI322I64: true, ssa.OpI642I32: true,
	ssa.OpAnd: true, ssa.OpOr: true, ssa.OpXor: true, ssa.OpCall: true,
	ssa.OpStoreGlobal: true, ssa.OpRet: true, ssa.OpBr: true, ssa.OpJump: true,
	ssa.OpAddOvf: true, ssa.OpSubOvf: true, ssa.OpMulOvf: true, ssa.OpNegOvf: true,
}

// foldedArg maps the Source of the externs whose tuple of variadic arguments
// is lowered from its items to the position of that tuple.
var foldedArg = map[string]int{
	"print": 0, "set.union": 1, "set.intersection": 1, "set.difference": 1, "set.update": 1,
}

func schedule(f *ssa.Function) *plan {
	p := &plan{f: f, folded: map[*ssa.Instr]*ssa.Instr{}, sunk: map[*ssa.Instr]bool{},
		uses: map[ssa.Value]int{}, user: map[ssa.Value]*ssa.Instr{}, slots: map[ssa.Value]int{},
		via: map[*ssa.Instr]ssa.Value{}, views: map[*ssa.Instr]bool{}, virtual: map[*ssa.Instr]bool{}, cursor: map[*ssa.Instr]*ssa.Param{}, idx: map[*ssa.Instr]int{}, handle: map[*ssa.Instr]bool{}}
	p.fold()
	p.thrownJumps()
	p.lookThrough()
	for _, b := range f.Blocks {
		for _, in := range b.Instrs {
			if p.elided(in) {
				continue
			}
			for i, v := range p.inputs(in) {
				p.uses[v]++
				p.user[v] = in
				if it, ok := v.(*ssa.Instr); ok && it.Op == ssa.OpIter && !(i == 0 && (in.Op == ssa.OpNext || in.Op == ssa.OpCurrent)) {
					p.handle[it] = true
				}
			}
		}
	}
	for _, b := range f.Blocks {
		for _, in := range b.Instrs {
			if d := p.elided(in); !d && p.canSink(b, in) {
				p.sunk[in] = true
			}
		}
	}
	p.allocate()
	return p
}

// fold marks the tuples of print calls that the compiler lowers from the
// items themselves.
func (p *plan) fold() {
	count := map[*ssa.Instr]int{}
	for _, b := range p.f.Blocks {
		for _, in := range b.Instrs {
			for _, a := range in.Args {
				if t, ok := resolve(a).(*ssa.Instr); ok && t.Op == ssa.OpNewTuple {
					count[t]++
				}
			}
			for _, e := range in.Succs {
				for _, a := range e.Args {
					if t, ok := resolve(a).(*ssa.Instr); ok && t.Op == ssa.OpNewTuple {
						count[t] += 2
					}
				}
			}
		}
	}
	for _, b := range p.f.Blocks {
		for _, in := range b.Instrs {
			if in.Op != ssa.OpCall || in.Callee == nil || in.Callee.Blocks != nil || len(in.Args) == 0 {
				continue
			}
			at, ok := foldedArg[in.Callee.Source]
			if !ok || at >= len(in.Args) {
				continue
			}
			if t, ok := resolve(in.Args[at]).(*ssa.Instr); ok && t.Op == ssa.OpNewTuple && count[t] == 1 {
				p.folded[t] = in
			}
		}
	}
}

// thrownJumps finds the jumps that stand for a raise caught in its own
// function: the builder lowers such a raise to a jump to the handler, which
// the landing block of the handler also jumps to.
func (p *plan) thrownJumps() {
	handlers := map[*ssa.Block]bool{}
	for _, b := range p.f.Blocks {
		if len(b.Instrs) > 0 && b.Instrs[0].Op == ssa.OpLandingPad {
			if last := b.Instrs[len(b.Instrs)-1]; last.Op == ssa.OpJump {
				handlers[last.Succs[0].Block] = true
			}
		}
	}
	for _, b := range p.f.Blocks {
		last := b.Instrs[len(b.Instrs)-1]
		if last.Op == ssa.OpJump && handlers[last.Succs[0].Block] && b.Instrs[0].Op != ssa.OpLandingPad && len(last.Succs[0].Args) > 0 {
			if p.thrown == nil {
				p.thrown = map[*ssa.Instr]bool{}
			}
			p.thrown[last] = true
		}
	}
}

func (p *plan) canSink(b *ssa.Block, d *ssa.Instr) bool {
	if d.Op == ssa.OpNext {
		// next advances its iterator: it may only move to the branch right after it.
		u := p.user[d]
		i := slices.Index(b.Instrs, d)
		return p.uses[d] == 1 && u != nil && u.Op == ssa.OpBr && i+1 < len(b.Instrs) && b.Instrs[i+1] == u
	}
	if !sinkable[d.Op] || !hasValue(d.Typ) || d.Typ.Kind == ssa.KindInt || p.uses[d] != 1 {
		return false
	}
	u := p.user[d]
	if u == nil || !readsOnce[u.Op] || !slices.Contains(b.Instrs, u) || slices.Index(b.Instrs, u) < slices.Index(b.Instrs, d) {
		return false
	}
	switch u.Op {
	case ssa.OpAdd, ssa.OpSub, ssa.OpMul, ssa.OpNeg, ssa.OpEq, ssa.OpNe, ssa.OpLt, ssa.OpLe, ssa.OpGt, ssa.OpGe:
		for _, a := range u.Args {
			if staticType(a).Kind == ssa.KindInt {
				return false
			}
		}
	}
	return true
}

// allocate assigns locals by liveness: a linear scan over the hull of the
// positions where each value is live, so values that never overlap share a
// slot of the same type. Function parameters keep slots 0..n-1.
func (p *plan) allocate() {
	f := p.f
	for i, prm := range f.Params {
		p.slots[prm] = i
	}
	type span struct {
		v      ssa.Value
		lo, hi int
	}
	ids := map[ssa.Value]int{}
	var spans []*span
	track := func(v ssa.Value) {
		if _, ok := ids[v]; ok {
			return
		}
		if _, fixed := p.slots[v]; fixed || !p.stored(v) {
			return
		}
		ids[v] = len(spans)
		spans = append(spans, &span{v: v, lo: 1 << 30, hi: -1})
	}
	for _, b := range f.Blocks {
		for _, prm := range b.Params {
			track(prm)
		}
		for _, in := range b.Instrs {
			track(in)
		}
	}
	n := len(spans)
	words := (n + 63) / 64
	newSet := func() []uint64 { return make([]uint64, words) }
	nb := len(f.Blocks)
	use, def, in, out := make([][]uint64, nb), make([][]uint64, nb), make([][]uint64, nb), make([][]uint64, nb)
	g := 0
	start, end := make([]int, nb), make([]int, nb)
	widen := func(v ssa.Value, pos int) {
		if id, ok := ids[v]; ok {
			s := spans[id]
			s.lo, s.hi = min(s.lo, pos), max(s.hi, pos)
		}
	}
	set := func(s []uint64, v ssa.Value) {
		if id, ok := ids[v]; ok {
			s[id/64] |= 1 << (id % 64)
		}
	}
	has := func(s []uint64, v ssa.Value) bool {
		id, ok := ids[v]
		return ok && s[id/64]&(1<<(id%64)) != 0
	}
	for bi, b := range f.Blocks {
		use[bi], def[bi], in[bi], out[bi] = newSet(), newSet(), newSet(), newSet()
		start[bi] = 4 * g
		for _, prm := range b.Params {
			set(def[bi], prm)
			widen(prm, start[bi])
		}
		for _, ins := range b.Instrs {
			if !p.elided(ins) && !p.sunk[ins] {
				for _, v := range p.reads(ins) {
					if !has(def[bi], v) {
						set(use[bi], v)
					}
					widen(v, 4*g+2)
				}
				set(def[bi], ins)
				widen(ins, 4*g+3)
			}
			g++
		}
		end[bi] = 4*g - 1
	}
	for changed := true; changed; {
		changed = false
		for bi := nb - 1; bi >= 0; bi-- {
			for _, s := range f.Blocks[bi].Succs {
				for w := range out[bi] {
					out[bi][w] |= in[s.Index][w]
				}
			}
			for w := range in[bi] {
				v := use[bi][w] | out[bi][w]&^def[bi][w]
				if v != in[bi][w] {
					in[bi][w], changed = v, true
				}
			}
		}
	}
	for bi := range f.Blocks {
		for id, s := range spans {
			if in[bi][id/64]&(1<<(id%64)) != 0 {
				s.lo, s.hi = min(s.lo, start[bi]), max(s.hi, start[bi])
			}
			if out[bi][id/64]&(1<<(id%64)) != 0 {
				s.lo, s.hi = min(s.lo, end[bi]), max(s.hi, end[bi])
			}
		}
	}
	for _, s := range slices.Clone(spans) {
		if in, ok := s.v.(*ssa.Instr); ok && in.Op == ssa.OpIter && s.hi >= 0 && !p.handle[in] {
			d := &ssa.Param{Typ: ssa.Type{Kind: ssa.KindI32}}
			p.cursor[in] = d
			spans = append(spans, &span{v: d, lo: s.lo, hi: s.hi})
		}
	}
	order := slices.Clone(spans)
	slices.SortStableFunc(order, func(a, b *span) int { return a.lo - b.lo })
	type live struct {
		hi, slot int
		key      string
	}
	var active []live
	free := map[string][]int{}
	next := len(f.Params)
	for _, s := range order {
		if s.hi < 0 {
			continue
		}
		rest := active[:0]
		for _, a := range active {
			if a.hi < s.lo {
				free[a.key] = append(free[a.key], a.slot)
			} else {
				rest = append(rest, a)
			}
		}
		active = rest
		t := p.slotType(s.v)
		key := t.String()
		slot := -1
		if fl := free[key]; len(fl) > 0 {
			slot, free[key] = fl[len(fl)-1], fl[:len(fl)-1]
		} else {
			slot = next
			next++
			p.types = append(p.types, t)
		}
		p.slots[s.v] = slot
		if d, ok := s.v.(*ssa.Param); ok {
			for in, c := range p.cursor {
				if c == d {
					p.idx[in] = slot
				}
			}
		}
		active = append(active, live{s.hi, slot, key})
	}
}

// slotType is the minivm type of the local that holds v: an iterator that
// leaves the function is a coroutine handle.
func (p *plan) slotType(v ssa.Value) vmtypes.Type {
	if in, ok := v.(*ssa.Instr); ok && p.handle[in] {
		return vmtypes.TypeAny()
	}
	return slotType(v)
}

// reads is inputs with each sunk value replaced by what it reads.
func (p *plan) reads(in *ssa.Instr) []ssa.Value {
	var out []ssa.Value
	var expand func(v ssa.Value)
	expand = func(v ssa.Value) {
		if d, ok := v.(*ssa.Instr); ok && p.sunk[d] {
			for _, w := range p.inputs(d) {
				expand(w)
			}
			return
		}
		out = append(out, v)
	}
	for _, v := range p.inputs(in) {
		expand(v)
	}
	return out
}

// inputs lists the values an emitted instruction reads: its operands, with a
// folded tuple replaced by its items, and the arguments of its edges.
func (p *plan) inputs(in *ssa.Instr) []ssa.Value {
	var out []ssa.Value
	for i, a := range in.Args {
		a = resolve(a)
		if t, ok := a.(*ssa.Instr); ok && p.folded[t] == in {
			for _, e := range t.Args {
				out = append(out, resolve(e))
			}
			continue
		}
		out = append(out, p.operand(a, i, in))
	}
	for _, e := range in.Succs {
		for _, a := range e.Args {
			out = append(out, resolve(a))
		}
	}
	if in.Except != nil {
		for _, a := range in.Except.Args {
			out = append(out, resolve(a))
		}
	}
	if t, ok := tableOfWalk(in); ok {
		out = append(out, t)
	}
	return out
}

// operand is the value an instruction reads for its operand i: a conversion
// that is elided and an unpack that is not materialized stand for what they
// read.
func (p *plan) operand(a ssa.Value, i int, in *ssa.Instr) ssa.Value {
	t, ok := a.(*ssa.Instr)
	if !ok {
		return a
	}
	if v, ok := p.via[t]; ok {
		return v
	}
	if p.virtual[t] && i == 0 && in.Op == ssa.OpIndex {
		return resolve(t.Args[0])
	}
	if p.views[t] && i == 0 {
		return resolve(t.Args[0])
	}
	return a
}

// resolve looks through box, which emits nothing: an any slot holds the word
// of the value it boxes.
func resolve(v ssa.Value) ssa.Value {
	for {
		in, ok := v.(*ssa.Instr)
		if !ok || in.Op != ssa.OpBox {
			return v
		}
		v = in.Args[0]
	}
}

// stored reports whether v lives in a local of its own.
func (p *plan) stored(v ssa.Value) bool {
	switch v := v.(type) {
	case *ssa.Instr:
		return !p.elided(v) && !p.sunk[v] && hasValue(v.Typ) && p.uses[v] > 0
	case *ssa.Param:
		return hasValue(v.Typ) && p.uses[v] > 0
	}
	return false
}

func (p *plan) elided(in *ssa.Instr) bool {
	_, folded := p.folded[in]
	_, via := p.via[in]
	_, bare := bareClosure(in)
	return in.Op == ssa.OpBox || folded || via || p.views[in] || bare
}
