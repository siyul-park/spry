package compiler

import (
	"math"

	"github.com/siyul-park/minivm/instr"
	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/ast"
	"github.com/siyul-park/spry/builtins"
	"github.com/siyul-park/spry/ssa"
)

// A target is the method a class answers an operator with: the function, and
// how its result becomes the answer.
type target struct {
	f    *ssa.Function
	mode int
}

const (
	asIs   = iota // the result is the answer
	negate        // != answered by __eq__: the bool of the result, inverted
	length        // bool() answered by __len__: the int of the result is not 0
)

// dynScratch is the local of dynOpHelper that holds a class ID while it is
// tested against ranges.
const dynScratch = 5

// dynResult is the local of dynOpHelper that holds the answer of a method.
const dynResult = 4

// Dynamic operators (ADR 0013, Dynamic operations). An operator, a subscript,
// a membership test or a truth test whose operands are any is `dynbinop`; its
// attr is the dunder it stands for, and a unary one passes its operand twice.
//
// The site tests the common word kinds inline: two i64 words (checked add,
// sub and mul, comparisons, negation) in the hot path, two f64 words after
// it, and everything else goes to the dispatch, which is cold:
//
//   - a program without classes calls the host function spry.dyn.<dunder>,
//     which implements the numeric tower, str, bytes, list, tuple, dict, set
//     and None and raises CPython's TypeError otherwise;
//   - a program with classes calls the helper spry.dyn.<dunder>, compiled
//     code that finds the class ids of the operands (spry.dyn.classid), calls
//     the method of the left operand's class, then the reflected method of the
//     right one when the left declines with NotImplemented, in CPython's
//     order (a right operand whose class derives from the left's and
//     overrides the reflected method goes first), and ends in the host
//     function with the class ids, which raises or answers for the builtin
//     operands and for an instance no method answered for (== is identity).
//
// Class ids are found by REF_TEST of each struct layout, so a tuple whose
// first item is an i32 is never taken for an instance. The methods are those
// of the class table (ssa.Class.Methods under their dunder names): the
// version of each that takes Any operands.

var sigDynOp = builtins.Signature{Params: []string{"any", "any", "i32", "i32"}, Result: "any"}

// arithmetic operators with an inline fast path, by dunder.
var (
	dynI64Op = map[string]instr.Opcode{"__add__": instr.I64_ADD_OVF_S, "__sub__": instr.I64_SUB_OVF_S, "__mul__": instr.I64_MUL_OVF_S}
	dynF64Op = map[string]instr.Opcode{"__add__": instr.F64_ADD, "__sub__": instr.F64_SUB, "__mul__": instr.F64_MUL}
	dynI64Eq = map[string]instr.Opcode{
		"__eq__": instr.I64_EQ, "__ne__": instr.I64_NE, "__lt__": instr.I64_LT_S, "__le__": instr.I64_LE_S,
		"__gt__": instr.I64_GT_S, "__ge__": instr.I64_GE_S,
	}
	dynF64Eq = map[string]instr.Opcode{
		"__eq__": instr.F64_EQ, "__ne__": instr.F64_NE, "__lt__": instr.F64_LT, "__le__": instr.F64_LE,
		"__gt__": instr.F64_GT, "__ge__": instr.F64_GE,
	}
)

// resultKinds are the dunders whose result Python checks, with the kind it
// must have.
var resultKinds = map[string]ssa.Kind{"__bool__": ssa.KindI1, "__str__": ssa.KindStr, "__repr__": ssa.KindStr}

// dynBinOp lowers dynbinop.
func (l *lowerer) dynBinOp(in *ssa.Instr) {
	attr := in.Attr
	unary := isUnaryDunder(attr)
	a, b := in.Args[0], in.Args[1]
	ka, kb := operandKind(a), operandKind(b)
	intOK := (ka == 'i' || ka == 'x') && (kb == 'i' || kb == 'x') && !(ka == 'i' && kb == 'i')
	floatOK := (ka == 'f' || ka == 'x') && (kb == 'f' || kb == 'x') && !(ka == 'f' && kb == 'f')
	if unary {
		intOK, floatOK = ka == 'x', ka == 'x'
	}
	slowCall := func() {
		l.push(a)
		l.push(b)
		l.callConst(l.u.dynOpCallee(attr))
	}
	fastInt, hasInt := l.dynInt(attr, a, b)
	fastFloat, hasFloat := l.dynFloat(attr, a, b)
	intOK, floatOK = intOK && hasInt, floatOK && hasFloat
	mixed := func() { l.dynMixed(attr, a, b, slowCall) }
	switch {
	case intOK:
		s := l.newSite()
		l.guard(s, a, b)
		fastInt(s)
		s.finishWith(func() {
			if !floatOK {
				mixed()
				return
			}
			l.dynFloatThen(a, b, fastFloat, mixed)
		}, slowCall)
	case floatOK:
		l.dynFloatThen(a, b, fastFloat, mixed)
	default:
		mixed()
	}
}

