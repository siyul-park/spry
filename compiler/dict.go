package compiler

import (
	"fmt"

	"github.com/siyul-park/minivm/instr"
	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/builtins"
	"github.com/siyul-park/spry/ssa"
)

// A dict is a minivm map from its key to its value and a set a map to i1
// (ADR 0013). Both keep insertion order. The key kinds whose VM equality is
// Python's equality are used directly: int words, str, f64 and i1. A key whose
// equality is structural (a tuple) needs the hashed table that waits for
// minivm#374 and is a GEN error until then.

// tableSrc is what an iteration walks: a dict or a set, and what it yields.
type tableSrc struct {
	table ssa.Value
	view  view
}

// view is what a dict iteration yields.
type view int

const (
	viewKeys view = iota
	viewValues
	viewItems
)

// Signatures of the spry.dict host functions.
var (
	sigDictMissing = builtins.Signature{Params: []string{"any"}, Result: "none"}
	sigDictChanged = builtins.Signature{Result: "none"}
	sigDictEq      = builtins.Signature{Params: []string{"any", "any"}, Result: "i1"}
	sigDictCopy    = builtins.Signature{Params: []string{"any"}, Result: "any"}
	sigDictUpdate  = builtins.Signature{Params: []string{"any", "any"}, Result: "none"}
	sigDictDefault = builtins.Signature{Params: []string{"any", "any", "any"}, Result: "any"}
	sigDictPop     = builtins.Signature{Params: []string{"any", "any", "any", "i1"}, Result: "any"}
	sigSetPop      = builtins.Signature{Params: []string{"any"}, Result: "any"}
	sigSetFilter   = builtins.Signature{Params: []string{"any", "any", "any"}, Result: "none"}
)

// views maps the Source of the dict methods that return a view to what the
// view yields.
var views = map[string]view{"dict.keys": viewKeys, "dict.values": viewValues, "dict.items": viewItems}

// newTable lowers newdict and newset: the entries are pushed in order and
// gathered by MAP_NEW, which takes the entry count from the stack.
func (l *lowerer) newTable(in *ssa.Instr) {
	step := 1
	if in.Typ.Kind == ssa.KindDict {
		step = 2
	}
	n := 0
	for i := 0; i+step <= len(in.Args); i += step {
		l.pushKey(in, in.Typ, in.Args[i])
		l.pushMember(in.Typ, in.Args, i)
		n++
	}
	l.emit(instr.I32_CONST, uint64(n))
	l.emit(instr.MAP_NEW, l.typeIdx(mustVMType(in.Typ)))
}

// tableIndex lowers d[k]: a lookup that raises KeyError for a missing key.
func (l *lowerer) tableIndex(in *ssa.Instr, c ssa.Value, t ssa.Type) {
	l.push(c)
	l.pushKey(in, t, in.Args[1])
	l.emit(instr.MAP_LOOKUP)
	l.emit(instr.I32_EQZ)
	l.brIf(l.missing(in.Args[1]))
	l.fromAny(t.Elems[1])
}

// tableSetIndex lowers d[k] = v.
func (l *lowerer) tableSetIndex(in *ssa.Instr, t ssa.Type) {
	l.push(in.Args[0])
	l.pushKey(in, t, in.Args[1])
	l.pushItem(t.Elems[1], in.Args[2])
	l.emit(instr.MAP_SET)
}

// delIndex lowers del d[k]: the delete takes the entry, and a size that did
// not change means the key was missing.
func (l *lowerer) delIndex(in *ssa.Instr) {
	t := staticType(in.Args[0])
	if t.Kind != ssa.KindDict || !isTable(t) {
		l.unsupported(in, "delindex of "+t.String())
	}
	l.removeKey(in, t, in.Args[0], in.Args[1], true)
}

// tableContains lowers `k in d` for a dict or a set.
func (l *lowerer) tableContains(in *ssa.Instr, t ssa.Type) {
	l.push(in.Args[1])
	l.pushKey(in, t, in.Args[0])
	l.emit(instr.MAP_LOOKUP)
	l.emit(instr.SWAP)
	l.emit(instr.DROP)
}

// tableKeys lowers list(d) and list(s): the keys in insertion order.
func (l *lowerer) tableKeys(src tableSrc) {
	l.push(src.table)
	l.emit(instr.MAP_KEYS)
}

