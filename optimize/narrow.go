package optimize

import (
	"fmt"

	"github.com/siyul-park/spry/ssa"
)

// rewriter builds the new instruction list of one block.
type rewriter struct {
	p     *plan
	block *ssa.Block
	out   []*ssa.Instr
	made  map[converted]ssa.Value
}

type converted struct {
	v    ssa.Value
	want ssa.Kind
}

// plan is the representation chosen for each int value of a function, and
// the rewrite that carries it out: operations compute in a narrow type where
// their operands and result fit, and conversions meet the places that need
// another representation.
type plan struct {
	a *analysis
	// repr is the new kind of each block parameter and instruction that is
	// narrowed.
	repr map[ssa.Value]ssa.Kind
	// op is the kind an operation computes in, for the operations that move
	// to a narrow type.
	op map[*ssa.Instr]ssa.Kind
}

func newPlan(a *analysis) *plan {
	p := &plan{a: a, repr: map[ssa.Value]ssa.Kind{}, op: map[*ssa.Instr]ssa.Kind{}}
	for _, b := range a.fn.Blocks {
		for _, par := range b.Params {
			if k := kindOfBits(a.val[par].width()); isInt(par.Typ) && k != ssa.KindInt && p.mayNarrow(b) {
				p.repr[par] = k
			}
		}
		for _, in := range b.Instrs {
			if in.Op == ssa.OpLen && isInt(in.Typ) {
				// A length is bounded by lenRange: it is an i32 where it is made.
				p.repr[in] = ssa.KindI32
				continue
			}
			if k, ok := p.opKind(in, b.Index); ok {
				p.op[in] = k
				if isInt(in.Typ) {
					p.repr[in] = k
				}
			}
		}
	}
	p.keepNative()
	return p
}

// keepNative computes a comparison in the kind of its narrowed operands when
// they are already wider than their intervals need, which saves a conversion.
func (p *plan) keepNative() {
	for in, k := range p.op {
		if !comparison(in.Op) {
			continue
		}
		for _, v := range in.Args {
			if n := p.repr[v]; isKind(n) && n != ssa.KindInt {
				k = wider(k, n)
			}
		}
		p.op[in] = k
	}
}

// apply rewrites the function and retypes the narrowed values.
func (p *plan) apply() error {
	p.markNonNeg()
	for _, b := range p.a.fn.Blocks {
		rw := &rewriter{p: p, block: b, made: map[converted]ssa.Value{}}
		for _, in := range b.Instrs {
			if err := rw.instr(in); err != nil {
				return err
			}
		}
		b.Instrs = rw.out
	}
	for v, k := range p.repr {
		switch v := v.(type) {
		case *ssa.Param:
			v.Typ = ssa.Type{Kind: k}
		case *ssa.Instr:
			v.Typ = ssa.Type{Kind: k}
		}
	}
	p.a.fn.Renumber()
	return nil
}

// markNonNeg marks the index and setindex of a sequence whose index operand
// is proven to be zero or more, so that the lowering skips the normalization
// of a negative index (ADR 0015). A constant index is left alone: the lowering
// sees it.
func (p *plan) markNonNeg() {
	for _, b := range p.a.fn.Blocks {
		for _, in := range b.Instrs {
			if in.Op != ssa.OpIndex && in.Op != ssa.OpSetIndex || !isSequence(ssa.TypeOf(in.Args[0])) {
				continue
			}
			if _, isConst := in.Args[1].(*ssa.Const); isConst || !isInt(ssa.TypeOf(in.Args[1])) {
				continue
			}
			if iv := p.a.at(in.Args[1], b.Index); !iv.none && iv.lo != nil && iv.lo.Sign() >= 0 {
				in.NonNeg = true
			}
		}
	}
}

// isSequence reports whether t is indexed by position, as opposed to by key.
func isSequence(t ssa.Type) bool {
	switch t.Kind {
	case ssa.KindList, ssa.KindStr, ssa.KindBytes:
		return !t.Nullable
	case ssa.KindTuple:
		return !t.Nullable && t.Variadic
	}
	return false
}

