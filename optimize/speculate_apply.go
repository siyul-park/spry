package optimize

import (
	"strconv"

	"github.com/siyul-park/spry/ssa"
)

// versioner carries out a spec: it builds the fast copy, the overflow exits,
// the preheader and the join blocks of the exits, and puts them in the
// function.
type versioner struct {
	*spec
	taken map[string]bool
	next  int
	// fast maps each block of the loop to the first block of its fast copy and
	// cont lists the blocks that follow it after the checked operations.
	fast map[*ssa.Block]*ssa.Block
	cont map[*ssa.Block][]*ssa.Block
	// val maps each value the loop defines to its fast copy.
	val map[ssa.Value]ssa.Value
	cur *piece
	// checks are the int2i64.ovf instructions of the preheader, by the value
	// they check.
	checks  []*ssa.Instr
	checked map[ssa.Value]*ssa.Instr
	joins   map[*specExit]*ssa.Block
	liveVal map[*specExit]map[ssa.Value]*ssa.Param
	fsites  []*fastSite
	// restClones are the blocks cloned after each operation, in order.
	restClones map[*specSite][]*ssa.Block
	// made are the instructions created for the fast copy, which are removed
	// when nothing reads them.
	made []*ssa.Instr
	pre  []*ssa.Block
	// stubs are the blocks that convert speculated values on the way out.
	stubs []*ssa.Block
	cold  []*ssa.Block
}

// piece is the block being filled and its conversions, which later code of
// the same block may reuse.
type piece struct {
	block *ssa.Block
	out   []*ssa.Instr
	conv  map[convKey]ssa.Value
}

type convKey struct {
	op ssa.Op
	v  ssa.Value
}

// fastSite is the checked operation of the fast copy that stands for site.
type fastSite struct {
	site *specSite
	in   *ssa.Instr
}

var (
	typeI64 = ssa.Type{Kind: ssa.KindI64}
	typeInt = ssa.Type{Kind: ssa.KindInt}
)

// checkedOp is the operation with an overflow edge that stands for op on i64.
var checkedOp = map[ssa.Op]ssa.Op{
	ssa.OpAdd: ssa.OpAddOvf, ssa.OpSub: ssa.OpSubOvf, ssa.OpMul: ssa.OpMulOvf, ssa.OpNeg: ssa.OpNegOvf,
}

// apply versions the loop: the original blocks stay as the slow loop.
func (s *spec) apply() {
	v := &versioner{
		spec: s, taken: map[string]bool{}, fast: map[*ssa.Block]*ssa.Block{}, cont: map[*ssa.Block][]*ssa.Block{},
		val: map[ssa.Value]ssa.Value{}, checked: map[ssa.Value]*ssa.Instr{},
		joins: map[*specExit]*ssa.Block{}, liveVal: map[*specExit]map[ssa.Value]*ssa.Param{}, restClones: map[*specSite][]*ssa.Block{},
	}
	for _, p := range s.f.Params {
		v.taken[p.Name] = true
	}
	for _, p := range s.f.Captures {
		v.taken[p.Name] = true
	}
	for _, b := range s.f.Blocks {
		for _, p := range b.Params {
			v.taken[p.Name] = true
		}
	}
	v.joinExits()
	v.cloneFast()
	v.overflowExits()
	v.preheader()
	v.finish()
}

// joinExits puts a block between each exit and its target that stands for the
// loop: every copy of the loop leaves through it, and the code after the loop
// reads what the loop defines from its parameters.
func (v *versioner) joinExits() {
	for _, x := range v.exits {
		e := x.edge
		args := append(append([]ssa.Value(nil), e.Args...), x.live...)
		j := &ssa.Block{}
		params := make([]ssa.Value, len(args))
		for i, a := range args {
			p := v.param(ssa.TypeOf(a), "")
			j.Params = append(j.Params, p)
			params[i] = p
		}
		j.Instrs = []*ssa.Instr{{Op: ssa.OpJump, Succs: []ssa.Edge{{Block: e.Block, Args: params[:len(e.Args)]}}}}
		v.liveVal[x] = map[ssa.Value]*ssa.Param{}
		for i, w := range x.live {
			v.liveVal[x][w] = j.Params[len(e.Args)+i]
		}
		v.joins[x] = j
		e.Block, e.Args = j, args
	}
	for _, u := range v.rewrite {
		replaceUses(u.block, u.v, v.liveVal[u.exit][u.v])
	}
}

