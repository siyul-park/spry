package compiler

import (
	"fmt"
	"strings"

	"github.com/siyul-park/minivm/instr"
	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/builtins"
	"github.com/siyul-park/spry/ssa"
)

// Exceptions (ADR 0013). An exception instance is a class struct whose
// BaseException prefix holds the Python fields (args, __cause__, __context__,
// __suppress_context__, __traceback__). `raise` wraps the instance in a minivm
// Error whose code is ErrorCodeUserBase plus the class ID and throws it; an
// instruction with an exception edge is a protected range of the handler
// table whose catch stub copies the edge's arguments and enters the handler.
// The Error stays reachable from the instance as __traceback__, so a reraise
// throws the same Error and keeps the frames of its first raise.

// exceptionRange is a protected range of the handler table: the code of one
// instruction with an exception edge, or of its cold paths.
type exceptionRange struct {
	start, end instr.Label
	g          *guard
	endIdx     int // len(srcs) where the range ends, to merge adjacent ranges
}

// guard is the catch stub of an exception edge. Instructions whose edges lead
// to the same block with the same arguments share one.
type guard struct {
	edge  ssa.Edge
	catch instr.Label
	src   uint32
}

type guardKey struct {
	block *ssa.Block
	args  string
}

var sigAnyAny = builtins.Signature{Params: []string{"any"}, Result: "any"}

// builtinExceptions are the exception classes that a trap or a host function
// can raise, with their base: a program that has a handler gets each of them
// in its class table, since the landing helper builds an instance of the class
// the failure names.
var builtinExceptions = []struct{ name, base string }{
	{"BaseException", ""}, {"Exception", "BaseException"}, {"ArithmeticError", "Exception"},
	{"ZeroDivisionError", "ArithmeticError"}, {"OverflowError", "ArithmeticError"},
	{"LookupError", "Exception"}, {"IndexError", "LookupError"}, {"KeyError", "LookupError"},
	{"ValueError", "Exception"}, {"TypeError", "Exception"}, {"AttributeError", "Exception"},
	{"NameError", "Exception"}, {"RuntimeError", "Exception"}, {"RecursionError", "RuntimeError"},
	{"MemoryError", "Exception"}, {"StopIteration", "Exception"}, {"AssertionError", "Exception"},
}

// later defers a cold path to the end of the function, covered by the guard
// that is active where it is deferred.
func (l *lowerer) later(path func()) {
	g := l.covered
	l.cold = append(l.cold, func() {
		if g == nil {
			path()
			return
		}
		l.within(g, path)
	})
}

// guarded lowers an instruction with an exception edge: its code is covered by
// the catch stub of the edge, and the normal edge follows it.
func (l *lowerer) guarded(in *ssa.Instr, bi int, body func()) {
	l.within(l.guardOf(in.Except), func() {
		body()
		l.edge(in.Succs[0])
		l.jump(in.Succs[0], bi)
	})
}

// within emits code that the handler table covers with g.
func (l *lowerer) within(g *guard, emit func()) {
	saved := l.covered
	l.covered = g
	start, begin := l.fb.Label(), len(l.srcs)
	l.fb.Bind(start)
	emit()
	l.covered = saved
	end := l.fb.Label()
	l.fb.Bind(end)
	if len(l.srcs) == begin {
		return
	}
	if n := len(l.ranges); n > 0 && l.ranges[n-1].g == g && l.ranges[n-1].endIdx == begin {
		l.ranges[n-1].end, l.ranges[n-1].endIdx = end, len(l.srcs)
		return
	}
	l.ranges = append(l.ranges, exceptionRange{start: start, end: end, g: g, endIdx: len(l.srcs)})
}

func (l *lowerer) guardOf(e *ssa.Edge) *guard {
	var key strings.Builder
	for _, a := range e.Args {
		fmt.Fprintf(&key, "%p;", resolve(a))
	}
	k := guardKey{e.Block, key.String()}
	if g := l.guards[k]; g != nil {
		return g
	}
	g := &guard{edge: *e, catch: l.fb.Label(), src: l.cur}
	if l.guards == nil {
		l.guards = map[guardKey]*guard{}
	}
	l.guards[k] = g
	l.stubs = append(l.stubs, g)
	return g
}

