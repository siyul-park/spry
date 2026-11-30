package builtins

import (
	"strings"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

// shape is a parsed IR type: just what repr needs.
type shape struct {
	kind     string // int f64 i1 str none any list tuple
	elems    []*shape
	variadic bool
	nullable bool
}

// NotImplementedName is the name of the function constant that stands for the
// singleton NotImplemented (the compiler emits it, the host recognizes it).
const NotImplementedName = "spry.NotImplemented"

const modRepr = "spry.repr"

var anyShape = &shape{kind: "any"}

// registerRepr binds the repr and str of lists and tuples: the compiler passes
// the IR type of the operand as text, because a list and a variadic tuple are
// both arrays.
func (r *Runtime) registerRepr() {
	r.register(modRepr, "any", Signature{[]string{"any"}, "str"}, func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		s, err := r.strDynamic(vm, p[0])
		if err != nil {
			return nil, err
		}
		return strResult(vm, s)
	})
	r.register(modRepr, "value", Signature{[]string{"any", "str"}, "str"}, func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		desc, err := strOf(vm, p[1])
		if err != nil {
			return nil, err
		}
		s, err := r.reprOf(vm, p[0], desc)
		if err != nil {
			return nil, err
		}
		return strResult(vm, s)
	})
}

// strDynamic is str() of a word of unknown type: a str is itself.
func (r *Runtime) strDynamic(vm *interp.Interpreter, w types.Boxed) (string, error) {
	if w.Kind() == types.KindRef && w.Ref() != 0 {
		if v, err := vm.Load(w.Ref()); err == nil {
			switch v := v.(type) {
			case types.String:
				return string(v), nil
			case *types.Struct:
				if r.instanceText != nil {
					if s, ok := r.instanceText(vm, v, false); ok {
						return s, nil
					}
				}
			}
		}
	}
	return r.reprShape(vm, w, anyShape)
}

// reprOf is repr() of w, a value of the IR type desc.
func (r *Runtime) reprOf(vm *interp.Interpreter, w types.Boxed, desc string) (string, error) {
	return r.reprShape(vm, w, parseShape(desc))
}

// parseShape reads an IR type such as `list<tuple<int,str>>` or `tuple<int...>`.
func parseShape(s string) *shape {
	sh, _ := parseShapeAt(s)
	return sh
}

func parseShapeAt(s string) (*shape, string) {
	end := strings.IndexAny(s, "<>,.?")
	if end < 0 {
		end = len(s)
	}
	sh := &shape{kind: s[:end]}
	rest := s[end:]
	if strings.HasPrefix(rest, "<") {
		rest = rest[1:]
		for rest != "" && rest[0] != '>' {
			var e *shape
			e, rest = parseShapeAt(rest)
			sh.elems = append(sh.elems, e)
			if strings.HasPrefix(rest, "...") {
				sh.variadic, rest = true, rest[3:]
			}
			rest = strings.TrimPrefix(rest, ",")
		}
		rest = strings.TrimPrefix(rest, ">")
	}
	if strings.HasPrefix(rest, "?") {
		sh.nullable, rest = true, rest[1:]
	}
	switch sh.kind {
	case "int", "f64", "i1", "str", "none", "list", "tuple", "dict", "set":
	default:
		sh.kind, sh.elems = "any", nil
	}
	return sh, rest
}

func (r *Runtime) reprShape(vm *interp.Interpreter, w types.Boxed, sh *shape) (string, error) {
	if w.Kind() == types.KindRef && w.Ref() == 0 {
		return "None", nil
	}
	switch sh.kind {
	case "none":
		return "None", nil
	case "f64":
		if w.Kind() != types.KindF64 {
			return "", ErrOperand
		}
		return FormatFloat(w.F64()), nil
	case "i1":
		return boolText(w.Bool()), nil
	case "int":
		x, err := Int(vm, w)
		if err != nil {
			return "", err
		}
		return x.String(), nil
	case "str":
		s, err := strOf(vm, w)
		return reprStr(s), err
	case "list":
		return r.reprItems(vm, w, "[", "]", sh, false)
	case "tuple":
		return r.reprItems(vm, w, "(", ")", sh, true)
	case "dict", "set":
		return r.reprTable(vm, w, sh)
	}
	return r.reprDynamic(vm, w)
}

