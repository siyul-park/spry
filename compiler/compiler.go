package compiler

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/optimize"
	"github.com/siyul-park/minivm/program"
	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/ast"
	"github.com/siyul-park/spry/builtins"
	"github.com/siyul-park/spry/interp"
	"github.com/siyul-park/spry/ssa"
)

// Option configures Compile.
type Option func(*config)

// unit is the state of one Compile call.
type unit struct {
	pb      *program.Builder
	cfg     config
	funcs   []*function // index+1 is the position in interp.Program.Funcs
	byFunc  map[*ssa.Function]*function
	globals map[*ssa.Global]int
	imports map[string]*importDef
	order   []*importDef
	sources []interp.Source
	entry   *function
	exports []*function
	prog    *program.Program
	helpers map[string]*vmtypes.Function // iterator helpers by name
	classes *classTable
	modules []string
	ssa     *ssa.Program
	// values are the function types of the function values, by arity
	// (dyncall.go), and valueParams the declared types of their parameters.
	values      map[int][]*vmtypes.FunctionType
	valueParams map[string][]ssa.Type
	// collects is set when a function that fills in or collects arguments is
	// a value of the program (funcValues).
	collects bool
}

// function is an ssa function with a body and its minivm function constant.
type function struct {
	f     *ssa.Function
	index int // index into interp.Program.Funcs
	shell *vmtypes.Function
	// locals and labels are recorded for unoptimized code only.
	locals []interp.Local
	labels []interp.Label
}

// importDef is an extern the program calls: a placeholder constant that the
// linker replaces.
type importDef struct {
	module, name string
	sig          builtins.Signature
	shell        *vmtypes.Function
}

type config struct {
	level int
}

// ErrGen reports a program that uses something the backend does not lower
// yet, or an output that minivm rejects. The message starts with `GEN` and
// names the operation or type.
var ErrGen = errors.New("compiler: GEN")

// WithLevel sets the level of minivm's bytecode optimizer, 0 to 3. At level 0
// the program keeps its locals and block labels for debuggers. The default is
// 0.
func WithLevel(level int) Option {
	return func(c *config) { c.level = level }
}

// Compile lowers p to an interp program: minivm bytecode, its source map,
// imports and class descriptors. A construct the backend does not support
// yet fails with an error wrapping ErrGen.
func Compile(p *ssa.Program, opts ...Option) (*interp.Program, error) {
	var cfg config
	for _, opt := range opts {
		opt(&cfg)
	}
	if cfg.level < 0 || cfg.level > 3 {
		return nil, fmt.Errorf("%w: optimization level %d is not in 0..3", ErrGen, cfg.level)
	}
	if p == nil || p.Entry == nil {
		return nil, fmt.Errorf("%w: program has no entry", ErrGen)
	}
	u := &unit{pb: program.NewBuilder(), cfg: cfg, globals: map[*ssa.Global]int{}, imports: map[string]*importDef{}, helpers: map[string]*vmtypes.Function{}}
	if err := u.compile(p); err != nil {
		return nil, err
	}
	return u.link()
}

func (u *unit) compile(p *ssa.Program) (err error) {
	defer recoverGen(&err)
	u.byFunc = map[*ssa.Function]*function{}
	u.ssa = p
	refuseClassObjects(p)
	classes := withExceptionClasses(p)
	u.classes = newClassTable(classes)
	for _, c := range classes {
		if _, err := classStruct(c); err != nil {
			panic(fmt.Errorf("%w: %w", ErrGen, err))
		}
	}
	for _, m := range p.Modules {
		u.modules = append(u.modules, m.Name)
	}
	if p.Entry.Blocks == nil {
		gen("the entry has no body")
	}
	var globalTypes []vmtypes.Type
	for _, m := range p.Modules {
		for _, g := range m.Globals {
			u.globals[g] = len(globalTypes)
			t, err := vmType(g.Type)
			if err != nil {
				panic(fmt.Errorf("%w: global %s.%s: %w", ErrGen, m.Name, g.Name, err))
			}
			globalTypes = append(globalTypes, t)
		}
	}
	u.pb.Globals(globalTypes...)
	// The entry is the top-level code, so it comes first: Python shows no
	// frame for a trampoline, and the recursion limit counts the module's.
	order := []*ssa.Function{p.Entry}
	for _, m := range p.Modules {
		for _, f := range m.Functions {
			if f.Blocks != nil && f != p.Entry {
				order = append(order, f)
			}
		}
	}
	for _, f := range order {
		{
			fn := &function{f: f, index: len(u.funcs), shell: &vmtypes.Function{Name: qualified(f)}}
			typ, err := signatureOf(f)
			if err != nil {
				panic(fmt.Errorf("%w: function %s: %w", ErrGen, qualified(f), err))
			}
			fn.shell.Typ = typ
			u.funcs = append(u.funcs, fn)
			u.byFunc[f] = fn
			if f.Export {
				u.exports = append(u.exports, fn)
			}
		}
	}
	u.entry = u.funcs[0]
	for _, fn := range u.funcs {
		newLowerer(u, fn).lower()
	}
	for _, fn := range u.exports {
		u.pb.Const(fn.shell) // no call site adds a function that nothing calls
	}
	code, err := u.pb.Build()
	if err != nil {
		panic(fmt.Errorf("%w: program: %w", ErrGen, err))
	}
	top := u.entry.shell
	code.Code, code.Locals, code.Handlers, code.Positions = top.Code, top.Locals, top.Handlers, top.Positions
	u.prog = code
	return nil
}

