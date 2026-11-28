package builtins

import (
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

// spec is a parsed format specification:
// [[fill]align][sign][z][#][0][width][grouping][.precision][type].
type spec struct {
	fill      rune
	align     byte
	sign      byte
	alt       bool
	zero      bool
	width     int
	grouping  byte
	precision int // -1 when absent
	kind      byte
	text      string
}

const modFmt = "spry.fmt"

// registerFormat binds format(value, spec) for int, float and str.
func (r *Runtime) registerFormat() {
	r.register(modFmt, "int", Signature{[]string{"int", "str"}, "str"}, func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		x, err := Int(vm, p[0])
		if err != nil {
			return nil, err
		}
		return withSpec(vm, p[1], func(sp spec) (string, error) { return sp.formatInt(x) })
	})
	r.register(modFmt, "float", Signature{[]string{"f64", "str"}, "str"}, func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		return withSpec(vm, p[1], func(sp spec) (string, error) { return sp.formatFloat(p[0].F64()) })
	})
	r.register(modFmt, "str", Signature{[]string{"str", "str"}, "str"}, func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		s, err := strOf(vm, p[0])
		if err != nil {
			return nil, err
		}
		return withSpec(vm, p[1], func(sp spec) (string, error) { return sp.formatStr(s) })
	})
}

func withSpec(vm *interp.Interpreter, w types.Boxed, f func(spec) (string, error)) ([]types.Boxed, error) {
	text, err := strOf(vm, w)
	if err != nil {
		return nil, err
	}
	sp, err := parseSpec(text)
	if err != nil {
		return nil, err
	}
	out, err := f(sp)
	if err != nil {
		return nil, err
	}
	return strResult(vm, out)
}

func parseSpec(s string) (spec, error) {
	sp := spec{fill: ' ', precision: -1, text: s}
	rest := s
	if c, n := utf8.DecodeRuneInString(rest); n > 0 && n < len(rest) && strings.IndexByte("<>=^", rest[n]) >= 0 {
		sp.fill, sp.align, rest = c, rest[n], rest[n+1:]
	} else if rest != "" && strings.IndexByte("<>=^", rest[0]) >= 0 {
		sp.align, rest = rest[0], rest[1:]
	}
	if rest != "" && strings.IndexByte("+- ", rest[0]) >= 0 {
		sp.sign, rest = rest[0], rest[1:]
	}
	if strings.HasPrefix(rest, "#") {
		sp.alt, rest = true, rest[1:]
	}
	if strings.HasPrefix(rest, "0") {
		sp.zero, rest = true, rest[1:]
	}
	digits := func() (int, bool) {
		i := 0
		for i < len(rest) && rest[i] >= '0' && rest[i] <= '9' {
			i++
		}
		n, _ := strconv.Atoi(rest[:i])
		rest = rest[i:]
		return n, i > 0
	}
	if n, ok := digits(); ok {
		sp.width = n
	}
	if rest != "" && (rest[0] == ',' || rest[0] == '_') {
		sp.grouping, rest = rest[0], rest[1:]
	}
	if strings.HasPrefix(rest, ".") {
		rest = rest[1:]
		n, ok := digits()
		if !ok {
			return sp, &Raise{"ValueError", "Format specifier missing precision"}
		}
		sp.precision = n
	}
	switch len(rest) {
	case 0:
	case 1:
		sp.kind = rest[0]
	default:
		return sp, &Raise{"ValueError", "Invalid format specifier '" + s + "'"}
	}
	return sp, nil
}

func (sp spec) formatStr(s string) (string, error) {
	if sp.kind != 0 && sp.kind != 's' {
		return "", sp.invalid("str")
	}
	if sp.sign != 0 || sp.alt || sp.grouping != 0 {
		return "", &Raise{"ValueError", "Invalid format specifier '" + sp.text + "' for object of type 'str'"}
	}
	if sp.precision >= 0 {
		if rs := []rune(s); len(rs) > sp.precision {
			s = string(rs[:sp.precision])
		}
	}
	return sp.pad("", s, '<'), nil
}

