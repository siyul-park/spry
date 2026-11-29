package optimize

import "github.com/siyul-park/spry/ssa"

// overflowExits gives each checked operation of the fast copy its overflow
// block. The block converts what the iteration holds to ints, recomputes the
// operation on ints and enters a clone of the rest of the iteration, which
// runs on ints and joins the slow loop at its header.
func (v *versioner) overflowExits() {
	for _, fs := range v.fsites {
		site := fs.site
		o := &ssa.Block{}
		v.cur = &piece{block: o, conv: map[convKey]ssa.Value{}}
		ints := make([]ssa.Value, len(site.in.Args))
		for i, a := range site.in.Args {
			ints[i] = v.intOf(a)
		}
		r := &ssa.Instr{Op: site.in.Op, Typ: site.in.Typ, Args: ints, Pos: site.in.Pos, End: site.in.End, Var: site.in.Var}
		v.cur.out = append(v.cur.out, r)
		free := v.freeValues(site)
		entry := v.cloneRest(site, free)
		args := make([]ssa.Value, len(free))
		for i, w := range free {
			if w == ssa.Value(site.in) {
				args[i] = r
			} else {
				args[i] = v.intOf(w)
			}
		}
		v.cur.out = append(v.cur.out, &ssa.Instr{Op: ssa.OpJump, Succs: []ssa.Edge{{Block: entry, Args: args}}})
		o.Instrs = v.cur.out
		fs.in.Except.Block = o
		v.cold = append(append(v.cold, o), entry)
		v.cold = append(v.cold, v.restClones[site]...)
	}
}

// intOf is a as an int in an overflow block. The int of a narrowed value is
// made again there from the narrowed value, so that the fast copy does not
// keep it for the sake of the exit.
func (v *versioner) intOf(a ssa.Value) ssa.Value {
	if in, ok := a.(*ssa.Instr); ok && (in.Op == ssa.OpI642Int || in.Op == ssa.OpI322Int) {
		return v.convert(in.Op, v.mapped(in.Args[0]), typeInt)
	}
	return v.read(a)
}

// freeValues are the values of the loop that the rest of the iteration after
// site reads and does not define, the result of site first: the clone of the
// rest takes them as parameters, because the path into it does not run what
// defined them.
func (v *versioner) freeValues(site *specSite) []ssa.Value {
	defined := map[ssa.Value]bool{}
	tail := site.block.Instrs[site.index+1:]
	for _, in := range tail {
		defined[in] = true
	}
	for _, b := range site.rest {
		for _, p := range b.Params {
			defined[p] = true
		}
		for _, in := range b.Instrs {
			defined[in] = true
		}
	}
	free := []ssa.Value{site.in}
	seen := map[ssa.Value]bool{site.in: true}
	note := func(a ssa.Value) {
		if v.defs[a] && !defined[a] && !seen[a] {
			seen[a] = true
			free = append(free, a)
		}
	}
	visit := func(ins []*ssa.Instr) {
		for _, in := range ins {
			for _, a := range in.Args {
				note(a)
			}
			for _, e := range instrEdges(in) {
				for _, a := range e.Args {
					note(a)
				}
			}
		}
	}
	visit(tail)
	for _, b := range site.rest {
		visit(b.Instrs)
	}
	return free
}

// cloneRest clones what follows site in its iteration, which is the tail of
// its block and the blocks reachable from it, on ints. The clone's entry
// block takes free as parameters; it leaves the loop through the join blocks
// and returns to the header of the slow loop.
func (v *versioner) cloneRest(site *specSite, free []ssa.Value) *ssa.Block {
	fm := map[ssa.Value]ssa.Value{}
	entry := &ssa.Block{}
	for _, w := range free {
		p := v.param(ssa.TypeOf(w), "")
		entry.Params = append(entry.Params, p)
		fm[w] = p
	}
	clones := map[*ssa.Block]*ssa.Block{}
	for _, b := range site.rest {
		c := &ssa.Block{}
		clones[b] = c
		for _, p := range b.Params {
			np := v.param(p.Typ, p.Var)
			c.Params = append(c.Params, np)
			fm[p] = np
		}
		for _, in := range b.Instrs {
			fm[in] = copyInstr(in)
		}
	}
	tail := site.block.Instrs[site.index+1:]
	for _, in := range tail {
		fm[in] = copyInstr(in)
	}
	pick := func(a ssa.Value) ssa.Value {
		if m, ok := fm[a]; ok {
			return m
		}
		return a
	}
	fill := func(dst *ssa.Block, ins []*ssa.Instr) {
		for _, in := range ins {
			c := fm[in].(*ssa.Instr)
			for _, a := range in.Args {
				c.Args = append(c.Args, pick(a))
			}
			for _, e := range in.Succs {
				ne := ssa.Edge{Block: e.Block, Args: make([]ssa.Value, len(e.Args))}
				if t, ok := clones[e.Block]; ok {
					ne.Block = t
				}
				for i, a := range e.Args {
					ne.Args[i] = pick(a)
				}
				c.Succs = append(c.Succs, ne)
			}
			dst.Instrs = append(dst.Instrs, c)
		}
	}
	fill(entry, tail)
	var rest []*ssa.Block
	for _, b := range site.rest {
		fill(clones[b], b.Instrs)
		rest = append(rest, clones[b])
	}
	v.restClones[site] = rest
	return entry
}

