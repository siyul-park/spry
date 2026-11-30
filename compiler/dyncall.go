package compiler

import (
	"fmt"
	"sort"

	"github.com/siyul-park/minivm/instr"
	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/builtins"
	"github.com/siyul-park/spry/ssa"
)

// hb emits the code of a helper function, which is built outside any
// lowerer: no source map, no scratch slots.
type hb struct {
	u  *unit
	fb *vmtypes.FunctionBuilder
	// truthFn, when set, makes the helper that holds the truth value of an any
	// (the dispatch of __bool__), which a negated comparison needs.
	truthFn func() *vmtypes.Function
}

// Calls through a value of unknown type (ADR 0013, Callables). A function
// value is a function constant or a closure over one, whatever the language
// makes it of: a def, a lambda, a bound method, an adapter, a builtin or a
// method of a builtin class (a host function with the boxed signature). An
// any callee is called through a dispatch on the function types that the
// program makes values of, which is closed: the compiler finds them all.
//
//   - one candidate of the arity: test, convert the arguments, CALL;
//   - several: the call goes through the helper spry.dyn.call.<n>, which
//     tests each in turn;
//   - none, or none matches: spry.dyn.callfail raises the TypeError.
//
// A callee whose signature is static (a Callable annotation, a closure the
// checker specialized) never reaches here: it is a callclosure on a typed
// function ref.

// valueBuiltins maps the builtins that can be passed as values to the host
// function of spry.dyn that implements them over one any operand.
var valueBuiltins = map[string]string{
	"len": "len", "abs": "abs", "str.__new__": "str", "repr": "repr", "int.__new__": "int",
	"float.__new__": "float", "bool.__new__": "bool", "ord": "ord", "chr": "chr",
}

// valueDunder maps the builtins that dispatch on the class of their operand to
// the special method that implements them for an instance.
var valueDunder = map[string]string{
	"len": "__len__", "abs": "__abs__", "str": "__str__", "repr": "__repr__", "int": "__int__",
	"float": "__float__", "bool": "__bool__",
}

var sigDynValue = builtins.Signature{Params: []string{"any"}, Result: "any"}

var sigDynCallFail = builtins.Signature{Params: []string{"any", "i32"}, Result: "none"}

// dynCall lowers dyncall: the callee, then n arguments, all any.
func (l *lowerer) dynCall(in *ssa.Instr) {
	n := len(in.Args) - 1
	cands := l.u.funcValues(n)
	if l.u.collects {
		gen("%s: a call of a value of unknown type in a program where a function with default, *args or keyword-only parameters is a value: the call would have to fill them in", qualified(l.f))
	}
	switch len(cands) {
	case 0:
		l.push(in.Args[0])
		l.emit(instr.I32_CONST, uint64(n))
		l.hostCall("spry.dyn", "callfail", sigDynCallFail)
		l.emit(instr.UNREACHABLE)
		return
	case 1:
		l.dynCallOne(in, cands[0])
		return
	}
	for _, a := range in.Args {
		l.push(a)
	}
	l.callConst(l.u.dynCallHelper(n))
}

// dynCallOne is the call of a callee that can only have the function type t:
// a type test, with the TypeError on a cold path, and a typed CALL.
func (l *lowerer) dynCallOne(in *ssa.Instr, t *vmtypes.FunctionType) {
	n := len(in.Args) - 1
	fail := l.fb.Label()
	done := l.fb.Label()
	l.push(in.Args[0])
	l.emit(instr.REF_TEST, l.typeIdx(t))
	l.emit(instr.I32_EQZ)
	l.brIf(fail)
	for i, a := range in.Args[1:] {
		l.push(a)
		l.castFromAny(t.Params[i], l.u.valueParam(t, i))
	}
	l.push(in.Args[0])
	l.emit(instr.REF_CAST, l.typeIdx(t))
	l.emit(instr.CALL)
	if len(t.Returns) == 0 {
		l.emit(instr.REF_NULL)
	}
	l.br(done)
	src := l.cur
	l.later(func() {
		l.cur = src
		l.fb.Bind(fail)
		l.push(in.Args[0])
		l.emit(instr.I32_CONST, uint64(n))
		l.hostCall("spry.dyn", "callfail", sigDynCallFail)
		l.emit(instr.UNREACHABLE)
	})
	l.fb.Bind(done)
}

