package interp

import (
	"context"
	"errors"
	"fmt"

	vminterp "github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/builtins"
	"github.com/siyul-park/spry/token"
)

// Exception is a Python exception that escaped the program.
type Exception struct {
	Class     string     // qualified class name, e.g. "ZeroDivisionError"
	Message   string     // str(exc)
	Traceback []Frame    // outermost first, as traceback.py prints
	Cause     *Exception // __cause__ or __context__
	Direct    bool       // Cause is __cause__ (`raise ... from`), not __context__
}

// Exit is SystemExit with its code reduced as CPython does: None is 0, an int
// is itself, anything else is printed to stderr and is 1.
type Exit struct{ Code int }

// Frame is one traceback entry.
type Frame struct {
	File, Name string // co_filename, co_qualname
	Pos, End   token.Position
	Line       string // text of line Pos.Line, empty when unavailable
}

// Field names of an exception instance that the runtime reads: the fields of
// BaseException and SystemExit as Python names them (docs/interp.md).
const (
	fieldArgs      = "args"
	fieldCause     = "__cause__"
	fieldContext   = "__context__"
	fieldSuppress  = "__suppress_context__"
	fieldTraceback = "__traceback__"
	fieldCode      = "code"
)

// maxChain bounds the __cause__ and __context__ chain read from an instance,
// which Python code can make cyclic.
const maxChain = 32

var trapExceptions = [...]struct{ class, message string }{
	TrapZeroDivision: {"ZeroDivisionError", "division by zero"},
	TrapZeroPower:    {"ZeroDivisionError", "zero to a negative power"},
	TrapListIndex:    {"IndexError", "list index out of range"},
	TrapListAssign:   {"IndexError", "list assignment index out of range"},
	TrapTupleIndex:   {"IndexError", "tuple index out of range"},
	TrapStrIndex:     {"IndexError", "string index out of range"},
	TrapBytesIndex:   {"IndexError", "index out of range"},
	TrapPopEmpty:     {"IndexError", "pop from empty list"},
	TrapKey:          {"KeyError", ""},
}

func (e *Exception) Error() string {
	if e.Message == "" {
		return e.Class
	}
	return e.Class + ": " + e.Message
}

func (e *Exit) Error() string {
	return fmt.Sprintf("exit status %d", e.Code)
}

// translate turns the error of a minivm run into an *Exit, an *Exception, or,
// for a limit, itself wrapped.
func (i *Interpreter) translate(ctx context.Context, err error) error {
	if isLimit(ctx, err) {
		return fmt.Errorf("interp: run: %w", err)
	}
	var (
		rt     *vminterp.RuntimeError
		raise  *builtins.Raise
		host   *builtins.Exception
		thrown *types.Error
	)
	var frames []types.Frame
	if errors.As(err, &rt) {
		frames = rt.Frames
	}
	if errors.As(err, &thrown) && len(thrown.Frames()) > 0 {
		frames = thrown.Frames()
	}

	var out error
	switch {
	case errors.As(err, &raise):
		out = &Exception{Class: raise.Class, Message: raise.Message}
	case errors.As(err, &host):
		out = i.instance(host.Addr, frames)
		_ = host.Release(i.vm) // the instance is read; a failed release only keeps it until Close
	case thrown != nil && thrown.Code() >= types.ErrorCodeUserBase && thrown.Value().Kind() == types.KindRef:
		out = i.instance(thrown.Value().Ref(), frames)
	default:
		out = i.trap(err, frames)
	}
	var exc *Exception
	if errors.As(out, &exc) {
		exc.Traceback = i.traceback(frames)
	}
	return out
}

// trap is the exception a minivm failure stands for: RecursionError for frame
// or stack overflow, the Trap of the faulting source for any other trap, else
// RuntimeError with minivm's message.
func (i *Interpreter) trap(err error, frames []types.Frame) *Exception {
	class, message := i.trapClass(err, frames)
	return &Exception{Class: class, Message: message}
}

// trapClass is the class name and message of the exception a minivm failure
// stands for.
func (i *Interpreter) trapClass(err error, frames []types.Frame) (class, message string) {
	if errors.Is(err, vminterp.ErrFrameOverflow) || errors.Is(err, vminterp.ErrStackOverflow) {
		return "RecursionError", "maximum recursion depth exceeded"
	}
	code := vminterp.ErrorCode(err)
	if code < 0 && code != vminterp.TrapCodeHostError && code != vminterp.TrapCodeUncaughtException && len(frames) > 0 {
		if idx, ok := i.funcs[frames[0].Func]; ok {
			if _, src, ok := i.program.Position(idx, frames[0].IP); ok && src.Trap != TrapNone {
				t := trapExceptions[src.Trap]
				return t.class, t.message
			}
		}
	}
	var rt *vminterp.RuntimeError
	if errors.As(err, &rt) && rt.Err != nil {
		err = rt.Err
	}
	if errors.Is(err, builtins.ErrOperand) {
		// a host function met a value of the wrong type: a value that a
		// declared type did not admit, which Python reports as a TypeError
		return "TypeError", "unsupported operand type"
	}
	return "RuntimeError", err.Error()
}

// instance reads the exception instance at heap address addr, raised or
// caught with the minivm frames given: an *Exit for SystemExit, else an
// *Exception with the chain of its causes.
func (i *Interpreter) instance(addr int, frames []types.Frame) error {
	obj, class, err := i.object(addr)
	if err != nil {
		return &Exception{Class: "RuntimeError", Message: err.Error()}
	}
	if i.isSubclass(class, "SystemExit", 0) {
		return i.exit(obj, class)
	}
	return i.read(addr, 0, frames)
}

