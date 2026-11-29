package compiler

import (
	"github.com/siyul-park/minivm/instr"
	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/ssa"
)

// checkedOpcodes are the checked i64 instructions of add.ovf, sub.ovf and
// mul.ovf (ADR 0018).
var checkedOpcodes = map[ssa.Op]instr.Opcode{
	ssa.OpAddOvf: instr.I64_ADD_OVF_S, ssa.OpSubOvf: instr.I64_SUB_OVF_S, ssa.OpMulOvf: instr.I64_MUL_OVF_S,
}

// checked lowers an operation with an overflow edge. The machine operation
// leaves the wrapped result below the overflow flag, and a branch on the flag
// goes to a cold block that drops the result, copies the arguments of the
// overflow edge and jumps; the hot path stores the result and takes the
// normal edge. int2i64.ovf tests the kind of its int word instead and has no
// result to drop on the cold path.
func (l *lowerer) checked(in *ssa.Instr, bi int) {
	over := l.fb.Label()
	drop := true
	switch in.Op {
	case ssa.OpInt2I64Ovf:
		l.push(in.Args[0])
		l.emit(instr.REF_TEST, uint64(l.u.pb.Type(vmtypes.TypeI64())))
		l.emit(instr.I32_EQZ)
		l.brIf(over)
		l.pushWord(in.Args[0])
		drop = false
	case ssa.OpNegOvf:
		l.emit(instr.I64_CONST, 0)
		l.push(in.Args[0])
		l.emit(instr.I64_SUB_OVF_S)
		l.brIf(over)
	default:
		l.push(in.Args[0])
		l.push(in.Args[1])
		l.emit(checkedOpcodes[in.Op])
		l.brIf(over)
	}
	l.store(in)
	target, edge := l.labels[in.Except.Block.Index], *in.Except
	src := l.cur
	l.cold = append(l.cold, func() {
		l.cur = src
		l.fb.Bind(over)
		if drop {
			l.emit(instr.DROP)
		}
		l.edge(edge)
		l.br(target)
	})
	l.edge(in.Succs[0])
	l.jump(in.Succs[0], bi)
}

// slowBlocks returns the blocks that no path from the entry reaches without
// taking an overflow edge: the int-word loop of a speculated loop and the
// blocks that enter it. It is nil when the function has no overflow edge.
func slowBlocks(f *ssa.Function) map[*ssa.Block]bool {
	hot := map[*ssa.Block]bool{f.Blocks[0]: true}
	found := false
	for work := []*ssa.Block{f.Blocks[0]}; len(work) > 0; {
		b := work[len(work)-1]
		work = work[:len(work)-1]
		last := b.Instrs[len(b.Instrs)-1]
		for _, e := range edgesOf(last) {
			if last.Except == e && isChecked(last.Op) {
				found = true
				continue
			}
			if !hot[e.Block] {
				hot[e.Block] = true
				work = append(work, e.Block)
			}
		}
	}
	if !found {
		return nil
	}
	slow := map[*ssa.Block]bool{}
	for _, b := range f.Blocks {
		slow[b] = !hot[b]
	}
	return slow
}

// isChecked reports whether op is one of the operations with an overflow edge.
func isChecked(op ssa.Op) bool {
	switch op {
	case ssa.OpAddOvf, ssa.OpSubOvf, ssa.OpMulOvf, ssa.OpNegOvf, ssa.OpInt2I64Ovf:
		return true
	}
	return false
}

// edgesOf returns the edges that leave the block that ends in last.
func edgesOf(last *ssa.Instr) []*ssa.Edge {
	var out []*ssa.Edge
	for i := range last.Succs {
		out = append(out, &last.Succs[i])
	}
	if last.Except != nil {
		out = append(out, last.Except)
	}
	return out
}
