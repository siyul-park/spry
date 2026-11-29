package builtins_test

import (
	"testing"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/builtins"
)

func TestDict(t *testing.T) {
	rt := builtins.NewRuntime(nil)
	ints := types.NewMapType(types.TypeAny(), types.TypeAny())
	set := types.NewMapType(types.TypeAny(), types.TypeI1())
	yes := types.BoxI1(true)

	t.Run("repr prints a dict, a set and the empty set as CPython does", func(t *testing.T) {
		vm := newVM(t)
		strs := types.NewMapType(types.TypeString(), types.TypeAny())
		d := table(t, vm, strs, strWord(t, vm, "it's"), types.BoxI64(1))

		got, err := call(t, rt, vm, "spry.repr", "value", d, strWord(t, vm, "dict<str,int>"))
		require.NoError(t, err)
		require.Equal(t, `{"it's": 1}`, readStr(t, vm, got[0]))

		got, err = call(t, rt, vm, "spry.repr", "value", table(t, vm, set, types.BoxI64(2), yes, types.BoxI64(1), yes), strWord(t, vm, "set<int>"))
		require.NoError(t, err)
		require.Equal(t, "{2, 1}", readStr(t, vm, got[0]))

		got, err = call(t, rt, vm, "spry.repr", "value", table(t, vm, set), strWord(t, vm, "set<int>"))
		require.NoError(t, err)
		require.Equal(t, "set()", readStr(t, vm, got[0]))

		got, err = call(t, rt, vm, "spry.repr", "value", table(t, vm, ints), strWord(t, vm, "dict<int,int>"))
		require.NoError(t, err)
		require.Equal(t, "{}", readStr(t, vm, got[0]))
	})

	t.Run("missing raises the KeyError of repr(key)", func(t *testing.T) {
		vm := newVM(t)

		_, err := call(t, rt, vm, "spry.dict", "missing", strWord(t, vm, "x"))

		require.EqualError(t, err, "KeyError: 'x'")
		_, err = call(t, rt, vm, "spry.dict", "missing", types.BoxI64(5))
		require.EqualError(t, err, "KeyError: 5")
	})

	t.Run("changed raises the RuntimeError of a table that changed size", func(t *testing.T) {
		vm := newVM(t)

		_, err := call(t, rt, vm, "spry.dict", "changed")
		require.EqualError(t, err, "RuntimeError: dictionary changed size during iteration")
		_, err = call(t, rt, vm, "spry.dict", "setchanged")
		require.EqualError(t, err, "RuntimeError: Set changed size during iteration")
	})

	t.Run("eq compares keys and values", func(t *testing.T) {
		vm := newVM(t)
		a := table(t, vm, ints, types.BoxI64(1), types.BoxI64(2), types.BoxI64(3), types.BoxI64(4))
		b := table(t, vm, ints, types.BoxI64(3), types.BoxI64(4), types.BoxI64(1), types.BoxI64(2))
		c := table(t, vm, ints, types.BoxI64(3), types.BoxI64(4), types.BoxI64(1), types.BoxI64(9))

		got, err := call(t, rt, vm, "spry.dict", "eq", a, b)
		require.NoError(t, err)
		require.True(t, got[0].Bool())
		got, err = call(t, rt, vm, "spry.dict", "eq", a, c)
		require.NoError(t, err)
		require.False(t, got[0].Bool())
	})

	t.Run("pop removes the entry and returns its value, or the default", func(t *testing.T) {
		vm := newVM(t)
		d := table(t, vm, ints, types.BoxI64(1), types.BoxI64(2))

		got, err := call(t, rt, vm, "spry.dict", "pop", d, types.BoxI64(1), types.BoxedNull, types.BoxI1(false))
		require.NoError(t, err)
		require.Equal(t, types.BoxI64(2), got[0])
		got, err = call(t, rt, vm, "spry.dict", "pop", d, types.BoxI64(1), types.BoxI64(7), types.BoxI1(true))
		require.NoError(t, err)
		require.Equal(t, types.BoxI64(7), got[0])
		_, err = call(t, rt, vm, "spry.dict", "pop", d, types.BoxI64(1), types.BoxedNull, types.BoxI1(false))
		require.EqualError(t, err, "KeyError: 1")
	})

	t.Run("setdefault stores the default only for a missing key", func(t *testing.T) {
		vm := newVM(t)
		d := table(t, vm, ints, types.BoxI64(1), types.BoxI64(2))

		got, err := call(t, rt, vm, "spry.dict", "setdefault", d, types.BoxI64(1), types.BoxI64(9))
		require.NoError(t, err)
		require.Equal(t, types.BoxI64(2), got[0])
		got, err = call(t, rt, vm, "spry.dict", "setdefault", d, types.BoxI64(5), types.BoxI64(9))
		require.NoError(t, err)
		require.Equal(t, types.BoxI64(9), got[0])
	})

	t.Run("set operations build the result from the operands", func(t *testing.T) {
		vm := newVM(t)
		a := table(t, vm, set, types.BoxI64(1), yes, types.BoxI64(2), yes)
		b := table(t, vm, set, types.BoxI64(2), yes, types.BoxI64(3), yes)
		inter, diff := table(t, vm, set), table(t, vm, set)

		_, err := call(t, rt, vm, "spry.dict", "intersect", inter, a, b)
		require.NoError(t, err)
		_, err = call(t, rt, vm, "spry.dict", "difference", diff, a, b)
		require.NoError(t, err)

		got, err := call(t, rt, vm, "spry.repr", "value", inter, strWord(t, vm, "set<int>"))
		require.NoError(t, err)
		require.Equal(t, "{2}", readStr(t, vm, got[0]))
		got, err = call(t, rt, vm, "spry.repr", "value", diff, strWord(t, vm, "set<int>"))
		require.NoError(t, err)
		require.Equal(t, "{1}", readStr(t, vm, got[0]))
	})

	t.Run("setpop removes the first element and raises on an empty set", func(t *testing.T) {
		vm := newVM(t)
		s := table(t, vm, set, types.BoxI64(4), yes)

		got, err := call(t, rt, vm, "spry.dict", "setpop", s)
		require.NoError(t, err)
		require.Equal(t, types.BoxI64(4), got[0])
		_, err = call(t, rt, vm, "spry.dict", "setpop", s)
		require.EqualError(t, err, "KeyError: 'pop from an empty set'")
	})
}

// table allocates a map of type typ holding the entries, which are key and
// value words in turn.
func table(t *testing.T, vm *interp.Interpreter, typ *types.MapType, entries ...types.Boxed) types.Boxed {
	t.Helper()
	m := types.NewMap(vm.Heap(), typ, len(entries)/2)
	for i := 0; i < len(entries); i += 2 {
		m.Store(entries[i], entries[i+1])
	}
	addr, err := vm.Alloc(m)
	require.NoError(t, err)
	return types.BoxRef(addr)
}