// preheader puts the checks of the entry in front of the fast copy. Every
// edge that entered the loop enters the preheader, whose first block takes the
// arguments of the header; each check leaves for the slow loop when its int is
// not an i64 word, and the last block enters the fast copy.
func (v *versioner) preheader() {
	h := v.l.header
	first := &ssa.Block{}
	for _, p := range h.Params {
		first.Params = append(first.Params, v.param(p.Typ, p.Var))
	}
	var entryArgs []ssa.Value
	if len(v.entry) == 1 {
		entryArgs = append(entryArgs, v.entry[0].Args...)
	}
	v.cur = &piece{block: first, conv: map[convKey]ssa.Value{}}
	args := make([]ssa.Value, len(h.Params))
	for i, p := range h.Params {
		args[i] = first.Params[i]
		if !v.inV[p] {
			continue
		}
		var src ssa.Value = first.Params[i]
		if entryArgs != nil {
			src = entryArgs[i]
		}
		args[i] = v.asI64(src)
	}
	for _, e := range v.entry {
		e.Block = first
	}
	slow := make([]ssa.Value, len(first.Params))
	for i, p := range first.Params {
		slow[i] = p
	}
	blk := first
	for _, c := range v.checks {
		next := &ssa.Block{}
		c.Succs = []ssa.Edge{{Block: next}}
		c.Except = &ssa.Edge{Block: h, Args: slow}
		blk.Instrs = append(blk.Instrs, c)
		v.pre = append(v.pre, blk)
		blk = next
	}
	blk.Instrs = append(append(blk.Instrs, v.cur.out...), &ssa.Instr{Op: ssa.OpJump, Succs: []ssa.Edge{{Block: v.fast[h], Args: args}}})
	v.pre = append(v.pre, blk)
}

// finish puts the new blocks in the function: the preheader and the fast copy
// where the loop was, the original loop after them as the slow loop, and the
// overflow blocks at the end. It removes the conversions the fast copy does not
// read.
func (v *versioner) finish() {
	orig := v.f.Blocks
	at := len(orig)
	for _, b := range v.l.blocks {
		at = min(at, b.Index)
	}
	var out []*ssa.Block
	out = append(out, orig[:at]...)
	out = append(out, v.pre...)
	for _, b := range v.l.blocks {
		out = append(out, v.fast[b])
		out = append(out, v.cont[b]...)
	}
	out = append(out, v.stubs...)
	for _, x := range v.exits {
		out = append(out, v.joins[x])
	}
	out = append(out, orig[at:]...)
	out = append(out, v.cold...)
	v.f.Blocks = out
	v.dce()
	v.f.Renumber()
}

// dce removes the instructions the fast copy made that nothing reads, until
// none is left.
func (v *versioner) dce() {
	made := map[*ssa.Instr]bool{}
	for _, in := range v.made {
		made[in] = pure(in.Op)
	}
	for changed := true; changed; {
		changed = false
		uses := map[ssa.Value]int{}
		for _, b := range v.f.Blocks {
			for _, in := range b.Instrs {
				for _, a := range in.Args {
					uses[a]++
				}
				for i := range in.Succs {
					for _, a := range in.Succs[i].Args {
						uses[a]++
					}
				}
				if in.Except != nil {
					for _, a := range in.Except.Args {
						uses[a]++
					}
				}
			}
		}
		for _, b := range v.f.Blocks {
			kept := b.Instrs[:0]
			for _, in := range b.Instrs {
				if made[in] && uses[in] == 0 {
					changed = true
					continue
				}
				kept = append(kept, in)
			}
			b.Instrs = kept
		}
	}
}

// pure reports whether op has no effect besides its result and cannot raise.
func pure(op ssa.Op) bool {
	switch op {
	case ssa.OpAdd, ssa.OpSub, ssa.OpMul, ssa.OpNeg, ssa.OpAnd, ssa.OpOr, ssa.OpXor, ssa.OpInvert, ssa.OpNot,
		ssa.OpEq, ssa.OpNe, ssa.OpLt, ssa.OpLe, ssa.OpGt, ssa.OpGe, ssa.OpSelect, ssa.OpBox,
		ssa.OpI642Int, ssa.OpI322Int, ssa.OpI322I64, ssa.OpI642I32, ssa.OpInt2I32, ssa.OpInt2I64, ssa.OpClampI64:
		return true
	}
	return false
}