// link optimizes the program and assembles the artifact.
func (u *unit) link() (*interp.Program, error) {
	if u.cfg.level > 0 {
		if _, err := optimize.New(optimize.Level(u.cfg.level)).Optimize(u.prog); err != nil {
			return nil, fmt.Errorf("%w: optimize: %w", ErrGen, err)
		}
		u.restore()
	}
	if err := program.Verify(u.prog); err != nil {
		return nil, fmt.Errorf("%w: verify: %w\n%s", ErrGen, err, u.prog)
	}
	consts := map[string]int{}
	for i, c := range u.prog.Constants {
		if fn, ok := c.(*vmtypes.Function); ok {
			if _, dup := consts[fn.Name]; !dup {
				consts[fn.Name] = i
			}
		}
	}
	var funcs []interp.Func
	index := make([]int, len(u.funcs))
	for i, fn := range u.funcs {
		idx := -1
		if fn != u.entry {
			var ok bool
			if idx, ok = consts[fn.shell.Name]; !ok {
				// Nothing calls the function (a prelude function that a call
				// site folded into a loop): the optimizer removed it.
				index[i] = -1
				continue
			}
		}
		f := fn.f
		index[i] = len(funcs)
		funcs = append(funcs, interp.Func{
			Const: idx, Name: f.Source[strings.LastIndex(f.Source, ".")+1:], QualName: f.Source, Module: f.Module.Name,
			File: f.Pos.Filename, Line: f.Pos.Line, Locals: fn.locals, Labels: fn.labels,
		})
	}
	// Source IDs index u.sources, so the entries of a removed function stay:
	// its code is gone and no position refers to them.
	for i := range u.sources {
		u.sources[i].Func = max(index[u.sources[i].Func], 0)
	}
	var imports []interp.Import
	for _, d := range u.order {
		c, ok := consts[d.shell.Name]
		if !ok {
			continue // no code calls it any more: the optimizer removed it
		}
		imports = append(imports, interp.Import{Const: c, Module: d.module, Name: d.name, Type: d.sig})
	}
	var exports []interp.Export
	for _, fn := range u.exports {
		c, ok := consts[fn.shell.Name]
		if !ok {
			return nil, fmt.Errorf("%w: export %s is missing from the program", ErrGen, qualified(fn.f))
		}
		exports = append(exports, interp.Export{Const: c, Module: fn.f.Module.Name, Name: fn.f.Source, Params: exportParams(fn.f), Type: exportSignature(fn.f)})
	}
	return interp.NewProgram(u.prog, funcs, u.sources, u.classes.descriptors(u.modules), imports, exports)
}

// restore appends the export functions that the optimizer dropped. Its
// compaction removes a function constant that no code names and has no option
// to keep one (minivm#404), but it counts what every function of the pool
// refers to, so an export's own constants are kept and renumbered and the
// function is valid as it was. Builder.Const keeps the shell as the pool entry
// and the optimizer rewrites it in place, so the shell is the function.
func (u *unit) restore() {
	for _, fn := range u.exports {
		if !slices.ContainsFunc(u.prog.Constants, func(c vmtypes.Value) bool { return c == vmtypes.Value(fn.shell) }) {
			u.prog.Constants = append(u.prog.Constants, fn.shell)
		}
	}
}

