package builtins

import (
	"errors"
	"math"
	"math/big"
	"strconv"
	"strings"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

// dkind is the Python type of a word.
type dkind int

// Dynamic operations: the operators and subscripts of operands whose type is
// only known at run time (an any). The compiler emits inline fast paths for
// i64 and f64 words and calls these for everything else: the numeric tower
// (bool, int, bigint, float with Python's promotion), str, bytes, list,
// tuple, dict and None. Operands that are instances of the program's classes
// are dispatched to their dunder methods by compiled code (the compiler's
// dynop.go); these functions only see them when no method took the
// operation, with the class ids ia and ib (-1 for any other value) so that
// the TypeError names them.
//
// Every operation is `spry.dyn.<dunder>(a any, b any, ia i32, ib i32) any`.
// A unary operation passes its operand twice. A tuple that becomes an any is
// a fixed tuple (a struct, tuple.go) and a list an array, so the two differ
// there; a set cannot be the value of an any (the builder refuses it), and
// `str % x` (printf-style formatting) is not implemented. docs/subset.md
// lists what differs from Python.

const modDyn = "spry.dyn"

const (
	dNone dkind = iota
	dBool
	dInt
	dFloat
	dStr
	dBytes
	dList
	dTuple
	dDict
	dFunc
	dInstance
	dOther
)

const (
	orderNo = iota
	orderOK
	orderUnordered
)

// DynBinary lists the dunders spry.dyn implements for two operands, and
// DynUnary those for one; the compiler dispatches every one of them.
var (
	DynBinary = []string{
		"__add__", "__sub__", "__mul__", "__truediv__", "__floordiv__", "__mod__", "__pow__",
		"__lshift__", "__rshift__", "__and__", "__or__", "__xor__", "__matmul__",
		"__eq__", "__ne__", "__lt__", "__le__", "__gt__", "__ge__",
		"__contains__", "__getitem__",
		"__iadd__", "__isub__", "__imul__", "__itruediv__", "__ifloordiv__", "__imod__", "__ipow__",
		"__ilshift__", "__irshift__", "__iand__", "__ior__", "__ixor__", "__imatmul__",
	}
	DynUnary = []string{"__neg__", "__pos__", "__invert__", "__bool__", "__len__", "__abs__", "__str__", "__repr__", "__int__", "__float__"}

	// InPlace maps an augmented assignment dunder to its binary operator,
	// the fallback when the left operand has no in-place method.
	InPlace = map[string]string{
		"__iadd__": "__add__", "__isub__": "__sub__", "__imul__": "__mul__", "__itruediv__": "__truediv__",
		"__ifloordiv__": "__floordiv__", "__imod__": "__mod__", "__ipow__": "__pow__", "__ilshift__": "__lshift__",
		"__irshift__": "__rshift__", "__iand__": "__and__", "__ior__": "__or__", "__ixor__": "__xor__", "__imatmul__": "__matmul__",
	}

	// DynReflected maps a dunder to the one tried on the right operand.
	DynReflected = map[string]string{
		"__add__": "__radd__", "__sub__": "__rsub__", "__mul__": "__rmul__", "__truediv__": "__rtruediv__",
		"__floordiv__": "__rfloordiv__", "__mod__": "__rmod__", "__pow__": "__rpow__", "__lshift__": "__rlshift__",
		"__rshift__": "__rrshift__", "__and__": "__rand__", "__or__": "__ror__", "__xor__": "__rxor__",
		"__matmul__": "__rmatmul__",
		"__eq__":     "__eq__", "__ne__": "__ne__", "__lt__": "__gt__", "__le__": "__ge__", "__gt__": "__lt__", "__ge__": "__le__",
	}
)

var (
	sigDynOp       = Signature{[]string{"any", "any", "i32", "i32"}, "any"}
	sigDynCallFail = Signature{[]string{"any", "i32"}, "none"}
	sigDynAttrFail = Signature{[]string{"any", "i32", "str", "i1"}, "none"}

	symbols = map[string]string{
		"__add__": "+", "__sub__": "-", "__mul__": "*", "__truediv__": "/", "__floordiv__": "//", "__mod__": "%",
		"__pow__": "** or pow()", "__lshift__": "<<", "__rshift__": ">>", "__and__": "&", "__or__": "|", "__xor__": "^",
		"__matmul__": "@", "__eq__": "==", "__ne__": "!=", "__lt__": "<", "__le__": "<=", "__gt__": ">", "__ge__": ">=",
	}
	unarySymbols = map[string]string{"__neg__": "-", "__pos__": "+", "__invert__": "~"}
)

var kindNames = [...]string{"NoneType", "bool", "int", "float", "str", "bytes", "list", "tuple", "dict", "function", "object", "object"}

// DynInstanceClasses lists the builtin classes isinstance tests on an any
// value at run time: the others have no instance that an any can hold.
var DynInstanceClasses = map[string]bool{"int": true, "bool": true, "float": true, "str": true, "bytes": true, "list": true, "tuple": true, "dict": true}

// SetClassNames tells the host the names of the program's classes by class
// ID, which the errors of dynamic operations quote.
func (r *Runtime) SetClassNames(name func(id int) string) {
	r.className = name
}

// SetClassEq tells the host which classes define an __eq__ of their own.
func (r *Runtime) SetClassEq(eq func(id int) bool) {
	r.classEq = eq
}

// SetClassTexts tells the host the module of each class and whether it has a
// __str__ or __repr__ of its own: the default repr of an instance names the
// module, and the host cannot print an instance that has its own.
func (r *Runtime) SetClassTexts(module func(id int) string, text func(id int) bool) {
	r.classModule, r.classText = module, text
}

func (r *Runtime) registerDyn() {
	for _, attr := range DynBinary {
		r.register(modDyn, attr, sigDynOp, r.dynOp(attr, false))
	}
	for _, attr := range DynUnary {
		r.register(modDyn, attr, sigDynOp, r.dynOp(attr, true))
	}
	r.registerDynValues()
	r.register(modSeq, "iadd", anyAnySig, func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		_, err := r.seqExtend(vm, p)
		return []types.Boxed{p[0]}, err
	})
	r.register(modDyn, "coerce", Signature{[]string{"any", "str"}, "any"}, r.dynCoerce)
	r.register(modDyn, "isinstance", Signature{[]string{"any", "str"}, "i1"}, r.dynIsInstance)
	r.register(modDyn, "callfail", sigDynCallFail, r.dynCallFail)
	r.register(modDyn, "attrfail", sigDynAttrFail, r.dynAttrFail)
}

