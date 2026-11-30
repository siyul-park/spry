package builtins

import (
	"fmt"
	"io"
	"math/big"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

// Runtime is the state of the object model for one minivm interpreter: the
// hash-consing table of bigints, the standard output of print, and the host
// functions bound to them. It is not safe for concurrent use, as an
// interpreter is not.
type Runtime struct {
	stdout  io.Writer
	bigints map[string]*Bigint
	externs map[string]Extern
	// funcNames maps the heap address of a function constant to its Python
	// qualified name (SetFuncNames).
	funcNames map[int]string
	// instanceText writes the str and repr of an instance (SetInstanceText).
	instanceText func(vm *interp.Interpreter, s *types.Struct, repr bool) (string, bool)
	// className names a class by ID (SetClassNames).
	unaryValues map[string]hostFunc
	classModule func(id int) string
	classText   func(id int) bool
	classEq     func(id int) bool
	className   func(id int) string
}

// Extern is a host function with its Python-level signature. Module and Name
// are those of the import the function binds; doc.go lists the reserved
// modules.
type Extern struct {
	Module    string
	Name      string
	Signature Signature
	Func      *interp.HostFunction
}

// HostFunc is the body of a host function: it reads its parameters, borrowed,
// and returns the results, each reference owned by the VM.
type HostFunc = func(vm *interp.Interpreter, params []types.Boxed) ([]types.Boxed, error)

type hostFunc = HostFunc

// FunctionType returns the minivm type of a function with signature sig: an
// int is an int word, so it is any. It is an error when a parameter or the
// result has no scalar mapping yet.
func FunctionType(sig Signature) (*types.FunctionType, error) {
	typ := &types.FunctionType{}
	for _, p := range sig.Params {
		t, err := vmType(p)
		if err != nil {
			return nil, err
		}
		typ.Params = append(typ.Params, t)
	}
	if sig.Result != "none" {
		t, err := vmType(sig.Result)
		if err != nil {
			return nil, err
		}
		typ.Returns = []types.Type{t}
	}
	return typ, nil
}

// NewRuntime returns a Runtime whose print writes to stdout; a nil stdout
// discards the output.
func NewRuntime(stdout io.Writer) *Runtime {
	if stdout == nil {
		stdout = io.Discard
	}
	r := &Runtime{stdout: stdout, bigints: map[string]*Bigint{}, externs: map[string]Extern{}}
	r.registerInt()
	r.registerFloat()
	r.registerMath()
	r.registerStr()
	r.registerSeq()
	r.registerRepr()
	r.registerStrMethods()
	r.registerFormat()
	r.registerDict()
	r.registerObject()
	r.registerDyn()
	return r
}

// Lookup returns the extern named name of module.
func (r *Runtime) Lookup(module, name string) (Extern, bool) {
	e, ok := r.externs[module+"."+name]
	return e, ok
}

// SetFuncNames gives the qualified names of the functions of the program by
// the heap address of their constant, which the repr of a function shows.
func (r *Runtime) SetFuncNames(names map[int]string) {
	r.funcNames = names
}

// NewInt64 is NewInt for a value that fits int64, without a big.Int.
func (r *Runtime) NewInt64(vm *interp.Interpreter, x int64) (types.Boxed, error) {
	return wordOf(vm, x)
}

// NewInt returns the int word of x with one reference owned by the caller. A
// value that fits int64 is an i64 word, inline or a heap I64; any other value
// is the hash-consed Bigint.
func (r *Runtime) NewInt(vm *interp.Interpreter, x *big.Int) (types.Boxed, error) {
	if x.IsInt64() {
		return wordOf(vm, x.Int64())
	}
	key := intKey(x)
	if b, ok := r.bigints[key]; ok {
		if _, err := vm.Retain(b.addr); err != nil {
			return 0, err
		}
		return types.BoxRef(b.addr), nil
	}
	b := &Bigint{val: new(big.Int).Set(x), key: key, table: r.bigints}
	addr, err := vm.Alloc(b)
	if err != nil {
		return 0, err
	}
	b.addr = addr
	r.bigints[key] = b
	return types.BoxRef(addr), nil
}

// Register binds fn as the host function module.name with signature sig.
// interp uses it for the functions that need its program, the class table
// and the source map (docs/interp.md).
func (r *Runtime) Register(module, name string, sig Signature, fn HostFunc) {
	r.register(module, name, sig, fn)
}

// SetInstanceText sets how the repr and str of a struct that carries a class
// ID in field 0 are written: text returns the str, or the repr when repr is
// set, of the instance, and false for a struct that is not one it knows. A
// dynamic repr uses it for the exceptions that a handler binds as any.
func (r *Runtime) SetInstanceText(text func(vm *interp.Interpreter, s *types.Struct, repr bool) (string, bool)) {
	r.instanceText = text
}

// Str is str() of a word of unknown type, Repr its repr().
func (r *Runtime) Str(vm *interp.Interpreter, w types.Boxed) (string, error) {
	return r.strDynamic(vm, w)
}

// Repr is repr() of a word of unknown type.
func (r *Runtime) Repr(vm *interp.Interpreter, w types.Boxed) (string, error) {
	return r.reprDynamic(vm, w)
}

func (r *Runtime) register(module, name string, sig Signature, fn hostFunc) {
	typ, err := FunctionType(sig)
	if err != nil {
		panic(err)
	}
	r.externs[module+"."+name] = Extern{module, name, sig, interp.NewHostFunction(typ, fn)}
}

// vmType maps an SSA scalar type to the minivm type that holds it.
func vmType(t string) (types.Type, error) {
	switch t {
	case "int":
		return types.TypeAny(), nil
	case "f64":
		return types.TypeF64(), nil
	case "i1":
		return types.TypeI1(), nil
	case "str":
		return types.TypeString(), nil
	case "i32":
		return types.TypeI32(), nil
	case "any":
		return types.TypeAny(), nil
	}
	return nil, fmt.Errorf("builtins: no minivm type for %q", t)
}
