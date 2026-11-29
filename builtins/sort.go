package builtins

import (
	"cmp"
	"math/big"
	"slices"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

// Element kinds of spry.seq.sort.
const (
	SortFloat = iota
	SortInt
	SortStr
)

// seqSort returns a sorted copy of a list of floats, ints or strs: p[0] is
// the list, p[1] reverse and p[2] the element kind. The sort is stable and
// compares with <, as list.sort does; with NaNs the order is the one a merge
// sort gives, which can differ from CPython's timsort (docs/subset.md).
func (r *Runtime) seqSort(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	v, ws, err := seqOf(vm, p[0])
	if err != nil {
		return nil, err
	}
	items := collect(ws)
	less, err := lessOf(vm, int(p[2].I32()), items)
	if err != nil {
		return nil, err
	}
	reverse := p[1].Bool()
	slices.SortStableFunc(items, func(a, b types.Boxed) int {
		if reverse {
			a, b = b, a
		}
		switch {
		case less(a, b):
			return -1
		case less(b, a):
			return 1
		}
		return 0
	})
	w, err := arrayLike(vm, v, items)
	return []types.Boxed{w}, err
}

// lessOf is the < of an element kind. Strings and big ints are read once into
// keys, so a comparison does not load them again.
func lessOf(vm *interp.Interpreter, kind int, items []types.Boxed) (func(a, b types.Boxed) bool, error) {
	switch kind {
	case SortFloat:
		return func(a, b types.Boxed) bool { return a.F64() < b.F64() }, nil
	case SortInt:
		return intLess(vm, items)
	}
	keys := make(map[types.Boxed]string, len(items))
	for _, w := range items {
		s, err := strOf(vm, w)
		if err != nil {
			return nil, err
		}
		keys[w] = s
	}
	return func(a, b types.Boxed) bool { return cmp.Less(keys[a], keys[b]) }, nil
}

// intLess compares int words: two i64 words directly, any other through big
// ints read up front.
func intLess(vm *interp.Interpreter, items []types.Boxed) (func(a, b types.Boxed) bool, error) {
	var err error
	bigs := map[types.Boxed]*big.Int{}
	for _, w := range items {
		if w.Kind() == types.KindI64 {
			continue
		}
		if bigs[w], err = Int(vm, w); err != nil {
			return nil, err
		}
	}
	return func(a, b types.Boxed) bool {
		if a.Kind() == types.KindI64 && b.Kind() == types.KindI64 {
			return a.I64() < b.I64()
		}
		return word(a, bigs).Cmp(word(b, bigs)) < 0
	}, nil
}

// word is the big int of w: read up front, or an i64 word.
func word(w types.Boxed, bigs map[types.Boxed]*big.Int) *big.Int {
	if x, ok := bigs[w]; ok {
		return x
	}
	return big.NewInt(w.I64())
}
