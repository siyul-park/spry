package compiler

import (
	"github.com/siyul-park/minivm/instr"
	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/builtins"
)

// notImplemented is the singleton NotImplemented: a function constant that no
// program calls, so that its reference is one nothing else can hold and an
// identity test (`r is NotImplemented`) tells it from every value, None
// included. A dunder method that declines an operand returns it, and the
// dispatch of a dynamic operator (dynop.go) tests the result against it.
func (u *unit) notImplemented() *vmtypes.Function {
	return u.helper(builtins.NotImplementedName, &vmtypes.FunctionType{}, func(fb *vmtypes.FunctionBuilder) {
		fb.Emit(instr.UNREACHABLE)
	})
}
