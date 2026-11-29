package compiler

import (
	"strings"

	"github.com/siyul-park/minivm/instr"

	"github.com/siyul-park/spry/ast"
	"github.com/siyul-park/spry/ssa"
)

// Raising a builtin exception from a constant message, outside any handler,
// is the one raise the backend lowers before exceptions are (the NameError of
// a free variable that is not bound yet, which a function that calls itself
// through a closure holds on its cold path): the class and the message are
// passed to spry.object.raise, which raises it from the host. The call that
// builds the exception emits no code of its own.

// raise lowers a raise that rawRaise accepts, if the exception is elided.
func (l *lowerer) raise(in *ssa.Instr) bool {
	class, msg, ok := rawRaise(in)
	if !ok || !l.p.raised[resolve(in.Args[0]).(*ssa.Instr)] {
		return false
	}
	l.constGet(vmString(class))
	l.constGet(vmString(msg))
	l.hostCall("spry.object", "raise", sigStrStrNone)
	l.emit(instr.UNREACHABLE)
	return true
}

// rawRaise reports the class and message that the raise in raises, when it
// raises the NameError of a free variable or the StopIteration of next() built in place.
func rawRaise(in *ssa.Instr) (class, msg string, ok bool) {
	if in.Op != ssa.OpRaise || in.Except != nil || len(in.Args) != 1 {
		return "", "", false
	}
	call, isInstr := resolve(in.Args[0]).(*ssa.Instr)
	if !isInstr || call.Op != ssa.OpCall || call.Callee == nil || call.Callee.Blocks != nil || call.Callee.Module.Name != "builtins" || len(call.Args) > 1 || call.Except != nil {
		return "", "", false
	}
	if call.Typ.Kind != ssa.KindClass || call.Typ.Class == nil || !call.Typ.Class.Extern {
		return "", "", false
	}
	if len(call.Args) == 1 {
		c, isConst := resolve(call.Args[0]).(*ssa.Const)
		s, isStr := ast.Str(""), false
		if isConst {
			s, isStr = c.Value.(ast.Str)
		}
		if !isStr {
			return "", "", false
		}
		msg = string(s)
	}
	switch {
	case call.Callee.Source == "NameError" && strings.HasPrefix(msg, "cannot access free variable"):
	case call.Callee.Source == "StopIteration" && len(call.Args) == 0:
		// next() of a generator that has no item left.
	default:
		return "", "", false
	}
	return call.Callee.Source, msg, true
}