// mayNarrow reports whether the parameters of b may be narrowed: the
// handler of an exception edge and the normal successor of an instruction
// with one receive values that cannot be converted on the edge.
func (p *plan) mayNarrow(b *ssa.Block) bool {
	if b.Index == 0 {
		return false
	}
	for _, pred := range b.Preds {
		if pred.Instrs[len(pred.Instrs)-1].Except != nil {
			return false
		}
	}
	return true
}

// opKind is the kind in which in computes when it is an integer operation
// that can move to a machine type: the narrowest kind that holds its operands
// and its result, and for shifts and the remainder, one in which the machine
// instruction agrees with Python's.
func (p *plan) opKind(in *ssa.Instr, b int) (ssa.Kind, bool) {
	if in.Except != nil || !p.integer(in) {
		return 0, false
	}
	k := ssa.KindI32
	for _, v := range in.Args {
		if isInt(ssa.TypeOf(v)) {
			k = wider(k, kindOfBits(p.a.at(v, b).width()))
		}
	}
	if isInt(in.Typ) {
		k = wider(k, kindOfBits(p.a.val[in].width()))
	}
	switch in.Op {
	case ssa.OpLShift, ssa.OpRShift:
		k = p.shiftKind(k, p.a.at(in.Args[1], b))
	case ssa.OpMod:
		k = p.remKind(k, p.a.at(in.Args[0], b), p.a.at(in.Args[1], b))
	}
	return k, k != ssa.KindInt
}

// integer reports whether in is an operation on ints that has a machine form.
func (p *plan) integer(in *ssa.Instr) bool {
	switch in.Op {
	case ssa.OpAdd, ssa.OpSub, ssa.OpMul, ssa.OpFloorDiv, ssa.OpMod, ssa.OpAnd, ssa.OpOr, ssa.OpXor,
		ssa.OpNeg, ssa.OpInvert, ssa.OpLShift, ssa.OpRShift:
		return isInt(in.Typ)
	case ssa.OpSelect:
		return isInt(in.Typ)
	case ssa.OpEq, ssa.OpNe, ssa.OpLt, ssa.OpLe, ssa.OpGt, ssa.OpGe:
		return isInt(ssa.TypeOf(in.Args[0])) && isInt(ssa.TypeOf(in.Args[1]))
	}
	return false
}

// shiftKind widens k until every shift count is below its width; a machine
// shift by the width or more is not Python's.
func (p *plan) shiftKind(k ssa.Kind, count interval) ssa.Kind {
	if k == ssa.KindI32 && !count.hiBelow(32) {
		k = ssa.KindI64
	}
	if k == ssa.KindI64 && !count.hiBelow(64) {
		k = ssa.KindInt
	}
	return k
}

// remKind widens k when the dividend can be the smallest value of k and the
// divisor -1, which traps on some machines.
func (p *plan) remKind(k ssa.Kind, a, b interval) ssa.Kind {
	if k == ssa.KindInt || !b.has(-1) {
		return k
	}
	if k == ssa.KindI32 && a.atMin(32) {
		k = ssa.KindI64
	}
	if k == ssa.KindI64 && a.atMin(64) {
		k = ssa.KindInt
	}
	return k
}

func (rw *rewriter) instr(in *ssa.Instr) error {
	if k, ok := rw.p.op[in]; ok {
		if err := rw.operands(in, k); err != nil {
			return err
		}
	} else if err := rw.widen(in); err != nil {
		return err
	}
	for i := range in.Succs {
		if err := rw.edge(&in.Succs[i]); err != nil {
			return err
		}
	}
	if in.Except != nil {
		if err := rw.edge(in.Except); err != nil {
			return err
		}
	}
	rw.out = append(rw.out, in)
	return nil
}

// operands converts the int operands of in to the kind it computes in.
func (rw *rewriter) operands(in *ssa.Instr, k ssa.Kind) error {
	for i, v := range in.Args {
		if isKind(rw.p.kindOf(v)) {
			nv, err := rw.use(v, k)
			if err != nil {
				return err
			}
			in.Args[i] = nv
		}
	}
	return nil
}