// tableMethod lowers the call of a dict or set method or constructor and
// reports whether the callee is one.
func (l *lowerer) tableMethod(in *ssa.Instr) bool {
	switch in.Callee.Source {
	case "set":
		l.newSet(in)
		return true
	case "dict":
		l.dictCopy(in)
		return true
	}
	if len(in.Args) == 0 || !isTable(staticType(in.Args[0])) {
		return false
	}
	t, d, args := staticType(in.Args[0]), in.Args[0], in.Args[1:]
	switch in.Callee.Source {
	case "dict.copy", "set.copy":
		l.push(d)
		l.hostCall("spry.dict", "copy", sigDictCopy)
	case "dict.clear", "set.clear":
		l.push(d)
		l.emit(instr.MAP_CLEAR)
	case "dict.__eq__", "set.__eq__":
		l.arity(in, 1)
		l.push(d)
		l.push(args[0])
		l.hostCall("spry.dict", "eq", sigDictEq)
	default:
		return l.dictMethod(in, t) || l.setMethod(in, t)
	}
	return true
}

// dictMethod lowers the methods only a dict has and reports whether the
// callee is one.
func (l *lowerer) dictMethod(in *ssa.Instr, t ssa.Type) bool {
	switch in.Callee.Source {
	case "dict.get":
		l.tableGet(in, t)
	case "dict.setdefault":
		l.arity(in, 2)
		l.push(in.Args[0])
		l.pushKey(in, t, in.Args[1])
		l.pushItem(t.Elems[1], in.Args[2])
		l.hostCall("spry.dict", "setdefault", sigDictDefault)
	case "dict.pop":
		l.tablePop(in, t)
	case "dict.update":
		l.arity(in, 1)
		if staticType(in.Args[1]).Kind != ssa.KindDict {
			l.unsupported(in, "dict.update of "+staticType(in.Args[1]).String())
		}
		l.push(in.Args[0])
		l.push(in.Args[1])
		l.hostCall("spry.dict", "update", sigDictUpdate)
	default:
		return false
	}
	return true
}

// setMethod lowers the methods only a set has and reports whether the callee
// is one.
func (l *lowerer) setMethod(in *ssa.Instr, t ssa.Type) bool {
	switch in.Callee.Source {
	case "set.add":
		l.arity(in, 1)
		l.push(in.Args[0])
		l.pushKey(in, t, in.Args[1])
		l.pushBool(true)
		l.emit(instr.MAP_SET)
	case "set.discard":
		l.arity(in, 1)
		l.removeKey(in, t, in.Args[0], in.Args[1], false)
	case "set.remove":
		l.arity(in, 1)
		l.removeKey(in, t, in.Args[0], in.Args[1], true)
	case "set.pop":
		l.push(in.Args[0])
		l.hostCall("spry.dict", "setpop", sigSetPop)
	case "set.union", "set.intersection", "set.difference", "set.update":
		l.setOthers(in, t)
	default:
		return false
	}
	return true
}

// arity checks that the call has n arguments besides the receiver.
func (l *lowerer) arity(in *ssa.Instr, n int) {
	if len(in.Args)-1 != n {
		l.unsupported(in, fmt.Sprintf("builtin %s with %d arguments", in.Callee.Name, len(in.Args)-1))
	}
}

// newSet lowers set(iterable): an empty set filled from the iterable.
func (l *lowerer) newSet(in *ssa.Instr) {
	l.emptyTable(in.Typ)
	if len(in.Args) == 0 {
		return
	}
	if k := staticType(in.Args[0]).Kind; k == ssa.KindStr || !isIterableTable(in.Args[0]) {
		l.unsupported(in, "set() of "+staticType(in.Args[0]).String())
	}
	l.emit(instr.DUP)
	if src, ok := viewOf(in.Args[0]); ok && isTable(staticType(src.table)) {
		l.push(src.table)
	} else {
		l.push(in.Args[0])
	}
	l.hostCall("spry.dict", "setupdate", sigDictUpdate)
}

// dictCopy lowers dict(d).
func (l *lowerer) dictCopy(in *ssa.Instr) {
	if len(in.Args) != 1 || staticType(in.Args[0]).Kind != ssa.KindDict {
		l.unsupported(in, "builtin dict with a non-dict")
	}
	l.push(in.Args[0])
	l.hostCall("spry.dict", "copy", sigDictCopy)
}