func (r *Runtime) dynOp(attr string, unary bool) hostFunc {
	return func(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
		ia, ib := p[2].I32(), p[3].I32()
		if unary {
			return r.dynUnary(vm, attr, p[0], ia)
		}
		return r.dynBinary(vm, attr, p[0], p[1], ia, ib)
	}
}

func (r *Runtime) dynUnary(vm *interp.Interpreter, attr string, a types.Boxed, ia int32) ([]types.Boxed, error) {
	if fn, ok := r.unaryValues[attr]; ok {
		if ia >= 0 {
			return r.instanceValue(vm, attr, a, ia)
		}
		return fn(vm, []types.Boxed{a})
	}
	k, _ := classify(vm, a)
	if ia >= 0 {
		if attr == "__bool__" {
			return []types.Boxed{types.BoxI1(true)}, nil
		}
		return nil, &Raise{"TypeError", "bad operand type for unary " + unarySymbols[attr] + ": '" + r.typeName(vm, a, ia) + "'"}
	}
	if attr == "__bool__" {
		t, err := r.truth(vm, a, k)
		return []types.Boxed{types.BoxI1(t)}, err
	}
	bad := &Raise{"TypeError", "bad operand type for unary " + unarySymbols[attr] + ": '" + kindNames[k] + "'"}
	switch {
	case k == dFloat && attr != "__invert__":
		f := a.F64()
		if attr == "__neg__" {
			f = -f
		}
		return []types.Boxed{types.BoxF64(f)}, nil
	case k == dBool || k == dInt:
		x, err := intOfWord(vm, a)
		if err != nil {
			return nil, err
		}
		switch attr {
		case "__neg__":
			x = new(big.Int).Neg(x)
		case "__invert__":
			x = new(big.Int).Not(x)
		}
		return r.intResult(vm, x)
	}
	return nil, bad
}

// truth is bool(w) for a value that is not an instance.
func (r *Runtime) truth(vm *interp.Interpreter, w types.Boxed, k dkind) (bool, error) {
	switch k {
	case dNone:
		return false, nil
	case dBool:
		return w.Bool(), nil
	case dInt:
		x, err := intOfWord(vm, w)
		return x.Sign() != 0, err
	case dFloat:
		return w.F64() != 0, nil
	case dStr:
		s, err := strOf(vm, w)
		return s != "", err
	case dBytes, dList, dTuple:
		_, ws, err := seqOf(vm, w)
		return ws.n > 0, err
	case dDict:
		m, err := tableOf(vm, w)
		return m.Len() > 0, err
	}
	return true, nil
}

func (r *Runtime) dynBinary(vm *interp.Interpreter, attr string, a, b types.Boxed, ia, ib int32) ([]types.Boxed, error) {
	out, err := r.dynBinaryOp(vm, attr, a, b, ia, ib)
	if base, ok := InPlace[attr]; ok {
		var raise *Raise
		if errors.As(err, &raise) && raise.Class == "TypeError" {
			sym, inplace := symbols[base], symbols[base]+"="
			if base == "__pow__" {
				inplace = "**="
			}
			raise.Message = strings.Replace(raise.Message, "unsupported operand type(s) for "+sym+":", "unsupported operand type(s) for "+inplace+":", 1)
		}
	}
	return out, err
}

func (r *Runtime) dynBinaryOp(vm *interp.Interpreter, attr string, a, b types.Boxed, ia, ib int32) ([]types.Boxed, error) {
	ka, va := classify(vm, a)
	kb, vb := classify(vm, b)
	if ia >= 0 {
		ka = dOther
	}
	if ib >= 0 {
		kb = dOther
	}
	if base, ok := InPlace[attr]; ok {
		// a list and a dict are changed in place; anything else is the
		// binary operator
		if res, done, err := r.inPlace(vm, attr, a, b, ka, kb, va, vb, ia, ib); done || err != nil {
			return res, err
		}
		attr = base
	}
	switch attr {
	case "__eq__", "__ne__":
		eq := false
		if ia < 0 && ib < 0 && (ka == dList && kb == dTuple || ka == dTuple && kb == dList) {
			// a list is never equal to a tuple
		} else if ia < 0 && ib < 0 {
			var err error
			if eq, err = r.valuesEqual(vm, a, b); err != nil {
				return nil, err
			}
		} else {
			eq = a == b // an instance with no __eq__ is equal to itself only
		}
		return []types.Boxed{types.BoxI1(eq == (attr == "__eq__"))}, nil
	case "__lt__", "__le__", "__gt__", "__ge__":
		if ia >= 0 || ib >= 0 || ka == dList && kb == dTuple || ka == dTuple && kb == dList {
			break
		}
		c, ok, err := r.order(vm, attr, a, b)
		if err != nil {
			return nil, err
		}
		if ok == orderUnordered {
			return []types.Boxed{types.BoxI1(false)}, nil
		}
		if ok == orderOK {
			return []types.Boxed{types.BoxI1(orderResult(attr, c))}, nil
		}
	case "__contains__":
		if ia >= 0 {
			break
		}
		return r.contains(vm, a, b, ka, kb, va)
	case "__getitem__":
		if ia >= 0 || ib >= 0 {
			break
		}
		return r.getItem(vm, a, b, ka, kb, va)
	default:
		if attr == "__or__" && ka == dDict && kb == dDict && ia < 0 && ib < 0 {
			return r.dictOr(vm, a, b, va)
		}
		if res, ok, err := r.arith(vm, attr, a, b, ka, kb, va, vb, ia, ib); ok || err != nil {
			return res, err
		}
	}
	return nil, r.unsupported(vm, attr, a, b, ia, ib)
}

