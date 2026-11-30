package builtins

import (
	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

// entry is a key and value of a table, each owned by the table.
type entry struct{ key, value types.Boxed }

const modDict = "spry.dict"

// Messages of the errors that mutating a table during iteration raises.
const (
	msgDictChanged = "dictionary changed size during iteration"
	msgSetChanged  = "Set changed size during iteration"
)

var (
	sigDictAny1   = Signature{[]string{"any"}, "any"}
	sigDictAny3   = Signature{[]string{"any", "any", "any"}, "any"}
	sigDictPop    = Signature{[]string{"any", "any", "any", "i1"}, "any"}
	sigDictNone   = Signature{nil, "none"}
	sigDictNone1  = Signature{[]string{"any"}, "none"}
	sigDictNone2  = Signature{[]string{"any", "any"}, "none"}
	sigDictNone3  = Signature{[]string{"any", "any", "any"}, "none"}
	sigDictCmp    = Signature{[]string{"any", "any"}, "i1"}
	setMemberWord = types.BoxI1(true)
)

// registerDict binds the operations on dicts and sets that have no opcode. A
// dict is a minivm map and a set a map to i1 (ADR 0013); the keys and values
// are the words of the map, which the compiler has already converted to the
// key kind of the table.
func (r *Runtime) registerDict() {
	r.register(modDict, "missing", sigDictNone1, dictMissing)
	r.register(modDict, "changed", sigDictNone, func(*interp.Interpreter, []types.Boxed) ([]types.Boxed, error) {
		return nil, &Raise{"RuntimeError", msgDictChanged}
	})
	r.register(modDict, "setchanged", sigDictNone, func(*interp.Interpreter, []types.Boxed) ([]types.Boxed, error) {
		return nil, &Raise{"RuntimeError", msgSetChanged}
	})
	r.register(modDict, "eq", sigDictCmp, r.dictEq)
	r.register(modDict, "copy", sigDictAny1, tableCopy)
	r.register(modDict, "update", sigDictNone2, dictUpdate)
	r.register(modDict, "setupdate", sigDictNone2, setUpdate)
	r.register(modDict, "setdefault", sigDictAny3, dictSetDefault)
	r.register(modDict, "pop", sigDictPop, dictPop)
	r.register(modDict, "setpop", sigDictAny1, setPop)
	r.register(modDict, "intersect", sigDictNone3, r.setIntersect)
	r.register(modDict, "difference", sigDictNone3, r.setDifference)
}

func dictMissing(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	return nil, keyError(vm, p[0])
}

// tableCopy is d.copy() and s.copy().
func tableCopy(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	m, err := tableOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	out := types.NewMap(vm.Heap(), m.Typ, m.Len())
	for _, e := range entries(m) {
		e = own(vm, e)
		out.Store(e.key, e.value)
	}
	addr, err := vm.Alloc(out)
	if err != nil {
		return nil, err
	}
	return []types.Boxed{types.BoxRef(addr)}, nil
}

// dictUpdate is d.update(other) for a dict.
func dictUpdate(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	dst, err := tableOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	src, err := tableOf(vm, p[1])
	if err != nil {
		return nil, err
	}
	for _, e := range entries(src) {
		e = own(vm, e)
		dst.Store(e.key, e.value)
	}
	return nil, nil
}

// own retains the key and the value of e for a table that takes them.
func own(vm *interp.Interpreter, e entry) entry {
	vm.Heap().Retain(e.key)
	vm.Heap().Retain(e.value)
	return e
}

// setUpdate adds the items of an iterable that is a list, a tuple, a set or a
// dict to the set p[0].
func setUpdate(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	dst, err := tableOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	items, err := itemsOf(vm, p[1])
	if err != nil {
		return nil, err
	}
	for _, w := range items {
		vm.Heap().Retain(w)
		dst.Store(w, setMemberWord)
	}
	return nil, nil
}

// itemsOf lists the items an iterable yields: the keys of a map, the items of
// an array or of a tuple.
func itemsOf(vm *interp.Interpreter, w types.Boxed) ([]types.Boxed, error) {
	if w.Kind() != types.KindRef || w.Ref() == 0 {
		return nil, ErrOperand
	}
	v, err := vm.Load(w.Ref())
	if err != nil {
		return nil, err
	}
	if m, ok := v.(*types.Map); ok {
		var out []types.Boxed
		for _, e := range entries(m) {
			out = append(out, e.key)
		}
		return out, nil
	}
	ws, ok := wordsOf(v)
	if !ok {
		return nil, ErrOperand
	}
	return collect(ws), nil
}

// setIntersect and setDifference fill the empty set dst with the items of a
// that are (not) in b.
func (r *Runtime) setIntersect(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	return nil, r.filterSet(vm, p, true)
}

func (r *Runtime) setDifference(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	return nil, r.filterSet(vm, p, false)
}

func (r *Runtime) filterSet(vm *interp.Interpreter, p []types.Boxed, keep bool) error {
	dst, err := tableOf(vm, p[0])
	if err != nil {
		return err
	}
	a, err := tableOf(vm, p[1])
	if err != nil {
		return err
	}
	if p[2].Kind() != types.KindRef || p[2].Ref() == 0 {
		return ErrOperand
	}
	other, err := vm.Load(p[2].Ref())
	if err != nil {
		return err
	}
	for _, e := range entries(a) {
		in, err := r.member(vm, other, e.key)
		if err != nil {
			return err
		}
		if in == keep {
			vm.Heap().Retain(e.key)
			dst.Store(e.key, setMemberWord)
		}
	}
	return nil
}

// member reports whether the iterable c holds x.
func (r *Runtime) member(vm *interp.Interpreter, c types.Value, x types.Boxed) (bool, error) {
	if m, ok := c.(*types.Map); ok {
		_, found := m.Load(x)
		return found, nil
	}
	ws, ok := wordsOf(c)
	if !ok {
		return false, ErrOperand
	}
	for i := 0; i < ws.n; i++ {
		eq, err := r.valuesEqual(vm, ws.at(i), x)
		if err != nil || eq {
			return eq, err
		}
	}
	return false, nil
}

// dictSetDefault is d.setdefault(key, default).
func dictSetDefault(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	m, err := tableOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	if v, ok := m.Load(p[1]); ok {
		return []types.Boxed{v}, nil
	}
	vm.Heap().Retain(p[1])
	vm.Heap().Retain(p[2])
	m.Store(p[1], p[2])
	return []types.Boxed{p[2]}, nil
}

// dictPop is d.pop(key[, default]); p[3] says whether a default was given.
func dictPop(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	m, err := tableOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	v, ok := m.Load(p[1])
	if !ok {
		if p[3].Bool() {
			return []types.Boxed{p[2]}, nil
		}
		return nil, keyError(vm, p[1])
	}
	// The table drops its reference when the entry goes; the caller's copy of
	// the value is one more.
	vm.Heap().Retain(v)
	m.Delete(p[1])
	return []types.Boxed{v}, nil
}

// keyError is the KeyError of a missing key: str(KeyError(key)) is repr(key).
func keyError(vm *interp.Interpreter, key types.Boxed) error {
	s, err := (*Runtime)(nil).reprDynamic(vm, key)
	if err != nil {
		return err
	}
	raise := &Raise{"KeyError", s}
	if k, err := strOf(vm, key); err == nil {
		return &RaiseArgs{raise, []any{k}}
	} else if n, err := Int(vm, key); err == nil {
		return &RaiseArgs{raise, []any{n}}
	}
	return raise
}

// setPop is s.pop(): the first element, since the order of a set is the order
// of insertion (docs/subset.md).
func setPop(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	m, err := tableOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	es := entries(m)
	if len(es) == 0 {
		return nil, &RaiseArgs{&Raise{"KeyError", "'pop from an empty set'"}, []any{"pop from an empty set"}}
	}
	key := es[0].key
	vm.Heap().Retain(key)
	m.Delete(key)
	return []types.Boxed{key}, nil
}

// dictEq is a == b for dicts and for sets: the same keys, and for a dict an
// equal value for each key.
func (r *Runtime) dictEq(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	eq, err := r.tablesEqual(vm, p[0], p[1])
	return []types.Boxed{types.BoxI1(eq)}, err
}

func (r *Runtime) tablesEqual(vm *interp.Interpreter, a, b types.Boxed) (bool, error) {
	x, err := tableOf(vm, a)
	if err != nil {
		return false, err
	}
	y, err := tableOf(vm, b)
	if err != nil {
		return false, err
	}
	if x.Len() != y.Len() {
		return false, nil
	}
	isSet := x.Typ.ElemKind == types.KindI1 && y.Typ.ElemKind == types.KindI1
	for _, e := range entries(x) {
		w, ok := y.Load(e.key)
		if !ok {
			return false, nil
		}
		if isSet {
			continue
		}
		eq, err := r.valuesEqual(vm, e.value, w)
		if err != nil || !eq {
			return false, err
		}
	}
	return true, nil
}

// tableOf loads the map the word w refers to.
func tableOf(vm *interp.Interpreter, w types.Boxed) (*types.Map, error) {
	if w.Kind() != types.KindRef || w.Ref() == 0 {
		return nil, ErrOperand
	}
	v, err := vm.Load(w.Ref())
	if err != nil {
		return nil, err
	}
	m, ok := v.(*types.Map)
	if !ok {
		return nil, ErrOperand
	}
	return m, nil
}

// entries lists the entries of m in insertion order. A key lent by the table
// is retained for the caller of own.
func entries(m *types.Map) []entry {
	out := make([]entry, 0, m.Len())
	m.Range(func(k, v types.Boxed) bool {
		out = append(out, entry{k, v})
		return true
	})
	return out
}