// emitStubs writes the catch stubs. The Error that minivm pushes is kept in a
// local of the handler block, for its landingpad, while the edge's arguments
// are copied into the parameters of the handler.
func (l *lowerer) emitStubs() {
	for _, g := range l.stubs {
		l.cur = g.src
		l.fb.Bind(g.catch)
		l.emit(instr.LOCAL_SET, uint64(l.errorSlot(g.edge.Block)))
		l.edge(g.edge)
		l.br(l.labels[g.edge.Block.Index])
	}
}

// declareRanges registers the protected ranges once the number of locals is
// final: the handler restores the operand stack to the locals.
func (l *lowerer) declareRanges() {
	for _, r := range l.ranges {
		l.fb.Try(r.start, r.end, r.g.catch, l.nslots)
	}
}

// landingPad lowers landingpad: the exception instance of the Error that the
// catch stub left in the local of its block.
func (l *lowerer) landingPad(in *ssa.Instr, b *ssa.Block) {
	l.emit(instr.LOCAL_GET, uint64(l.errorSlot(b)))
	l.callConst(l.u.landing())
}

// errorSlot is the local that holds the Error a handler block was entered with.
func (l *lowerer) errorSlot(b *ssa.Block) int {
	if slot, ok := l.errSlots[b]; ok {
		return slot
	}
	if l.errSlots == nil {
		l.errSlots = map[*ssa.Block]int{}
	}
	slot := l.nslots
	l.errSlots[b] = slot
	l.extra = append(l.extra, vmtypes.TypeAny())
	l.nslots++
	return slot
}

// exceptionHelpers: the landing helper is built once per program.
//
//	spry.exc.landing(err any) any
//
// An Error with a code from ErrorCodeUserBase carries the instance as its
// payload, and the helper records the Error in its __traceback__ (no host
// call). Any other Error is a trap or a host failure: the host function
// spry.exc.make builds the instance of its class, which `interp` provides.
func (u *unit) landing() *vmtypes.Function {
	typ := &vmtypes.FunctionType{Params: []vmtypes.Type{vmtypes.TypeAny()}, Returns: []vmtypes.Type{vmtypes.TypeAny()}}
	return u.helper("spry.exc.landing", typ, func(fb *vmtypes.FunctionBuilder) {
		base := u.baseException()
		st, err := classStruct(base)
		if err != nil {
			gen("BaseException: %v", err)
		}
		tb, _, _ := fieldIndex(base, "__traceback__")
		host := fb.Label()
		fb.Emit(instr.LOCAL_GET, 0)
		fb.Emit(instr.ERROR_CODE)
		fb.Emit(instr.I32_CONST, uint64(vmtypes.ErrorCodeUserBase))
		fb.Emit(instr.I32_LT_S)
		fb.BrIf(host)
		fb.Emit(instr.LOCAL_GET, 0)
		fb.Emit(instr.ERROR_GET)
		fb.Emit(instr.REF_CAST, uint64(u.pb.Type(st)))
		fb.Emit(instr.DUP)
		fb.Emit(instr.I32_CONST, uint64(tb))
		fb.Emit(instr.LOCAL_GET, 0)
		fb.Emit(instr.STRUCT_SET)
		fb.Emit(instr.RETURN)
		fb.Bind(host)
		fb.Emit(instr.LOCAL_GET, 0)
		fb.Emit(instr.CONST_GET, uint64(u.pb.Const(u.importOf("spry.exc", "make", sigAnyAny))))
		fb.Emit(instr.CALL)
		fb.Emit(instr.RETURN)
	})
}

// baseException is the class that holds the fields every exception has.
func (u *unit) baseException() *ssa.Class {
	if c := u.findBase(); c != nil {
		return c
	}
	gen("the program has handlers but no BaseException class")
	return nil
}

// withExceptionClasses adds the builtin exception classes that p lacks when
// one of its functions has a handler. The classes of p are kept as they are.
func withExceptionClasses(p *ssa.Program) []*ssa.Class {
	classes := append([]*ssa.Class(nil), p.Classes...)
	if !hasHandler(p) {
		return classes
	}
	byName := map[string]*ssa.Class{}
	for _, c := range classes {
		if c.Extern {
			byName[c.Name] = c
		}
	}
	for _, b := range builtinExceptions {
		if byName[b.name] != nil {
			continue
		}
		c := &ssa.Class{Name: b.name, Extern: true}
		if b.base == "" {
			c.Fields = baseFields(c)
		} else {
			base := byName[b.base]
			c.Bases = []*ssa.Class{base}
			c.Fields = append([]ssa.Field(nil), base.Fields...)
		}
		byName[b.name] = c
		classes = append(classes, c)
	}
	return classes
}