func (sp spec) formatInt(x *big.Int) (string, error) {
	var body, prefix string
	abs := new(big.Int).Abs(x)
	switch sp.kind {
	case 0, 'd', 'n':
		body = abs.String()
	case 'b':
		body, prefix = abs.Text(2), "0b"
	case 'o':
		body, prefix = abs.Text(8), "0o"
	case 'x':
		body, prefix = abs.Text(16), "0x"
	case 'X':
		body, prefix = strings.ToUpper(abs.Text(16)), "0X"
	case 'c':
		return sp.pad("", string(rune(x.Int64())), '<'), nil
	case 'e', 'E', 'f', 'F', 'g', 'G', '%':
		f, _ := new(big.Float).SetInt(x).Float64()
		return sp.formatFloat(f)
	default:
		return "", sp.invalid("int")
	}
	if sp.precision >= 0 {
		return "", &Raise{"ValueError", "Precision not allowed in integer format specifier"}
	}
	if sp.grouping != 0 {
		group := 3
		if sp.kind == 'b' || sp.kind == 'o' || sp.kind == 'x' || sp.kind == 'X' {
			group = 4
		}
		body = groupDigits(body, string(sp.grouping), group)
	}
	if !sp.alt {
		prefix = ""
	}
	return sp.pad(sp.signOf(x.Sign() < 0)+prefix, body, '>'), nil
}

func (sp spec) formatFloat(f float64) (string, error) {
	neg := math.Signbit(f)
	abs := math.Abs(f)
	var body string
	prec := sp.precision
	switch {
	case math.IsNaN(f):
		body, neg = "nan", false
	case math.IsInf(f, 0):
		body = "inf"
	default:
		switch sp.kind {
		case 'f', 'F':
			if prec < 0 {
				prec = 6
			}
			body = strconv.FormatFloat(abs, 'f', prec, 64)
		case 'e', 'E':
			if prec < 0 {
				prec = 6
			}
			body = strconv.FormatFloat(abs, 'e', prec, 64)
		case 'g', 'G', 'n':
			if prec < 0 {
				prec = 6
			}
			if prec == 0 {
				prec = 1
			}
			body = strconv.FormatFloat(abs, 'g', prec, 64)
			if sp.alt && !strings.ContainsAny(body, ".e") {
				body += "."
			}
		case '%':
			if prec < 0 {
				prec = 6
			}
			body = strconv.FormatFloat(abs*100, 'f', prec, 64) + "%"
		case 0:
			if prec < 0 {
				body = FormatFloat(abs)
			} else {
				if prec == 0 {
					prec = 1
				}
				body = strconv.FormatFloat(abs, 'g', prec, 64)
				if !strings.ContainsAny(body, ".e") {
					body += ".0"
				}
			}
		default:
			return "", sp.invalid("float")
		}
		if sp.kind == 'E' || sp.kind == 'G' || sp.kind == 'F' {
			body = strings.ToUpper(body)
		}
	}
	if sp.grouping != 0 {
		intPart, rest := body, ""
		if i := strings.IndexAny(body, ".eE%"); i >= 0 {
			intPart, rest = body[:i], body[i:]
		}
		body = groupDigits(intPart, string(sp.grouping), 3) + rest
	}
	return sp.pad(sp.signOf(neg), body, '>'), nil
}

func (sp spec) invalid(typ string) error {
	return &Raise{"ValueError", "Unknown format code '" + string(sp.kind) + "' for object of type '" + typ + "'"}
}

// pad aligns body (which has the sign prefix already split off) to the width.
func (sp spec) pad(sign, body string, defaultAlign byte) string {
	n := utf8.RuneCountInString(sign) + utf8.RuneCountInString(body)
	if n >= sp.width {
		return sign + body
	}
	gap := sp.width - n
	align, fill := sp.align, sp.fill
	if sp.zero && sp.align == 0 {
		align, fill = '=', '0'
	}
	if align == 0 {
		align = defaultAlign
	}
	f := func(k int) string { return strings.Repeat(string(fill), k) }
	switch align {
	case '<':
		return sign + body + f(gap)
	case '^':
		return f(gap/2) + sign + body + f(gap-gap/2)
	case '=':
		return sign + f(gap) + body
	}
	return f(gap) + sign + body
}

func (sp spec) signOf(neg bool) string {
	switch {
	case neg:
		return "-"
	case sp.sign == '+':
		return "+"
	case sp.sign == ' ':
		return " "
	}
	return ""
}

func groupDigits(s, sep string, n int) string {
	var parts []string
	for len(s) > n {
		parts = append([]string{s[len(s)-n:]}, parts...)
		s = s[:len(s)-n]
	}
	return strings.Join(append([]string{s}, parts...), sep)
}
