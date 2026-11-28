package interp_test

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/interp"
	"github.com/siyul-park/spry/token"
)

// span is the range of columns [from, to) of line, 1-based as token.Position.
func span(line, from, to int) (token.Position, token.Position) {
	return token.Position{Line: line, Column: from}, token.Position{Line: line, Column: to}
}

// TestException_Format compares with the text of CPython 3.14's default
// excepthook for the same program, but for the `~` anchors under binary
// operators and calls, which Format draws as `^`.
func TestException_Format(t *testing.T) {
	pos, end := span(2, 12, 18)
	raisePos, raiseEnd := span(12, 9, 40)
	callPos, callEnd := span(14, 1, 7)
	uniPos, uniEnd := span(1, 5, 13)

	tests := []struct {
		name string
		exc  *interp.Exception
		want string
	}{
		{
			name: "message only",
			exc:  &interp.Exception{Class: "KeyboardInterrupt"},
			want: "KeyboardInterrupt\n",
		},
		{
			name: "traceback with a caret range under part of the line",
			exc: &interp.Exception{
				Class: "ZeroDivisionError", Message: "division by zero",
				Traceback: []interp.Frame{{File: "f.py", Name: "inner", Pos: pos, End: end, Line: "    return a // b + 1"}},
			},
			want: `Traceback (most recent call last):
  File "f.py", line 2, in inner
    return a // b + 1
           ^^^^^^
ZeroDivisionError: division by zero
`,
		},
		{
			name: "no carets when the range is the whole line",
			exc: &interp.Exception{
				Class: "ValueError", Message: "bad",
				Traceback: []interp.Frame{{File: "f.py", Name: "main", Pos: raisePos, End: raiseEnd, Line: `        raise ValueError("bad") from e`}},
			},
			want: `Traceback (most recent call last):
  File "f.py", line 12, in main
    raise ValueError("bad") from e
ValueError: bad
`,
		},
		{
			name: "explicit cause is printed first",
			exc: &interp.Exception{
				Class: "ValueError", Message: "bad", Direct: true,
				Traceback: []interp.Frame{
					{File: "f.py", Name: "<module>", Pos: callPos, End: callEnd, Line: "main()"},
					{File: "f.py", Name: "main", Pos: raisePos, End: raiseEnd, Line: `        raise ValueError("bad") from e`},
				},
				Cause: &interp.Exception{
					Class: "ZeroDivisionError", Message: "division by zero",
					Traceback: []interp.Frame{{File: "f.py", Name: "inner", Pos: pos, End: end, Line: "    return a // b + 1"}},
				},
			},
			want: `Traceback (most recent call last):
  File "f.py", line 2, in inner
    return a // b + 1
           ^^^^^^
ZeroDivisionError: division by zero

The above exception was the direct cause of the following exception:

Traceback (most recent call last):
  File "f.py", line 14, in <module>
    main()
  File "f.py", line 12, in main
    raise ValueError("bad") from e
ValueError: bad
`,
		},
		{
			name: "implicit context, empty message and multi-line message",
			exc: &interp.Exception{
				Class: "RuntimeError", Message: "x\ny",
				Traceback: []interp.Frame{{File: "h.py", Name: "<module>", Pos: token.Position{Line: 7}, Line: `    raise RuntimeError("x\ny")`}},
				Cause: &interp.Exception{
					Class:     "KeyError",
					Traceback: []interp.Frame{{File: "h.py", Name: "<module>", Pos: token.Position{Line: 5}, Line: "    raise KeyError"}},
				},
			},
			want: `Traceback (most recent call last):
  File "h.py", line 5, in <module>
    raise KeyError
KeyError

During handling of the above exception, another exception occurred:

Traceback (most recent call last):
  File "h.py", line 7, in <module>
    raise RuntimeError("x\ny")
RuntimeError: x
y
`,
		},
		{
			name: "carets count code points",
			exc: &interp.Exception{
				Class: "TypeError", Message: "unsupported operand type(s) for +: 'str' and 'int'",
				Traceback: []interp.Frame{{File: "u.py", Name: "<module>", Pos: uniPos, End: uniEnd, Line: `s = "é" + 1`}},
			},
			want: `Traceback (most recent call last):
  File "u.py", line 1, in <module>
    s = "é" + 1
        ^^^^^^^
TypeError: unsupported operand type(s) for +: 'str' and 'int'
`,
		},
		{
			name: "frame without source text",
			exc: &interp.Exception{
				Class: "ValueError", Message: "bad",
				Traceback: []interp.Frame{{File: "<string>", Name: "<module>", Pos: token.Position{Line: 3, Column: 1}, End: token.Position{Line: 3, Column: 4}}},
			},
			want: `Traceback (most recent call last):
  File "<string>", line 3, in <module>
ValueError: bad
`,
		},
		{
			name: "repeated frames are summarized",
			exc: &interp.Exception{
				Class: "RecursionError", Message: "maximum recursion depth exceeded",
				Traceback: []interp.Frame{
					{File: "g.py", Name: "<module>", Pos: token.Position{Line: 3}, Line: "f(0)"},
					{File: "g.py", Name: "f", Pos: token.Position{Line: 2}, Line: "    f(n + 1)"},
					{File: "g.py", Name: "f", Pos: token.Position{Line: 2}, Line: "    f(n + 1)"},
					{File: "g.py", Name: "f", Pos: token.Position{Line: 2}, Line: "    f(n + 1)"},
					{File: "g.py", Name: "f", Pos: token.Position{Line: 2}, Line: "    f(n + 1)"},
					{File: "g.py", Name: "f", Pos: token.Position{Line: 2}, Line: "    f(n + 1)"},
				},
			},
			want: `Traceback (most recent call last):
  File "g.py", line 3, in <module>
    f(0)
  File "g.py", line 2, in f
    f(n + 1)
  File "g.py", line 2, in f
    f(n + 1)
  File "g.py", line 2, in f
    f(n + 1)
  [Previous line repeated 2 more times]
RecursionError: maximum recursion depth exceeded
`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer

			err := tt.exc.Format(&out)

			require.NoError(t, err)
			require.Equal(t, tt.want, out.String())
		})
	}
}
