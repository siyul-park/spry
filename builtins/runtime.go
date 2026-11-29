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

type hostFunc = func(vm *interp.Interpreter, params []types.Boxed) ([]types.Boxed, error)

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
	r.registerStr()
	r.registerSeq()
	r.registerRepr()
	r.registerStrMethods()
	r.registerFormat()
	r.registerDict()
	r.registerObject()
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
