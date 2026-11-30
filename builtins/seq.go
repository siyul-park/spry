package builtins

import (
	"math"
	"math/big"
	"strconv"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

// words is a sequence read for its elements: an array of any element
// representation, or the struct of a tuple.
type words struct {
	n  int
	at func(i int) types.Boxed
}

// Mask bits of spry.seq.slice and spry.str.slice: the bound that is left out.
const (
	SliceNoLo   = 1
	SliceNoHi   = 2
	SliceNoStep = 4
)

const modSeq = "spry.seq"

var (
	anyAnySig  = Signature{[]string{"any", "any"}, "any"}
	anyCmpSig  = Signature{[]string{"any", "any"}, "i1"}
	anyIntSig  = Signature{[]string{"any", "int"}, "any"}
	sliceSig   = Signature{[]string{"any", "int", "int", "int", "i32"}, "any"}
	anyIdxSig  = Signature{[]string{"any", "any"}, "int"}
	popSig     = Signature{[]string{"any", "int"}, "any"}
	insertSig  = Signature{[]string{"any", "int", "any"}, "none"}
	extendSig  = Signature{[]string{"any", "any"}, "none"}
	reverseSig = Signature{[]string{"any"}, "none"}
	sortSig    = Signature{[]string{"any", "i1", "i32"}, "any"}
)

var errIndexSize = &Raise{"IndexError", "cannot fit 'int' into an index-sized integer"}

// SliceIndices lists the indices a Python slice selects from a sequence of
// length n (PySlice_AdjustIndices). mask says which bounds were left out.
func SliceIndices(n int, lo, hi, step int64, mask int) ([]int, error) {
	if mask&SliceNoStep != 0 {
		step = 1
	}
	if step == 0 {
		return nil, &Raise{"ValueError", "slice step cannot be zero"}
	}
	length := int64(n)
	adjust := func(v int64, none bool, dflt int64) int64 {
		if none {
			return dflt
		}
		if v < 0 {
			v += length
			if v < 0 {
				if step < 0 {
					return -1
				}
				return 0
			}
			return v
		}
		if v >= length {
			if step < 0 {
				return length - 1
			}
			return length
		}
		return v
	}
	var startDefault, stopDefault int64 = 0, length
	if step < 0 {
		startDefault, stopDefault = length-1, -1
	}
	start := adjust(lo, mask&SliceNoLo != 0, startDefault)
	stop := adjust(hi, mask&SliceNoHi != 0, stopDefault)
	var out []int
	if step > 0 {
		for i := start; i < stop; i += step {
			out = append(out, int(i))
		}
	} else {
		for i := start; i > stop; i += step {
			out = append(out, int(i))
		}
	}
	return out, nil
}

// registerSeq binds the operations on lists and variadic tuples (minivm
// arrays of any element representation) and the equality of tuples (minivm
// structs) that have no opcode.
func (r *Runtime) registerSeq() {
	r.registerTuple()
	r.register(modSeq, "slice", sliceSig, r.seqSlice)
	r.register(modSeq, "add", anyAnySig, r.seqAdd)
	r.register(modSeq, "mul", anyIntSig, r.seqMul)
	r.register(modSeq, "eq", anyCmpSig, r.seqEq)
	r.register(modSeq, "lt", anyCmpSig, r.seqOrder("__lt__", func(c int) bool { return c < 0 }))
	r.register(modSeq, "le", anyCmpSig, r.seqOrder("__le__", func(c int) bool { return c <= 0 }))
	r.register(modSeq, "gt", anyCmpSig, r.seqOrder("__gt__", func(c int) bool { return c > 0 }))
	r.register(modSeq, "ge", anyCmpSig, r.seqOrder("__ge__", func(c int) bool { return c >= 0 }))
	r.register(modSeq, "contains", anyCmpSig, r.seqContains)
	r.register(modSeq, "count", anyIdxSig, r.seqCount)
	r.register(modSeq, "index", anyIdxSig, r.seqIndex)
	r.register(modSeq, "pop", popSig, r.seqPop)
	r.register(modSeq, "insert", insertSig, r.seqInsert)
	r.register(modSeq, "extend", extendSig, r.seqExtend)
	r.register(modSeq, "reverse", reverseSig, r.seqReverse)
	r.register(modSeq, "sort", sortSig, r.seqSort)
	r.register(modSeq, "unpack", Signature{[]string{"any", "int"}, "none"}, r.seqUnpack)
}

// seqUnpack raises the ValueError of unpacking a sequence of the wrong
// length into n variables.
func (r *Runtime) seqUnpack(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	_, ws, err := seqOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	n, err := clampArg(vm, p[1])
	if err != nil {
		return nil, err
	}
	if int64(ws.n) < n {
		return nil, &Raise{"ValueError", "not enough values to unpack (expected " + strconv.FormatInt(n, 10) + ", got " + strconv.Itoa(ws.n) + ")"}
	}
	return nil, &Raise{"ValueError", "too many values to unpack (expected " + strconv.FormatInt(n, 10) + ", got " + strconv.Itoa(ws.n) + ")"}
}

func (r *Runtime) seqSlice(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	v, ws, err := seqOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	lo, err := clampArg(vm, p[1])
	if err != nil {
		return nil, err
	}
	hi, err := clampArg(vm, p[2])
	if err != nil {
		return nil, err
	}
	step, err := clampArg(vm, p[3])
	if err != nil {
		return nil, err
	}
	idx, err := SliceIndices(ws.n, lo, hi, step, int(p[4].I32()))
	if err != nil {
		return nil, err
	}
	out := make([]types.Boxed, len(idx))
	for i, j := range idx {
		out[i] = ws.at(j)
	}
	w, err := arrayLike(vm, v, out)
	return []types.Boxed{w}, err
}

func (r *Runtime) seqAdd(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	a, wa, err := seqOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	_, wb, err := seqOf(vm, p[1])
	if err != nil {
		return nil, err
	}
	w, err := arrayLike(vm, a, append(collect(wa), collect(wb)...))
	return []types.Boxed{w}, err
}

func (r *Runtime) seqMul(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	a, ws, err := seqOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	n, err := clampArg(vm, p[1])
	if err != nil {
		return nil, err
	}
	if n < 0 {
		n = 0
	}
	if ws.n > 0 && n > math.MaxInt32/int64(ws.n) {
		return nil, &Raise{"MemoryError", ""}
	}
	one := collect(ws)
	out := make([]types.Boxed, 0, len(one)*int(n))
	for i := int64(0); i < n; i++ {
		out = append(out, one...)
	}
	w, err := arrayLike(vm, a, out)
	return []types.Boxed{w}, err
}

// arrayLike allocates an array of the representation of like holding ws,
// which are borrowed. The VM owns the reference of the result.
func arrayLike(vm *interp.Interpreter, like types.Value, ws []types.Boxed) (types.Boxed, error) {
	var out types.Value
	switch a := like.(type) {
	case types.TypedArray[bool]:
		out = convert(ws, func(w types.Boxed) bool { return w.Bool() })
	case types.TypedArray[int8]:
		out = convert(ws, func(w types.Boxed) int8 { return w.I8() })
	case types.TypedArray[int32]:
		out = convert(ws, func(w types.Boxed) int32 { return w.I32() })
	case types.TypedArray[int64]:
		out = convert(ws, func(w types.Boxed) int64 { return w.I64() })
	case types.TypedArray[float32]:
		out = convert(ws, func(w types.Boxed) float32 { return w.F32() })
	case types.TypedArray[float64]:
		out = convert(ws, func(w types.Boxed) float64 { return w.F64() })
	case *types.Array:
		arr := types.NewArray(nil, a.Typ, 0)
		retain(vm, ws)
		arr.Append(ws...)
		out = arr
	default:
		return 0, ErrOperand
	}
	addr, err := vm.Alloc(out)
	if err != nil {
		return 0, err
	}
	return types.BoxRef(addr), nil
}

func (r *Runtime) seqEq(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	eq, err := r.valuesEqual(vm, p[0], p[1])
	return []types.Boxed{types.BoxI1(eq)}, err
}

// seqOrder is the host function of < <= > >= on two lists or two tuples:
// the lexicographic order of Python, false when an element pair is unordered.
func (r *Runtime) seqOrder(attr string, holds func(c int) bool) hostFunc {
	return func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		c, ok, err := r.order(vm, attr, p[0], p[1])
		if err != nil {
			return nil, err
		}
		return []types.Boxed{types.BoxI1(ok == orderOK && holds(c))}, nil
	}
}