// mapIter starts the walk of a table: the iterator is the VM's, already at
// the first entry, and the size is kept in the position slot to detect a
// change as CPython does.
func (l *lowerer) mapIter(in *ssa.Instr, src tableSrc) {
	if slot, ok := l.p.idx[in]; ok {
		l.push(src.table)
		l.emit(instr.MAP_LEN)
		l.emit(instr.LOCAL_SET, uint64(slot))
	}
	l.push(src.table)
	l.emit(instr.MAP_ITER)
}

// mapNext raises when the table changed size and tests whether the walk has
// an entry left. The VM's iterator is read through a helper function, so that
// no user function holds a coroutine operation (see iterHelper).
func (l *lowerer) mapNext(it *ssa.Instr, src tableSrc) {
	changed := "changed"
	if staticType(src.table).Kind == ssa.KindSet {
		changed = "setchanged"
	}
	l.push(src.table)
	l.emit(instr.MAP_LEN)
	l.emit(instr.LOCAL_GET, uint64(l.p.idx[it]))
	l.emit(instr.I32_NE)
	target := l.fb.Label()
	l.brIf(target)
	at := l.cur
	l.cold = append(l.cold, func() {
		l.cur = at
		l.fb.Bind(target)
		l.hostCall("spry.dict", changed, sigDictChanged)
		l.emit(instr.UNREACHABLE)
	})
	slot := l.slotOf(it)
	l.emit(instr.LOCAL_GET, uint64(slot))
	l.callConst(l.u.iterHelper(slotType(it), false))
	l.emit(instr.I32_EQZ)
}

// mapCurrent reads the entry the walk is at and moves the walk past it: the
// key, the value or the (key, value) pair.
func (l *lowerer) mapCurrent(in, it *ssa.Instr, src tableSrc) {
	t := staticType(src.table)
	take := func() {
		l.emit(instr.LOCAL_GET, uint64(l.slotOf(it)))
		l.callConst(l.u.iterHelper(slotType(it), true))
	}
	switch src.view {
	case viewKeys:
		take()
		l.fromAny(t.Elems[0])
	case viewValues:
		l.push(src.table)
		take()
		l.emit(instr.MAP_GET)
		l.fromAny(t.Elems[1])
	default:
		key := l.scratch(vmtypes.TypeAny())
		take()
		l.emit(instr.LOCAL_SET, uint64(key))
		l.emit(instr.LOCAL_GET, uint64(key))
		l.fromAny(t.Elems[0])
		l.push(src.table)
		l.emit(instr.LOCAL_GET, uint64(key))
		l.emit(instr.MAP_GET)
		l.fromAny(t.Elems[1])
		l.emit(instr.STRUCT_NEW, l.typeIdx(mustVMType(in.Typ)))
	}
}

// pushMember pushes the value stored under the key args[i].
func (l *lowerer) pushMember(t ssa.Type, args []ssa.Value, i int) {
	if t.Kind == ssa.KindSet {
		l.pushBool(true)
		return
	}
	l.pushItem(t.Elems[1], args[i+1])
}

// removeKey deletes k from table d; when strict the missing key raises
// KeyError.
func (l *lowerer) removeKey(in *ssa.Instr, t ssa.Type, d, k ssa.Value, strict bool) {
	size := l.scratch(vmtypes.TypeI32())
	if strict {
		l.push(d)
		l.emit(instr.MAP_LEN)
		l.emit(instr.LOCAL_SET, uint64(size))
	}
	l.push(d)
	l.pushKey(in, t, k)
	l.emit(instr.MAP_DELETE)
	if !strict {
		return
	}
	l.push(d)
	l.emit(instr.MAP_LEN)
	l.emit(instr.LOCAL_GET, uint64(size))
	l.emit(instr.I32_EQ)
	l.brIf(l.missing(k))
}

// tableGet lowers d.get(k) and d.get(k, default): the lookup's presence flag
// chooses between the value and the default, which is None when left out.
func (l *lowerer) tableGet(in *ssa.Instr, t ssa.Type) {
	if len(in.Args) < 2 || len(in.Args) > 3 {
		l.unsupported(in, "builtin dict.get with the wrong arguments")
	}
	l.push(in.Args[0])
	l.pushKey(in, t, in.Args[1])
	l.emit(instr.MAP_LOOKUP)
	done := l.fb.Label()
	l.brIf(done)
	l.emit(instr.DROP)
	if len(in.Args) == 3 {
		l.pushItem(t.Elems[1], in.Args[2])
	} else {
		l.emit(instr.REF_NULL)
	}
	l.fb.Bind(done)
}

