package interp

import (
	"strings"

	"github.com/siyul-park/minivm/types"
)

// traceback resolves minivm frames, innermost first, to Python frames,
// outermost first. The innermost frame reports the faulting instruction and a
// caller reports its return address, so a caller's call is at ip-1
// (ADR 0014). A frame of a function with no entry in Funcs is skipped, and so is
// the adapter that converts a function value to another signature.
func (i *Interpreter) traceback(frames []types.Frame) []Frame {
	var out []Frame
	for k := len(frames) - 1; k >= 0; k-- {
		idx, ok := i.funcs[frames[k].Func]
		if !ok {
			continue
		}
		if i.calling && k == len(frames)-1 {
			continue // the root frame of a Call holds no Python code
		}
		ip := frames[k].IP
		if k > 0 {
			ip--
		}
		f, src, found := i.program.Position(idx, ip)
		if f.File == "" && f.QualName == "adapt" {
			continue // a function value the compiler synthesized (ADR 0019)
		}
		frame := Frame{File: f.File, Name: f.QualName}
		if found {
			frame.Pos, frame.End = src.Pos, src.End
			frame.Line = i.sourceLine(frameFile(f, src), src.Pos.Line)
		}
		out = append(out, frame)
	}
	return out
}

func frameFile(f Func, src Source) string {
	if src.Pos.Filename != "" {
		return src.Pos.Filename
	}
	return f.File
}

// sourceLine returns line n (1-based) of file as the source provider reads
// it, without its line break.
func (i *Interpreter) sourceLine(file string, n int) string {
	lines, ok := i.lines[file]
	if !ok {
		if text, found := i.config.source(file); found {
			text := strings.ToValidUTF8(string(text), "�")
			text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
			lines = strings.Split(text, "\n")
		}
		i.lines[file] = lines
	}
	if n < 1 || n > len(lines) {
		return ""
	}
	return lines[n-1]
}
