package compiler

import (
	"github.com/siyul-park/spry/ast"
	"github.com/siyul-park/spry/builtins"
	"github.com/siyul-park/spry/ssa"
)

// hostMethod is a builtin method or operator that a host function implements.
// use lists the operands passed, in order; the others must be None (a
// defaulted start or end).
type hostMethod struct {
	module, name string
	sig          builtins.Signature
	use          []int
}

var (
	sigAnyKind = builtins.Signature{Params: []string{"any", "str"}, Result: "any"}
	sigAny2Any = builtins.Signature{Params: []string{"any", "any"}, Result: "any"}
	sigAny2Int = builtins.Signature{Params: []string{"any", "any"}, Result: "int"}
	sigAnyInt  = builtins.Signature{Params: []string{"any", "int"}, Result: "any"}
	sigAny2Cmp = builtins.Signature{Params: []string{"any", "any"}, Result: "i1"}
	sigAnyNone = builtins.Signature{Params: []string{"any"}, Result: "none"}
	sigAnyIns  = builtins.Signature{Params: []string{"any", "int", "any"}, Result: "none"}
	sigAny2Non = builtins.Signature{Params: []string{"any", "any"}, Result: "none"}
	sigStr1    = builtins.Signature{Params: []string{"str"}, Result: "str"}
	sigStrB    = builtins.Signature{Params: []string{"str"}, Result: "i1"}
	sigStr2    = builtins.Signature{Params: []string{"str", "str"}, Result: "str"}
	sigStr2B   = builtins.Signature{Params: []string{"str", "str"}, Result: "i1"}
	sigStr2I   = builtins.Signature{Params: []string{"str", "str"}, Result: "int"}
	sigStrPad  = builtins.Signature{Params: []string{"str", "int", "str"}, Result: "str"}
	sigStrSplt = builtins.Signature{Params: []string{"str", "str", "int"}, Result: "any"}
	sigStrJoin = builtins.Signature{Params: []string{"str", "any"}, Result: "str"}
	sigStrRepl = builtins.Signature{Params: []string{"str", "str", "str", "int"}, Result: "str"}
	sigStrMul  = builtins.Signature{Params: []string{"str", "int"}, Result: "str"}
	sigStrZ    = builtins.Signature{Params: []string{"str", "int"}, Result: "str"}
)

// methods maps ssa.Function.Source of an extern to its host function.
var methods = map[string]hostMethod{
	"list.__add__":    seq("add", sigAny2Any, 0, 1),
	"list.__iadd__":   seq("iadd", sigAny2Any, 0, 1),
	"list.__mul__":    seq("mul", sigAnyInt, 0, 1),
	"list.__rmul__":   seq("mul", sigAnyInt, 0, 1),
	"tuple.__rmul__":  seq("mul", sigAnyInt, 0, 1),
	"list.__eq__":     seq("eq", sigAny2Cmp, 0, 1),
	"tuple.__eq__":    seq("eq", sigAny2Cmp, 0, 1),
	"list.__lt__":     seq("lt", sigAny2Cmp, 0, 1),
	"list.__le__":     seq("le", sigAny2Cmp, 0, 1),
	"list.__gt__":     seq("gt", sigAny2Cmp, 0, 1),
	"list.__ge__":     seq("ge", sigAny2Cmp, 0, 1),
	"tuple.__lt__":    seq("lt", sigAny2Cmp, 0, 1),
	"tuple.__le__":    seq("le", sigAny2Cmp, 0, 1),
	"tuple.__gt__":    seq("gt", sigAny2Cmp, 0, 1),
	"tuple.__ge__":    seq("ge", sigAny2Cmp, 0, 1),
	"tuple.__add__":   seq("add", sigAny2Any, 0, 1),
	"tuple.__box__":   seq("tbox", sigAnyAny, 0),
	"tuple.__unbox__": seq("tunbox", sigAnyKind, 0, 1),
	"tuple.__mul__":   seq("mul", sigAnyInt, 0, 1),
	"list.pop":        seq("pop", sigAnyInt, 0, 1),
	"list.insert":     seq("insert", sigAnyIns, 0, 1, 2),
	"list.extend":     seq("extend", sigAny2Non, 0, 1),
	"list.reverse":    seq("reverse", sigAnyNone, 0),
	"list.count":      seq("count", sigAny2Int, 0, 1),

	"str.upper":      strm("upper", sigStr1, 0),
	"str.lower":      strm("lower", sigStr1, 0),
	"str.capitalize": strm("capitalize", sigStr1, 0),
	"str.title":      strm("title", sigStr1, 0),
	"str.isdigit":    strm("isdigit", sigStrB, 0),
	"str.isalpha":    strm("isalpha", sigStrB, 0),
	"str.isspace":    strm("isspace", sigStrB, 0),
	"str.strip":      strm("strip", sigStr2, 0, 1),
	"str.lstrip":     strm("lstrip", sigStr2, 0, 1),
	"str.rstrip":     strm("rstrip", sigStr2, 0, 1),
	"str.split":      strm("split", sigStrSplt, 0, 1, 2),
	"str.join":       strm("join", sigStrJoin, 0, 1),
	"str.replace":    strm("replace", sigStrRepl, 0, 1, 2, 3),
	"str.center":     strm("center", sigStrPad, 0, 1, 2),
	"str.ljust":      strm("ljust", sigStrPad, 0, 1, 2),
	"str.rjust":      strm("rjust", sigStrPad, 0, 1, 2),
	"str.zfill":      strm("zfill", sigStrZ, 0, 1),
	"str.startswith": strm("startswith", sigStr2B, 0, 1),
	"str.endswith":   strm("endswith", sigStr2B, 0, 1),
	"str.find":       strm("find", sigStr2I, 0, 1),
	"str.index":      strm("strindex", sigStr2I, 0, 1),
	"str.count":      strm("count", sigStr2I, 0, 1),
	"str.__mul__":    strm("mul", sigStrMul, 0, 1),
}

