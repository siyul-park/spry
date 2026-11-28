package optimize

import (
	"fmt"

	"github.com/siyul-park/spry/ssa"
)

// intrange retypes the int values whose interval fits 32 or 64 bits (ADR
// 0015). It narrows each function on its own and never touches what other
// code relies on: globals, cells, signatures, exception-edge arguments and
// container elements stay int.
func intrange(p *ssa.Program) error {
	for _, m := range p.Modules {
		for _, f := range m.Functions {
			if len(f.Blocks) == 0 || narrowed(f) {
				continue
			}
			a := analyze(f)
			for clampLoop(a) {
				f.Renumber()
				a = analyze(f)
			}
			if err := newPlan(a).apply(); err != nil {
				return fmt.Errorf("@%s: %w", f.Name, err)
			}
		}
	}
	return nil
}

// clampLoop puts a clampi64 on the stop of the outermost counted loop whose
// stop is not known to be small, so that its induction variable is bounded,
// and reports whether it did. One loop per call: the bound of an outer
// induction variable may be what makes the stop of an inner loop small.
//
// A loop is clamped when its step is a constant with 0 < |step| <= maxStep (4)
// and its start lies within +-2^61; its stop is fixed before the loop starts.
// The clamped loop runs exactly like the original until the induction variable
// reaches the guard (2^62), which takes at least (2^62-2^61)/4 = 2^59
// iterations; the two differ only for a loop that runs that long. A loop with a
// larger step is narrowed only when its stop is itself bounded.
func clampLoop(a *analysis) bool {
	for _, h := range a.rpo {
		l, ok := a.countedLoop(h)
		if !ok {
			continue
		}
		pre := l.pre.Index
		stop, start := a.at(l.cmp.Args[1], pre), a.at(l.start, pre)
		if isClamp(l.cmp.Args[1]) || !a.available(l.cmp.Args[1], pre) || stop.none || stop.guarded() || start.none || !start.startOK() {
			continue
		}
		last := len(l.pre.Instrs) - 1
		clamp := &ssa.Instr{Op: ssa.OpClampI64, Typ: ssa.Type{Kind: ssa.KindI64}, Args: []ssa.Value{l.cmp.Args[1]}}
		l.pre.Instrs = append(l.pre.Instrs[:last:last], clamp, l.pre.Instrs[last])
		l.cmp.Args[1] = clamp
		return true
	}
	return false
}

func isClamp(v ssa.Value) bool {
	in, ok := v.(*ssa.Instr)
	return ok && in.Op == ssa.OpClampI64
}

// narrowed reports whether f already holds machine integers, which means it
// went through intrange.
func narrowed(f *ssa.Function) bool {
	for _, b := range f.Blocks {
		for _, p := range b.Params {
			if p.Typ.Kind == ssa.KindI32 || p.Typ.Kind == ssa.KindI64 {
				return true
			}
		}
		for _, in := range b.Instrs {
			if in.Typ.Kind == ssa.KindI32 || in.Typ.Kind == ssa.KindI64 {
				return true
			}
		}
	}
	return false
}
