package interp

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/siyul-park/minivm/instr"
)

// Print writes the minivm disassembly of every function, one block per entry
// of Funcs, for `-X spry.dump=asm`. A function starts with `func` and its
// qualified name and its locals (`.local slot name`). Each instruction is
// preceded by the `@name:` lines of the SSA blocks that start there, by
// minivm's branch labels, and, when it begins a new source line, by a
// `; file:line` marker.
func (p *Program) Print(w io.Writer) error {
	var out strings.Builder
	for i, f := range p.Funcs {
		if i > 0 {
			out.WriteByte('\n')
		}
		p.printFunc(&out, i, f)
	}
	_, err := io.WriteString(w, out.String())
	return err
}

func (p *Program) printFunc(out *strings.Builder, index int, f Func) {
	name := f.QualName
	if f.Module != "" {
		name = f.Module + "." + name
	}
	if name == "" {
		name = "func#" + strconv.Itoa(index)
	}
	out.WriteString("func " + name + "\n")
	for _, l := range f.Locals {
		fmt.Fprintf(out, ".local %d %s\n", l.Slot, l.Name)
	}
	code := p.code.Code
	if fn := p.function(f.Const); fn != nil {
		code = fn.Code
	}
	positions := p.positions(f)
	labels := map[int][]string{}
	for _, l := range f.Labels {
		labels[l.IP] = append(labels[l.IP], l.Name)
	}

	var pending []string
	var marker string
	for _, line := range strings.Split(strings.TrimRight(instr.Format(code), "\n"), "\n") {
		if line == "" {
			continue
		}
		colon := strings.IndexByte(line, ':')
		ip, err := strconv.Atoi(line[:max(colon, 0)])
		if err != nil || !strings.HasPrefix(line[colon:], ":\t") {
			pending = append(pending, line)
			continue
		}
		for _, name := range labels[ip] {
			out.WriteString("@" + name + ":\n")
		}
		for _, l := range pending {
			out.WriteString(l + "\n")
		}
		pending = pending[:0]
		if id := instr.Find(positions, ip); id != 0 && int(id) <= len(p.Sources) {
			if m := p.marker(p.Sources[id-1]); m != marker {
				marker = m
				out.WriteString("; " + m + "\n")
			}
		}
		out.WriteString(line + "\n")
	}
	for _, l := range pending {
		out.WriteString(l + "\n")
	}
}

func (p *Program) marker(s Source) string {
	file := s.Pos.Filename
	if file == "" {
		file = p.Funcs[s.Func].File
	}
	return file + ":" + strconv.Itoa(s.Pos.Line)
}
