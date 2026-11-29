package compiler

import (
	"fmt"

	"github.com/siyul-park/minivm/instr"
	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/ast"
	"github.com/siyul-park/spry/builtins"
	"github.com/siyul-park/spry/ssa"
)

// extern lowers a call of a function the stubs declare. The Python-visible
// builtins take `any` operands and tuples, which the compiler does not
// materialize for scalars: it selects the typed host function from the static
// type of each operand instead (docs/compiler.md).
func (l *lowerer) extern(in *ssa.Instr) {
	callee := in.Callee
	if callee.Module.Name != "builtins" {
		l.unsupported(in, "call of "+qualified(callee))
	}
	if cls, ok := exceptionClass(in); ok {
		l.newException(in, cls)
		return
	}
	for _, a := range in.Args {
		if k := staticType(a).Kind; k == ssa.KindGen || k == ssa.KindIter {
			l.unsupported(in, "a generator or iterator passed to "+callee.Name+": a host function cannot resume a coroutine")
		}
	}
	switch callee.Source {
	case "print":
		l.print(in)
	case "str.__new__":
		l.toStr(in.Args[0])
	case "repr":
		l.repr(in.Args[0])
	case "int.__new__":
		l.toInt(in)
	case "float.__new__":
		l.toFloat(in)
	case "abs":
		l.abs(in)
	case "list", "tuple":
		l.toSeq(in)
	case "range":
		l.rangeIter(in)
	default:
		l.method(in)
	}
}

// print writes the items converted with str(), joined by sep and followed by
// end, with one call of spry.str.write. Items and separators known at compile
// time are joined at compile time.
func (l *lowerer) print(in *ssa.Instr) {
	tuple, ok := resolve(in.Args[0]).(*ssa.Instr)
	if !ok || l.p.folded[tuple] != in {
		l.unsupported(in, "print of a computed tuple")
	}
	sep, end := " ", "\n"
	if s, ok := optStr(in.Args[1]); ok {
		sep = s
	} else {
		l.unsupported(in, "print with a computed sep")
	}
	if s, ok := optStr(in.Args[2]); ok {
		end = s
	} else {
		l.unsupported(in, "print with a computed end")
	}
	if c, ok := resolve(in.Args[3]).(*ssa.Const); !ok || c.Value != (ast.None{}) {
		l.unsupported(in, "print to a file")
	}
	if c, ok := resolve(in.Args[4]).(*ssa.Const); !ok || c.Value != ast.Bool(false) {
		l.unsupported(in, "print with flush")
	}
	type part struct {
		text string
		v    ssa.Value
	}
	var parts []part
	add := func(p part) {
		if n := len(parts); n > 0 && p.v == nil && parts[n-1].v == nil {
			parts[n-1].text += p.text
			return
		}
		parts = append(parts, p)
	}
	for i, e := range tuple.Args {
		if i > 0 {
			add(part{text: sep})
		}
		if c, ok := resolve(e).(*ssa.Const); ok {
			if s, ok := constText(c); ok {
				add(part{text: s})
				continue
			}
		}
		add(part{v: e})
	}
	add(part{text: end})
	for i, p := range parts {
		if p.v == nil {
			l.constGet(vmString(p.text))
		} else {
			l.toStr(p.v)
		}
		if i > 0 {
			l.emit(instr.STRING_CONCAT)
		}
	}
	l.hostCall("spry.str", "write", sigStrNone)
}

// constText is str() of a constant, computed at compile time.
func constText(c *ssa.Const) (string, bool) {
	switch v := c.Value.(type) {
	case ast.Int:
		return v.N.String(), true
	case ast.Float:
		return builtins.FormatFloat(float64(v)), true
	case ast.Bool:
		if v {
			return "True", true
		}
		return "False", true
	case ast.Str:
		return string(v), true
	case ast.None:
		return "None", true
	}
	return "", false
}

func optStr(v ssa.Value) (string, bool) {
	c, ok := resolve(v).(*ssa.Const)
	if !ok {
		return "", false
	}
	switch s := c.Value.(type) {
	case ast.Str:
		return string(s), true
	case ast.None:
		return "", false
	}
	return "", false
}

func (l *lowerer) repr(v ssa.Value) {
	switch t := staticType(v); {
	case t.Kind == ssa.KindStr:
		l.push(v)
		l.hostCall("spry.str", "repr", sigStrStr)
	case t.Kind == ssa.KindAny || t.Kind == ssa.KindClass && isException(t.Class):
		l.push(v)
		l.constGet(vmString("any"))
		l.hostCall("spry.repr", "value", sigAnyStrStr)
	default:
		l.toStr(v)
	}
}

func vmString(s string) vmtypes.Value {
	return vmtypes.String(s)
}

func (l *lowerer) toInt(in *ssa.Instr) {
	if len(in.Args) != 1 {
		l.unsupported(in, "int() with a base")
	}
	a := in.Args[0]
	switch staticType(a).Kind {
	case ssa.KindInt:
		l.push(a)
	case ssa.KindI1:
		l.push(a)
		l.emit(instr.I32_TO_I64_S)
	case ssa.KindF64:
		l.push(a)
		l.hostCall("spry.float", "toint", sigF64Int)
	case ssa.KindStr:
		l.push(a)
		l.hostCall("spry.int", "parse", sigStrInt)
	default:
		l.unsupported(in, "int() of "+staticType(a).String())
	}
}

func (l *lowerer) toFloat(in *ssa.Instr) {
	a := in.Args[0]
	switch staticType(a).Kind {
	case ssa.KindF64:
		l.push(a)
	case ssa.KindInt:
		l.push(a)
		l.hostCall("spry.int", "tofloat", sigIntF64)
	default:
		l.unsupported(in, "float() of "+staticType(a).String())
	}
}

func (l *lowerer) abs(in *ssa.Instr) {
	switch in.Typ.Kind {
	case ssa.KindInt:
		l.push(in.Args[0])
		l.hostCall("spry.int", "abs", sigInt1)
	case ssa.KindF64:
		l.push(in.Args[0])
		l.emit(instr.F64_ABS)
	default:
		l.unsupported(in, fmt.Sprintf("abs of %s", in.Typ))
	}
}