func orderResult(attr string, c int) bool {
	switch attr {
	case "__lt__":
		return c < 0
	case "__le__":
		return c <= 0
	case "__gt__":
		return c > 0
	}
	return c >= 0
}

// order compares two values that Python orders: numbers, strings, bytes and
// sequences of them. ok is orderNo for a pair that has no order, and
// orderUnordered when a NaN is involved, where every comparison is false.
func (r *Runtime) order(vm *interp.Interpreter, attr string, a, b types.Boxed) (c, ok int, err error) {
	ka, va := classify(vm, a)
	kb, vb := classify(vm, b)
	switch {
	case isNumber(ka) && isNumber(kb):
		return compareNumbers(vm, a, b, ka, kb)
	case ka == dStr && kb == dStr:
		return strings.Compare(string(va.(types.String)), string(vb.(types.String))), orderOK, nil
	case (ka == dBytes && kb == dBytes) || (ka == dList && kb == dList) || (ka == dTuple && kb == dTuple) || (ka == dList && kb == dTuple) || (ka == dTuple && kb == dList):
		_, wa, err := seqOf(vm, a)
		if err != nil {
			return 0, 0, err
		}
		_, wb, err := seqOf(vm, b)
		if err != nil {
			return 0, 0, err
		}
		for i := 0; i < wa.n && i < wb.n; i++ {
			eq, err := r.valuesEqual(vm, wa.at(i), wb.at(i))
			if err != nil {
				return 0, 0, err
			}
			if !eq {
				c, ok, err := r.order(vm, attr, wa.at(i), wb.at(i))
				if err != nil || ok == orderUnordered {
					return c, ok, err
				}
				if ok == orderNo {
					return 0, 0, r.unsupported(vm, attr, wa.at(i), wb.at(i), -1, -1)
				}
				return c, orderOK, nil
			}
		}
		switch {
		case wa.n < wb.n:
			return -1, orderOK, nil
		case wa.n > wb.n:
			return 1, orderOK, nil
		}
		return 0, orderOK, nil
	}
	return 0, orderNo, nil
}

func (r *Runtime) unsupported(vm *interp.Interpreter, attr string, a, b types.Boxed, ia, ib int32) error {
	x, y := r.typeName(vm, a, ia), r.typeName(vm, b, ib)
	switch attr {
	case "__eq__", "__ne__", "__lt__", "__le__", "__gt__", "__ge__":
		return &Raise{"TypeError", "'" + symbols[attr] + "' not supported between instances of '" + x + "' and '" + y + "'"}
	case "__contains__":
		// a is the container and b the item
		if k, _ := classify(vm, a); ia < 0 && k == dStr {
			return &Raise{"TypeError", "'in <string>' requires string as left operand, not " + y}
		}
		return &Raise{"TypeError", "argument of type '" + x + "' is not a container or iterable"}
	case "__getitem__":
		return &Raise{"TypeError", "'" + x + "' object is not subscriptable"}
	}
	return &Raise{"TypeError", "unsupported operand type(s) for " + symbols[attr] + ": '" + x + "' and '" + y + "'"}
}

// compareNumbers compares two int, bool and float words exactly.
func compareNumbers(vm *interp.Interpreter, a, b types.Boxed, ka, kb dkind) (int, int, error) {
	if ka == dFloat && kb == dFloat {
		x, y := a.F64(), b.F64()
		switch {
		case math.IsNaN(x) || math.IsNaN(y):
			return 0, orderUnordered, nil
		case x < y:
			return -1, orderOK, nil
		case x > y:
			return 1, orderOK, nil
		}
		return 0, orderOK, nil
	}
	if ka != dFloat && kb != dFloat {
		x, err := intOfWord(vm, a)
		if err != nil {
			return 0, 0, err
		}
		y, err := intOfWord(vm, b)
		if err != nil {
			return 0, 0, err
		}
		return x.Cmp(y), orderOK, nil
	}
	// One is an int and one a float: compare without rounding the int.
	flip := 1
	if ka != dFloat {
		a, b, ka, kb = b, a, kb, ka
		flip = -1
	}
	f := a.F64()
	if math.IsNaN(f) {
		return 0, orderUnordered, nil
	}
	x, err := intOfWord(vm, b)
	if err != nil {
		return 0, 0, err
	}
	if math.IsInf(f, 0) {
		if f > 0 {
			return flip, orderOK, nil
		}
		return -flip, orderOK, nil
	}
	return flip * new(big.Float).SetFloat64(f).Cmp(new(big.Float).SetInt(x)), orderOK, nil
}

// arith is a binary operator between builtin values; ok is false when the
// operands do not support it.
func (r *Runtime) arith(vm *interp.Interpreter, attr string, a, b types.Boxed, ka, kb dkind, va, vb types.Value, ia, ib int32) ([]types.Boxed, bool, error) {
	switch {
	case isNumber(ka) && isNumber(kb):
		return r.numeric(vm, attr, a, b, ka, kb)
	case ka == dStr && kb == dStr && attr == "__add__":
		res, err := strResult(vm, string(va.(types.String))+string(vb.(types.String)))
		return res, true, err
	case attr == "__add__" && ia < 0 && ib < 0:
		return r.concat(vm, a, b, ka, kb)
	case attr == "__add__" && ia < 0 && (ka == dStr || ka == dList || ka == dTuple):
		// an instance on the right whose class has no __radd__
		return nil, true, &Raise{"TypeError", "can only concatenate " + kindNames[ka] + " (not \"" + r.typeName(vm, b, -1) + "\") to " + kindNames[ka]}
	case attr == "__mul__" && (ia >= 0 || ib >= 0):
		return r.repeat(vm, a, b, ka, kb)
	case attr == "__mul__":
		return r.repeat(vm, a, b, ka, kb)
	}
	return nil, false, nil
}

