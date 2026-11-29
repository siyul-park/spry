package interp

import (
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/siyul-park/minivm/instr"
)

// printer rewrites the text of the minivm program line by line, adding the
// comments of Print.
type printer struct {
	p       *Program
	out     strings.Builder
	cur     *annotated
	pending []string // label lines, which follow the notes of their instruction
	section string
	inFunc  bool
}

// annotated is what Print knows about one function while it walks its code.
type annotated struct {
	p         *Program
	fn        Func
	ok        bool
	indent    string
	positions []instr.Position
	labels    map[int][]string
	marker    string
	started   bool
}

var (
	constEntry = regexp.MustCompile(`^(\d+):\t(.*)$`)
	ipLine     = regexp.MustCompile(`^(\d+):\t`)
	labelLine  = regexp.MustCompile(`^L\d+:$`)
)

// Print writes the program as minivm text, the format that minivm's
// program.Parse reads, for `-X spry.dump=asm`: the sections of
// program.Program.String, with each function's name and positions in the
// format's own `name` and `position` lines. Spry's annotations are `;` line
// comments: the function that the top-level code is, a local's name (`local
// slot name`), the SSA blocks that start at an instruction (`@b3`) and the
// `file:line` of the instruction that begins a new source line. minivm's text
// has no comments yet (minivm#379), so a reader strips them first.
func (p *Program) Print(w io.Writer) error {
	pr := &printer{p: p}
	for _, line := range strings.Split(strings.TrimRight(p.code.String(), "\n"), "\n") {
		pr.line(line)
	}
	pr.flush()
	_, err := io.WriteString(w, pr.out.String())
	return err
}

func (pr *printer) line(line string) {
	switch {
	case strings.HasPrefix(line, "."):
		pr.flush()
		pr.section, pr.cur, pr.inFunc = line, nil, false
		if line == ".code" {
			pr.cur = newAnnotated(pr.p, -1, "")
			if pr.cur.ok {
				pr.out.WriteString("; func " + pr.cur.fn.qualified() + "\n")
			}
		}
	case pr.section == ".constants" && !strings.HasPrefix(line, "\t"):
		pr.flush()
		pr.cur, pr.inFunc = nil, false
		if m := constEntry.FindStringSubmatch(line); m != nil && strings.HasPrefix(m[2], "func(") {
			idx, _ := strconv.Atoi(m[1])
			pr.cur, pr.inFunc = newAnnotated(pr.p, idx, "\t"), true
		}
	case pr.cur != nil && (pr.section == ".code" || pr.inFunc):
		pr.code(line)
		return
	}
	pr.out.WriteString(line + "\n")
}

// code writes one line of a function's code section.
func (pr *printer) code(line string) {
	body := strings.TrimPrefix(line, pr.cur.indent)
	if m := ipLine.FindStringSubmatch(body); m != nil {
		ip, _ := strconv.Atoi(m[1])
		pr.cur.writeNotes(&pr.out, ip)
		pr.flush()
	} else if labelLine.MatchString(body) {
		pr.pending = append(pr.pending, line)
		return
	}
	pr.out.WriteString(line + "\n")
}

func (pr *printer) flush() {
	for _, l := range pr.pending {
		pr.out.WriteString(l + "\n")
	}
	pr.pending = pr.pending[:0]
}

// newAnnotated returns the notes of the function whose constant is c (-1 for
// the top-level code).
func newAnnotated(p *Program, c int, indent string) *annotated {
	a := &annotated{p: p, indent: indent, labels: map[int][]string{}}
	for _, f := range p.Funcs {
		if f.Const == c {
			a.fn, a.ok = f, true
			break
		}
	}
	if !a.ok {
		return a
	}
	a.positions = p.positions(a.fn)
	for _, l := range a.fn.Labels {
		a.labels[l.IP] = append(a.labels[l.IP], l.Name)
	}
	return a
}

// writeNotes writes the comments that precede the instruction at ip.
func (a *annotated) writeNotes(out *strings.Builder, ip int) {
	if !a.ok {
		return
	}
	if !a.started {
		a.started = true
		for _, l := range a.fn.Locals {
			out.WriteString(a.indent + "; local " + strconv.Itoa(l.Slot) + " " + l.Name + "\n")
		}
		if fn := a.p.function(a.fn.Const); fn != nil {
			for _, h := range fn.Handlers {
				out.WriteString(a.indent + "; handler start=" + strconv.Itoa(h.Start) + " end=" + strconv.Itoa(h.End) + " catch=" + strconv.Itoa(h.Catch) + " depth=" + strconv.Itoa(h.Depth) + "\n")
			}
		}
	}
	for _, name := range a.labels[ip] {
		out.WriteString(a.indent + "; @" + name + "\n")
	}
	if id := instr.Find(a.positions, ip); id != 0 && int(id) <= len(a.p.Sources) {
		if m := a.p.sourceMarker(a.p.Sources[id-1]); m != a.marker {
			a.marker = m
			out.WriteString(a.indent + "; " + m + "\n")
		}
	}
}

func (p *Program) sourceMarker(s Source) string {
	file := s.Pos.Filename
	if file == "" {
		file = p.Funcs[s.Func].File
	}
	return file + ":" + strconv.Itoa(s.Pos.Line)
}