func seq(name string, sig builtins.Signature, use ...int) hostMethod {
	return hostMethod{"spry.seq", name, sig, use}
}

func strm(name string, sig builtins.Signature, use ...int) hostMethod {
	return hostMethod{"spry.str", name, sig, use}
}

// method lowers the call of an extern that has a host function.
func (l *lowerer) method(in *ssa.Instr) {
	if l.tableMethod(in) {
		return
	}
	m, ok := methods[in.Callee.Source]
	if !ok {
		l.unsupported(in, "builtin "+in.Callee.Name)
	}
	used := map[int]bool{}
	for _, i := range m.use {
		used[i] = true
	}
	for i, a := range in.Args {
		if used[i] {
			continue
		}
		if c, ok := resolve(a).(*ssa.Const); !ok || c.Value != (ast.None{}) {
			l.unsupported(in, "builtin "+in.Callee.Name+" with a start or end")
		}
	}
	for i, k := range m.use {
		if k >= len(in.Args) {
			l.unsupported(in, "builtin "+in.Callee.Name+" with fewer arguments")
		}
		l.methodArg(in, m, i, in.Args[k])
	}
	l.hostCall(m.module, m.name, m.sig)
}

// methodArg pushes an operand for the parameter i of the host function: a
// parameter of type str takes the str, int the word of an integer.
func (l *lowerer) methodArg(in *ssa.Instr, m hostMethod, i int, a ssa.Value) {
	switch m.sig.Params[i] {
	case "int":
		l.pushInt(a)
	case "str":
		if k := staticType(a).Kind; k != ssa.KindStr && k != ssa.KindNone {
			l.unsupported(in, "builtin "+in.Callee.Name+" with a "+staticType(a).String()+" operand")
		}
		l.push(a)
	default:
		l.pushSeqOperand(in, a)
	}
}

// pushSeqOperand pushes a sequence operand of a host function, which reads an
// array: a fixed tuple is gathered into an array of its element type, when the
// elements share one.
func (l *lowerer) pushSeqOperand(in *ssa.Instr, a ssa.Value) {
	from := staticType(a)
	if from.Kind != ssa.KindTuple || from.Variadic || from.Nullable || !gathersTuple(in.Callee.Source) {
		l.push(a)
		return
	}
	if len(from.Elems) == 0 {
		l.gatherTuple(a, from, ssa.Type{Kind: ssa.KindTuple, Elems: []ssa.Type{{Kind: ssa.KindAny}}, Variadic: true})
		return
	}
	for _, e := range from.Elems[1:] {
		if e.String() != from.Elems[0].String() {
			l.unsupported(in, "builtin "+in.Callee.Name+" of the tuple "+from.String()+" whose elements differ in type")
		}
	}
	l.gatherTuple(a, from, ssa.Type{Kind: ssa.KindTuple, Elems: from.Elems[:1], Variadic: true})
}

// gathersTuple reports whether the host function of a tuple method reads an
// array: the comparisons read a fixed tuple's struct as it is.
func gathersTuple(source string) bool {
	switch source {
	case "tuple.__add__", "tuple.__mul__", "tuple.__rmul__":
		return true
	}
	return false
}
