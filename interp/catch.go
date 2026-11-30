package interp

import (
	"errors"
	"math/big"

	vminterp "github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/builtins"
)

// The host functions that need the program: the landing helper of compiled
// code calls spry.exc.make for an Error that is not a raised instance, and the
// dynamic repr asks for the text of exception instances (docs/interp.md).

var (
	sigMake   = builtins.Signature{Params: []string{"any"}, Result: "any"}
	sigRecord = builtins.Signature{Params: []string{"any"}, Result: "none"}
)

func (i *Interpreter) bindExceptions(rt *builtins.Runtime) {
	rt.Register("spry.exc", "make", sigMake, i.makeException)
	rt.Register("spry.exc", "record", sigRecord, i.recordRaise)
	rt.SetInstanceText(i.instanceText)
	rt.SetClassTexts(func(id int) string {
		if id >= 0 && id < len(i.program.Classes) {
			return i.program.Classes[id].Module
		}
		return ""
	}, func(id int) bool {
		return id >= 0 && id < len(i.program.Classes) && i.program.Classes[id].Text
	})
	rt.SetClassEq(func(id int) bool {
		return id >= 0 && id < len(i.program.Classes) && i.program.Classes[id].Eq
	})
	rt.SetClassNames(func(id int) string {
		if id >= 0 && id < len(i.program.Classes) {
			return i.program.Classes[id].Name
		}
		return "object"
	})
}

// makeException is the exception instance an Error stands for when it did not
// come from `raise`: the instance of a host function that failed with one, the
// class a Raise names, or the class that the trap at the faulting source
// stands for. The instance keeps the Error as its __traceback__.
func (i *Interpreter) makeException(vm *vminterp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	v, err := vm.Load(p[0].Ref())
	if err != nil {
		return nil, err
	}
	e, ok := v.(*types.Error)
	if !ok {
		return nil, builtins.ErrOperand
	}
	var (
		host  *builtins.Exception
		raise *builtins.Raise
		extra *builtins.RaiseArgs
	)
	var obj types.Boxed
	switch {
	case errors.As(e, &host):
		obj = types.BoxRef(host.Addr) // the reference the Exception owns is the result's
	case errors.As(e, &raise):
		var items []any
		if errors.As(e, &extra) {
			items = extra.Args
		} else if raise.Message != "" {
			items = []any{raise.Message}
		}
		obj, err = i.newInstance(vm, raise.Class, items)
	default:
		class, msg := i.trapClass(e, e.Frames())
		var items []any
		if msg != "" {
			items = []any{msg}
		}
		obj, err = i.newInstance(vm, class, items)
	}
	if err != nil {
		return nil, err
	}
	if err := i.recordError(vm, obj, p[0]); err != nil {
		return nil, err
	}
	return []types.Boxed{obj}, nil
}

// recordError stores err as the __traceback__ of the instance obj.
func (i *Interpreter) recordError(vm *vminterp.Interpreter, obj, err types.Boxed) error {
	v, loadErr := vm.Load(obj.Ref())
	if loadErr != nil {
		return loadErr
	}
	inst, ok := v.(*types.Struct)
	if !ok {
		return nil
	}
	class, ok := i.classOf(inst)
	if !ok {
		return nil
	}
	for k, f := range class.Fields {
		if f.Name == fieldTraceback && k+1 < len(inst.Typ.Fields) {
			if _, retainErr := vm.Retain(err.Ref()); retainErr != nil {
				return retainErr
			}
			inst.SetField(k+1, err)
		}
	}
	return nil
}

// newInstance builds an instance of the builtin class name with items as its
// args: a string, a *big.Int or an int64.
func (i *Interpreter) newInstance(vm *vminterp.Interpreter, name string, items []any) (types.Boxed, error) {
	class, ok := i.builtinClass(name)
	if !ok {
		class, ok = i.builtinClass("Exception")
	}
	if !ok {
		return 0, builtins.ErrOperand
	}
	words := make([]types.Boxed, len(items))
	for k, item := range items {
		w, err := i.item(vm, item)
		if err != nil {
			return 0, err
		}
		words[k] = w
	}
	args, err := builtins.ExceptionArgs(vm, words...)
	if err != nil {
		return 0, err
	}
	fields := []types.StructField{types.NewStructField(types.TypeI32())}
	values := []types.Boxed{types.BoxI32(int32(class.ID))}
	for _, f := range class.Fields {
		fields = append(fields, types.NewStructField(storage(f.Type)))
		switch {
		case f.Name == fieldArgs:
			values = append(values, args)
		case f.Type == "i1":
			values = append(values, types.BoxI1(false))
		default:
			values = append(values, types.BoxedNull)
		}
	}
	addr, err := vm.Alloc(types.NewStruct(vm.Heap(), types.NewStructType(fields...), values...))
	if err != nil {
		return 0, err
	}
	return types.BoxRef(addr), nil
}