func (r *Runtime) seqContains(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	i, err := r.find(vm, p[0], p[1])
	return []types.Boxed{types.BoxI1(i >= 0)}, err
}

func (r *Runtime) seqCount(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	_, ws, err := seqOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	n := 0
	for i := 0; i < ws.n; i++ {
		eq, err := r.valuesEqual(vm, ws.at(i), p[1])
		if err != nil {
			return nil, err
		}
		if eq {
			n++
		}
	}
	return []types.Boxed{types.BoxI64(int64(n))}, nil
}

func (r *Runtime) seqIndex(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	i, err := r.find(vm, p[0], p[1])
	if err != nil {
		return nil, err
	}
	if i < 0 {
		x, err := r.reprOf(vm, p[1], "any")
		if err != nil {
			return nil, err
		}
		return nil, &Raise{"ValueError", x + " is not in list"}
	}
	return []types.Boxed{types.BoxI64(int64(i))}, nil
}

// find is the index of the first element equal to x, or -1.
func (r *Runtime) find(vm *interp.Interpreter, seq, x types.Boxed) (int, error) {
	_, ws, err := seqOf(vm, seq)
	if err != nil {
		return 0, err
	}
	for i := 0; i < ws.n; i++ {
		eq, err := r.valuesEqual(vm, ws.at(i), x)
		if err != nil {
			return 0, err
		}
		if eq {
			return i, nil
		}
	}
	return -1, nil
}