// dynInt returns the inline i64 path of attr: it pushes the result, and
// branches to the overflow exit of s when the operation overflows.
func (l *lowerer) dynInt(attr string, a, b ssa.Value) (func(s *site), bool) {
	switch {
	case dynI64Op[attr] != 0:
		return func(s *site) {
			l.pushWord(a)
			l.pushWord(b)
			l.emit(dynI64Op[attr])
			s.toOvf()
		}, true
	case dynI64Eq[attr] != 0:
		return func(s *site) {
			l.pushWord(a)
			l.pushWord(b)
			l.emit(dynI64Eq[attr])
		}, true
	case attr == "__neg__":
		return func(s *site) {
			l.emit(instr.I64_CONST, 0)
			l.pushWord(a)
			l.emit(instr.I64_SUB_OVF_S)
			s.toOvf()
		}, true
	case attr == "__bool__":
		return func(s *site) {
			l.pushWord(a)
			l.emit(instr.I64_CONST, 0)
			l.emit(instr.I64_NE)
		}, true
	}
	return nil, false
}

// dynFloat returns the inline f64 path of attr: it pushes the result.
func (l *lowerer) dynFloat(attr string, a, b ssa.Value) (func(), bool) {
	switch {
	case dynF64Op[attr] != 0:
		return func() {
			l.pushFloat(a)
			l.pushFloat(b)
			l.emit(dynF64Op[attr])
		}, true
	case dynF64Eq[attr] != 0:
		return func() {
			l.pushFloat(a)
			l.pushFloat(b)
			l.emit(dynF64Eq[attr])
		}, true
	case attr == "__neg__":
		return func() {
			l.pushFloat(a)
			l.emit(instr.F64_NEG)
		}, true
	}
	return nil, false
}

// dynFloatThen emits the f64 path guarded by two kind tests, and the slow
// call when a test fails; both leave one result on the stack.
func (l *lowerer) dynFloatThen(a, b ssa.Value, fast func(), slow func()) {
	notFloat, end := l.fb.Label(), l.fb.Label()
	n := 0
	for _, v := range []ssa.Value{a, b} {
		if operandKind(v) == 'f' {
			continue
		}
		l.push(v)
		l.emit(instr.REF_TEST, uint64(l.u.pb.Type(vmtypes.TypeF64())))
		if n++; n == 2 {
			l.emit(instr.I32_AND)
		}
	}
	l.emit(instr.I32_EQZ)
	l.brIf(notFloat)
	fast()
	l.br(end)
	l.fb.Bind(notFloat)
	slow()
	l.fb.Bind(end)
}

// hasText reports whether a class of the program has a __str__ or a __repr__
// of its own, which the host cannot call.
func (u *unit) hasText() bool {
	for _, c := range u.classes.list {
		if c.Extern {
			continue
		}
		for _, m := range c.Methods {
			if m.Name == "__str__" || m.Name == "__repr__" {
				return true
			}
		}
	}
	return false
}

// dynText turns the any on the stack into its text by the dispatch helper of
// attr (__str__ or __repr__), which calls the method of the class.
func (l *lowerer) dynText(attr string) {
	l.emit(instr.REF_NULL)
	l.callConst(l.u.dynOpCallee(attr))
	l.emit(instr.REF_CAST, uint64(l.u.pb.Type(vmtypes.TypeString())))
}

