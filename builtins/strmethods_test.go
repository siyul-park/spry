package builtins_test

import (
	"testing"

	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/builtins"
)

// isIntParam reports whether parameter i of the str host function fn is an int.
func isIntParam(fn string, i int) bool {
	switch fn {
	case "center", "ljust", "rjust":
		return i == 1
	case "zfill", "mul", "index":
		return i == 1
	case "replace":
		return i == 3
	}
	return false
}

func TestStrMethods(t *testing.T) {
	rt := builtins.NewRuntime(nil)
	null := types.BoxedNull

	tests := []struct {
		fn   string
		args []string // "\x00" is None
		want string
	}{
		{"upper", []string{"héllo"}, "HÉLLO"},
		{"lower", []string{"AbC"}, "abc"},
		{"capitalize", []string{"hELLO wORLD"}, "Hello world"},
		{"title", []string{"hello wORLD-x"}, "Hello World-X"},
		{"strip", []string{"  a b \n", "\x00"}, "a b"},
		{"strip", []string{"xxaxx", "x"}, "a"},
		{"lstrip", []string{"  a ", "\x00"}, "a "},
		{"rstrip", []string{"  a ", "\x00"}, "  a"},
		{"center", []string{"ab", "5", "*"}, "**ab*"},
		{"center", []string{"x", "5", "*"}, "**x**"},
		{"center", []string{"abc", "6", "*"}, "*abc**"},
		{"ljust", []string{"ab", "4", "-"}, "ab--"},
		{"rjust", []string{"ab", "4", " "}, "  ab"},
		{"zfill", []string{"-4", "4"}, "-004"},
		{"zfill", []string{"42", "1"}, "42"},
		{"replace", []string{"abcabc", "b", "B", "-1"}, "aBcaBc"},
		{"replace", []string{"abcabc", "b", "", "1"}, "acabc"},
		{"mul", []string{"ab", "3"}, "ababab"},
		{"mul", []string{"ab", "-1"}, ""},
		{"index", []string{"héy", "1"}, "é"},
		{"index", []string{"héy", "-1"}, "y"},
	}
	for _, tt := range tests {
		t.Run(tt.fn+" "+tt.want, func(t *testing.T) {
			vm := newVM(t)
			var args []types.Boxed
			for i, a := range tt.args {
				switch {
				case a == "\x00":
					args = append(args, null)
				case isIntParam(tt.fn, i):
					args = append(args, intWord(t, rt, vm, a))
				default:
					args = append(args, strWord(t, vm, a))
				}
			}

			got, err := call(t, rt, vm, "spry.str", tt.fn, args...)

			require.NoError(t, err)
			require.Equal(t, tt.want, readStr(t, vm, got[0]))
		})
	}

	t.Run("predicates", func(t *testing.T) {
		vm := newVM(t)
		tests := []struct {
			fn, in string
			want   bool
		}{
			{"isdigit", "12", true}, {"isdigit", "", false}, {"isdigit", "1a", false},
			{"isalpha", "ab", true}, {"isalpha", "a1", false},
			{"isspace", " \t", true}, {"isspace", "", false},
			{"contains", "x", true},
		}
		for _, tt := range tests {
			args := []types.Boxed{strWord(t, vm, tt.in)}
			if tt.fn == "contains" {
				args = []types.Boxed{strWord(t, vm, "axb"), strWord(t, vm, "x")}
			}

			got, err := call(t, rt, vm, "spry.str", tt.fn, args...)

			require.NoError(t, err)
			require.Equal(t, tt.want, got[0].Bool(), tt.fn+" "+tt.in)
		}
	})

	t.Run("prefix and suffix", func(t *testing.T) {
		vm := newVM(t)

		yes, err := call(t, rt, vm, "spry.str", "startswith", strWord(t, vm, "abc"), strWord(t, vm, "ab"))
		require.NoError(t, err)
		no, err := call(t, rt, vm, "spry.str", "endswith", strWord(t, vm, "abc"), strWord(t, vm, "ab"))
		require.NoError(t, err)

		require.True(t, yes[0].Bool())
		require.False(t, no[0].Bool())
	})

	t.Run("find, index and count use code points", func(t *testing.T) {
		vm := newVM(t)
		s, sub := strWord(t, vm, "héllo"), strWord(t, vm, "l")

		at, err := call(t, rt, vm, "spry.str", "find", s, sub)
		require.NoError(t, err)
		miss, err := call(t, rt, vm, "spry.str", "find", s, strWord(t, vm, "z"))
		require.NoError(t, err)
		n, err := call(t, rt, vm, "spry.str", "count", s, sub)
		require.NoError(t, err)
		_, err = call(t, rt, vm, "spry.str", "strindex", s, strWord(t, vm, "z"))

		require.Equal(t, types.BoxI64(2), at[0])
		require.Equal(t, types.BoxI64(-1), miss[0])
		require.Equal(t, types.BoxI64(2), n[0])
		var raised *builtins.Raise
		require.ErrorAs(t, err, &raised)
		require.Equal(t, "substring not found", raised.Message)
	})

	t.Run("split", func(t *testing.T) {
		tests := []struct {
			name      string
			s, sep    string
			max       string
			want      []string
			errString string
		}{
			{"separator", "a,b,,c", ",", "-1", []string{"a", "b", "", "c"}, ""},
			{"limit", "a,b,c", ",", "1", []string{"a", "b,c"}, ""},
			{"whitespace", "  a  b ", "\x00", "-1", []string{"a", "b"}, ""},
			{"whitespace limit", "a b  c ", "\x00", "1", []string{"a", "b  c"}, ""},
			{"empty", "", "\x00", "-1", nil, ""},
			{"empty separator", "abc", "", "-1", nil, "empty separator"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				vm := newVM(t)
				sep := null
				if tt.sep != "\x00" {
					sep = strWord(t, vm, tt.sep)
				}

				got, err := call(t, rt, vm, "spry.str", "split", strWord(t, vm, tt.s), sep, intWord(t, rt, vm, tt.max))

				if tt.errString != "" {
					var raised *builtins.Raise
					require.ErrorAs(t, err, &raised)
					require.Equal(t, tt.errString, raised.Message)
					return
				}
				require.NoError(t, err)
				require.Equal(t, tt.want, readStrings(t, vm, got[0]))
			})
		}
	})

	t.Run("join and chars", func(t *testing.T) {
		vm := newVM(t)

		joined, err := call(t, rt, vm, "spry.str", "join", strWord(t, vm, "-"), strList(t, rt, vm, "a", "b"))
		require.NoError(t, err)
		chars, err := call(t, rt, vm, "spry.str", "chars", strWord(t, vm, "hé"))
		require.NoError(t, err)

		require.Equal(t, "a-b", readStr(t, vm, joined[0]))
		require.Equal(t, []string{"h", "é"}, readStrings(t, vm, chars[0]))
	})

	t.Run("slice counts code points", func(t *testing.T) {
		vm := newVM(t)
		none := builtins.SliceNoLo | builtins.SliceNoHi | builtins.SliceNoStep
		tests := []struct {
			s            string
			lo, hi, step int64
			mask         int
			want         string
		}{
			{"héllo", 1, 3, 1, 0, "él"},
			{"héllo", 0, 0, -1, builtins.SliceNoLo | builtins.SliceNoHi, "olléh"},
			{"abcdef", 0, 0, 2, builtins.SliceNoLo | builtins.SliceNoHi, "ace"},
			{"abc", 0, 0, 0, none, "abc"},
			{"abc", 5, 9, 1, 0, ""},
			{"abc", -2, 0, 1, builtins.SliceNoHi, "bc"},
		}
		for _, tt := range tests {
			got, err := call(t, rt, vm, "spry.str", "slice", strWord(t, vm, tt.s),
				types.BoxI64(tt.lo), types.BoxI64(tt.hi), types.BoxI64(tt.step), types.BoxI32(int32(tt.mask)))

			require.NoError(t, err)
			require.Equal(t, tt.want, readStr(t, vm, got[0]), tt.s)
		}
	})

	t.Run("index raises IndexError", func(t *testing.T) {
		vm := newVM(t)

		_, err := call(t, rt, vm, "spry.str", "index", strWord(t, vm, "abc"), types.BoxI64(3))
		var raised *builtins.Raise
		require.ErrorAs(t, err, &raised)
		require.Equal(t, "IndexError", raised.Class)
		require.Equal(t, "string index out of range", raised.Message)
		_, err = call(t, rt, vm, "spry.str", "index", strWord(t, vm, "é"), types.BoxI64(-2))
		require.ErrorAs(t, err, &raised)
	})

	t.Run("chr and a bad fill", func(t *testing.T) {
		vm := newVM(t)

		got, err := call(t, rt, vm, "spry.str", "chr", types.BoxI32(0x1F600))
		require.NoError(t, err)
		_, err = call(t, rt, vm, "spry.str", "center", strWord(t, vm, "a"), types.BoxI64(5), strWord(t, vm, "ab"))

		require.Equal(t, "😀", readStr(t, vm, got[0]))
		var raised *builtins.Raise
		require.ErrorAs(t, err, &raised)
		require.Equal(t, "TypeError", raised.Class)
	})
}

func readStrings(t *testing.T, vm allocator, w types.Boxed) []string {
	t.Helper()
	loader, ok := vm.(interface {
		Load(int) (types.Value, error)
	})
	require.True(t, ok)
	v, err := loader.Load(w.Ref())
	require.NoError(t, err)
	arr := v.(*types.Array)
	var out []string
	for i := 0; i < arr.Len(); i++ {
		s, err := loader.Load(arr.Index(i).Ref())
		require.NoError(t, err)
		out = append(out, string(s.(types.String)))
	}
	return out
}
