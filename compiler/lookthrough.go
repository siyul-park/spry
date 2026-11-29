package compiler

import (
	"github.com/siyul-park/spry/ssa"
)

// lookThrough finds the values that need no code of their own because every
// user reads through them: the int conversion of a narrowed index, which
// ARRAY_GET takes as the i32 itself, and the unpack whose items are read one
// by one from the sequence.
func (p *plan) lookThrough() {
	total := map[*ssa.Instr]int{}
	index := map[*ssa.Instr]int{} // uses as the index operand of a list or tuple
	items := map[*ssa.Instr]int{} // uses as the sequence of an index by a constant
	walks := map[*ssa.Instr]int{} // uses as what an iteration or list() reads
	logs := map[*ssa.Instr]int{}  // uses as an operand of math.log, which takes an int of any size
	note := func(v ssa.Value, m map[*ssa.Instr]int) {
		if d, ok := resolve(v).(*ssa.Instr); ok {
			m[d]++
		}
	}
	for _, b := range p.f.Blocks {
		for _, in := range b.Instrs {
			for i, a := range in.Args {
				note(a, total)
				if (in.Op == ssa.OpIndex || in.Op == ssa.OpSetIndex) && i == 1 && arrayLike(staticType(in.Args[0])) {
					note(a, index)
				}
				if i == 0 && (in.Op == ssa.OpIter || in.Op == ssa.OpCall && in.Callee != nil && in.Callee.Blocks == nil && in.Callee.Source == "list") {
					note(a, walks)
				}
				if isLogCall(in) && i < 2 {
					note(a, logs)
				}
				if in.Op == ssa.OpIndex && i == 0 {
					if _, ok := intConst(in.Args[1]); ok {
						note(a, items)
					}
				}
			}
			for _, e := range in.Succs {
				for _, a := range e.Args {
					note(a, total)
				}
			}
			if in.Except != nil {
				for _, a := range in.Except.Args {
					note(a, total)
				}
			}
		}
	}
	for _, b := range p.f.Blocks {
		for _, in := range b.Instrs {
			switch in.Op {
			case ssa.OpI322Int, ssa.OpI642Int:
				if total[in] > 0 && total[in] == index[in] {
					p.via[in] = resolve(in.Args[0])
				}
			case ssa.OpInt2F64:
				if total[in] > 0 && total[in] == logs[in] {
					p.via[in] = resolve(in.Args[0])
				}
			case ssa.OpCall:
				if _, ok := viewOf(in); ok && in.Callee.Blocks == nil && total[in] > 0 && total[in] == walks[in] {
					if _, known := views[in.Callee.Source]; known {
						p.views[in] = true
					}
				}
			case ssa.OpUnpack:
				if t := staticType(in.Args[0]); arrayLike(t) && total[in] > 0 && total[in] == items[in] {
					p.virtual[in] = true
				}
			}
		}
	}
}

// isLogCall reports whether in calls math.log, log2 or log10, whose operands
// that were ints the lowering reads as ints (mathCall).
func isLogCall(in *ssa.Instr) bool {
	if in.Op != ssa.OpCall || in.Callee == nil || in.Callee.Blocks != nil || in.Callee.Module == nil || in.Callee.Module.Name != "math" {
		return false
	}
	switch in.Callee.Source {
	case "math.log", "math.log2", "math.log10", "log", "log2", "log10":
		return true
	}
	return false
}

// arrayLike reports whether values of t are minivm arrays of their items
// that code indexes directly: lists and variadic tuples.
func arrayLike(t ssa.Type) bool {
	return !t.Nullable && (t.Kind == ssa.KindList || t.Kind == ssa.KindTuple && t.Variadic)
}
