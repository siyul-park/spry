package interp

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"strings"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/builtins"
)

// export is a callable function of the program. Its arguments reach it as
// words in the globals args, which the function shim reads: the codec boxes
// an int as a heap cell, where an int word is an inline i64.
type export struct {
	def  Export
	shim int   // constant index of the shim
	args []int // global slot of each parameter
	call any   // the shim as a Go func, decoded on the first call
}

// Errors of Call.
var (
	// ErrNotRun reports a Call before a Run that finished: the top-level code
	// defines the globals an export may read, as an import does in CPython.
	ErrNotRun = errors.New("interp: program has not run")
	// ErrNoExport reports a Call of a name that no export has. The error names
	// the function.
	ErrNoExport = errors.New("interp: no such export")
)

// Call calls the export `module.qualname`, such as `__main__.f`, with Go
// values, and returns its result. The arguments are converted as docs/interp.md
// "Values From Go" says, to the declared parameter types: an int takes any Go
// integer or a *big.Int, a float any Go float or integer, a bool a bool, a str
// a string. The result is an int64 or *big.Int, float64, bool, string or nil
// (None). A call passes every argument, also those that have a default.
//
// A wrong count is a TypeError such as `f() takes 2 positional arguments but 1
// was given`, and an argument of another type is `f() argument 1: expected int,
// got str`. An exception that escapes is an *Exception, SystemExit an *Exit.
// Call before a Run that finished is ErrNotRun; an unknown name wraps
// ErrNoExport.
func (i *Interpreter) Call(ctx context.Context, name string, args ...any) (any, error) {
	e, ok := i.exports[name]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNoExport, name)
	}
	if !i.ran {
		return nil, fmt.Errorf("%w: %s", ErrNotRun, name)
	}
	if err := arity(e, len(args)); err != nil {
		return nil, err
	}
	for k, a := range args {
		w, err := i.word(e.def.Type.Params[k], a)
		if err == nil {
			err = i.vm.SetGlobal(e.args[k], w)
			if err != nil {
				i.drop(w)
				err = fmt.Errorf("interp: call %s: %w", name, err)
			}
		}
		if err != nil {
			i.clear(e, k)
			return nil, argError(e, k, err)
		}
	}
	defer i.clear(e, len(args))
	if e.call == nil {
		if err := i.decode(e); err != nil {
			return nil, err
		}
	}
	prev := i.calling
	i.calling = true
	defer func() { i.calling = prev }()
	switch f := e.call.(type) {
	case func(context.Context) error:
		return nil, i.failure(ctx, f(ctx))
	case func(context.Context) (any, error):
		v, err := f(ctx)
		if err != nil {
			return nil, i.failure(ctx, err)
		}
		return fromInt(v)
	case func(context.Context) (float64, error):
		v, err := f(ctx)
		return v, i.failure(ctx, err)
	case func(context.Context) (bool, error):
		v, err := f(ctx)
		return v, i.failure(ctx, err)
	case func(context.Context) (string, error):
		v, err := f(ctx)
		return v, i.failure(ctx, err)
	}
	return nil, fmt.Errorf("interp: call %s: %w", name, ErrProgram)
}

// bindExports adds to code the shim of each export and the globals that carry
// its arguments, and records them for Call.
//
// The shim and the globals stand in for a public way to invoke a guest
// function from the host: minivm#405. Without it the codec would box a small
// int as a heap cell, where an int word is an inline i64.
func (i *Interpreter) bindExports(code *program.Program) error {
	if len(i.program.Exports) == 0 {
		return nil
	}
	i.exports = map[string]*export{}
	for _, def := range i.program.Exports {
		typ, err := builtins.FunctionType(def.Type)
		if err != nil {
			return fmt.Errorf("%w: export %s.%s: %w", ErrProgram, def.Module, def.Name, err)
		}
		e := &export{def: def}
		fb := types.NewFunctionBuilder(&types.FunctionType{Returns: typ.Returns})
		for _, p := range typ.Params {
			e.args = append(e.args, len(code.Globals))
			code.Globals = append(code.Globals, p)
			fb.Emit(instr.GLOBAL_GET, uint64(e.args[len(e.args)-1]))
		}
		fb.Emit(instr.CONST_GET, uint64(def.Const))
		fb.Emit(instr.CALL)
		fb.Emit(instr.RETURN)
		built, err := fb.Build()
		if err != nil {
			return fmt.Errorf("%w: export %s.%s: %w", ErrProgram, def.Module, def.Name, err)
		}
		e.shim = len(code.Constants)
		code.Constants = append(code.Constants, &types.Function{Name: "spry.call." + def.Module + "." + def.Name, Typ: built.Typ, Code: built.Code, Locals: built.Locals})
		i.exports[def.Module+"."+def.Name] = e
	}
	return nil
}