// dynMixed is the path of an arithmetic operator whose operands are an int
// and a float: the int converts to a float, as in Python, and the operation
// is the float one. An operand of any other kind is slow's. Comparisons do not
// come here: they compare an int with a float exactly, which a conversion
// would not.
func (l *lowerer) dynMixed(attr string, a, b ssa.Value, slow func()) {
	op, ok := dynF64Op[attr]
	if !ok {
		slow()
		return
	}
	// pushes the operand v as an f64 given that it holds a float (isFloat) or
	// an int word
	push := func(v ssa.Value, isFloat bool) {
		switch {
		case isFloat && operandKind(v) == 'f':
			l.push(v)
		case isFloat:
			l.pushFloat(v)
		default:
			if c, isConst := intConst(v); isConst {
				l.emit(instr.F64_CONST, math.Float64bits(float64(c)))
				return
			}
			l.pushWord(v)
			l.emit(instr.I64_TO_F64_S)
		}
	}
	ka, kb := operandKind(a), operandKind(b)
	end := l.fb.Label()
	try := func(aFloat, bFloat bool) {
		next := l.fb.Label()
		n := 0
		test := func(v ssa.Value, float bool) {
			if float && operandKind(v) == 'f' || !float && operandKind(v) == 'i' {
				return
			}
			l.push(v)
			t := vmtypes.TypeI64()
			if float {
				t = vmtypes.TypeF64()
			}
			l.emit(instr.REF_TEST, uint64(l.u.pb.Type(t)))
			if n++; n == 2 {
				l.emit(instr.I32_AND)
			}
		}
		test(a, aFloat)
		test(b, bFloat)
		if n > 0 {
			l.emit(instr.I32_EQZ)
			l.brIf(next)
		}
		push(a, aFloat)
		push(b, bFloat)
		l.emit(op)
		l.br(end)
		l.fb.Bind(next)
	}
	if (ka == 'x' || ka == 'f') && (kb == 'x' || kb == 'i') {
		try(true, false)
	}
	if (ka == 'x' || ka == 'i') && (kb == 'x' || kb == 'f') {
		try(false, true)
	}
	slow()
	l.fb.Bind(end)
}

// pushFloat pushes an operand the guard proved to be an f64 word.
func (l *lowerer) pushFloat(v ssa.Value) {
	l.push(v)
	if operandKind(v) != 'f' {
		l.emit(instr.REF_CAST, uint64(l.u.pb.Type(vmtypes.TypeF64())))
	}
}

// operandKind classifies an operand of a dynamic operator for the fast paths:
// 'i' an int constant or word, 'f' a float constant, 'x' a value of unknown
// kind and 'o' any other constant.
func operandKind(v ssa.Value) byte {
	if _, ok := intConst(v); ok || isWord(v) {
		return 'i'
	}
	if c, ok := resolve(v).(*ssa.Const); ok {
		if _, isFloat := c.Value.(ast.Float); isFloat && !c.Undef {
			return 'f'
		}
		return 'o'
	}
	if t := staticType(v); t.Kind != ssa.KindAny && t.Kind != ssa.KindInt {
		return 'o' // a typed operand is never boxed here: the operator would not be dynamic
	}
	return 'x'
}

// dynOpCallee is the function the slow path of the operator attr calls with
// its two operands pushed: the host function with no class ids when the
// program has no classes (the ids are pushed here), else the dispatch helper.
func (u *unit) dynOpCallee(attr string) *vmtypes.Function {
	if !u.hasClasses() {
		return u.dynHostShim(attr)
	}
	return u.dynOpHelper(attr)
}

// hasClasses reports whether the program has a class that is not builtin.
func (u *unit) hasClasses() bool {
	for _, c := range u.classes.list {
		if !c.Extern {
			return true
		}
	}
	return false
}

// dynHostShim is spry.dyn.<attr>(a, b) -> any for a program without classes:
// it adds the ids -1 and calls the host function.
func (u *unit) dynHostShim(attr string) *vmtypes.Function {
	typ := &vmtypes.FunctionType{Params: []vmtypes.Type{vmtypes.TypeAny(), vmtypes.TypeAny()}, Returns: []vmtypes.Type{vmtypes.TypeAny()}}
	return u.helper("spry.dyn."+attr+".shim", typ, func(fb *vmtypes.FunctionBuilder) {
		h := &hb{u: u, fb: fb}
		h.emit(instr.LOCAL_GET, 0)
		h.emit(instr.LOCAL_GET, 1)
		h.emit(instr.I32_CONST, uint64(math.MaxUint32))
		h.emit(instr.I32_CONST, uint64(math.MaxUint32))
		h.hostCall("spry.dyn", attr, sigDynOp)
		h.emit(instr.RETURN)
	})
}