func (r *Runtime) seqPop(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	v, ws, err := seqOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	if ws.n == 0 {
		return nil, &Raise{"IndexError", "pop from empty list"}
	}
	i, err := indexArg(vm, p[1])
	if err != nil {
		return nil, err
	}
	if i < 0 {
		i += int64(ws.n)
	}
	if i < 0 || i >= int64(ws.n) {
		return nil, &Raise{"IndexError", "pop index out of range"}
	}
	got := ws.at(int(i))
	if a, ok := v.(*types.Array); ok {
		return []types.Boxed{a.Delete(int(i))}, nil // the VM owns the reference of the removed word
	}
	rest := append(collect(ws)[:i:i], collect(ws)[i+1:]...)
	if err := storeLike(vm, p[0], v, rest); err != nil {
		return nil, err
	}
	return []types.Boxed{got}, nil
}

// indexArg reads an index: an int beyond int64 is an IndexError, as CPython
// raises for one that does not fit Py_ssize_t, and any other saturates.
func indexArg(vm *interp.Interpreter, w types.Boxed) (int64, error) {
	x, err := Int(vm, w)
	if err != nil {
		return 0, err
	}
	if !x.IsInt64() {
		return 0, errIndexSize
	}
	c, _ := clamp62(x)
	return c.Int64(), nil
}

func (r *Runtime) seqInsert(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	v, ws, err := seqOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	i, err := clampArg(vm, p[1])
	if err != nil {
		return nil, err
	}
	if i < 0 {
		i = max(i+int64(ws.n), 0)
	}
	i = min(i, int64(ws.n))
	if a, ok := v.(*types.Array); ok {
		vm.Heap().Retain(p[2])
		a.Append(types.BoxedNull)
		a.Copy(int(i)+1, a, int(i), ws.n-int(i))
		a.SetIndex(int(i), p[2])
		return nil, nil
	}
	all := collect(ws)
	all = append(all[:i:i], append([]types.Boxed{p[2]}, all[i:]...)...)
	return nil, storeLike(vm, p[0], v, all)
}

