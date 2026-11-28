package compiler

import (
	"github.com/siyul-park/minivm/instr"

	"github.com/siyul-park/spry/interp"
	"github.com/siyul-park/spry/ssa"
)

// sourceAt records the source of instruction in (the function itself when in
// is nil) and returns its ID: the index into Sources plus one (ADR 0014).
func (u *unit) sourceAt(fn int, f *ssa.Function, in *ssa.Instr) uint32 {
	s := interp.Source{Func: fn}
	if in != nil {
		s.Pos, s.End = in.Pos, in.End
	} else {
		s.Pos, s.End = f.Pos, f.Pos
	}
	u.sources = append(u.sources, s)
	return uint32(len(u.sources))
}

// positions turns the source ID recorded for each emitted instruction into
// minivm's run-length table, and returns the ip of every instruction.
func positions(code []byte, srcs []uint32) ([]instr.Position, []int) {
	var out []instr.Position
	ips := make([]int, 0, len(srcs))
	ip := 0
	for k, in := range instr.Unmarshal(code) {
		ips = append(ips, ip)
		if k < len(srcs) && (len(out) == 0 || out[len(out)-1].Source != srcs[k]) {
			out = append(out, instr.Position{IP: ip, Source: srcs[k]})
		}
		ip += len(in)
	}
	return out, ips
}
