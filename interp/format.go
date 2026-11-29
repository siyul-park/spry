package interp

import (
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// recursiveCutoff is the number of identical consecutive frames traceback.py
// prints before it summarizes the rest.
const recursiveCutoff = 3

// Format writes e as CPython's default sys.excepthook does (Lib/traceback.py):
// the chain of causes first, each with its traceback, then `Class: message`.
// Carets mark the source range of a frame with `^` only; CPython's `~`
// anchors on binary operations and calls, and its omission of carets for a
// statement that is one call, are not reproduced. A multi-line range is
// marked on its first line.
func (e *Exception) Format(w io.Writer) error {
	var b strings.Builder
	e.write(&b)
	_, err := io.WriteString(w, b.String())
	return err
}

func (e *Exception) write(b *strings.Builder) {
	if e.Cause != nil {
		e.Cause.write(b)
		if e.Direct {
			b.WriteString("\nThe above exception was the direct cause of the following exception:\n\n")
		} else {
			b.WriteString("\nDuring handling of the above exception, another exception occurred:\n\n")
		}
	}
	if len(e.Traceback) > 0 {
		b.WriteString("Traceback (most recent call last):\n")
		writeFrames(b, e.Traceback)
	}
	b.WriteString(e.Error() + "\n")
}

func writeFrames(b *strings.Builder, frames []Frame) {
	var last Frame
	count := 0
	for k, f := range frames {
		if k == 0 || f.File != last.File || f.Pos.Line != last.Pos.Line || f.Name != last.Name {
			writeRepeat(b, count)
			last, count = f, 0
		}
		count++
		if count > recursiveCutoff {
			continue
		}
		b.WriteString("  File \"" + f.File + "\", line " + strconv.Itoa(f.Pos.Line) + ", in " + codeName(f.Name) + "\n")
		writeSource(b, f)
	}
	writeRepeat(b, count)
}

// codeName is co_name, the last component of the qualified name: a traceback
// shows `g`, not `f.<locals>.g`.
func codeName(qualName string) string {
	return qualName[strings.LastIndex(qualName, ".")+1:]
}

func writeRepeat(b *strings.Builder, count int) {
	if count <= recursiveCutoff {
		return
	}
	n := count - recursiveCutoff
	b.WriteString("  [Previous line repeated " + strconv.Itoa(n) + " more time")
	if n > 1 {
		b.WriteByte('s')
	}
	b.WriteString("]\n")
}

// writeSource prints the source line of f without its indentation, and the
// caret line when the range does not cover everything the line holds.
func writeSource(b *strings.Builder, f Frame) {
	if strings.TrimSpace(f.Line) == "" {
		return
	}
	if f.Pos.Column <= 0 || f.End.Column <= 0 {
		b.WriteString("    " + strings.TrimSpace(f.Line) + "\n")
		return
	}
	line := []rune(f.Line)
	lead := 0
	for lead < len(line) && unicode.IsSpace(line[lead]) {
		lead++
	}
	body := line[lead:]
	start := max(0, offset(f.Line, f.Pos.Column-1)-lead)
	end := len(body)
	if f.End.Line == 0 || f.End.Line == f.Pos.Line {
		end = max(0, offset(f.Line, f.End.Column-1)-lead)
	}
	start, end = min(start, len(body)), min(end, len(body))
	b.WriteString("    " + string(body) + "\n")
	if end <= start || strings.TrimSpace(string(body[:start])) == "" && strings.TrimSpace(string(body[end:])) == "" {
		return
	}
	b.WriteString("    " + strings.Repeat(" ", start) + strings.Repeat("^", end-start) + "\n")
}

// offset converts a byte column of line to a code point count.
func offset(line string, col int) int {
	return utf8.RuneCountInString(line[:max(0, min(col, len(line)))])
}