// tablePop lowers d.pop(k) and d.pop(k, default) with one host call.
func (l *lowerer) tablePop(in *ssa.Instr, t ssa.Type) {
	if len(in.Args) < 2 || len(in.Args) > 3 {
		l.unsupported(in, "builtin dict.pop with the wrong arguments")
	}
	l.push(in.Args[0])
	l.pushKey(in, t, in.Args[1])
	if len(in.Args) == 3 {
		l.pushItem(t.Elems[1], in.Args[2])
		l.pushBool(true)
	} else {
		l.emit(instr.REF_NULL)
		l.pushBool(false)
	}
	l.hostCall("spry.dict", "pop", sigDictPop)
}

// setOthers lowers the set methods that take any number of iterables: union,
// intersection, difference and update.
func (l *lowerer) setOthers(in *ssa.Instr, t ssa.Type) {
	if t.Kind != ssa.KindSet {
		l.unsupported(in, "builtin "+in.Callee.Name)
	}
	others := l.variadic(in)
	switch in.Callee.Source {
	case "set.update":
		for _, o := range others {
			l.push(in.Args[0])
			l.push(o)
			l.hostCall("spry.dict", "setupdate", sigDictUpdate)
		}
	case "set.union":
		l.emptyTable(in.Typ)
		for _, o := range append([]ssa.Value{in.Args[0]}, others...) {
			l.emit(instr.DUP)
			l.push(o)
			l.hostCall("spry.dict", "setupdate", sigDictUpdate)
		}
	default:
		if len(others) != 1 {
			l.unsupported(in, "builtin "+in.Callee.Name+" with "+fmt.Sprint(len(others))+" arguments")
		}
		name := "intersect"
		if in.Callee.Source == "set.difference" {
			name = "difference"
		}
		l.emptyTable(in.Typ)
		l.emit(instr.DUP)
		l.push(in.Args[0])
		l.push(others[0])
		l.hostCall("spry.dict", name, sigSetFilter)
	}
}

// fromAny converts the any that a map operation leaves on the stack to the
// representation of t.
func (l *lowerer) fromAny(t ssa.Type) {
	if t.Nullable {
		return
	}
	switch t.Kind {
	case ssa.KindF64, ssa.KindI1, ssa.KindStr, ssa.KindClass:
		l.emit(instr.REF_CAST, l.typeIdx(mustVMType(t)))
	}
}

// missing returns the label of the KeyError for the key k: a branch to it
// raises in the host.
func (l *lowerer) missing(k ssa.Value) instr.Label {
	target := l.fb.Label()
	src := l.cur
	l.cold = append(l.cold, func() {
		l.cur = src
		l.fb.Bind(target)
		l.push(k)
		l.hostCall("spry.dict", "missing", sigDictMissing)
		l.emit(instr.UNREACHABLE)
	})
	return target
}

// pushItem pushes v as an item of type t.
func (l *lowerer) pushItem(t ssa.Type, v ssa.Value) {
	if t.Kind == ssa.KindInt {
		l.pushInt(v)
		return
	}
	l.push(v)
}

// pushKey pushes k as a key of the table type t. A bool is stored as an int
// in a table whose keys are int or any, so that True and 1 are one key.
func (l *lowerer) pushKey(in *ssa.Instr, t ssa.Type, k ssa.Value) {
	want, got := t.Elems[0], staticType(k)
	switch want.Kind {
	case ssa.KindI1, ssa.KindF64, ssa.KindStr:
		if got.Kind == want.Kind && !got.Nullable {
			l.push(k)
			return
		}
	case ssa.KindClass:
		if got.Kind == ssa.KindClass && !got.Nullable {
			l.push(k)
			return
		}
	case ssa.KindInt, ssa.KindAny, ssa.KindNone:
		switch got.Kind {
		case ssa.KindI1:
			l.push(k)
			l.emit(instr.I32_TO_I64_S)
			return
		case ssa.KindInt, ssa.KindI32, ssa.KindI64:
			l.pushInt(k)
			return
		case ssa.KindAny, ssa.KindF64, ssa.KindStr, ssa.KindClass:
			if want.Kind != ssa.KindInt && !got.Nullable {
				l.push(k)
				return
			}
		}
	}
	l.unsupported(in, "key of type "+got.String()+" in "+t.String())
}