// baseFields are the fields of BaseException, as the stubs declare them
// (types/lib/builtins.py).
func baseFields(base *ssa.Class) []ssa.Field {
	nullable := ssa.Type{Kind: ssa.KindClass, Class: base, Nullable: true}
	args := ssa.Type{Kind: ssa.KindTuple, Elems: []ssa.Type{{Kind: ssa.KindAny}}, Variadic: true}
	return []ssa.Field{
		{Name: "args", Type: args, Owner: base},
		{Name: "__cause__", Type: nullable, Owner: base},
		{Name: "__context__", Type: nullable, Owner: base},
		{Name: "__suppress_context__", Type: ssa.Type{Kind: ssa.KindI1}, Owner: base},
		{Name: "__traceback__", Type: ssa.Type{Kind: ssa.KindAny}, Owner: base},
	}
}

// hasHandler reports whether a function of p has an exception edge to a handler.
func hasHandler(p *ssa.Program) bool {
	for _, m := range p.Modules {
		for _, f := range m.Functions {
			for _, b := range f.Blocks {
				if len(b.Instrs) > 0 && b.Instrs[0].Op == ssa.OpLandingPad {
					return true
				}
			}
		}
	}
	return false
}

// exceptionClass reports the class of the builtin exception that in
// constructs: a call of BaseException.__init__ or of the function of the
// builder that makes one for a failure of the language.
func exceptionClass(in *ssa.Instr) (*ssa.Class, bool) {
	t := in.Typ
	if in.Op != ssa.OpCall || t.Kind != ssa.KindClass || t.Nullable || t.Class == nil || !t.Class.Extern || in.Callee.Blocks != nil {
		return nil, false
	}
	if _, _, ok := fieldIndex(t.Class, "args"); !ok {
		return nil, false
	}
	src := in.Callee.Source
	return t.Class, src == "BaseException.__init__" || src == t.Class.Name
}

// newException lowers the construction of a builtin exception in place: the
// struct with its class ID and args, and the `code` of SystemExit or the
// `value` of StopIteration that CPython derives from them.
func (l *lowerer) newException(in *ssa.Instr, cls *ssa.Class) {
	st, err := classStruct(cls)
	if err != nil {
		gen("%s: %v", qualified(l.f), err)
	}
	l.emit(instr.STRUCT_NEW_DEFAULT, l.typeIdx(st))
	l.emit(instr.DUP)
	l.emit(instr.I32_CONST, 0)
	l.emit(instr.I32_CONST, uint64(l.classIDOf(cls)))
	l.emit(instr.STRUCT_SET)
	l.nullExceptionFields(cls)
	args := l.pushArgs(in)
	l.storeException(cls, "args", func() { l.emit(instr.LOCAL_GET, uint64(args)) })
	l.storeDerived(in, cls, args)
}

// pushArgs builds the args array of the construction in a scratch local,
// which it returns.
func (l *lowerer) pushArgs(in *ssa.Instr) int {
	arr := vmtypes.NewArrayType(vmtypes.TypeAny())
	args := l.scratch(arr)
	if len(in.Args) > 0 && staticType(in.Args[0]).Kind == ssa.KindTuple {
		l.push(in.Args[0])
	} else {
		for _, a := range in.Args {
			l.pushItem(ssa.Type{Kind: ssa.KindStr}, a)
		}
		l.emit(instr.I32_CONST, uint64(len(in.Args)))
		l.emit(instr.ARRAY_NEW, l.typeIdx(arr))
	}
	l.emit(instr.LOCAL_SET, uint64(args))
	return args
}