// decode turns the shim of e into a Go func of its result type.
func (i *Interpreter) decode(e *export) error {
	var call any
	switch e.def.Type.Result {
	case "none":
		call = (func(context.Context) error)(nil)
	case "int":
		call = (func(context.Context) (any, error))(nil)
	case "f64":
		call = (func(context.Context) (float64, error))(nil)
	case "i1":
		call = (func(context.Context) (bool, error))(nil)
	default:
		call = (func(context.Context) (string, error))(nil)
	}
	fn := reflect.New(reflect.TypeOf(call))
	w, err := i.vm.Const(e.shim)
	if err == nil {
		err = i.vm.Unmarshal(w, fn.Interface())
	}
	if err != nil {
		return fmt.Errorf("interp: call %s.%s: %w", e.def.Module, e.def.Name, err)
	}
	e.call = fn.Elem().Interface()
	return nil
}

// word converts a Go value to the word of a parameter of type typ, which the
// caller owns.
func (i *Interpreter) word(typ string, a any) (types.Boxed, error) {
	switch typ {
	case "int":
		if n, x, ok := intArg(a); ok {
			if x != nil {
				return i.rt.NewInt(i.vm, x)
			}
			return i.rt.NewInt64(i.vm, n)
		}
	case "f64":
		if f, ok, err := floatArg(a); err != nil || ok {
			return types.BoxF64(f), err
		}
	case "i1":
		if b, ok := a.(bool); ok {
			return types.BoxI1(b), nil
		}
	case "str":
		if s, ok := a.(string); ok {
			addr, err := i.vm.Alloc(types.String(s))
			return types.BoxRef(addr), err
		}
	}
	return 0, typeError("expected %s, got %s", pythonType(typ), goType(a))
}

// drop releases a word that no global took.
func (i *Interpreter) drop(w types.Boxed) {
	if w.Kind() == types.KindRef {
		_ = i.vm.Release(w.Ref())
	}
}

// clear replaces the reference words that the first n argument globals of e
// hold, so that a finished call retains no argument: an int slot takes the
// word 0 and a str slot an empty string.
func (i *Interpreter) clear(e *export, n int) {
	for k := range n {
		if w, err := i.vm.Global(e.args[k]); err != nil || w.Kind() != types.KindRef {
			continue
		}
		blank := types.BoxI64(0)
		if e.def.Type.Params[k] == "str" {
			if i.blank == 0 {
				addr, err := i.vm.Alloc(types.String(""))
				if err != nil {
					continue
				}
				i.blank = addr
			}
			if _, err := i.vm.Retain(i.blank); err != nil {
				continue
			}
			blank = types.BoxRef(i.blank)
		}
		_ = i.vm.SetGlobal(e.args[k], blank)
	}
}

// failure translates the error of a call as Run does.
func (i *Interpreter) failure(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	return i.translate(ctx, err)
}