// emptyTable pushes an empty table of type t.
func (l *lowerer) emptyTable(t ssa.Type) {
	l.emit(instr.I32_CONST, 0)
	l.emit(instr.MAP_NEW, l.typeIdx(mustVMType(t)))
}

// variadic lists the items of the *args tuple of a call, which the plan
// folds into the call (the tuple builds nothing).
func (l *lowerer) variadic(in *ssa.Instr) []ssa.Value {
	t, ok := resolve(in.Args[1]).(*ssa.Instr)
	if !ok || l.p.folded[t] != in {
		l.unsupported(in, "builtin "+in.Callee.Name+" with a computed argument list")
	}
	return t.Args
}

// tableType maps dict<K,V> and set<T> to their minivm map.
func tableType(t ssa.Type) (vmtypes.Type, error) {
	key, err := keyType(t.Elems[0])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", t, err)
	}
	if t.Kind == ssa.KindSet {
		return vmtypes.NewMapType(key, vmtypes.TypeI1()), nil
	}
	val, err := itemType(t.Elems[1])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", t, err)
	}
	return vmtypes.NewMapType(key, val), nil
}

// iteratorType is the type of the local that holds the walk of a table.
func iteratorType(src tableSrc) vmtypes.Type {
	key, err := keyType(staticType(src.table).Elems[0])
	if err != nil {
		panic(fmt.Errorf("%w: %w", ErrGen, err))
	}
	return vmtypes.NewIteratorType(key)
}

// tableOfWalk is the table a next or current instruction reads, so that the
// plan keeps it alive through the loop.
func tableOfWalk(in *ssa.Instr) (ssa.Value, bool) {
	if in.Op != ssa.OpNext && in.Op != ssa.OpCurrent {
		return nil, false
	}
	it, ok := resolve(in.Args[0]).(*ssa.Instr)
	if !ok || it.Op != ssa.OpIter {
		return nil, false
	}
	src, ok := viewOf(it.Args[0])
	return resolve(src.table), ok
}

// isIterableTable reports whether v is a list, a tuple, a set or a dict,
// which the set host function reads.
func isIterableTable(v ssa.Value) bool {
	t := staticType(v)
	return arrayLike(t) || isTable(t)
}

// keyType is the minivm type of the keys of a table whose keys are k.
func keyType(k ssa.Type) (vmtypes.Type, error) {
	if k.Nullable {
		return nil, fmt.Errorf("key type %s is not supported yet", k)
	}
	switch k.Kind {
	case ssa.KindInt, ssa.KindAny, ssa.KindNone:
		return vmtypes.TypeAny(), nil
	case ssa.KindI1, ssa.KindF64, ssa.KindStr:
		return vmType(k)
	case ssa.KindClass:
		return vmtypes.TypeAny(), nil // instances are keys by identity
	case ssa.KindTuple:
		return nil, fmt.Errorf("key type %s needs the hashed table (minivm#374)", k)
	}
	return nil, fmt.Errorf("key type %s is not supported yet", k)
}

// viewOf recognizes what an iteration walks: a dict, a set, or the view that
// keys, values or items of a dict returns.
func viewOf(v ssa.Value) (tableSrc, bool) {
	r := resolve(v)
	if c, ok := r.(*ssa.Instr); ok && c.Op == ssa.OpCall && c.Callee != nil && c.Callee.Blocks == nil {
		w, known := views[c.Callee.Source]
		if known && len(c.Args) == 1 && staticType(c.Args[0]).Kind == ssa.KindDict && isTable(staticType(c.Args[0])) {
			return tableSrc{c.Args[0], w}, true
		}
		if known {
			return tableSrc{}, false
		}
	}
	if isTable(staticType(r)) {
		return tableSrc{r, viewKeys}, true
	}
	return tableSrc{}, false
}

// isTable reports whether t is a dict or a set.
func isTable(t ssa.Type) bool {
	return !t.Nullable && (t.Kind == ssa.KindDict || t.Kind == ssa.KindSet)
}