func isNumber(k dkind) bool {
	return k == dBool || k == dInt || k == dFloat
}

func (r *Runtime) concat(vm *interp.Interpreter, a, b types.Boxed, ka, kb dkind) ([]types.Boxed, bool, error) {
	seq := func(k dkind) bool { return k == dList || k == dTuple }
	switch {
	case ka == dBytes && kb == dBytes, seq(ka) && seq(kb) && ka == kb && ka == dList:
		res, err := r.seqAdd(vm, []types.Boxed{a, b})
		return res, true, err
	case seq(ka) && seq(kb) && ka != kb:
		return nil, true, &Raise{"TypeError", "can only concatenate " + r.typeName(vm, a, -1) + " (not \"" + r.typeName(vm, b, -1) + "\") to " + r.typeName(vm, a, -1)}
	case seq(ka) && seq(kb):
		return r.tupleAdd(vm, a, b)
	case ka == dStr && kb != dStr:
		return nil, true, &Raise{"TypeError", "can only concatenate str (not \"" + r.typeName(vm, b, -1) + "\") to str"}
	case ka == dBytes && kb != dBytes:
		return nil, true, &Raise{"TypeError", "can't concat " + r.typeName(vm, b, -1) + " to bytes"}
	case seq(ka) && !seq(kb):
		return nil, true, &Raise{"TypeError", "can only concatenate " + r.typeName(vm, a, -1) + " (not \"" + r.typeName(vm, b, -1) + "\") to " + r.typeName(vm, a, -1)}
	}
	return nil, false, nil
}

// tupleAdd concatenates two sequences of which at least one is a fixed tuple
// (a struct): the result is a struct of both items' fields.
func (r *Runtime) tupleAdd(vm *interp.Interpreter, a, b types.Boxed) ([]types.Boxed, bool, error) {
	va, wa, err := seqOf(vm, a)
	if err != nil {
		return nil, true, err
	}
	vb, wb, err := seqOf(vm, b)
	if err != nil {
		return nil, true, err
	}
	_, sa := va.(*types.Struct)
	_, sb := vb.(*types.Struct)
	if !sa && !sb {
		res, err := r.seqAdd(vm, []types.Boxed{a, b})
		return res, true, err
	}
	var fields []types.StructField
	var words []types.Boxed
	for _, v := range []types.Value{va, vb} {
		if s, ok := v.(*types.Struct); ok {
			fields = append(fields, s.Typ.Fields...)
		} else {
			for i := 0; i < wordsLen(v); i++ {
				fields = append(fields, types.NewStructField(types.TypeAny()))
			}
		}
	}
	words = append(collect(wa), collect(wb)...)
	for _, w := range words {
		vm.Heap().Retain(w)
	}
	s := types.NewStruct(vm.Heap(), types.NewStructType(fields...), words...)
	addr, err := vm.Alloc(s)
	if err != nil {
		return nil, true, err
	}
	return []types.Boxed{types.BoxRef(addr)}, true, nil
}

func wordsLen(v types.Value) int {
	ws, _ := wordsOf(v)
	return ws.n
}

// repeat is str, bytes, list and tuple times an int, either way round.
func (r *Runtime) repeat(vm *interp.Interpreter, a, b types.Boxed, ka, kb dkind) ([]types.Boxed, bool, error) {
	seqLike := func(k dkind) bool { return k == dStr || k == dBytes || k == dList || k == dTuple }
	if kb == dInt || kb == dBool {
		a, b, ka, kb = b, a, kb, ka
	}
	if !(ka == dInt || ka == dBool) || !seqLike(kb) {
		if seqLike(ka) && kb != dInt && kb != dBool {
			return nil, true, &Raise{"TypeError", "can't multiply sequence by non-int of type '" + r.typeName(vm, b, -1) + "'"}
		}
		if seqLike(kb) && ka != dInt && ka != dBool {
			return nil, true, &Raise{"TypeError", "can't multiply sequence by non-int of type '" + r.typeName(vm, a, -1) + "'"}
		}
		return nil, false, nil
	}
	x, err := intOfWord(vm, a)
	if err != nil {
		return nil, true, err
	}
	if !x.IsInt64() {
		return nil, true, &Raise{"OverflowError", "cannot fit 'int' into an index-sized integer"}
	}
	c, _ := clamp62(x)
	n := c.Int64()
	if kb == dStr {
		s, err := strOf(vm, b)
		if err != nil {
			return nil, true, err
		}
		if n < 0 {
			n = 0
		}
		if int64(len(s))*n > math.MaxInt32 {
			return nil, true, &Raise{"MemoryError", ""}
		}
		res, err := strResult(vm, strings.Repeat(s, int(n)))
		return res, true, err
	}
	if kb == dTuple {
		v, _, err := seqOf(vm, b)
		if err != nil {
			return nil, true, err
		}
		if _, isStruct := v.(*types.Struct); isStruct {
			return r.tupleRepeat(vm, v.(*types.Struct), n)
		}
	}
	res, err := r.seqMul(vm, []types.Boxed{b, types.BoxI64(n)})
	return res, true, err
}