// clampArg reads an int word as an int64 that saturates at plus or minus
// 2^62, which every index and count is far below.
func clampArg(vm *interp.Interpreter, w types.Boxed) (int64, error) {
	x, err := Int(vm, w)
	if err != nil {
		return 0, err
	}
	c, _ := clamp62(x)
	return c.Int64(), nil
}

func (r *Runtime) seqExtend(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	v, ws, err := seqOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	_, other, err := seqOf(vm, p[1])
	if err != nil {
		return nil, err
	}
	add := collect(other)
	if a, ok := v.(*types.Array); ok {
		retain(vm, add)
		a.Append(add...)
		return nil, nil
	}
	return nil, storeLike(vm, p[0], v, append(collect(ws), add...))
}

// retain adds a reference to each word, which the new array takes.
func retain(vm *interp.Interpreter, ws []types.Boxed) {
	for _, w := range ws {
		vm.Heap().Retain(w)
	}
}

func (r *Runtime) seqReverse(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	v, ws, err := seqOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	if a, ok := v.(*types.Array); ok {
		for i, j := 0, ws.n-1; i < j; i, j = i+1, j-1 {
			x := a.Index(i)
			y := a.SwapIndex(j, x)
			a.SwapIndex(i, y) // the words only change place: no count changes
		}
		return nil, nil
	}
	all := collect(ws)
	for i, j := 0, len(all)-1; i < j; i, j = i+1, j-1 {
		all[i], all[j] = all[j], all[i]
	}
	return nil, storeLike(vm, p[0], v, all)
}

// seqOf loads the sequence the ref word w names.
func seqOf(vm *interp.Interpreter, w types.Boxed) (types.Value, words, error) {
	if w.Kind() != types.KindRef || w.Ref() == 0 {
		return nil, words{}, ErrOperand
	}
	v, err := vm.Load(w.Ref())
	if err != nil {
		return nil, words{}, err
	}
	ws, ok := wordsOf(v)
	if !ok {
		return nil, words{}, ErrOperand
	}
	return v, ws, nil
}

func collect(ws words) []types.Boxed {
	out := make([]types.Boxed, ws.n)
	for i := range out {
		out[i] = ws.at(i)
	}
	return out
}

// storeLike replaces the elements of the typed array at ref.
func storeLike(vm *interp.Interpreter, ref types.Boxed, like types.Value, ws []types.Boxed) error {
	var out types.Value
	switch like.(type) {
	case types.TypedArray[bool]:
		out = convert(ws, func(w types.Boxed) bool { return w.Bool() })
	case types.TypedArray[int8]:
		out = convert(ws, func(w types.Boxed) int8 { return w.I8() })
	case types.TypedArray[int32]:
		out = convert(ws, func(w types.Boxed) int32 { return w.I32() })
	case types.TypedArray[int64]:
		out = convert(ws, func(w types.Boxed) int64 { return w.I64() })
	case types.TypedArray[float32]:
		out = convert(ws, func(w types.Boxed) float32 { return w.F32() })
	case types.TypedArray[float64]:
		out = convert(ws, func(w types.Boxed) float64 { return w.F64() })
	default:
		return ErrOperand
	}
	return vm.Store(ref.Ref(), out)
}

func convert[T types.Scalar](ws []types.Boxed, f func(types.Boxed) T) types.TypedArray[T] {
	out := make(types.TypedArray[T], len(ws))
	for i, w := range ws {
		out[i] = f(w)
	}
	return out
}

