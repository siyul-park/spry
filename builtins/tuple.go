package builtins

import (
	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

// A variadic tuple and a list are the same minivm array, so a tuple that
// becomes the value of an any (a value whose type is not known) is made a
// fixed tuple, the struct of its items, which no list is; the any that holds
// a tuple is then told from a list by the representation (ADR 0013, Object
// layout). tbox converts at the boundary and tunbox back; typed code never
// meets either.

var sigTupleUnbox = Signature{[]string{"any", "str"}, "any"}

func (r *Runtime) registerTuple() {
	r.register(modSeq, "tbox", Signature{[]string{"any"}, "any"}, r.tupleBox)
	r.register(modSeq, "tunbox", sigTupleUnbox, r.tupleUnbox)
}

// tupleBox is the fixed tuple that holds the items of the variadic tuple (an
// array) w; None stays None.
func (r *Runtime) tupleBox(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	if p[0].Kind() != types.KindRef || p[0].Ref() == 0 {
		return []types.Boxed{p[0]}, nil
	}
	v, ws, err := seqOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	et, ok := itemType(v)
	if !ok {
		return nil, ErrOperand
	}
	fields := make([]types.StructField, ws.n)
	words := make([]types.Boxed, ws.n)
	for i := range fields {
		fields[i] = types.NewStructField(et)
		words[i] = ws.at(i)
		vm.Heap().Retain(words[i])
	}
	addr, err := vm.Alloc(types.NewStruct(vm.Heap(), types.NewStructType(fields...), words...))
	if err != nil {
		return nil, err
	}
	return []types.Boxed{types.BoxRef(addr)}, nil
}

// itemType is the minivm type of the items of the array value v.
func itemType(v types.Value) (types.Type, bool) {
	switch a := v.(type) {
	case types.TypedArray[bool]:
		return types.TypeI1(), true
	case types.TypedArray[int8]:
		return types.TypeI8(), true
	case types.TypedArray[int32]:
		return types.TypeI32(), true
	case types.TypedArray[int64]:
		return types.TypeI64(), true
	case types.TypedArray[float32]:
		return types.TypeF32(), true
	case types.TypedArray[float64]:
		return types.TypeF64(), true
	case *types.Array:
		return a.Typ.Elem, true
	}
	return nil, false
}

// tupleUnbox is the variadic tuple (an array of the kind of items given) of
// the fixed tuple w, and a TypeError for any other value.
func (r *Runtime) tupleUnbox(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	kind, err := strOf(vm, p[1])
	if err != nil {
		return nil, err
	}
	k, v := classify(vm, p[0])
	if k == dNone {
		return []types.Boxed{p[0]}, nil
	}
	if k != dTuple {
		return nil, &Raise{"TypeError", "expected tuple, got '" + r.typeName(vm, p[0], -1) + "'"}
	}
	s := v.(*types.Struct)
	words := make([]types.Boxed, len(s.Typ.Fields))
	for i := range words {
		words[i] = s.Field(i)
	}
	var like types.Value
	switch kind {
	case "any":
		like = types.NewArray(nil, types.NewArrayType(types.TypeAny()), 0)
	case "int":
		like = types.NewArray(nil, types.NewArrayType(types.TypeAny()), 0)
		for i, w := range words {
			switch k, _ := classify(vm, w); k {
			case dInt:
			case dBool:
				words[i] = types.BoxI64(int64(boolInt(w.Bool())))
			default:
				return nil, r.tupleItemError(vm, "int", w)
			}
		}
	case "str":
		like = types.NewArray(nil, types.NewArrayType(types.TypeString()), 0)
		for _, w := range words {
			if k, _ := classify(vm, w); k != dStr {
				return nil, r.tupleItemError(vm, "str", w)
			}
		}
	case "f64":
		like = types.TypedArray[float64]{}
		for i, w := range words {
			f, err := r.itemFloat(vm, w)
			if err != nil {
				return nil, err
			}
			words[i] = types.BoxF64(f)
		}
	case "i1":
		like = types.TypedArray[bool]{}
		for _, w := range words {
			if w.Kind() != types.KindI1 {
				return nil, r.tupleItemError(vm, "bool", w)
			}
		}
	default:
		return nil, ErrOperand
	}
	w, err := arrayLike(vm, like, words)
	return []types.Boxed{w}, err
}

func (r *Runtime) itemFloat(vm *interp.Interpreter, w types.Boxed) (float64, error) {
	k, _ := classify(vm, w)
	switch k {
	case dFloat:
		return w.F64(), nil
	case dInt, dBool:
		return asFloat(vm, w, k)
	}
	return 0, r.tupleItemError(vm, "float", w)
}

func (r *Runtime) tupleItemError(vm *interp.Interpreter, want string, w types.Boxed) error {
	return &Raise{"TypeError", "expected " + want + ", got '" + r.typeName(vm, w, -1) + "'"}
}
