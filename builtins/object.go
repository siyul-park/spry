package builtins

import (
	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

const modObject = "spry.object"

// fakeAddress is the address `<C object at 0x...>` shows. CPython prints the
// address of the object; spry prints one constant, a documented divergence
// (docs/subset.md), so that the text is reproducible.
const fakeAddress = "0x7f0000000000"

var (
	sigObjectNoAttr = Signature{[]string{"str"}, "none"}
	sigObjectRepr   = Signature{[]string{"str"}, "str"}
)

// registerObject binds the operations on class instances that have no opcode:
// the AttributeError of an attribute access on None and the default repr.
func (r *Runtime) registerObject() {
	r.register(modObject, "noattr", sigObjectNoAttr, objectNoAttr)
	r.register(modObject, "repr", sigObjectRepr, objectRepr)
}

// objectNoAttr raises the AttributeError of `None.name`.
func objectNoAttr(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	name, err := strOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	return nil, &Raise{"AttributeError", "'NoneType' object has no attribute '" + name + "'"}
}

// objectRepr is the default repr of an instance of the class named p[0].
func objectRepr(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	name, err := strOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	return strResult(vm, "<"+name+" object at "+fakeAddress+">")
}