// importOf returns the placeholder constant of the host function module.name.
func (u *unit) importOf(module, name string, sig builtins.Signature) *vmtypes.Function {
	key := module + "." + name
	if d, ok := u.imports[key]; ok {
		return d.shell
	}
	typ, err := builtins.FunctionType(sig)
	if err != nil {
		panic(fmt.Errorf("%w: import %s: %w", ErrGen, key, err))
	}
	body := instr.Marshal([]instr.Instruction{instr.MustNew(instr.UNREACHABLE)})
	d := &importDef{module: module, name: name, sig: sig, shell: &vmtypes.Function{Typ: typ, Code: body, Name: key}}
	u.imports[key] = d
	u.order = append(u.order, d)
	return d.shell
}

// iterHelper returns the function that reads the minivm iterator of type it:
// done reports whether the walk is over, and take returns the key the walk is
// at and moves it on.
func (u *unit) iterHelper(it vmtypes.Type, take bool) *vmtypes.Function {
	name, ret := "spry.iter.done."+it.String(), vmtypes.TypeI1()
	if take {
		name, ret = "spry.iter.take."+it.String(), vmtypes.TypeAny()
	}
	typ := &vmtypes.FunctionType{Params: []vmtypes.Type{it}, Returns: []vmtypes.Type{ret}}
	return u.helper(name, typ, func(fb *vmtypes.FunctionBuilder) {
		fb.Emit(instr.LOCAL_GET, 0)
		if take {
			fb.Emit(instr.CORO_VALUE)
			fb.Emit(instr.LOCAL_GET, 0)
			fb.Emit(instr.REF_NULL)
			fb.Emit(instr.RESUME)
			fb.Emit(instr.DROP)
		} else {
			fb.Emit(instr.CORO_DONE)
		}
		fb.Emit(instr.RETURN)
	})
}

// helper returns the shared function called name, building it with body the
// first time. minivm's JIT and bytecode optimizer decline a function that
// holds YIELD, RESUME or CORO_VALUE, so user functions reach every coroutine
// operation through helpers like these, which are the only functions that
// hold one; minivm#380 adds RESUME-free iteration operations that remove the
// calls.
func (u *unit) helper(name string, typ *vmtypes.FunctionType, body func(fb *vmtypes.FunctionBuilder)) *vmtypes.Function {
	if fn, ok := u.helpers[name]; ok {
		return fn
	}
	fb := vmtypes.NewFunctionBuilder(typ)
	body(fb)
	built, err := fb.Build()
	if err != nil {
		panic(fmt.Errorf("%w: %s: %w", ErrGen, name, err))
	}
	fn := &vmtypes.Function{Name: name, Typ: typ, Code: built.Code, Locals: built.Locals}
	u.helpers[name] = fn
	return fn
}

// exportParams names the parameters of an export as Python does.
func exportParams(f *ssa.Function) []string {
	names := make([]string, len(f.Params))
	for i, p := range f.Params {
		names[i] = p.Var
		if names[i] == "" {
			names[i] = p.Name
		}
	}
	return names
}

// exportSignature is the signature of an export at the host boundary.
func exportSignature(f *ssa.Function) builtins.Signature {
	sig := builtins.Signature{Result: f.Result.String()}
	for _, p := range f.Params {
		sig.Params = append(sig.Params, p.Typ.String())
	}
	return sig
}

func signatureOf(f *ssa.Function) (*vmtypes.FunctionType, error) {
	typ := &vmtypes.FunctionType{}
	for _, p := range f.Params {
		t, err := vmType(p.Typ)
		if err != nil {
			return nil, err
		}
		typ.Params = append(typ.Params, t)
	}
	if f.Generator {
		// Calling a coroutine function returns its handle, whatever it returns.
		typ.Returns = []vmtypes.Type{vmtypes.TypeAny()}
	} else if hasValue(f.Result) {
		t, err := vmType(f.Result)
		if err != nil {
			return nil, err
		}
		typ.Returns = []vmtypes.Type{t}
	}
	return typ, nil
}

func mustVMType(t ssa.Type) vmtypes.Type {
	vt, err := vmType(t)
	if err != nil {
		panic(fmt.Errorf("%w: %w", ErrGen, err))
	}
	return vt
}

// hasValue reports whether a value of type t occupies a stack slot: none is
// the unit and has no representation.
func hasValue(t ssa.Type) bool {
	return t.Kind != ssa.KindNone && t.Kind != ssa.KindInvalid
}

// intConst reports the value of an int constant that fits int64.
func intConst(v ssa.Value) (int64, bool) {
	c, ok := resolve(v).(*ssa.Const)
	if !ok {
		return 0, false
	}
	n, ok := c.Value.(ast.Int)
	if !ok || n.N == nil || !n.N.IsInt64() {
		return 0, false
	}
	return n.N.Int64(), true
}