// dynOpHelper is spry.dyn.<attr>(a, b) -> any for a program with classes.
func (u *unit) dynOpHelper(attr string) *vmtypes.Function {
	typ := &vmtypes.FunctionType{Params: []vmtypes.Type{vmtypes.TypeAny(), vmtypes.TypeAny()}, Returns: []vmtypes.Type{vmtypes.TypeAny()}}
	return u.helper("spry.dyn."+attr, typ, func(fb *vmtypes.FunctionBuilder) {
		const a, b, ia, ib = 0, 1, 2, 3
		fb.Locals(vmtypes.TypeI32(), vmtypes.TypeI32(), vmtypes.TypeAny(), vmtypes.TypeI32())
		h := &hb{u: u, fb: fb, truthFn: func() *vmtypes.Function { return u.dynOpHelper("__bool__") }}
		unary := isUnaryDunder(attr)
		classID := u.classIDHelper()
		h.emit(instr.LOCAL_GET, a)
		h.callConst(classID)
		h.emit(instr.LOCAL_SET, ia)
		if unary {
			h.emit(instr.I32_CONST, uint64(math.MaxUint32))
		} else {
			h.emit(instr.LOCAL_GET, b)
			h.callConst(classID)
		}
		h.emit(instr.LOCAL_SET, ib)

		fwd := map[int]target{}
		refl := map[int]target{}
		for id, k := range u.classes.list {
			if t, ok := forward(k, attr); ok {
				fwd[id] = t
			}
			if t, ok := reflected(k, attr); ok && !unary {
				refl[id] = t
			}
		}
		sameClassSkips := attr != "__eq__" && attr != "__ne__" && attr != "__lt__" && attr != "__le__" && attr != "__gt__" && attr != "__ge__"
		host := fb.Label()
		reflFirst := fb.Label()
		forwardAt := fb.Label()
		swap := u.swapFirst(attr, refl)
		if len(swap) > 0 {
			// A right operand of a subclass that overrides the reflected
			// method is tried first.
			h.emit(instr.LOCAL_GET, ib)
			h.emit(instr.I32_CONST, 0)
			h.emit(instr.I32_LT_S)
			fb.BrIf(forwardAt)
			h.emit(instr.LOCAL_GET, ia)
			h.emit(instr.I32_CONST, 0)
			h.emit(instr.I32_LT_S)
			fb.BrIf(forwardAt)
			targets := make([]instr.Label, len(u.classes.list))
			blocks := map[int]instr.Label{}
			for id := range u.classes.list {
				targets[id] = forwardAt
				if _, ok := swap[id]; ok {
					blocks[id] = fb.Label()
					targets[id] = blocks[id]
				}
			}
			h.emit(instr.LOCAL_GET, ia)
			fb.BrTable(forwardAt, targets...)
			for id, lbl := range blocks {
				fb.Bind(lbl)
				h.emit(instr.LOCAL_GET, ib)
				h.idInRuns(swap[id])
				h.emit(instr.I32_EQZ)
				fb.BrIf(forwardAt)
				fb.Br(reflFirst)
			}
		}
		fb.Bind(forwardAt)
		afterForward := fb.Label()
		h.attempt(attr, ia, a, b, fwd, afterForward, false)
		fb.Bind(afterForward)
		if len(refl) > 0 {
			skip := fb.Label()
			if sameClassSkips {
				h.emit(instr.LOCAL_GET, ia)
				h.emit(instr.LOCAL_GET, ib)
				h.emit(instr.I32_EQ)
				fb.BrIf(skip)
			}
			h.attempt(attr, ib, b, a, refl, skip, true)
			fb.Bind(skip)
		}
		fb.Br(host)
		if len(swap) > 0 {
			fb.Bind(reflFirst)
			done := fb.Label()
			h.attempt(attr, ib, b, a, refl, done, true)
			fb.Bind(done)
			h.attempt(attr, ia, a, b, fwd, host, false)
		}
		fb.Bind(host)
		h.emit(instr.LOCAL_GET, a)
		h.emit(instr.LOCAL_GET, b)
		h.emit(instr.LOCAL_GET, ia)
		h.emit(instr.LOCAL_GET, ib)
		h.hostCall("spry.dyn", attr, sigDynOp)
		h.emit(instr.RETURN)
	})
}

func isUnaryDunder(attr string) bool {
	for _, a := range builtins.DynUnary {
		if a == attr {
			return true
		}
	}
	return false
}

