package builtins

import (
	"io"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

const (
	modStr   = "spry.str"
	modFloat = "spry.float"
	modBool  = "spry.bool"
	modNone  = "spry.none"
)

// FormatFloat formats f as CPython's repr does: the shortest digits that
// read back exactly, in positional form when the decimal exponent is in
// (-4, 16] and in scientific form otherwise, and always with a fraction or
// an exponent.
func FormatFloat(f float64) string {
	switch {
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 1):
		return "inf"
	case math.IsInf(f, -1):
		return "-inf"
	}
	sci := strconv.FormatFloat(f, 'e', -1, 64)
	exp, _ := strconv.Atoi(sci[strings.IndexByte(sci, 'e')+1:])
	if exp < -4 || exp >= 16 {
		return sci
	}
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// registerStr binds the typed fast paths of len and print and the str of
// the scalar types; each takes the operand types of its module only.
func (r *Runtime) registerStr() {
	r.register(modStr, "len", Signature{[]string{"str"}, "int"}, r.length)
	r.register(modStr, "print", Signature{[]string{"str"}, "none"}, r.print)
	r.register(modStr, "write", Signature{[]string{"str"}, "none"}, r.write)
	r.register(modStr, "repr", Signature{[]string{"str"}, "str"}, r.repr)
	r.register(modStr, "writeall", Signature{[]string{"any", "any", "any"}, "none"}, r.writeAll)
	r.register(modStr, "dflt", Signature{[]string{"any", "str"}, "str"}, r.orDefault)
	r.register(modFloat, "str", Signature{[]string{"f64"}, "str"}, r.floatStr)
	r.register(modBool, "str", Signature{[]string{"i1"}, "str"}, r.boolStr)
	r.register(modNone, "str", Signature{nil, "str"}, r.noneStr)
}

func (r *Runtime) length(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	s, err := strOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	return []types.Boxed{types.BoxI64(int64(utf8.RuneCountInString(s)))}, nil
}

// print writes s and a newline: print(s) without sep, end, file or flush.
func (r *Runtime) print(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	s, err := strOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	_, err = io.WriteString(r.stdout, s+"\n")
	return nil, err
}

// write writes s as it is: the end of print is already part of s.
func (r *Runtime) write(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	s, err := strOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	_, err = io.WriteString(r.stdout, s)
	return nil, err
}

// writeAll is print of a tuple known at run time: the items converted with
// str(), joined by sep and followed by end, where a None sep is a space and a
// None end a newline.
func (r *Runtime) writeAll(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	_, ws, err := seqOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	sep, end := " ", "\n"
	if v, none, err := optStrOf(vm, p[1]); err != nil {
		return nil, err
	} else if !none {
		sep = v
	}
	if v, none, err := optStrOf(vm, p[2]); err != nil {
		return nil, err
	} else if !none {
		end = v
	}
	var sb strings.Builder
	for i := 0; i < ws.n; i++ {
		if i > 0 {
			sb.WriteString(sep)
		}
		text, err := r.strDynamic(vm, ws.at(i))
		if err != nil {
			return nil, err
		}
		sb.WriteString(text)
	}
	sb.WriteString(end)
	_, err = io.WriteString(r.stdout, sb.String())
	return nil, err
}

// orDefault is a str that may be None, as the default when it is.
func (r *Runtime) orDefault(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	s, none, err := optStrOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	if none {
		if s, err = strOf(vm, p[1]); err != nil {
			return nil, err
		}
	}
	return strResult(vm, s)
}

func (r *Runtime) repr(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	s, err := strOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	return strResult(vm, reprStr(s))
}

func (r *Runtime) floatStr(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	if p[0].Kind() != types.KindF64 {
		return nil, ErrOperand
	}
	return strResult(vm, FormatFloat(p[0].F64()))
}

func (r *Runtime) boolStr(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	if p[0].Kind() != types.KindI1 {
		return nil, ErrOperand
	}
	if p[0].Bool() {
		return strResult(vm, "True")
	}
	return strResult(vm, "False")
}

func (r *Runtime) noneStr(vm *interp.Interpreter, _ []types.Boxed) ([]types.Boxed, error) {
	return strResult(vm, "None")
}

func strOf(vm *interp.Interpreter, w types.Boxed) (string, error) {
	if w.Kind() != types.KindRef {
		return "", ErrOperand
	}
	v, err := vm.Load(w.Ref())
	if err != nil {
		return "", err
	}
	s, ok := v.(types.String)
	if !ok {
		return "", ErrOperand
	}
	return string(s), nil
}

func strResult(vm *interp.Interpreter, s string) ([]types.Boxed, error) {
	addr, err := vm.Alloc(types.String(s))
	if err != nil {
		return nil, err
	}
	return []types.Boxed{types.BoxRef(addr)}, nil
}

// reprStr is the repr of a str: single quotes unless the text has a single
// quote and no double quote.
func reprStr(s string) string {
	q := byte('\'')
	if strings.ContainsRune(s, '\'') && !strings.ContainsRune(s, '"') {
		q = '"'
	}
	var b strings.Builder
	b.WriteByte(q)
	for _, c := range s {
		switch {
		case c == rune(q) || c == '\\':
			b.WriteByte('\\')
			b.WriteRune(c)
		case c == '\n':
			b.WriteString(`\n`)
		case c == '\r':
			b.WriteString(`\r`)
		case c == '\t':
			b.WriteString(`\t`)
		case c == ' ' || unicode.IsPrint(c):
			b.WriteRune(c)
		case c < 0x100:
			b.WriteString(`\x` + strconv.FormatInt(int64(c)|0x100, 16)[1:])
		case c < 0x10000:
			b.WriteString(`\u` + strconv.FormatInt(int64(c)|0x10000, 16)[1:])
		default:
			b.WriteString(`\U` + strconv.FormatInt(int64(c)|0x100000000, 16)[1:])
		}
	}
	b.WriteByte(q)
	return b.String()
}