func (r *Runtime) tupleRepeat(vm *interp.Interpreter, s *types.Struct, n int64) ([]types.Boxed, bool, error) {
	if n < 0 {
		n = 0
	}
	var fields []types.StructField
	var words []types.Boxed
	for i := int64(0); i < n; i++ {
		fields = append(fields, s.Typ.Fields...)
		for k := range s.Typ.Fields {
			w := s.Field(k)
			vm.Heap().Retain(w)
			words = append(words, w)
		}
	}
	addr, err := vm.Alloc(types.NewStruct(vm.Heap(), types.NewStructType(fields...), words...))
	if err != nil {
		return nil, true, err
	}
	return []types.Boxed{types.BoxRef(addr)}, true, nil
}

// numeric is an arithmetic operator on bool, int and float words.
func (r *Runtime) numeric(vm *interp.Interpreter, attr string, a, b types.Boxed, ka, kb dkind) ([]types.Boxed, bool, error) {
	if ka == dFloat || kb == dFloat || attr == "__truediv__" {
		return r.floatOp(vm, attr, a, b, ka, kb)
	}
	x, err := intOfWord(vm, a)
	if err != nil {
		return nil, true, err
	}
	y, err := intOfWord(vm, b)
	if err != nil {
		return nil, true, err
	}
	var z *big.Int
	switch attr {
	case "__add__":
		z = new(big.Int).Add(x, y)
	case "__sub__":
		z = new(big.Int).Sub(x, y)
	case "__mul__":
		z = new(big.Int).Mul(x, y)
	case "__floordiv__":
		z, err = floorDiv(x, y)
	case "__mod__":
		z, err = floorMod(x, y)
	case "__pow__":
		if y.Sign() < 0 {
			return r.floatOp(vm, attr, a, b, ka, kb)
		}
		z, err = pow(x, y)
	case "__lshift__":
		z, err = lshift(new(big.Int).Set(x), y)
	case "__rshift__":
		z, err = rshift(new(big.Int).Set(x), y)
	case "__and__", "__or__", "__xor__":
		if ka == dBool && kb == dBool {
			p, q := a.Bool(), b.Bool()
			res := map[string]bool{"__and__": p && q, "__or__": p || q, "__xor__": p != q}[attr]
			return []types.Boxed{types.BoxI1(res)}, true, nil
		}
		z = new(big.Int)
		switch attr {
		case "__and__":
			z.And(x, y)
		case "__or__":
			z.Or(x, y)
		default:
			z.Xor(x, y)
		}
	default:
		return nil, false, nil
	}
	if err != nil {
		return nil, true, err
	}
	res, err := r.intResult(vm, z)
	return res, true, err
}

func (r *Runtime) floatOp(vm *interp.Interpreter, attr string, a, b types.Boxed, ka, kb dkind) ([]types.Boxed, bool, error) {
	x, err := asFloat(vm, a, ka)
	if err != nil {
		return nil, true, err
	}
	y, err := asFloat(vm, b, kb)
	if err != nil {
		return nil, true, err
	}
	var z float64
	switch attr {
	case "__add__":
		z = x + y
	case "__sub__":
		z = x - y
	case "__mul__":
		z = x * y
	case "__truediv__":
		if ka != dFloat && kb != dFloat {
			res, err := r.trueDiv(vm, []types.Boxed{a, b})
			return res, true, err
		}
		z, err = floatDiv(x, y)
	case "__floordiv__":
		z, err = floatFloorDiv(x, y)
	case "__mod__":
		z, err = floatMod(x, y)
	case "__pow__":
		z, err = floatPow(x, y)
	default:
		return nil, false, nil
	}
	if err != nil {
		return nil, true, err
	}
	return []types.Boxed{types.BoxF64(z)}, true, nil
}

func floatDiv(x, y float64) (float64, error) {
	if y == 0 {
		return 0, zeroDivision
	}
	return x / y, nil
}

func (r *Runtime) contains(vm *interp.Interpreter, container, item types.Boxed, kc, ki dkind, vc types.Value) ([]types.Boxed, error) {
	switch kc {
	case dStr:
		if ki != dStr {
			return nil, &Raise{"TypeError", "'in <string>' requires string as left operand, not " + kindNames[ki]}
		}
		s, _ := strOf(vm, container)
		sub, _ := strOf(vm, item)
		return []types.Boxed{types.BoxI1(strings.Contains(s, sub))}, nil
	case dBytes:
		_, ws, err := seqOf(vm, container)
		if err != nil {
			return nil, err
		}
		switch ki {
		case dInt, dBool:
			n, err := intOfWord(vm, item)
			if err != nil {
				return nil, err
			}
			if !n.IsInt64() || n.Int64() < 0 || n.Int64() > 255 {
				return nil, &Raise{"ValueError", "byte must be in range(0, 256)"}
			}
			i, err := r.find(vm, container, types.BoxI8(int8(n.Int64())))
			return []types.Boxed{types.BoxI1(i >= 0)}, err
		case dBytes:
			_, wi, err := seqOf(vm, item)
			if err != nil {
				return nil, err
			}
			hay, needle := collect(ws), collect(wi)
			for i := 0; i+len(needle) <= len(hay); i++ {
				match := true
				for j := range needle {
					if hay[i+j].I8() != needle[j].I8() {
						match = false
						break
					}
				}
				if match {
					return []types.Boxed{types.BoxI1(true)}, nil
				}
			}
			return []types.Boxed{types.BoxI1(false)}, nil
		}
		return nil, &Raise{"TypeError", "a bytes-like object is required, not '" + kindNames[ki] + "'"}
	case dList, dTuple:
		i, err := r.find(vm, container, item)
		return []types.Boxed{types.BoxI1(i >= 0)}, err
	case dDict:
		m := vc.(*types.Map)
		if err := r.hashable(vm, item); err != nil {
			return nil, err
		}
		if !m.Accepts(item) {
			return []types.Boxed{types.BoxI1(false)}, nil
		}
		_, ok := m.Load(item)
		return []types.Boxed{types.BoxI1(ok)}, nil
	}
	return nil, &Raise{"TypeError", "argument of type '" + kindNames[kc] + "' is not a container or iterable"}
}