func (i *Interpreter) item(vm *vminterp.Interpreter, item any) (types.Boxed, error) {
	switch item := item.(type) {
	case string:
		return builtins.NewStr(vm, item)
	case *big.Int:
		return i.rt.NewInt(vm, item)
	}
	return 0, builtins.ErrOperand
}

// storage is the minivm type of a struct field of the IR type t, as the
// compiler lays out a class.
func storage(t string) types.Type {
	switch t {
	case "i1":
		return types.TypeI1()
	case "str":
		return types.TypeString()
	case "f64":
		return types.TypeF64()
	case "i32":
		return types.TypeI32()
	case "i64":
		return types.TypeI64()
	}
	return types.TypeAny()
}

// builtinClass finds the class of the builtins that is called name.
func (i *Interpreter) builtinClass(name string) (builtins.Class, bool) {
	for _, c := range i.program.Classes {
		if c.Name == name && c.Module == "builtins" {
			return c, true
		}
	}
	return builtins.Class{}, false
}

// instanceText is the str or repr of an exception instance.
func (i *Interpreter) instanceText(vm *vminterp.Interpreter, s *types.Struct, repr bool) (string, bool) {
	class, ok := i.classOf(s)
	if !ok || !i.isSubclass(class, "BaseException", 0) {
		return "", false
	}
	args, _ := field(s, class, fieldArgs)
	var text string
	var err error
	if repr {
		text, err = i.rt.ExceptionRepr(vm, class.Name, args)
	} else {
		text, err = i.rt.ExceptionStr(vm, args, i.isSubclass(class, "KeyError", 0))
	}
	return text, err == nil
}

// recordRaise gives the instance that a raise caught in its own function is
// about to hand to its handler the traceback of that raise: an Error that holds
// the active frames, which a throw caught by minivm would have recorded. An
// instance that already has one (a re-raise) keeps it.
func (i *Interpreter) recordRaise(vm *vminterp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	v, err := vm.Load(p[0].Ref())
	if err != nil {
		return nil, err
	}
	inst, ok := v.(*types.Struct)
	if !ok {
		return nil, nil
	}
	class, ok := i.classOf(inst)
	if !ok {
		return nil, nil
	}
	if w, has := field(inst, class, fieldTraceback); !has || w.Kind() == types.KindRef && w.Ref() != 0 {
		return nil, nil
	}
	frames := make([]types.Frame, 0, vm.FP())
	for n := 0; n < vm.FP(); n++ {
		fn, ip, err := vm.Frame(n)
		if err != nil {
			return nil, err
		}
		frames = append(frames, types.Frame{Func: fn, IP: ip})
	}
	if _, err := vm.Retain(p[0].Ref()); err != nil {
		return nil, err
	}
	e := types.NewError(types.ErrorCodeUserBase+types.ErrorCode(class.ID), class.Name, p[0])
	e.SetFrames(frames)
	addr, err := vm.Alloc(e)
	if err != nil {
		return nil, err
	}
	for k, f := range class.Fields {
		if f.Name == fieldTraceback && k+1 < len(inst.Typ.Fields) {
			inst.SetField(k+1, types.BoxRef(addr)) // the reference of Alloc is the field's
		}
	}
	return nil, nil
}

// classOf is the class of an instance struct.
func (i *Interpreter) classOf(s *types.Struct) (builtins.Class, bool) {
	if len(s.Typ.Fields) == 0 || s.Typ.Fields[0].Kind != types.KindI32 {
		return builtins.Class{}, false
	}
	id := int(s.Field(0).I32())
	if id < 0 || id >= len(i.program.Classes) {
		return builtins.Class{}, false
	}
	return i.program.Classes[id], true
}