// replaceUses reads to where b read from.
func replaceUses(b *ssa.Block, from ssa.Value, to ssa.Value) {
	swap := func(vals []ssa.Value) {
		for i, a := range vals {
			if a == from {
				vals[i] = to
			}
		}
	}
	for _, in := range b.Instrs {
		swap(in.Args)
		for i := range in.Succs {
			swap(in.Succs[i].Args)
		}
		if in.Except != nil {
			swap(in.Except.Args)
		}
	}
}

// cloneFast builds the fast copy of the loop: the speculated values are i64 and
// their operations are checked.
func (v *versioner) cloneFast() {
	for _, b := range v.l.blocks {
		c := &ssa.Block{}
		v.fast[b] = c
		for _, p := range b.Params {
			np := v.param(p.Typ, p.Var)
			if v.inV[p] {
				np.Typ = typeI64
			}
			c.Params = append(c.Params, np)
			v.val[p] = np
		}
		for _, in := range b.Instrs {
			c := copyInstr(in)
			if v.inV[in] {
				c.Op, c.Typ = checkedOp[in.Op], typeI64
			}
			v.val[in] = c
			v.made = append(v.made, c)
		}
	}
	for _, b := range v.l.blocks {
		v.fill(b)
	}
}

func (v *versioner) param(t ssa.Type, name string) *ssa.Param {
	return &ssa.Param{Name: v.fresh(), Typ: t, Var: name}
}

// fresh returns a parameter name no parameter of the function has.
func (v *versioner) fresh() string {
	for {
		name := "q" + strconv.Itoa(v.next)
		v.next++
		if !v.taken[name] {
			v.taken[name] = true
			return name
		}
	}
}

// fill writes the fast copy of block b. A checked operation ends the block it
// is in, and the instructions after it go to a new block, its normal
// successor.
func (v *versioner) fill(b *ssa.Block) {
	v.cur = &piece{block: v.fast[b], conv: map[convKey]ssa.Value{}}
	for _, in := range b.Instrs {
		c := v.val[in].(*ssa.Instr)
		last := in == b.Instrs[len(b.Instrs)-1]
		switch {
		case v.inV[in]:
			for _, a := range in.Args {
				c.Args = append(c.Args, v.asI64(a))
			}
			next := &ssa.Block{}
			c.Succs = []ssa.Edge{{Block: next}}
			c.Except = &ssa.Edge{}
			v.cur.out = append(v.cur.out, c)
			v.cur.block.Instrs = v.cur.out
			v.fsites = append(v.fsites, &fastSite{site: v.siteOf(in), in: c})
			v.cont[b] = append(v.cont[b], next)
			v.cur = &piece{block: next, conv: v.cur.conv}
		case last && len(in.Succs) > 0:
			c.Args = v.operands(in)
			for _, e := range in.Succs {
				c.Succs = append(c.Succs, v.edge(e))
			}
			v.cur.out = append(v.cur.out, c)
			v.cur.block.Instrs = v.cur.out
		default:
			c.Args = v.operands(in)
			v.cur.out = append(v.cur.out, c)
		}
	}
	if len(v.cur.block.Instrs) == 0 {
		v.cur.block.Instrs = v.cur.out
	}
}

func (v *versioner) siteOf(in *ssa.Instr) *specSite {
	for _, s := range v.sites {
		if s.in == in {
			return s
		}
	}
	return nil
}

// operands are the operands of in in the fast copy. A comparison of speculated
// values compares i64; any other use of a speculated value reads it as an int,
// which costs nothing.
func (v *versioner) operands(in *ssa.Instr) []ssa.Value {
	out := make([]ssa.Value, len(in.Args))
	if v.compares(in) {
		for i, a := range in.Args {
			out[i] = v.asI64(a)
		}
		return out
	}
	for i, a := range in.Args {
		out[i] = v.read(a)
	}
	return out
}

// compares reports whether in compares two ints that are i64 in the fast copy,
// at least one of them speculated.
func (v *versioner) compares(in *ssa.Instr) bool {
	if !comparison(in.Op) || len(in.Args) != 2 {
		return false
	}
	spec := false
	for _, a := range in.Args {
		if !isWord(ssa.TypeOf(a)) || !v.inV[a] && !v.leaf(a) {
			return false
		}
		spec = spec || v.inV[a]
	}
	return spec
}

