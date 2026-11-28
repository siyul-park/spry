package builtins

import (
	"errors"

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

func (e *Raise) Error() string {
	if e.Message == "" {
		return e.Class
	}
	return e.Class + ": " + e.Message
}

func (e *Exception) Error() string {
	return "python exception"
}
