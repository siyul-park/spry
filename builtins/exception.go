package builtins

import (
	"errors"
	"strings"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

// Raise is the error a host function returns to raise the builtin exception
// Class with Message, for example Raise{"ZeroDivisionError", "division by
// zero"}. interp builds the instance from the class table when the error
// reaches a handler; it recovers a Raise with errors.As.
type Raise struct {
	Class   string
	Message string
}

// RaiseArgs is a Raise whose instance has args other than its message: the
// key of a KeyError. Each is a string or a *big.Int. It unwraps to the Raise.
type RaiseArgs struct {
	*Raise
	Args []any
}

// Exception is the error that carries an exception instance built by
// compiled code through a host function. It owns one reference to the
// instance: the code that recovers it with errors.As (interp's landingpad
// helper) releases it with Release after reading the instance, and an
// Exception that is never recovered keeps the instance alive until the
// interpreter closes.
type Exception struct {
	Addr int
}

// ErrOperand reports a host function argument that is not of the type its
// signature promises. Compiled code never produces it.
var ErrOperand = errors.New("builtins: operand has the wrong type")

// ExceptionArgs makes the args tuple of a builtin exception instance: an array
// of any holding the items, each reference owned by the array. A host
// function that builds an instance for a failure it knows by class and message
// passes the message as the only item.
func ExceptionArgs(vm *interp.Interpreter, items ...types.Boxed) (types.Boxed, error) {
	arr := types.NewArray(nil, types.NewArrayType(types.TypeAny()), 0)
	arr.Append(items...)
	addr, err := vm.Alloc(arr)
	if err != nil {
		return 0, err
	}
	return types.BoxRef(addr), nil
}

// NewStr makes the str word of s, with one reference owned by the caller.
func NewStr(vm *interp.Interpreter, s string) (types.Boxed, error) {
	addr, err := vm.Alloc(types.String(s))
	if err != nil {
		return 0, err
	}
	return types.BoxRef(addr), nil
}

// NewException retains the instance referenced by the ref word instance for
// the returned Exception.
func NewException(vm *interp.Interpreter, instance types.Boxed) (*Exception, error) {
	if instance.Kind() != types.KindRef {
		return nil, ErrOperand
	}
	addr, err := vm.Alloc(instance)
	if err != nil {
		return nil, err
	}
	return &Exception{Addr: addr}, nil
}

// Release drops the reference e owns.
func (e *Exception) Release(vm *interp.Interpreter) error {
	return vm.Release(e.Addr)
}

// ExceptionStr is str() of an exception whose args tuple is args, as CPython's
// BaseException_str writes it: nothing for no argument, str of the only one,
// the tuple otherwise. keyError selects KeyError's own rule: the repr of the
// only argument.
func (r *Runtime) ExceptionStr(vm *interp.Interpreter, args types.Boxed, keyError bool) (string, error) {
	_, ws, err := r.argItems(vm, args)
	if err != nil {
		return "", err
	}
	switch {
	case ws.n == 0:
		return "", nil
	case ws.n == 1 && keyError:
		return r.reprDynamic(vm, ws.at(0))
	case ws.n == 1:
		return r.strDynamic(vm, ws.at(0))
	}
	return r.reprItems(vm, args, "(", ")", anyShape, true)
}

// ExceptionRepr is repr() of an exception of class name whose args tuple is
// args: `ValueError('a', 2)`.
func (r *Runtime) ExceptionRepr(vm *interp.Interpreter, name string, args types.Boxed) (string, error) {
	_, ws, err := r.argItems(vm, args)
	if err != nil {
		return "", err
	}
	parts := make([]string, ws.n)
	for i := range parts {
		if parts[i], err = r.reprDynamic(vm, ws.at(i)); err != nil {
			return "", err
		}
	}
	return name + "(" + strings.Join(parts, ", ") + ")", nil
}

func (e *Raise) Error() string {
	if e.Message == "" {
		return e.Class
	}
	return e.Class + ": " + e.Message
}

// Unwrap returns the Raise.
func (e *RaiseArgs) Unwrap() error {
	return e.Raise
}

func (e *Exception) Error() string {
	return "python exception"
}

// argItems reads the items of an args word; None reads as no items.
func (r *Runtime) argItems(vm *interp.Interpreter, args types.Boxed) (types.Value, words, error) {
	if args.Kind() == types.KindRef && args.Ref() == 0 {
		return nil, words{}, nil
	}
	return seqOf(vm, args)
}