// storeDerived stores the `code` of SystemExit and the `value` of
// StopIteration into the struct on top of the stack, which stays.
func (l *lowerer) storeDerived(in *ssa.Instr, cls *ssa.Class, args int) {
	for _, derived := range []struct{ base, field string }{{"SystemExit", "code"}, {"StopIteration", "value"}} {
		if idx, _, ok := fieldIndex(cls, derived.field); ok && derivesNamed(cls, derived.base) {
			l.emit(instr.DUP)
			l.emit(instr.I32_CONST, uint64(idx))
			l.pushDerived(in, args)
			l.emit(instr.STRUCT_SET)
		}
	}
}

// storeException stores the value that push leaves into field name of the
// struct on top of the stack, which stays.
func (l *lowerer) storeException(cls *ssa.Class, name string, push func()) {
	idx, _, _ := fieldIndex(cls, name)
	l.emit(instr.DUP)
	l.emit(instr.I32_CONST, uint64(idx))
	push()
	l.emit(instr.STRUCT_SET)
}

// pushDerived pushes what CPython derives from the args of SystemExit and
// StopIteration: None for none, the argument for one, the tuple for more.
func (l *lowerer) pushDerived(in *ssa.Instr, args int) {
	n := -1
	if len(in.Args) > 0 {
		if t, ok := resolve(in.Args[0]).(*ssa.Instr); ok && t.Op == ssa.OpNewTuple {
			n = len(t.Args)
		}
	} else {
		n = 0
	}
	switch n {
	case 0:
		l.emit(instr.REF_NULL)
	case 1:
		l.emit(instr.LOCAL_GET, uint64(args))
		l.emit(instr.I32_CONST, 0)
		l.emit(instr.ARRAY_GET)
	default:
		l.emit(instr.LOCAL_GET, uint64(args))
	}
}

// typeOf lowers typeof of an exception: the class of the value, for the
// first argument of __exit__. A class object is its class ID (classobj); here
// it is the ID plus one, so that an any slot never holds a null for `is None`.
func (l *lowerer) typeOf(in *ssa.Instr) {
	l.pushClassID(in.Args[0])
	l.emit(instr.I32_CONST, 1)
	l.emit(instr.I32_ADD)
}

// dynAttr lowers the dynamic read or write of a field of BaseException on a
// value of unknown type, which `with` and `raise ... from` use on the
// exception they handle. Any other dynamic attribute needs the host.
func (l *lowerer) dynAttr(in *ssa.Instr) {
	if base := l.u.findBase(); base == nil || !hasField(base, in.Attr) {
		l.unsupported(in, "dynamic attribute "+in.Attr+": the receiver is any and the attribute is not a field of BaseException, which needs a lookup by name at run time (step 17b)")
	}
	l.pushBase(in.Args[0])
	l.emit(instr.I32_CONST, uint64(l.baseIndex(in.Attr)))
	if in.Op == ssa.OpDynSetAttr {
		l.push(in.Args[1])
		l.emit(instr.STRUCT_SET)
		return
	}
	l.emit(instr.STRUCT_GET)
}

// findBase is BaseException, or nil when the program has no exception class.
func (u *unit) findBase() *ssa.Class {
	for _, c := range u.classes.list {
		if c.Extern && c.Name == "BaseException" {
			return c
		}
	}
	return nil
}

func hasField(c *ssa.Class, name string) bool {
	_, _, ok := fieldIndex(c, name)
	return ok
}

// nullExceptionFields sets the fields of a new exception that hold None, which
// the zeroed struct leaves as a zero word, to a null reference. The struct
// is on top of the stack and stays.
func (l *lowerer) nullExceptionFields(cls *ssa.Class) {
	if !isException(cls) {
		return
	}
	for _, name := range []string{"__cause__", "__context__", "__traceback__"} {
		if idx, _, ok := fieldIndex(cls, name); ok {
			l.emit(instr.DUP)
			l.emit(instr.I32_CONST, uint64(idx))
			l.emit(instr.REF_NULL)
			l.emit(instr.STRUCT_SET)
		}
	}
}

// isException reports whether c is a builtin exception class or derives from
// one.
func isException(c *ssa.Class) bool {
	return c != nil && derivesNamed(c, "BaseException")
}

// derivesNamed reports whether c is the builtin class name or derives from it.
func derivesNamed(c *ssa.Class, name string) bool {
	if c.Extern && c.Name == name {
		return true
	}
	for _, b := range c.Bases {
		if derivesNamed(b, name) {
			return true
		}
	}
	return false
}
