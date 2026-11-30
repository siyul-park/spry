package compiler

import (
	"fmt"

	"github.com/siyul-park/minivm/instr"
	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/ast"
	"github.com/siyul-park/spry/builtins"
	"github.com/siyul-park/spry/ssa"
)

var (
	sigSort      = builtins.Signature{Params: []string{"any", "i1", "i32"}, Result: "any"}
	sigWriteAll  = builtins.Signature{Params: []string{"any", "any", "any"}, Result: "none"}
	sigStrIntInt = builtins.Signature{Params: []string{"str", "int"}, Result: "int"}
	sigStrF64    = builtins.Signature{Params: []string{"str"}, Result: "f64"}
)

// extern lowers a call of a function the stubs declare. The Python-visible
// builtins take `any` operands and tuples, which the compiler does not
// materialize for scalars: it selects the typed host function from the static
// type of each operand instead (docs/compiler.md).
func (l *lowerer) extern(in *ssa.Instr) {
	callee := in.Callee
	if callee.Module.Name == "math" {
		l.mathCall(in)
		return
	}
	if callee.Module.Name != "builtins" {
		l.unsupported(in, "call of "+qualified(callee))
	}
	if cls, ok := exceptionClass(in); ok {
		l.newException(in, cls)
		return
	}
	for _, a := range in.Args {
		if k := staticType(a).Kind; k == ssa.KindGen || k == ssa.KindIter {
			l.unsupported(in, "a generator or iterator passed to "+callee.Name+": builtins over a generator are compiled loops at the call site, and a host function resumes a coroutine only after minivm#390")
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
	case "ord":
		l.ord(in)
	case "round":
		l.round(in)
	case "divmod":
		l.divmod(in)
	case "chr":
		l.pushInt(in.Args[0])
		l.hostCall("spry.str", "chrint", sigIntStr)
	case "__sortfloats__":
		l.sortList(in, builtins.SortFloat)
	case "__sortints__":
		l.sortList(in, builtins.SortInt)
	case "__sortstrs__":
		l.sortList(in, builtins.SortStr)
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
// time are joined at compile time; a computed sep or end is read at run time,
// and a computed tuple is written by spry.str.writeall. flush has no effect
// because every write goes straight to the writer of the interpreter.
func (l *lowerer) print(in *ssa.Instr) {
	if c, ok := resolve(in.Args[3]).(*ssa.Const); !ok || c.Value != (ast.None{}) {
		l.unsupported(in, "print to a file")
	}
	tuple, ok := resolve(in.Args[0]).(*ssa.Instr)
	if !ok || l.p.folded[tuple] != in {
		l.push(in.Args[0])
		l.push(in.Args[1])
		l.push(in.Args[2])
		l.hostCall("spry.str", "writeall", sigWriteAll)
		return
	}
	sep, sepConst := strArg(in.Args[1], " ")
	end, endConst := strArg(in.Args[2], "\n")
	// A part is a text known at compile time, an item, or (v is the sep or
	// end argument) a separator that is read at run time.
	type part struct {
		text string
		v    ssa.Value
		def  string
		item bool
	}
	var parts []part
	text := func(s string) {
		if n := len(parts); n > 0 && !parts[n-1].item && parts[n-1].v == nil {
			parts[n-1].text += s
			return
		}
		parts = append(parts, part{text: s})
	}
	for i, e := range tuple.Args {
		switch {
		case i == 0:
		case sepConst:
			text(sep)
		default:
			parts = append(parts, part{v: in.Args[1], def: " "})
		}
		if c, ok := resolve(e).(*ssa.Const); ok {
			if s, ok := constText(c); ok {
				text(s)
				continue
			}
		}
		parts = append(parts, part{v: e, item: true})
	}
	if endConst {
		text(end)
	} else {
		parts = append(parts, part{v: in.Args[2], def: "\n"})
	}
	for i, p := range parts {
		switch {
		case p.item:
			l.toStr(p.v)
		case p.v != nil:
			l.push(p.v)
			l.constGet(vmString(p.def))
			l.hostCall("spry.str", "dflt", sigAnyStrStr)
		default:
			l.constGet(vmString(p.text))
		}
		if i > 0 {
			l.emit(instr.STRING_CONCAT)
		}
	}
	l.hostCall("spry.str", "write", sigStrNone)
}

// strArg is a str or None argument known at compile time: its text, or def
// for None. It reports false for a computed one.
func strArg(v ssa.Value, def string) (string, bool) {
	c, ok := resolve(v).(*ssa.Const)
	if !ok {
		return "", false
	}
	switch s := c.Value.(type) {
	case ast.Str:
		return string(s), true
	case ast.None:
		return def, true
	}
	return "", false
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

func (l *lowerer) repr(v ssa.Value) {
	switch t := staticType(v); {
	case t.Kind == ssa.KindStr:
		l.push(v)
		l.hostCall("spry.str", "repr", sigStrStr)
	case t.Kind == ssa.KindAny && l.u.hasText():
		l.push(v)
		l.dynText("__repr__")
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
	if len(in.Args) == 2 {
		if k := staticType(in.Args[0]).Kind; k != ssa.KindStr {
			l.unsupported(in, "int() with a base of a "+staticType(in.Args[0]).String())
		}
		l.push(in.Args[0])
		l.pushInt(in.Args[1])
		l.hostCall("spry.int", "parsebase", sigStrIntInt)
		return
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
	case ssa.KindI1:
		l.push(a)
		l.emit(instr.I32_TO_F64_S)
	case ssa.KindStr:
		l.push(a)
		l.hostCall("spry.float", "parse", sigStrF64)
	default:
		l.unsupported(in, "float() of "+staticType(a).String())
	}
}

func (l *lowerer) abs(in *ssa.Instr) {
	switch in.Typ.Kind {
	case ssa.KindInt:
		l.intAbs(in.Args[0])
	case ssa.KindF64:
		l.push(in.Args[0])
		l.emit(instr.F64_ABS)
	default:
		l.unsupported(in, fmt.Sprintf("abs of %s", in.Typ))
	}
}

// ord is the code point of a str of one character; a bytes operand is not
// lowered yet.
func (l *lowerer) ord(in *ssa.Instr) {
	if k := staticType(in.Args[0]).Kind; k != ssa.KindStr {
		l.unsupported(in, "ord of "+staticType(in.Args[0]).String())
	}
	l.push(in.Args[0])
	l.hostCall("spry.str", "ord", sigStrInt)
}

// intAbs is abs of an int: the i64 word is negated with the overflow check
// when it is below zero, and the host function takes a bigint and the one
// i64 that has no negation.
func (l *lowerer) intAbs(a ssa.Value) {
	slow := func() {
		l.push(a)
		l.hostCall("spry.int", "abs", sigInt1)
	}
	if !l.isWordable(a) {
		slow()
		return
	}
	s := l.newSite()
	l.guard(s, a)
	v := l.scratch(vmtypes.TypeI64())
	l.pushWord(a)
	l.emit(instr.LOCAL_SET, uint64(v))
	l.emit(instr.I64_CONST, 0)
	l.emit(instr.LOCAL_GET, uint64(v))
	l.emit(instr.I64_SUB_OVF_S)
	s.toOvf()
	l.emit(instr.LOCAL_GET, uint64(v))
	l.emit(instr.LOCAL_GET, uint64(v))
	l.emit(instr.I64_CONST, 0)
	l.emit(instr.I64_LT_S)
	l.emit(instr.SELECT)
	s.finish(slow)
}

// sortList sorts the items of a list of floats, ints or strs in the host,
// which compares them as CPython does; a stable sort keeps the order of equal
// items when reverse is set, as sorted(reverse=True) does.
func (l *lowerer) sortList(in *ssa.Instr, kind uint64) {
	l.push(in.Args[0])
	l.push(in.Args[1])
	l.emit(instr.I32_CONST, kind)
	l.hostCall("spry.seq", "sort", sigSort)
}

// round lowers round(x) and round(x, n) of a float: the host rounds the exact
// binary value half to even, as CPython does, to an int or to a float.
func (l *lowerer) round(in *ssa.Instr) {
	if staticType(in.Args[0]).Kind == ssa.KindInt {
		l.push(in.Args[0])
		if staticType(in.Args[1]).Kind != ssa.KindNone {
			l.pushInt(in.Args[1])
			l.hostCall("spry.int", "round", sigInt2)
		}
		return
	}
	if staticType(in.Args[0]).Kind != ssa.KindF64 {
		l.unsupported(in, "round of "+staticType(in.Args[0]).String())
	}
	l.push(in.Args[0])
	if staticType(in.Args[1]).Kind == ssa.KindNone {
		l.hostCall("spry.float", "roundint", sigF64Int)
		return
	}
	l.pushInt(in.Args[1])
	l.hostCall("spry.float", "round", sigF64IntF64)
}

// divmod lowers divmod(x, y) of two ints or two floats as the floor quotient
// and the modulo, both from the host, gathered into the struct of the pair.
// The quotient comes first, so a zero divisor raises the error of //.
func (l *lowerer) divmod(in *ssa.Instr) {
	k := staticType(in.Args[0]).Kind
	if (k != ssa.KindInt && k != ssa.KindF64) || staticType(in.Args[1]).Kind != k || in.Typ.Kind != ssa.KindTuple {
		l.unsupported(in, "divmod of "+staticType(in.Args[0]).String()+" and "+staticType(in.Args[1]).String())
	}
	for _, name := range []string{"floordiv", "mod"} {
		l.push(in.Args[0])
		l.push(in.Args[1])
		if k == ssa.KindInt {
			l.hostCall("spry.int", name, sigInt2)
		} else {
			l.hostCall("spry.float", name, sigF64Op)
		}
	}
	l.emit(instr.STRUCT_NEW, l.typeIdx(mustVMType(in.Typ)))
}