// classIDHelper is spry.dyn.classid(v any) -> i32: the class ID of an
// instance, or -1.
func (u *unit) classIDHelper() *vmtypes.Function {
	typ := &vmtypes.FunctionType{Params: []vmtypes.Type{vmtypes.TypeAny()}, Returns: []vmtypes.Type{vmtypes.TypeI32()}}
	return u.helper("spry.dyn.classid", typ, func(fb *vmtypes.FunctionBuilder) {
		h := &hb{u: u, fb: fb}
		seen := map[string]bool{}
		for _, c := range u.classes.list {
			st, err := classStruct(c)
			if err != nil {
				gen("class %s: %v", c.Name, err)
			}
			if seen[st.String()] {
				continue
			}
			seen[st.String()] = true
			next := fb.Label()
			h.emit(instr.LOCAL_GET, 0)
			h.emit(instr.REF_TEST, h.typeIdx(st))
			h.emit(instr.I32_EQZ)
			fb.BrIf(next)
			h.emit(instr.LOCAL_GET, 0)
			h.emit(instr.REF_CAST, h.typeIdx(st))
			h.emit(instr.I32_CONST, 0)
			h.emit(instr.STRUCT_GET)
			h.emit(instr.RETURN)
			fb.Bind(next)
		}
		h.emit(instr.I32_CONST, uint64(math.MaxUint32))
		h.emit(instr.RETURN)
	})
}

// swapFirst lists, by class ID of the left operand, the runs of class IDs of
// right operands that CPython tries first: a proper subclass of the left
// operand's class that defines a reflected method of its own.
func (u *unit) swapFirst(attr string, refl map[int]target) map[int][][2]int {
	if len(refl) == 0 {
		return nil
	}
	out := map[int][][2]int{}
	for idA, a := range u.classes.list {
		var ids []int
		for idB, b := range u.classes.list {
			if idB == idA || !derives(b, a) {
				continue
			}
			rb, ok := refl[idB]
			if !ok {
				continue
			}
			// A rich comparison tries the subclass first whether or not it
			// overrides the method; an arithmetic operator only if it does.
			if ra, has := refl[idA]; has && ra.f == rb.f && !isComparison(attr) {
				continue
			}
			ids = append(ids, idB)
		}
		if len(ids) > 0 {
			out[idA] = runsOf(ids)
		}
	}
	return out
}

// runsOf groups sorted-or-not class IDs into inclusive ranges.
func runsOf(ids []int) [][2]int {
	sorted := append([]int(nil), ids...)
	for i := range sorted {
		for j := i + 1; j < len(sorted); j++ {
			if sorted[j] < sorted[i] {
				sorted[i], sorted[j] = sorted[j], sorted[i]
			}
		}
	}
	var out [][2]int
	for _, id := range sorted {
		if n := len(out); n > 0 && out[n-1][1] == id-1 {
			out[n-1][1] = id
		} else {
			out = append(out, [2]int{id, id})
		}
	}
	return out
}

// idInRuns replaces the class ID on the stack by whether it is in a range.
func (h *hb) idInRuns(runs [][2]int) {
	h.emit(instr.LOCAL_SET, dynScratch)
	for i, r := range runs {
		h.emit(instr.LOCAL_GET, dynScratch)
		if r[0] == r[1] {
			h.emit(instr.I32_CONST, uint64(r[0]))
			h.emit(instr.I32_EQ)
		} else {
			h.emit(instr.I32_CONST, uint64(r[0]))
			h.emit(instr.I32_SUB)
			h.emit(instr.I32_CONST, uint64(r[1]-r[0]+1))
			h.emit(instr.I32_LT_U)
		}
		if i > 0 {
			h.emit(instr.I32_OR)
		}
	}
}