// dynCallHelper is spry.dyn.call.<n>(callee, a1..an) -> any: the callee is
// tested against each function type of n parameters the program makes
// values of, and called with its arguments converted to the parameters.
func (u *unit) dynCallHelper(n int) *vmtypes.Function {
	typ := &vmtypes.FunctionType{Returns: []vmtypes.Type{vmtypes.TypeAny()}}
	for i := 0; i <= n; i++ {
		typ.Params = append(typ.Params, vmtypes.TypeAny())
	}
	return u.helper(fmt.Sprintf("spry.dyn.call.%d", n), typ, func(fb *vmtypes.FunctionBuilder) {
		h := &hb{u: u, fb: fb}
		for _, t := range u.funcValues(n) {
			next := fb.Label()
			h.emit(instr.LOCAL_GET, 0)
			h.emit(instr.REF_TEST, h.typeIdx(t))
			h.emit(instr.I32_EQZ)
			fb.BrIf(next)
			for i := 0; i < n; i++ {
				h.emit(instr.LOCAL_GET, uint64(i+1))
				h.castFromAny(t.Params[i], h.u.valueParam(t, i))
			}
			h.emit(instr.LOCAL_GET, 0)
			h.emit(instr.REF_CAST, h.typeIdx(t))
			h.emit(instr.CALL)
			if len(t.Returns) == 0 {
				h.emit(instr.REF_NULL)
			}
			h.emit(instr.RETURN)
			fb.Bind(next)
		}
		h.emit(instr.LOCAL_GET, 0)
		h.emit(instr.I32_CONST, uint64(n))
		h.hostCall("spry.dyn", "callfail", sigDynCallFail)
		h.emit(instr.UNREACHABLE)
	})
}

// funcValues lists, by function type, the functions of n parameters that the
// program makes values of, in a fixed order.
func (u *unit) funcValues(n int) []*vmtypes.FunctionType {
	if u.values == nil {
		u.values = map[int][]*vmtypes.FunctionType{}
		seen := map[string]bool{}
		for _, m := range u.ssa.Modules {
			for _, f := range m.Functions {
				for _, b := range f.Blocks {
					for _, in := range b.Instrs {
						var fns []*vmtypes.Function
						var params [][]ssa.Type
						switch {
						case in.Op == ssa.OpMakeClosure && in.Callee != nil:
							if fn, ok := u.valueFunc(in.Callee); ok {
								fns = append(fns, fn)
								params = append(params, paramTypes(in.Callee.Params))
								u.collects = u.collects || in.Callee.Collects
							}
						case in.Op == ssa.OpDynGetAttr:
							// A method read from an any is a bound method.
							for _, k := range u.classes.list {
								if impl := u.attrMethod(k, in.Attr); impl != nil {
									fns = append(fns, u.boundMethod(impl))
									params = append(params, paramTypes(impl.Params[1:]))
									u.collects = u.collects || impl.Collects
								}
							}
						}
						for i, fn := range fns {
							u.noteValueParams(fn.Typ, params[i])
							if !seen[fn.Typ.String()] {
								seen[fn.Typ.String()] = true
								u.values[len(fn.Typ.Params)] = append(u.values[len(fn.Typ.Params)], fn.Typ)
							}
						}
					}
				}
			}
		}
		for _, ts := range u.values {
			sort.Slice(ts, func(i, j int) bool { return ts[i].String() < ts[j].String() })
		}
	}
	return u.values[n]
}

func paramTypes(ps []*ssa.Param) []ssa.Type {
	out := make([]ssa.Type, len(ps))
	for i, p := range ps {
		out[i] = p.Typ
	}
	return out
}