func (r *Runtime) getItem(vm *interp.Interpreter, recv, key types.Boxed, kr, kk dkind, vr types.Value) ([]types.Boxed, error) {
	switch kr {
	case dDict:
		m := vr.(*types.Map)
		if err := r.hashable(vm, key); err != nil {
			return nil, err
		}
		if m.Accepts(key) {
			if v, ok := m.Load(key); ok {
				vm.Heap().Retain(v)
				return []types.Boxed{v}, nil
			}
		}
		return nil, keyError(vm, key)
	case dStr, dBytes, dList, dTuple:
		if kk != dInt && kk != dBool {
			name := map[dkind]string{dStr: "string", dBytes: "byte", dList: "list", dTuple: "tuple"}[kr]
			return nil, &Raise{"TypeError", name + " indices must be integers or slices, not " + kindNames[kk]}
		}
		i, err := indexArg(vm, key)
		if kk == dBool {
			i, err = 0, nil
			if key.Bool() {
				i = 1
			}
		}
		if err != nil {
			return nil, err
		}
		if kr == dStr {
			s, _ := strOf(vm, recv)
			rs := []rune(s)
			if i < 0 {
				i += int64(len(rs))
			}
			if i < 0 || i >= int64(len(rs)) {
				return nil, &Raise{"IndexError", "string index out of range"}
			}
			return strResult(vm, string(rs[i]))
		}
		_, ws, err := seqOf(vm, recv)
		if err != nil {
			return nil, err
		}
		if i < 0 {
			i += int64(ws.n)
		}
		if i < 0 || i >= int64(ws.n) {
			name := map[dkind]string{dBytes: "index", dList: "list index", dTuple: "tuple index"}[kr]
			return nil, &Raise{"IndexError", name + " out of range"}
		}
		w := ws.at(int(i))
		if kr == dBytes {
			return []types.Boxed{types.BoxI64(int64(w.I8()) & 0xff)}, nil
		}
		vm.Heap().Retain(w)
		return []types.Boxed{w}, nil
	}
	return nil, &Raise{"TypeError", "'" + kindNames[kr] + "' object is not subscriptable"}
}

// dynCallFail raises the TypeError of a call that no function the program
// can produce answers: the callee is not callable, or takes another number of
// positional arguments than the n it was given.
func (r *Runtime) dynCallFail(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	k, v := classify(vm, p[0])
	n := int(p[1].I32())
	if k != dFunc {
		return nil, &Raise{"TypeError", "'" + kindNames[k] + "' object is not callable"}
	}
	var fn *types.Function
	switch f := v.(type) {
	case *types.Function:
		fn = f
	case *types.Closure:
		loaded, err := vm.Load(int(f.Fn))
		if err == nil {
			fn, _ = loaded.(*types.Function)
		}
	}
	name := "function"
	want := -1
	if fn != nil {
		want = len(fn.Typ.Params)
		if q, ok := r.funcNames[p[0].Ref()]; ok {
			name = q
		}
	}
	if want < 0 {
		return nil, &Raise{"TypeError", name + "() takes a different number of arguments"}
	}
	return nil, &Raise{"TypeError", name + "() takes " + positional(want) + " but " + strconv.Itoa(n) + " " + wasWere(n) + " given"}
}

func positional(n int) string {
	if n == 1 {
		return "1 positional argument"
	}
	return strconv.Itoa(n) + " positional arguments"
}

func wasWere(n int) string {
	if n == 1 {
		return "was"
	}
	return "were"
}

// dynAttrFail raises the AttributeError of reading (or, when set is false,
// storing) the attribute name of a value that has none: attrfail(value, id,
// name, set).
func (r *Runtime) dynAttrFail(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	name, err := strOf(vm, p[2])
	if err != nil {
		return nil, err
	}
	id := p[1].I32()
	ty := r.typeName(vm, p[0], id)
	if id < 0 {
		if k, _ := classify(vm, p[0]); k == dOther {
			ty = "object"
		}
	}
	if k, _ := classify(vm, p[0]); id < 0 && !p[3].Bool() && hasBuiltinAttr(k, name) {
		return nil, &Raise{"RuntimeError", "the attribute " + name + " of a " + ty + " read through a value of unknown type is not supported yet"}
	}
	msg := "'" + ty + "' object has no attribute '" + name + "'"
	if id < 0 && p[3].Bool() {
		msg += " and no __dict__ for setting new attributes"
	}
	return nil, &Raise{"AttributeError", msg}
}

// dynIsInstance is isinstance(v, <builtin class>) for a value of unknown
// type. A list and a variadic tuple are both arrays, so list answers for the
// arrays and tuple only for a fixed tuple; bool is an int, as in Python.
func (r *Runtime) dynIsInstance(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	name, err := strOf(vm, p[1])
	if err != nil {
		return nil, err
	}
	k, _ := classify(vm, p[0])
	var ok bool
	switch name {
	case "int":
		ok = k == dInt || k == dBool
	case "bool":
		ok = k == dBool
	case "float":
		ok = k == dFloat
	case "str":
		ok = k == dStr
	case "bytes":
		ok = k == dBytes
	case "list":
		ok = k == dList
	case "tuple":
		ok = k == dTuple
	case "dict":
		ok = k == dDict
	}
	return []types.Boxed{types.BoxI1(ok)}, nil
}