// read reads the instance at addr as an Exception. Its traceback is cut from
// the Error it was caught with (__traceback__) at the frame that caught it,
// which is the deepest frame the frames of the exception raised while handling
// it, parent, share with it.
func (i *Interpreter) read(addr, depth int, parent []types.Frame) *Exception {
	obj, class, err := i.object(addr)
	if err != nil {
		return &Exception{Class: "RuntimeError", Message: err.Error()}
	}
	exc := &Exception{Class: qualified(class), Message: i.message(obj, class)}
	if depth >= maxChain {
		return exc
	}
	name := fieldCause
	w, ok := field(obj, class, name)
	direct := ok && w.Kind() == types.KindRef && w.Ref() != 0
	if !direct {
		name = fieldContext
		w, ok = field(obj, class, name)
		if s, has := field(obj, class, fieldSuppress); has && s.Kind() == types.KindI1 && s.Bool() {
			ok = false
		}
	}
	if !ok || w.Kind() != types.KindRef || w.Ref() == 0 {
		return exc
	}
	full, cut := i.caught(w.Ref(), parent)
	exc.Cause, exc.Direct = i.read(w.Ref(), depth+1, full), direct
	exc.Cause.Traceback = i.traceback(cut)
	return exc
}

// caught returns the frames of the exception at addr, all of them and as seen
// by the frame that caught it: from the innermost down to the frame that it
// shares with parent, the frames of the exception raised while it was
// handled. An exception that was never caught has none.
func (i *Interpreter) caught(addr int, parent []types.Frame) (full, cut []types.Frame) {
	obj, class, err := i.object(addr)
	if err != nil {
		return nil, nil
	}
	w, ok := field(obj, class, fieldTraceback)
	if !ok || w.Kind() != types.KindRef || w.Ref() == 0 {
		return nil, nil
	}
	v, err := i.vm.Load(w.Ref())
	if err != nil {
		return nil, nil
	}
	e, ok := v.(*types.Error)
	if !ok {
		return nil, nil
	}
	frames := e.Frames()
	shared := 0
	for shared < len(frames) && shared < len(parent) &&
		frames[len(frames)-1-shared] == parent[len(parent)-1-shared] {
		shared++
	}
	return frames, frames[:len(frames)-shared]
}

// message is str(exc) as CPython's BaseException_str writes it from args.
func (i *Interpreter) message(obj *types.Struct, class builtins.Class) string {
	args, _ := field(obj, class, fieldArgs)
	s, err := i.rt.ExceptionStr(i.vm, args, i.isSubclass(class, "KeyError", 0))
	if err != nil {
		return ""
	}
	return s
}

// exit reduces the `code` field of a SystemExit instance as Py_RunMain does.
func (i *Interpreter) exit(obj *types.Struct, class builtins.Class) *Exit {
	w, ok := field(obj, class, fieldCode)
	if !ok || w.Kind() == types.KindRef && w.Ref() == 0 {
		return &Exit{}
	}
	if w.Kind() == types.KindI1 {
		return &Exit{Code: int(w.Word())}
	}
	if n, err := builtins.Int(i.vm, w); err == nil {
		if n.IsInt64() {
			return &Exit{Code: int(n.Int64())}
		}
		return &Exit{Code: 1}
	}
	text := types.Unbox(w).String()
	if w.Kind() == types.KindRef {
		if v, err := i.vm.Load(w.Ref()); err == nil {
			text = v.String()
			if s, ok := v.(types.String); ok {
				text = string(s)
			}
		}
	}
	fmt.Fprintln(i.config.stderr, text)
	return &Exit{Code: 1}
}

// object loads the instance at addr and its class.
func (i *Interpreter) object(addr int) (*types.Struct, builtins.Class, error) {
	v, err := i.vm.Load(addr)
	if err != nil {
		return nil, builtins.Class{}, err
	}
	obj, ok := v.(*types.Struct)
	if !ok || len(obj.Typ.Fields) == 0 || obj.Typ.Fields[0].Kind != types.KindI32 {
		return nil, builtins.Class{}, fmt.Errorf("interp: exception instance %s has no class ID", v.Type())
	}
	id := int(obj.Field(0).I32())
	if id < 0 || id >= len(i.program.Classes) {
		return nil, builtins.Class{}, fmt.Errorf("interp: exception class %d is not in the class table", id)
	}
	return obj, i.program.Classes[id], nil
}

// isSubclass reports whether class is, or derives from, the builtin class name.
func (i *Interpreter) isSubclass(class builtins.Class, name string, depth int) bool {
	if class.Name == name && (class.Module == "" || class.Module == "builtins") {
		return true
	}
	if depth >= maxChain {
		return false
	}
	for _, b := range class.Bases {
		if b >= 0 && b < len(i.program.Classes) && i.isSubclass(i.program.Classes[b], name, depth+1) {
			return true
		}
	}
	return false
}

// field reads the named field of an instance. Field 0 is the class ID, so the
// fields of the class descriptor start at 1.
func field(obj *types.Struct, class builtins.Class, name string) (types.Boxed, bool) {
	for idx, f := range class.Fields {
		if f.Name == name && idx+1 < len(obj.Typ.Fields) {
			return obj.Field(idx + 1), true
		}
	}
	return 0, false
}

// qualified is the class name as Python prints it: builtins and __main__ are
// not qualified.
func qualified(class builtins.Class) string {
	switch class.Module {
	case "", "builtins", "__main__":
		return class.Name
	}
	return class.Module + "." + class.Name
}