// noteValueParams records the declared types of the parameters of a function
// value, by its function type. The test of the callee is structural, so two
// values of one type whose parameters are declared differently (an int and an
// any, two classes with one layout) cannot be told apart at run time: the
// parameter is then checked as the machine type only (docs/subset.md).
func (u *unit) noteValueParams(t *vmtypes.FunctionType, params []ssa.Type) {
	if u.valueParams == nil {
		u.valueParams = map[string][]ssa.Type{}
	}
	if len(params) != len(t.Params) {
		params = make([]ssa.Type, len(t.Params))
	}
	old, ok := u.valueParams[t.String()]
	if !ok {
		u.valueParams[t.String()] = params
		return
	}
	for i := range params {
		switch {
		case old[i].Kind != params[i].Kind:
			old[i] = ssa.Type{}
		case old[i].Class != params[i].Class:
			old[i].Class = nil
		}
	}
}

// valueParam is the declared type of parameter i of the function values of
// type t, the zero type when it is not known.
func (u *unit) valueParam(t *vmtypes.FunctionType, i int) ssa.Type {
	if ps := u.valueParams[t.String()]; i < len(ps) {
		return ps[i]
	}
	return ssa.Type{}
}

// valueFunc is the function constant that the value of ssa function f is: a
// function with a body is its own constant, a builtin is the import of its
// host function. It reports false for a builtin with none.
func (u *unit) valueFunc(f *ssa.Function) (*vmtypes.Function, bool) {
	if f.Blocks != nil {
		fn, ok := u.byFunc[f]
		if !ok {
			return nil, false
		}
		return fn.shell, true
	}
	if f.Module.Name != "builtins" {
		return nil, false
	}
	if name, ok := valueBuiltins[f.Source]; ok {
		if attr, dispatched := valueDunder[name]; dispatched {
			return u.valueWrapper(attr), true
		}
		return u.importOf("spry.dyn", name, sigDynValue), true
	}
	if m, ok := methods[f.Source]; ok && len(m.use) == len(f.Params) {
		for i, k := range m.use {
			if k != i {
				return nil, false
			}
		}
		return u.importOf(m.module, m.name, m.sig), true
	}
	return nil, false
}

// valueWrapper is the function a builtin stands for when it is a value:
// spry.dyn.value.<attr>(v any) -> any dispatches on the class of v, like the
// operators do, and goes to the host for everything that is not an instance.
func (u *unit) valueWrapper(attr string) *vmtypes.Function {
	typ := &vmtypes.FunctionType{Params: []vmtypes.Type{vmtypes.TypeAny()}, Returns: []vmtypes.Type{vmtypes.TypeAny()}}
	return u.helper("spry.dyn.value."+attr, typ, func(fb *vmtypes.FunctionBuilder) {
		h := &hb{u: u, fb: fb}
		h.emit(instr.LOCAL_GET, 0)
		h.emit(instr.REF_NULL)
		h.callConst(u.dynOpCallee(attr))
		h.emit(instr.RETURN)
	})
}

func (h *hb) typeIdx(t vmtypes.Type) uint64 {
	idx := h.u.pb.Type(t)
	if idx < 0 || idx > maxConst {
		gen("type table overflow")
	}
	return uint64(idx)
}

func (h *hb) hostCall(module, name string, sig builtins.Signature) {
	h.callConst(h.u.importOf(module, name, sig))
}

func (h *hb) callConst(fn *vmtypes.Function) {
	h.constGet(fn)
	h.emit(instr.CALL)
}

func (h *hb) constGet(v vmtypes.Value) {
	idx := h.u.pb.Const(v)
	if idx < 0 || idx > maxConst {
		gen("constant pool overflow")
	}
	h.emit(instr.CONST_GET, uint64(idx))
}

func (h *hb) emit(op instr.Opcode, operands ...uint64) {
	h.fb.Emit(op, operands...)
}