// dynCoerce converts the word w to the type a typed parameter, field or
// result declares, where Python takes the value as it is (an int, or a bool,
// for a float) and raises a TypeError where it is of no use to the type.
func (r *Runtime) dynCoerce(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	kind, err := strOf(vm, p[1])
	if err != nil {
		return nil, err
	}
	k, _ := classify(vm, p[0])
	if kind == "len" {
		if k != dInt && k != dBool {
			return nil, &Raise{"TypeError", "'" + r.typeName(vm, p[0], -1) + "' object cannot be interpreted as an integer"}
		}
		x, err := intOfWord(vm, p[0])
		if err != nil {
			return nil, err
		}
		switch {
		case x.Sign() < 0:
			return nil, &Raise{"ValueError", "__len__() should return >= 0"}
		case !x.IsInt64():
			return nil, &Raise{"OverflowError", "cannot fit 'int' into an index-sized integer"}
		}
		return []types.Boxed{p[0]}, nil
	}
	switch {
	case kind == "float" && (k == dInt || k == dBool):
		f, err := asFloat(vm, p[0], k)
		if err != nil {
			return nil, err
		}
		return []types.Boxed{types.BoxF64(f)}, nil
	case kind == "int" && k == dInt:
		return []types.Boxed{p[0]}, nil
	case kind == "bool" && k == dBool:
		return []types.Boxed{p[0]}, nil
	case kind == "float" && k == dFloat:
		return []types.Boxed{p[0]}, nil
	case kind == "str" && k == dStr:
		return []types.Boxed{p[0]}, nil
	case kind == "int" && k == dBool:
		return []types.Boxed{types.BoxI64(int64(boolInt(p[0].Bool())))}, nil
	}
	if attr, ok := strings.CutPrefix(kind, "ret:"); ok {
		return r.dunderResult(vm, attr, p[0], k)
	}
	kind = strings.TrimPrefix(kind, "class:")
	return nil, &Raise{"TypeError", "expected " + kind + ", got '" + r.typeName(vm, p[0], -1) + "'"}
}

// asFloat converts an int (bool) or float word to float64 as Python does.
func asFloat(vm *interp.Interpreter, w types.Boxed, k dkind) (float64, error) {
	if k == dFloat {
		return w.F64(), nil
	}
	x, err := intOfWord(vm, w)
	if err != nil {
		return 0, err
	}
	if x.IsInt64() && x.Int64() > -(1<<53) && x.Int64() < 1<<53 {
		return float64(x.Int64()), nil
	}
	f, _ := new(big.Float).SetInt(x).Float64()
	if math.IsInf(f, 0) {
		return 0, &Raise{"OverflowError", "int too large to convert to float"}
	}
	return f, nil
}