// edge is e in the fast copy: it enters the fast copy of a block of the loop,
// and an argument is i64 for a parameter that is, int otherwise.
func (v *versioner) edge(e ssa.Edge) ssa.Edge {
	out := ssa.Edge{Block: e.Block, Args: make([]ssa.Value, len(e.Args))}
	c, inLoop := v.fast[e.Block]
	if inLoop {
		out.Block = c
	} else if v.carriesSpeculated(e) {
		return v.stub(e)
	}
	for i, a := range e.Args {
		if v.inV[e.Block.Params[i]] {
			out.Args[i] = v.asI64(a)
		} else {
			out.Args[i] = v.read(a)
		}
	}
	return out
}

// asI64 is the int a as an i64 in the fast copy: a speculated value is one, a
// constant is, the int of a narrowed value is its source, and an int defined
// before the loop is the result of the check of the preheader.
func (v *versioner) asI64(a ssa.Value) ssa.Value {
	switch a := a.(type) {
	case *ssa.Const:
		return &ssa.Const{Value: a.Value, Undef: a.Undef, Why: a.Why, Typ: typeI64}
	case *ssa.Instr:
		switch {
		case v.inV[a]:
			return v.val[a]
		case a.Op == ssa.OpI642Int:
			return v.mapped(a.Args[0])
		case a.Op == ssa.OpI322Int:
			return v.convert(ssa.OpI322I64, v.mapped(a.Args[0]), typeI64)
		}
	case *ssa.Param:
		if v.inV[a] {
			return v.val[a]
		}
	}
	return v.invariant(a)
}

// carriesSpeculated reports whether e passes a speculated value.
func (v *versioner) carriesSpeculated(e ssa.Edge) bool {
	for _, a := range e.Args {
		if v.inV[a] {
			return true
		}
	}
	return false
}

// stub is the edge e out of the fast copy through a block of its own that
// reads the speculated values it passes as ints, so that the iterations that
// stay in the loop do not convert them.
func (v *versioner) stub(e ssa.Edge) ssa.Edge {
	saved := v.cur
	b := &ssa.Block{}
	v.cur = &piece{block: b, conv: map[convKey]ssa.Value{}}
	args := make([]ssa.Value, len(e.Args))
	for i, a := range e.Args {
		args[i] = v.read(a)
	}
	v.cur.out = append(v.cur.out, &ssa.Instr{Op: ssa.OpJump, Succs: []ssa.Edge{{Block: e.Block, Args: args}}})
	b.Instrs = v.cur.out
	v.cur = saved
	v.stubs = append(v.stubs, b)
	return ssa.Edge{Block: b}
}

// read is v in the fast copy as it was in the loop, an int where it is
// speculated.
func (v *versioner) read(a ssa.Value) ssa.Value {
	if v.inV[a] {
		return v.convert(ssa.OpI642Int, v.val[a], typeInt)
	}
	if m, ok := v.val[a]; ok {
		return m
	}
	return a
}

// mapped is a in the fast copy, whatever its representation.
func (v *versioner) mapped(a ssa.Value) ssa.Value {
	if m, ok := v.val[a]; ok {
		return m
	}
	return a
}

// convert emits op on x in the block being filled, once per block.
func (v *versioner) convert(op ssa.Op, x ssa.Value, t ssa.Type) ssa.Value {
	key := convKey{op, x}
	if c, ok := v.cur.conv[key]; ok {
		return c
	}
	c := &ssa.Instr{Op: op, Typ: t, Args: []ssa.Value{x}}
	v.cur.out = append(v.cur.out, c)
	v.cur.conv[key] = c
	v.made = append(v.made, c)
	return c
}

// invariant is the i64 of the int a, defined before the loop: the preheader
// checks it with int2i64.ovf, which enters the slow loop for a bigint.
func (v *versioner) invariant(a ssa.Value) ssa.Value {
	if c, ok := v.checked[a]; ok {
		return c
	}
	c := &ssa.Instr{Op: ssa.OpInt2I64Ovf, Typ: typeI64, Args: []ssa.Value{a}}
	v.checked[a] = c
	v.checks = append(v.checks, c)
	return c
}

// isChecked reports whether op carries an overflow edge.
func isChecked(op ssa.Op) bool {
	switch op {
	case ssa.OpAddOvf, ssa.OpSubOvf, ssa.OpMulOvf, ssa.OpNegOvf, ssa.OpInt2I64Ovf:
		return true
	}
	return false
}

// copyInstr copies the fields of in that do not refer to other values.
func copyInstr(in *ssa.Instr) *ssa.Instr {
	return &ssa.Instr{Op: in.Op, Typ: in.Typ, Callee: in.Callee, Global: in.Global, Class: in.Class,
		Attr: in.Attr, NonNeg: in.NonNeg, Pos: in.Pos, End: in.End, Var: in.Var}
}