// attempt calls the method that the class whose ID is in local id has in
// tbl, with self and other, and returns its answer unless it is
// NotImplemented; every other case jumps to next. The class IDs that have no
// target, and a value that is not an instance (ID -1), jump to next.
func (h *hb) attempt(attr string, id, self, other int, tbl map[int]target, next instr.Label, reflected bool) {
	if len(tbl) == 0 {
		h.fb.Br(next)
		return
	}
	h.emit(instr.LOCAL_GET, uint64(id))
	h.emit(instr.I32_CONST, 0)
	h.emit(instr.I32_LT_S)
	h.fb.BrIf(next)
	blocks := map[*ssa.Function]map[int]instr.Label{}
	var order []target
	targets := make([]instr.Label, len(h.u.classes.list))
	for cid := range targets {
		targets[cid] = next
		t, ok := tbl[cid]
		if !ok {
			continue
		}
		if blocks[t.f] == nil {
			blocks[t.f] = map[int]instr.Label{}
		}
		lbl, ok := blocks[t.f][t.mode]
		if !ok {
			lbl = h.fb.Label()
			blocks[t.f][t.mode] = lbl
			order = append(order, t)
		}
		targets[cid] = lbl
	}
	h.emit(instr.LOCAL_GET, uint64(id))
	h.fb.BrTable(next, targets...)
	ni := h.u.notImplemented()
	for _, t := range order {
		h.fb.Bind(blocks[t.f][t.mode])
		f := t.f
		h.emit(instr.LOCAL_GET, uint64(self))
		h.emit(instr.REF_CAST, h.typeIdx(mustVMType(f.Params[0].Typ)))
		if len(f.Params) > 1 {
			h.emit(instr.LOCAL_GET, uint64(other))
			h.castFromAny(mustVMType(f.Params[1].Typ), f.Params[1].Typ)
		}
		h.callConst(h.u.byFunc[f].shell)
		if !hasValue(f.Result) {
			h.emit(instr.REF_NULL)
		}
		h.emit(instr.LOCAL_SET, dynResult)
		if f.Result.Kind == ssa.KindAny {
			h.emit(instr.LOCAL_GET, dynResult)
			h.constGet(ni)
			h.emit(instr.REF_EQ)
			h.fb.BrIf(next)
		}
		if want, ok := resultKinds[attr]; ok && t.mode == asIs && f.Result.Kind != want {
			// the method must return a bool or a str: anything else is a TypeError
			h.emit(instr.LOCAL_GET, dynResult)
			h.constGet(vmString("ret:" + attr))
			h.hostCall("spry.dyn", "coerce", sigDynCoerce)
			h.emit(instr.LOCAL_SET, dynResult)
		}
		h.emit(instr.LOCAL_GET, dynResult)
		switch t.mode {
		case negate:
			// not <the truth of the result>, as Python derives != from ==
			h.truth()
			h.emit(instr.REF_CAST, h.typeIdx(vmtypes.TypeI1()))
			h.emit(instr.I32_EQZ)
		case length:
			// __len__ must return an int; a bigint is nonzero
			h.constGet(vmString("len"))
			h.hostCall("spry.dyn", "coerce", sigDynCoerce)
			h.emit(instr.REF_NULL)
			h.emit(instr.I32_CONST, uint64(math.MaxUint32))
			h.emit(instr.I32_CONST, uint64(math.MaxUint32))
			h.hostCall("spry.dyn", "__bool__", sigDynOp)
			h.emit(instr.REF_CAST, h.typeIdx(vmtypes.TypeI1()))
		}
		h.emit(instr.RETURN)
	}
}

// reflected is the method of class k that answers attr for its right operand.
func reflected(k *ssa.Class, attr string) (target, bool) {
	if base, ok := builtins.InPlace[attr]; ok {
		attr = base
	}
	r, ok := builtins.DynReflected[attr]
	if !ok {
		return target{}, false
	}
	if r == attr || attr == "__ne__" || attr == "__eq__" {
		return forward(k, r)
	}
	if f := implOf(k, r); f != nil && f.Blocks != nil {
		return target{f, asIs}, true
	}
	return target{}, false
}

// forward is the method of class k that answers attr for its left operand.
func forward(k *ssa.Class, attr string) (target, bool) {
	if f := implOf(k, attr); f != nil && f.Blocks != nil {
		return target{f, asIs}, true
	}
	if base, ok := builtins.InPlace[attr]; ok {
		return forward(k, base)
	}
	if attr == "__str__" {
		return forward(k, "__repr__")
	}
	switch attr {
	case "__ne__":
		if f := implOf(k, "__eq__"); f != nil && f.Blocks != nil {
			return target{f, negate}, true
		}
	case "__bool__":
		if f := implOf(k, "__len__"); f != nil && f.Blocks != nil {
			return target{f, length}, true
		}
	}
	return target{}, false
}

// truth turns the any on the stack into the any that holds its truth value.
func (h *hb) truth() {
	h.emit(instr.REF_NULL)
	h.callConst(h.truthFn())
}

func isComparison(attr string) bool {
	switch attr {
	case "__eq__", "__ne__", "__lt__", "__le__", "__gt__", "__ge__":
		return true
	}
	return false
}