// dunderResult checks the result of __bool__, __str__ or __repr__: Python
// accepts only a bool or a str.
func (r *Runtime) dunderResult(vm *interp.Interpreter, attr string, w types.Boxed, k dkind) ([]types.Boxed, error) {
	switch {
	case attr == "__bool__" && k == dBool, attr != "__bool__" && k == dStr:
		return []types.Boxed{w}, nil
	case attr == "__bool__":
		return nil, &Raise{"TypeError", "__bool__ should return bool, returned " + r.typeName(vm, w, -1)}
	}
	return nil, &Raise{"TypeError", attr + " returned non-string (type " + r.typeName(vm, w, -1) + ")"}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// instanceValue is the builtin function named by the dunder attr applied to
// an instance whose class has no such method: the default of Python.
func (r *Runtime) instanceValue(vm *interp.Interpreter, attr string, a types.Boxed, id int32) ([]types.Boxed, error) {
	name := r.typeName(vm, a, id)
	switch attr {
	case "__str__", "__repr__":
		s, err := r.objectRepr(vm, a, id, attr == "__repr__")
		if err != nil {
			return nil, err
		}
		return strResult(vm, s)
	case "__len__":
		return nil, &Raise{"TypeError", "object of type '" + name + "' has no len()"}
	case "__abs__":
		return nil, &Raise{"TypeError", "bad operand type for abs(): '" + name + "'"}
	case "__int__":
		return nil, &Raise{"TypeError", "int() argument must be a string, a bytes-like object or a real number, not '" + name + "'"}
	case "__float__":
		return nil, &Raise{"TypeError", "float() argument must be a string or a real number, not '" + name + "'"}
	}
	return nil, &Raise{"TypeError", "bad operand type for unary " + unarySymbols[attr] + ": '" + name + "'"}
}

// objectRepr is the default repr of an instance: an exception prints as
// Python does, any other instance names its class and a fixed address.
func (r *Runtime) objectRepr(vm *interp.Interpreter, w types.Boxed, id int32, repr bool) (string, error) {
	_, v := classify(vm, w)
	if r.instanceText != nil {
		if s, ok := r.instanceText(vm, v.(*types.Struct), repr); ok {
			return s, nil
		}
	}
	module, name := "__main__", r.typeName(vm, w, id)
	if r.classModule != nil {
		module = r.classModule(int(id))
	}
	return "<" + module + "." + name + " object at 0x7f0000000000>", nil
}

// typeName is the name Python gives the type of w; id is its class ID when it
// is an instance, else -1.
func (r *Runtime) typeName(vm *interp.Interpreter, w types.Boxed, id int32) string {
	if id >= 0 {
		if r.className != nil {
			return r.className(int(id))
		}
		return "object"
	}
	k, v := classify(vm, w)
	if k == dInstance && r.className != nil {
		return r.className(int(v.(*types.Struct).Field(0).I32()))
	}
	return kindNames[k]
}

// inPlace is a += b, a *= b and a |= b where the left operand is a list or a
// dict, which Python changes in place and answers; done is false for the
// other operands, which take the binary operator.
func (r *Runtime) inPlace(vm *interp.Interpreter, attr string, a, b types.Boxed, ka, kb dkind, va, vb types.Value, ia, ib int32) ([]types.Boxed, bool, error) {
	if ia >= 0 {
		return nil, false, nil
	}
	switch {
	case attr == "__iadd__" && ka == dList:
		return r.listExtend(vm, a, va, b, kb, vb)
	case attr == "__imul__" && ka == dList && (kb == dInt || kb == dBool):
		return r.listRepeat(vm, a, va, b)
	case attr == "__ior__" && ka == dDict && kb == dDict:
		return r.dictMerge(vm, a, a, b)
	}
	return nil, false, nil
}

// listExtend is list += iterable: the items of the iterable are appended.
func (r *Runtime) listExtend(vm *interp.Interpreter, a types.Boxed, va types.Value, b types.Boxed, kb dkind, vb types.Value) ([]types.Boxed, bool, error) {
	arr, isArray := va.(*types.Array)
	var items []types.Boxed
	var owned bool // the items are new words that the list takes over
	switch kb {
	case dList, dTuple:
		_, ws, err := seqOf(vm, b)
		if err != nil {
			return nil, true, err
		}
		items = collect(ws)
	case dStr:
		for _, c := range string(vb.(types.String)) {
			w, err := strResult(vm, string(c))
			if err != nil {
				return nil, true, err
			}
			items, owned = append(items, w[0]), true
		}
	case dDict:
		for _, e := range entries(vb.(*types.Map)) {
			items = append(items, e.key)
		}
	default:
		return nil, true, &Raise{"TypeError", "'" + kindNames[kb] + "' object is not iterable"}
	}
	if !isArray {
		if kb == dList || kb == dTuple {
			_, err := r.seqExtend(vm, []types.Boxed{a, b})
			return []types.Boxed{a}, true, err
		}
		return nil, true, &Raise{"RuntimeError", "extending a list of unboxed items by an iterable of another type is not supported yet"}
	}
	if !owned {
		retain(vm, items)
	}
	arr.Append(items...)
	return []types.Boxed{a}, true, nil
}

// listRepeat is list *= n.
func (r *Runtime) listRepeat(vm *interp.Interpreter, a types.Boxed, va types.Value, b types.Boxed) ([]types.Boxed, bool, error) {
	arr, ok := va.(*types.Array)
	if !ok {
		return nil, false, nil
	}
	x, err := intOfWord(vm, b)
	if err != nil {
		return nil, true, err
	}
	c, _ := clamp62(x)
	n := c.Int64()
	one := collect(words{arr.Len(), arr.Index})
	switch {
	case n <= 0:
		for arr.Len() > 0 {
			vm.Heap().Release(arr.Delete(arr.Len() - 1))
		}
	case len(one) > 0 && n > math.MaxInt32/int64(len(one)):
		return nil, true, &Raise{"MemoryError", ""}
	default:
		for i := int64(1); i < n; i++ {
			retain(vm, one)
			arr.Append(one...)
		}
	}
	return []types.Boxed{a}, true, nil
}

// intOfWord reads a bool, an int word or a bigint as an int.
func intOfWord(vm *interp.Interpreter, w types.Boxed) (*big.Int, error) {
	switch w.Kind() {
	case types.KindI1:
		if w.Bool() {
			return big.NewInt(1), nil
		}
		return new(big.Int), nil
	case types.KindI32:
		return big.NewInt(int64(w.I32())), nil
	case types.KindI8:
		return big.NewInt(int64(w.I8())), nil
	}
	return Int(vm, w)
}

// dictOr is a | b for two dicts: a copy of a updated with b.
func (r *Runtime) dictOr(vm *interp.Interpreter, a, b types.Boxed, va types.Value) ([]types.Boxed, error) {
	addr, err := vm.Alloc(va.(*types.Map).Clone())
	if err != nil {
		return nil, err
	}
	res, _, err := r.dictMerge(vm, a, types.BoxRef(addr), b)
	return res, err
}

// dictMerge is dst |= src when dst and a are the same dict, else a | src into
// a copy of a.
func (r *Runtime) dictMerge(vm *interp.Interpreter, a, dst, src types.Boxed) ([]types.Boxed, bool, error) {
	to, err := tableOf(vm, dst)
	if err != nil {
		return nil, true, err
	}
	from, err := tableOf(vm, src)
	if err != nil {
		return nil, true, err
	}
	for _, e := range entries(from) {
		if !to.Accepts(e.key) {
			return nil, true, &Raise{"RuntimeError", "a dict of another key type is merged with this one by a value of unknown type: not supported yet"}
		}
		e = own(vm, e)
		to.Store(e.key, e.value)
	}
	return []types.Boxed{dst}, true, nil
}

// hashable is nil for a key a dict can hold: a list, a dict and a set are not.
func (r *Runtime) hashable(vm *interp.Interpreter, key types.Boxed) error {
	if k, _ := classify(vm, key); k == dList || k == dDict {
		name := kindNames[k]
		return &Raise{"TypeError", "cannot use '" + name + "' as a dict key (unhashable type: '" + name + "')"}
	}
	return nil
}

// classify reads the Python type of a word.
func classify(vm *interp.Interpreter, w types.Boxed) (dkind, types.Value) {
	switch w.Kind() {
	case types.KindF64:
		return dFloat, nil
	case types.KindI1:
		return dBool, nil
	case types.KindI64, types.KindI32, types.KindI8:
		return dInt, nil
	case types.KindRef:
	default:
		return dOther, nil
	}
	if w.Ref() == 0 {
		return dNone, nil
	}
	v, err := vm.Load(w.Ref())
	if err != nil {
		return dOther, nil
	}
	switch v := v.(type) {
	case types.String:
		return dStr, v
	case types.I64, *Bigint:
		return dInt, v
	case types.TypedArray[int8]:
		return dBytes, v
	case *types.Struct:
		if isInstance(v) {
			return dInstance, v
		}
		return dTuple, v
	case *types.Map:
		return dDict, v
	case *types.Function, *types.Closure:
		return dFunc, v
	}
	if _, ok := wordsOf(v); ok {
		return dList, v
	}
	return dOther, v
}

// isInstance reports whether a struct is an instance of a class of the
// program: its first field is the class ID, an i32, which no tuple field is.
func isInstance(s *types.Struct) bool {
	st, ok := s.Type().(*types.StructType)
	return ok && len(st.Fields) > 0 && st.Fields[0].Type == types.TypeI32()
}