// valuesEqual compares two words by Python's ==: numbers by value, strings by
// content, sequences and tuples element by element.
func (r *Runtime) valuesEqual(vm *interp.Interpreter, a, b types.Boxed) (bool, error) {
	if a.Kind() == types.KindF64 || b.Kind() == types.KindF64 {
		return numbersEqual(vm, a, b)
	}
	if x, ok := intOf(vm, a); ok {
		y, ok := intOf(vm, b)
		return ok && x.Cmp(y) == 0, nil
	}
	if a.Kind() != types.KindRef || b.Kind() != types.KindRef {
		return false, nil
	}
	if a.Ref() == b.Ref() {
		return true, nil
	}
	if a.Ref() == 0 || b.Ref() == 0 {
		return false, nil
	}
	va, err := vm.Load(a.Ref())
	if err != nil {
		return false, err
	}
	vb, err := vm.Load(b.Ref())
	if err != nil {
		return false, err
	}
	if sa, ok := va.(types.String); ok {
		sb, ok := vb.(types.String)
		return ok && sa == sb, nil
	}
	if _, ok := va.(*types.Map); ok {
		if _, ok := vb.(*types.Map); !ok {
			return false, nil
		}
		return r.tablesEqual(vm, a, b)
	}
	sa, ia := va.(*types.Struct)
	sb, ib := vb.(*types.Struct)
	if ia && isInstance(sa) || ib && isInstance(sb) {
		return r.instancesEqual(vm, sa, ia, sb, ib)
	}
	wa, oka := wordsOf(va)
	wb, okb := wordsOf(vb)
	if !oka || !okb || wa.n != wb.n {
		return false, nil
	}
	for i := 0; i < wa.n; i++ {
		eq, err := r.valuesEqual(vm, wa.at(i), wb.at(i))
		if err != nil || !eq {
			return false, err
		}
	}
	return true, nil
}

func wordsOf(v types.Value) (words, bool) {
	switch a := v.(type) {
	case types.TypedArray[bool]:
		return words{len(a), func(i int) types.Boxed { return types.BoxI1(a[i]) }}, true
	case types.TypedArray[int8]:
		return words{len(a), func(i int) types.Boxed { return types.BoxI8(a[i]) }}, true
	case types.TypedArray[int32]:
		return words{len(a), func(i int) types.Boxed { return types.BoxI32(a[i]) }}, true
	case types.TypedArray[int64]:
		return words{len(a), func(i int) types.Boxed { return types.BoxI64(a[i]) }}, true
	case types.TypedArray[float32]:
		return words{len(a), func(i int) types.Boxed { return types.BoxF32(a[i]) }}, true
	case types.TypedArray[float64]:
		return words{len(a), func(i int) types.Boxed { return types.BoxF64(a[i]) }}, true
	case *types.Array:
		return words{a.Len(), a.Index}, true
	case *types.Struct:
		return words{len(a.Typ.Fields), a.Field}, true
	}
	return words{}, false
}

// numbersEqual compares an int, bool or float word with a float exactly, as
// Python does: the int is not rounded to a float first.
func numbersEqual(vm *interp.Interpreter, a, b types.Boxed) (bool, error) {
	if a.Kind() == types.KindF64 && b.Kind() == types.KindF64 {
		return a.F64() == b.F64(), nil
	}
	if a.Kind() != types.KindF64 {
		a, b = b, a
	}
	f := a.F64()
	x, ok := intOf(vm, b)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
		return false, nil
	}
	return new(big.Float).SetFloat64(f).Cmp(new(big.Float).SetInt(x)) == 0, nil
}

// intOf reads w as an int: an int word, a bigint or a bool.
func intOf(vm *interp.Interpreter, w types.Boxed) (*big.Int, bool) {
	if w.Kind() == types.KindI1 {
		if w.Bool() {
			return big.NewInt(1), true
		}
		return new(big.Int), true
	}
	if w.Kind() == types.KindRef && w.Ref() == 0 {
		return nil, false
	}
	x, err := Int(vm, w)
	return x, err == nil
}

// instancesEqual is == where an operand is an instance of a class of the
// program and the operands are not the same object: an instance with no
// __eq__ of its own equals only itself, and the __eq__ of the others is code
// the host cannot call.
func (r *Runtime) instancesEqual(vm *interp.Interpreter, sa *types.Struct, ia bool, sb *types.Struct, ib bool) (bool, error) {
	if r.classEq != nil {
		for _, s := range []*types.Struct{sa, sb} {
			if s != nil && isInstance(s) && r.classEq(int(s.Field(0).I32())) {
				return false, &Raise{"RuntimeError", "comparing instances of a class that defines __eq__ inside a container is not supported yet"}
			}
		}
	}
	return false, nil
}
