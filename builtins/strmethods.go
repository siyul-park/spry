package builtins

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

type padKind int

const (
	padCenter padKind = iota
	padLeft
	padRight
)

var (
	strStrSig    = Signature{[]string{"str"}, "str"}
	strBoolSig   = Signature{[]string{"str"}, "i1"}
	strStrStrSig = Signature{[]string{"str", "str"}, "str"}
	strStrBool   = Signature{[]string{"str", "str"}, "i1"}
	strStrInt    = Signature{[]string{"str", "str"}, "int"}
	strPadSig    = Signature{[]string{"str", "int", "str"}, "str"}
)

// registerStrMethods binds the str operations that have no opcode. Indices
// and lengths count code points, not bytes of the UTF-8 text.
func (r *Runtime) registerStrMethods() {
	r.register(modStr, "index", Signature{[]string{"str", "int"}, "str"}, r.strIndex)
	r.register(modStr, "slice", Signature{[]string{"str", "int", "int", "int", "i32"}, "str"}, r.strSlice)
	r.register(modStr, "contains", strStrBool, mapStr2(func(s, sub string) bool { return strings.Contains(s, sub) }, boolWord))
	r.register(modStr, "mul", Signature{[]string{"str", "int"}, "str"}, r.strMul)
	r.register(modStr, "chars", Signature{[]string{"str"}, "any"}, r.chars)
	r.register(modStr, "chr", Signature{[]string{"i32"}, "str"}, r.chr)
	r.register(modStr, "ord", Signature{[]string{"str"}, "int"}, r.ord)
	r.register(modStr, "chrint", Signature{[]string{"int"}, "str"}, r.chrInt)
	r.register(modStr, "split", Signature{[]string{"str", "str", "int"}, "any"}, r.split)
	r.register(modStr, "join", Signature{[]string{"str", "any"}, "str"}, r.join)
	r.register(modStr, "replace", Signature{[]string{"str", "str", "str", "int"}, "str"}, r.replace)
	r.register(modStr, "startswith", strStrBool, mapStr2(strings.HasPrefix, boolWord))
	r.register(modStr, "endswith", strStrBool, mapStr2(strings.HasSuffix, boolWord))
	r.register(modStr, "find", strStrInt, r.findSub(false))
	r.register(modStr, "strindex", strStrInt, r.findSub(true))
	r.register(modStr, "count", strStrInt, mapStr2(func(s, sub string) int64 {
		if sub == "" {
			return int64(utf8.RuneCountInString(s) + 1)
		}
		return int64(strings.Count(s, sub))
	}, intWord))
	r.register(modStr, "center", strPadSig, r.pad(padCenter))
	r.register(modStr, "ljust", strPadSig, r.pad(padLeft))
	r.register(modStr, "rjust", strPadSig, r.pad(padRight))
	r.register(modStr, "zfill", Signature{[]string{"str", "int"}, "str"}, r.zfill)
	r.mapStr("upper", strings.ToUpper)
	r.mapStr("lower", strings.ToLower)
	r.mapStr("capitalize", capitalize)
	r.mapStr("title", title)
	r.register(modStr, "strip", strStrStrSig, r.strip(strings.TrimFunc, strings.Trim))
	r.register(modStr, "lstrip", strStrStrSig, r.strip(strings.TrimLeftFunc, strings.TrimLeft))
	r.register(modStr, "rstrip", strStrStrSig, r.strip(strings.TrimRightFunc, strings.TrimRight))
	r.register(modStr, "isdigit", strBoolSig, r.predicate(func(c rune) bool { return unicode.IsDigit(c) }))
	r.register(modStr, "isalpha", strBoolSig, r.predicate(unicode.IsLetter))
	r.register(modStr, "isspace", strBoolSig, r.predicate(unicode.IsSpace))
}

func boolWord(_ *interp.Interpreter, b bool) (types.Boxed, error) {
	return types.BoxI1(b), nil
}

func intWord(vm *interp.Interpreter, n int64) (types.Boxed, error) {
	return wordOf(vm, n)
}

// mapStr2 adapts a function of two strings.
func mapStr2[T any](f func(a, b string) T, word func(*interp.Interpreter, T) (types.Boxed, error)) hostFunc {
	return func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		a, err := strOf(vm, p[0])
		if err != nil {
			return nil, err
		}
		b, err := strOf(vm, p[1])
		if err != nil {
			return nil, err
		}
		w, err := word(vm, f(a, b))
		return []types.Boxed{w}, err
	}
}

func (r *Runtime) mapStr(name string, f func(string) string) {
	r.register(modStr, name, strStrSig, func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		s, err := strOf(vm, p[0])
		if err != nil {
			return nil, err
		}
		return strResult(vm, f(s))
	})
}