// arity is nil when n arguments fit the parameters of e, else the TypeError of
// CPython: missing arguments are named from the left, and "takes" counts all
// the parameters since a call never fills in a default.
func arity(e *export, n int) error {
	names := e.def.Params
	switch {
	case n == len(names):
		return nil
	case n > len(names):
		return typeError("%s() takes %d positional argument%s but %d %s given", e.def.Name, len(names), plural(len(names), "", "s"), n, plural(n, "was", "were"))
	}
	missing := make([]string, 0, len(names)-n)
	for _, name := range names[n:] {
		missing = append(missing, "'"+name+"'")
	}
	return typeError("%s() missing %d required positional argument%s: %s", e.def.Name, len(missing), plural(len(missing), "", "s"), joinNames(missing))
}

func joinNames(names []string) string {
	switch len(names) {
	case 1:
		return names[0]
	case 2:
		return names[0] + " and " + names[1]
	}
	return strings.Join(names[:len(names)-1], ", ") + ", and " + names[len(names)-1]
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

func argError(e *export, k int, err error) error {
	var exc *Exception
	if errors.As(err, &exc) && exc.Class == "TypeError" {
		return typeError("%s() argument %d: %s", e.def.Name, k+1, exc.Message)
	}
	return err
}

func typeError(format string, a ...any) *Exception {
	return &Exception{Class: "TypeError", Message: fmt.Sprintf(format, a...)}
}

// floatArg reads a float parameter: a Go float, or an integer as Python
// accepts one. ok is false for any other value; an integer too large for a
// float is OverflowError.
func floatArg(a any) (f float64, ok bool, err error) {
	switch v := a.(type) {
	case float64:
		return v, true, nil
	case float32:
		return float64(v), true, nil
	}
	n, x, ok := intArg(a)
	if !ok {
		return 0, false, nil
	}
	if x == nil {
		return float64(n), true, nil
	}
	f, _ = new(big.Float).SetInt(x).Float64()
	if math.IsInf(f, 0) {
		return 0, false, &Exception{Class: "OverflowError", Message: "int too large to convert to float"}
	}
	return f, true, nil
}

func pythonType(typ string) string {
	switch typ {
	case "f64":
		return "float"
	case "i1":
		return "bool"
	}
	return typ
}

// goType names the Python type of a Go value, or the Go type of one that has
// none.
func goType(a any) string {
	switch a.(type) {
	case nil:
		return "NoneType"
	case bool:
		return "bool"
	case string:
		return "str"
	case []byte:
		return "bytes"
	case builtins.Tuple:
		return "tuple"
	case float32, float64:
		return "float"
	}
	if _, _, ok := intArg(a); ok {
		return "int"
	}
	return fmt.Sprintf("%T", a)
}

// fromInt reads the int a function returned: the Go value of an int word.
func fromInt(v any) (any, error) {
	switch v := v.(type) {
	case types.I64:
		return int64(v), nil
	case *builtins.Bigint:
		return new(big.Int).Set(v.Value()), nil
	}
	return nil, fmt.Errorf("interp: call: result %T is not an int: %w", v, ErrProgram)
}

// intArg reads an int parameter. A value that fits int64 is n; any other is x
// (a *big.Int that the caller keeps, or a uint64 above MaxInt64). ok is false
// for a value that is not an integer, and for a nil *big.Int.
func intArg(a any) (n int64, x *big.Int, ok bool) {
	switch v := a.(type) {
	case int:
		return int64(v), nil, true
	case int8:
		return int64(v), nil, true
	case int16:
		return int64(v), nil, true
	case int32:
		return int64(v), nil, true
	case int64:
		return v, nil, true
	case uint:
		return unsigned(uint64(v))
	case uint8:
		return int64(v), nil, true
	case uint16:
		return int64(v), nil, true
	case uint32:
		return int64(v), nil, true
	case uint64:
		return unsigned(v)
	case uintptr:
		return unsigned(uint64(v))
	case *big.Int:
		if v == nil {
			return 0, nil, false
		}
		if v.IsInt64() {
			return v.Int64(), nil, true
		}
		return 0, v, true
	}
	return 0, nil, false
}

func unsigned(v uint64) (int64, *big.Int, bool) {
	if v <= math.MaxInt64 {
		return int64(v), nil, true
	}
	return 0, new(big.Int).SetUint64(v), true
}