func isBigConst(v ssa.Value) bool {
	c, ok := resolve(v).(*ssa.Const)
	if !ok {
		return false
	}
	n, ok := c.Value.(ast.Int)
	return ok && n.N != nil && !n.N.IsInt64()
}

// refuseClassObjects stops at a class object stored in an any: the object is
// the class ID, an i32 that an any slot cannot hold, so the value would read
// as something else (ADR 0019).
func refuseClassObjects(p *ssa.Program) {
	for _, m := range p.Modules {
		for _, f := range m.Functions {
			for _, b := range f.Blocks {
				for _, in := range b.Instrs {
					if in.Op == ssa.OpBox && len(in.Args) == 1 && staticType(in.Args[0]).Kind == ssa.KindTypeOf {
						gen("%s: a class object used as a value of unknown type is not supported yet", qualified(f))
					}
				}
			}
		}
	}
}

func qualified(f *ssa.Function) string {
	return f.Module.Name + "." + f.Name
}

// staticType is the type a value has for lowering: a constant by its literal
// and a boxed value as what it boxes.
func staticType(v ssa.Value) ssa.Type {
	switch v := resolve(v).(type) {
	case *ssa.Const:
		switch v.Value.(type) {
		case ast.Int:
			if isNarrow(v.Typ.Kind) {
				return v.Typ
			}
			return ssa.Type{Kind: ssa.KindInt}
		case ast.Float:
			return ssa.Type{Kind: ssa.KindF64}
		case ast.Bool:
			return ssa.Type{Kind: ssa.KindI1}
		case ast.Str:
			return ssa.Type{Kind: ssa.KindStr}
		case ast.None:
			return ssa.Type{Kind: ssa.KindNone}
		}
		return v.Typ
	default:
		return ssa.TypeOf(v)
	}
}

// vmType maps an IR type to the minivm type of the slot that holds it.
func vmType(t ssa.Type) (vmtypes.Type, error) {
	if t.Kind == ssa.KindNone {
		return vmtypes.TypeAny(), nil // None is the null word of an any slot
	}
	if t.Kind == ssa.KindTypeOf && !t.Nullable {
		return vmtypes.TypeI32(), nil // the class object is the class ID
	}
	if t.Kind == ssa.KindClass && t.Class != nil {
		if t.Nullable {
			return vmtypes.TypeAny(), nil
		}
		return classStruct(t.Class)
	}
	if t.Nullable && t.Kind == ssa.KindStr {
		return vmtypes.TypeAny(), nil // the optional text of print's sep and end
	}
	if !t.Nullable {
		switch t.Kind {
		case ssa.KindI1:
			return vmtypes.TypeI1(), nil
		case ssa.KindI32:
			return vmtypes.TypeI32(), nil
		case ssa.KindI64:
			return vmtypes.TypeI64(), nil
		case ssa.KindInt, ssa.KindAny:
			return vmtypes.TypeAny(), nil
		case ssa.KindF64:
			return vmtypes.TypeF64(), nil
		case ssa.KindStr:
			return vmtypes.TypeString(), nil
		case ssa.KindList:
			elem, err := itemType(t.Elems[0])
			if err != nil {
				return nil, fmt.Errorf("%s: %w", t, err)
			}
			return vmtypes.NewArrayType(elem), nil
		case ssa.KindTuple:
			return tupleType(t)
		case ssa.KindDict, ssa.KindSet:
			return tableType(t)
		case ssa.KindFunc:
			return funcType(t)
		case ssa.KindCell:
			return cellType(t.Elems[0])
		case ssa.KindGen, ssa.KindIter:
			return vmtypes.TypeAny(), nil // the handle of a coroutine
		}
	}
	return nil, fmt.Errorf("type %s is not supported yet", t)
}

// tupleType maps a variadic tuple to an array of its item type and a fixed
// tuple to a struct with a field per item.
func tupleType(t ssa.Type) (vmtypes.Type, error) {
	if t.Variadic {
		elem, err := itemType(t.Elems[0])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", t, err)
		}
		return vmtypes.NewArrayType(elem), nil
	}
	fields := make([]vmtypes.StructField, len(t.Elems))
	for i, e := range t.Elems {
		et, err := itemType(e)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", t, err)
		}
		fields[i] = vmtypes.NewStructField(et)
	}
	return vmtypes.NewStructType(fields...), nil
}

// itemType is the type of an item of a list or tuple: None is the null ref of
// an any, which also stands for the item of an empty list.
func itemType(t ssa.Type) (vmtypes.Type, error) {
	if t.Kind == ssa.KindNone {
		return vmtypes.TypeAny(), nil
	}
	return vmType(t)
}