func (r *Runtime) predicate(f func(rune) bool) hostFunc {
	return func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		s, err := strOf(vm, p[0])
		if err != nil {
			return nil, err
		}
		ok := s != ""
		for _, c := range s {
			ok = ok && f(c)
		}
		return []types.Boxed{types.BoxI1(ok)}, nil
	}
}

func (r *Runtime) strIndex(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	s, err := strOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	i, err := indexArg(vm, p[1])
	if err != nil {
		return nil, err
	}
	if isASCII(s) {
		if i < 0 {
			i += int64(len(s))
		}
		if i < 0 || i >= int64(len(s)) {
			return nil, &Raise{"IndexError", "string index out of range"}
		}
		return strResult(vm, s[i:i+1])
	}
	rs := []rune(s)
	if i < 0 {
		i += int64(len(rs))
	}
	if i < 0 || i >= int64(len(rs)) {
		return nil, &Raise{"IndexError", "string index out of range"}
	}
	return strResult(vm, string(rs[i]))
}

func (r *Runtime) strSlice(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	s, err := strOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	var b [3]int64
	for i := range b {
		if b[i], err = clampArg(vm, p[i+1]); err != nil {
			return nil, err
		}
	}
	rs := []rune(s)
	ascii := isASCII(s)
	n := len(rs)
	if ascii {
		n = len(s)
	}
	idx, err := SliceIndices(n, b[0], b[1], b[2], int(p[4].I32()))
	if err != nil {
		return nil, err
	}
	if ascii && len(idx) > 0 && (b[2] == 1 || p[4].I32()&SliceNoStep != 0) {
		return strResult(vm, s[idx[0]:idx[len(idx)-1]+1])
	}
	var out strings.Builder
	for _, i := range idx {
		if ascii {
			out.WriteByte(s[i])
		} else {
			out.WriteRune(rs[i])
		}
	}
	return strResult(vm, out.String())
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func (r *Runtime) strMul(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	s, err := strOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	n, err := clampArg(vm, p[1])
	if err != nil {
		return nil, err
	}
	if n <= 0 || s == "" {
		return strResult(vm, "")
	}
	if n > maxIntBits/int64(len(s)) {
		return nil, &Raise{"MemoryError", ""}
	}
	return strResult(vm, strings.Repeat(s, int(n)))
}

func (r *Runtime) chr(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	return strResult(vm, string(rune(p[0].I32())))
}

// ord is ord() of a str: the code point of a one-character text.
func (r *Runtime) ord(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	s, err := strOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	if n := utf8.RuneCountInString(s); n != 1 {
		return nil, &Raise{"TypeError", "ord() expected a character, but string of length " + strconv.Itoa(n) + " found"}
	}
	c, _ := utf8.DecodeRuneInString(s)
	w, err := wordOf(vm, int64(c))
	if err != nil {
		return nil, err
	}
	return []types.Boxed{w}, nil
}

// chrInt is chr() of an int word.
func (r *Runtime) chrInt(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	x, err := Int(vm, p[0])
	if err != nil {
		return nil, err
	}
	if !x.IsInt64() || x.Int64() < 0 || x.Int64() > unicode.MaxRune {
		return nil, &Raise{"ValueError", "chr() arg not in range(0x110000)"}
	}
	return strResult(vm, string(rune(x.Int64())))
}

func (r *Runtime) split(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	s, err := strOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	sep, none, err := optStrOf(vm, p[1])
	if err != nil {
		return nil, err
	}
	max, err := clampArg(vm, p[2])
	if err != nil {
		return nil, err
	}
	var parts []string
	switch {
	case none:
		parts = splitFields(s, max)
	case sep == "":
		return nil, &Raise{"ValueError", "empty separator"}
	case max < 0:
		parts = strings.Split(s, sep)
	default:
		parts = strings.SplitN(s, sep, int(max)+1)
	}
	return strArray(vm, parts)
}

// splitFields splits around runs of whitespace, at most max times when max is
// not negative; the rest keeps its inner whitespace and loses the trailing.
func splitFields(s string, max int64) []string {
	if max < 0 {
		return strings.Fields(s)
	}
	var out []string
	rest := strings.TrimLeftFunc(s, unicode.IsSpace)
	for rest != "" {
		if int64(len(out)) == max {
			out = append(out, strings.TrimRightFunc(rest, unicode.IsSpace))
			break
		}
		end := strings.IndexFunc(rest, unicode.IsSpace)
		if end < 0 {
			out = append(out, rest)
			break
		}
		out = append(out, rest[:end])
		rest = strings.TrimLeftFunc(rest[end:], unicode.IsSpace)
	}
	return out
}

func (r *Runtime) join(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	sep, err := strOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	_, ws, err := seqOf(vm, p[1])
	if err != nil {
		return nil, err
	}
	parts := make([]string, ws.n)
	for i := range parts {
		if parts[i], err = strOf(vm, ws.at(i)); err != nil {
			return nil, err
		}
	}
	return strResult(vm, strings.Join(parts, sep))
}

func (r *Runtime) replace(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	var s [3]string
	for i := range s {
		var err error
		if s[i], err = strOf(vm, p[i]); err != nil {
			return nil, err
		}
	}
	n, err := clampArg(vm, p[3])
	if err != nil {
		return nil, err
	}
	return strResult(vm, strings.Replace(s[0], s[1], s[2], int(n)))
}

// findSub is str.find, or str.index when raising is set; both return the
// index in code points.
func (r *Runtime) findSub(raise bool) hostFunc {
	return func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		s, err := strOf(vm, p[0])
		if err != nil {
			return nil, err
		}
		sub, err := strOf(vm, p[1])
		if err != nil {
			return nil, err
		}
		at := strings.Index(s, sub)
		if at < 0 && raise {
			return nil, &Raise{"ValueError", "substring not found"}
		}
		if at >= 0 {
			at = utf8.RuneCountInString(s[:at])
		}
		w, err := wordOf(vm, int64(at))
		return []types.Boxed{w}, err
	}
}