// reprDynamic is repr of a word of unknown type: an array is a list and a
// struct a tuple.
func (r *Runtime) reprDynamic(vm *interp.Interpreter, w types.Boxed) (string, error) {
	switch w.Kind() {
	case types.KindF64:
		return FormatFloat(w.F64()), nil
	case types.KindI1:
		return boolText(w.Bool()), nil
	case types.KindI32:
		return r.reprShape(vm, types.BoxI64(int64(w.I32())), &shape{kind: "int"})
	case types.KindI64:
		return r.reprShape(vm, w, &shape{kind: "int"})
	}
	if w.Kind() != types.KindRef {
		return "", ErrOperand
	}
	if w.Ref() == 0 {
		return "None", nil
	}
	v, err := vm.Load(w.Ref())
	if err != nil {
		return "", err
	}
	switch v := v.(type) {
	case types.String:
		return reprStr(string(v)), nil
	case types.I64, *Bigint:
		return r.reprShape(vm, w, &shape{kind: "int"})
	case *types.Struct:
		if isInstance(v) {
			id := v.Field(0).I32()
			if r.classText != nil && r.classText(int(id)) {
				return "", &Raise{"RuntimeError", "the __str__ or __repr__ of an instance inside a container of unknown type is not supported yet"}
			}
			return r.objectRepr(vm, w, id, true)
		}
		return r.reprItems(vm, w, "(", ")", anyShape, true)
	case *types.Map:
		return r.reprTable(vm, w, &shape{kind: "dict"})
	case *types.Function:
		if v.Name == NotImplementedName {
			return "NotImplemented", nil
		}
		return r.funcText(w.Ref()), nil
	case *types.Closure:
		return r.funcText(int(v.Fn)), nil
	}
	return r.reprItems(vm, w, "[", "]", anyShape, false)
}

func (r *Runtime) reprItems(vm *interp.Interpreter, w types.Boxed, open, close string, sh *shape, tuple bool) (string, error) {
	_, ws, err := seqOf(vm, w)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(open)
	for i := 0; i < ws.n; i++ {
		if i > 0 {
			b.WriteString(", ")
		}
		e := anyShape
		switch {
		case tuple && !sh.variadic && i < len(sh.elems):
			e = sh.elems[i]
		case len(sh.elems) > 0 && (!tuple || sh.variadic):
			e = sh.elems[0]
		}
		s, err := r.reprShape(vm, ws.at(i), e)
		if err != nil {
			return "", err
		}
		b.WriteString(s)
	}
	if tuple && ws.n == 1 {
		b.WriteString(",")
	}
	b.WriteString(close)
	return b.String(), nil
}

// reprTable is repr() of a dict or a set: `{'a': 1}`, `{1, 2}`, and `set()`
// for an empty set. A map of unknown shape is a dict.
func (r *Runtime) reprTable(vm *interp.Interpreter, w types.Boxed, sh *shape) (string, error) {
	m, err := tableOf(vm, w)
	if err != nil {
		return "", err
	}
	if sh.kind == "set" && m.Len() == 0 {
		return "set()", nil
	}
	key, val := anyShape, anyShape
	if len(sh.elems) > 0 {
		key = sh.elems[0]
	}
	if sh.kind == "dict" && len(sh.elems) > 1 {
		val = sh.elems[1]
	}
	var b strings.Builder
	b.WriteString("{")
	for i, e := range entries(m) {
		if i > 0 {
			b.WriteString(", ")
		}
		k, err := r.reprShape(vm, e.key, key)
		if err != nil {
			return "", err
		}
		b.WriteString(k)
		if sh.kind == "dict" {
			v, err := r.reprShape(vm, e.value, val)
			if err != nil {
				return "", err
			}
			b.WriteString(": " + v)
		}
	}
	b.WriteString("}")
	return b.String(), nil
}

func boolText(b bool) string {
	if b {
		return "True"
	}
	return "False"
}