// widen turns the narrowed operands of in, which takes ints, back into ints.
func (rw *rewriter) widen(in *ssa.Instr) error {
	for i, v := range in.Args {
		if k := rw.p.kindOf(v); k == ssa.KindI32 || k == ssa.KindI64 {
			nv, err := rw.use(v, ssa.KindInt)
			if err != nil {
				return err
			}
			in.Args[i] = nv
		}
	}
	return nil
}

// edge converts the arguments of e to the kinds of the parameters they bind.
func (rw *rewriter) edge(e *ssa.Edge) error {
	for i, v := range e.Args {
		want := rw.p.kindOf(e.Block.Params[i])
		if isKind(want) && isKind(rw.p.kindOf(v)) {
			nv, err := rw.use(v, want)
			if err != nil {
				return err
			}
			e.Args[i] = nv
		}
	}
	return nil
}

// use returns v in the kind want, converting it before the instruction being
// built. A conversion to a narrower kind is only correct where the interval of
// v fits, which the analysis guarantees at every use it planned for.
func (rw *rewriter) use(v ssa.Value, want ssa.Kind) (ssa.Value, error) {
	have := rw.p.kindOf(v)
	if have == want {
		return v, nil
	}
	if rank(want) < rank(have) || have == ssa.KindInt {
		iv := rw.p.a.at(v, rw.block.Index)
		if fit := kindOfBits(iv.width()); !iv.none && rank(fit) > rank(want) {
			return nil, fmt.Errorf("%w: a value that needs kind %d cannot be converted to kind %d in b%d", ErrPass, fit, want, rw.block.Index)
		}
	}
	if c, ok := v.(*ssa.Const); ok {
		return &ssa.Const{Value: c.Value, Undef: c.Undef, Why: c.Why, Typ: ssa.Type{Kind: want}}, nil
	}
	key := converted{v, want}
	if cv, ok := rw.made[key]; ok {
		return cv, nil
	}
	cv := &ssa.Instr{Op: conversion(have, want), Typ: ssa.Type{Kind: want}, Args: []ssa.Value{v}}
	rw.out = append(rw.out, cv)
	rw.made[key] = cv
	return cv, nil
}

// kindOf is the kind v has after the rewrite.
func (p *plan) kindOf(v ssa.Value) ssa.Kind {
	if k, ok := p.repr[v]; ok {
		return k
	}
	return ssa.TypeOf(v).Kind
}

// conversion is the operation that turns a value of kind from into one of
// kind to.
func conversion(from, to ssa.Kind) ssa.Op {
	switch {
	case from == ssa.KindInt && to == ssa.KindI32:
		return ssa.OpInt2I32
	case from == ssa.KindInt && to == ssa.KindI64:
		return ssa.OpInt2I64
	case from == ssa.KindI32 && to == ssa.KindInt:
		return ssa.OpI322Int
	case from == ssa.KindI64 && to == ssa.KindInt:
		return ssa.OpI642Int
	case from == ssa.KindI32:
		return ssa.OpI322I64
	}
	return ssa.OpI642I32
}

// isKind reports whether k is int or a machine integer.
func isKind(k ssa.Kind) bool {
	return k == ssa.KindInt || k == ssa.KindI32 || k == ssa.KindI64
}

// kindOfBits is the kind of the machine integer of the given width, or int
// for width 0.
func kindOfBits(bits int) ssa.Kind {
	switch bits {
	case 32:
		return ssa.KindI32
	case 64:
		return ssa.KindI64
	}
	return ssa.KindInt
}

func wider(a, b ssa.Kind) ssa.Kind {
	if rank(b) > rank(a) {
		return b
	}
	return a
}

func rank(k ssa.Kind) int {
	switch k {
	case ssa.KindI32:
		return 0
	case ssa.KindI64:
		return 1
	}
	return 2
}