func (r *Runtime) pad(kind padKind) hostFunc {
	return func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		s, err := strOf(vm, p[0])
		if err != nil {
			return nil, err
		}
		width, err := clampArg(vm, p[1])
		if err != nil {
			return nil, err
		}
		fill, err := strOf(vm, p[2])
		if err != nil {
			return nil, err
		}
		if utf8.RuneCountInString(fill) != 1 {
			return nil, &Raise{"TypeError", "The fill character must be exactly one character long"}
		}
		n := utf8.RuneCountInString(s)
		total := int(width) - n
		if width <= int64(n) {
			return strResult(vm, s)
		}
		left := 0
		switch kind {
		case padCenter:
			left = total/2 + total&int(width)&1
		case padRight:
			left = total
		}
		return strResult(vm, strings.Repeat(fill, left)+s+strings.Repeat(fill, total-left))
	}
}

func (r *Runtime) zfill(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	s, err := strOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	width, err := clampArg(vm, p[1])
	if err != nil {
		return nil, err
	}
	n := utf8.RuneCountInString(s)
	if width <= int64(n) {
		return strResult(vm, s)
	}
	zeros := strings.Repeat("0", int(width)-n)
	if s != "" && (s[0] == '+' || s[0] == '-') {
		return strResult(vm, s[:1]+zeros+s[1:])
	}
	return strResult(vm, zeros+s)
}

func (r *Runtime) strip(space func(string, func(rune) bool) string, chars func(string, string) string) hostFunc {
	return func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		s, err := strOf(vm, p[0])
		if err != nil {
			return nil, err
		}
		set, none, err := optStrOf(vm, p[1])
		if err != nil {
			return nil, err
		}
		if none {
			return strResult(vm, space(s, unicode.IsSpace))
		}
		return strResult(vm, chars(s, set))
	}
}

// optStrOf reads a str that may be None.
func optStrOf(vm *interp.Interpreter, w types.Boxed) (s string, none bool, err error) {
	if w.Kind() == types.KindRef && w.Ref() == 0 {
		return "", true, nil
	}
	s, err = strOf(vm, w)
	return s, false, err
}

// chars is list(s): the code points as strings.
func (r *Runtime) chars(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	s, err := strOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	parts := make([]string, 0, len(s))
	for _, c := range s {
		parts = append(parts, string(c))
	}
	return strArray(vm, parts)
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	c, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(c)) + strings.ToLower(s[n:])
}

func title(s string) string {
	var b strings.Builder
	prev := false
	for _, c := range s {
		if unicode.IsLetter(c) {
			if prev {
				b.WriteRune(unicode.ToLower(c))
			} else {
				b.WriteRune(unicode.ToUpper(c))
			}
			prev = true
			continue
		}
		prev = false
		b.WriteRune(c)
	}
	return b.String()
}

// strArray makes the list<str> of parts.
func strArray(vm *interp.Interpreter, parts []string) ([]types.Boxed, error) {
	arr := types.NewArray(nil, types.NewArrayType(types.TypeString()), 0)
	for _, part := range parts {
		addr, err := vm.Alloc(types.String(part))
		if err != nil {
			return nil, err
		}
		arr.Append(types.BoxRef(addr))
	}
	addr, err := vm.Alloc(arr)
	if err != nil {
		return nil, err
	}
	return []types.Boxed{types.BoxRef(addr)}, nil
}
