package optimize_test

import (
	"math/big"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/optimize"
	"github.com/siyul-park/spry/ssa"
)

func TestSpeculate(t *testing.T) {
	src, err := os.ReadFile("testdata/speculate.py")
	require.NoError(t, err)
	text := printed(t, optimized(t, string(src), optimize.O2))

	t.Run("carries the accumulator of a counted loop as i64 with a checked add", func(t *testing.T) {
		sum := funcText(t, text, "range_sum")

		require.Contains(t, sum, "add.ovf")
		require.Contains(t, sum, "ovf b")
		require.NotContains(t, sum, "int2i64.ovf", "constants and narrowed values enter without a check")
		require.Contains(t, sum, "i642int", "the result leaves as an int word")
	})

	t.Run("computes the other operand of the add as a machine integer", func(t *testing.T) {
		mix := funcText(t, text, "range_mix")

		require.Contains(t, mix, "add.ovf")
		require.NotContains(t, mix, "int2i64.ovf")
	})

	t.Run("checks an int word that enters the loop once, in front of it", func(t *testing.T) {
		acc := funcText(t, text, "param_acc")

		require.Equal(t, 1, strings.Count(acc, "int2i64.ovf"))
		require.Contains(t, acc, "add.ovf")
	})

	t.Run("speculates the product of a loop-carried int and the subtraction of an index", func(t *testing.T) {
		grow := funcText(t, text, "grow")

		require.Contains(t, grow, "mul.ovf")
		require.Contains(t, grow, "sub.ovf")
	})

	t.Run("speculates negation and an accumulator updated in one arm of a branch", func(t *testing.T) {
		require.Contains(t, funcText(t, text, "negate"), "neg.ovf")
		branchy := funcText(t, text, "branchy")
		require.Contains(t, branchy, "add.ovf")
		require.Contains(t, branchy, "sub.ovf")
	})

	t.Run("speculates a while loop whose index is a counter", func(t *testing.T) {
		acc := funcText(t, text, "while_acc")

		require.Contains(t, acc, "add.ovf")
		require.Contains(t, acc, "mul.ovf")
	})

	t.Run("speculates a loop that breaks out and is read after the loop", func(t *testing.T) {
		require.Contains(t, funcText(t, text, "early"), "add.ovf")
	})

	t.Run("speculates the inner loop of a nest and leaves the outer loop alone", func(t *testing.T) {
		nested := funcText(t, text, "nested")

		require.Contains(t, nested, "add.ovf")
		require.Equal(t, 1, strings.Count(nested, "= add.ovf"), "one operation of the inner loop")
	})

	t.Run("keeps int words where an operand is read from a container or is not closed under the operations", func(t *testing.T) {
		require.NotContains(t, funcText(t, text, "list_sum"), ".ovf", "every element would need a kind test")
		require.NotContains(t, funcText(t, text, "halve"), ".ovf", "floordiv is not checked")
	})

	t.Run("does nothing below O2", func(t *testing.T) {
		require.NotContains(t, printed(t, optimized(t, string(src), optimize.O1)), ".ovf")
		require.NotContains(t, printed(t, optimized(t, string(src), optimize.O0)), ".ovf")
	})

	t.Run("is idempotent and round-trips through text", func(t *testing.T) {
		p := optimized(t, string(src), optimize.O2)
		require.NoError(t, optimize.Run(p, optimize.O3, optimize.WithVerify()))
		require.Equal(t, text, printed(t, p))

		q, err := ssa.Parse(strings.NewReader(text))

		require.NoError(t, err)
		require.NoError(t, ssa.Verify(q))
		require.Equal(t, text, printed(t, q))
	})

	t.Run("skips a loop over the size limit", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("def big(s, n):\n    for i in range(n):\n")
		for k := range 40 {
			b.WriteString("        s += i * " + strings.Repeat("3", k%5+1) + " + " + strings.Repeat("7", k%4+1) + "\n")
		}
		b.WriteString("    return s\n\nprint(big(0, 3))\n")
		p := build(t, "big.py", b.String())
		require.NoError(t, optimize.Run(p, optimize.O2, optimize.WithVerify()))

		require.NotContains(t, printed(t, p), ".ovf")
	})

	evaluated(t, src)
}

// evaluated checks the speculated functions of testdata/speculate.py against
// the unoptimized program on starts that overflow mid-loop and on bigints.
func evaluated(t *testing.T, src []byte) {
	t.Helper()
	near := []string{
		"0", "1", "-1", "4611686018427387904", "9223372036854775807", "9223372036854775803", "9223372036854775800",
		"-9223372036854775808", "-9223372036854775805", "18446744073709551621", "-18446744073709551617",
		"123456789012345678901234567890",
	}
	cases := []struct {
		fn   string
		args func(s string, n int64) []*big.Int
		ns   []int64
	}{
		{"param_acc", func(s string, n int64) []*big.Int { return []*big.Int{bigOf(t, s), big.NewInt(n)} }, []int64{0, 1, 3, 10}},
		{"while_acc", func(s string, n int64) []*big.Int { return []*big.Int{bigOf(t, s), big.NewInt(n)} }, []int64{0, 1, 3, 10}},
		{"branchy", func(s string, n int64) []*big.Int { return []*big.Int{bigOf(t, s), big.NewInt(n)} }, []int64{0, 1, 4, 10}},
		{"negate", func(s string, n int64) []*big.Int { return []*big.Int{bigOf(t, s), big.NewInt(n)} }, []int64{0, 1, 2, 5}},
		{"grow", func(s string, n int64) []*big.Int { return []*big.Int{bigOf(t, s), big.NewInt(n)} }, []int64{0, 1, 2, 3, 12, 45}},
		{"early", func(s string, n int64) []*big.Int { return []*big.Int{bigOf(t, s), big.NewInt(n)} }, []int64{1, 2, 5, 12}},
		{"nested", func(s string, n int64) []*big.Int { return []*big.Int{bigOf(t, s), big.NewInt(n), big.NewInt(n + 1)} }, []int64{0, 1, 3}},
	}
	for _, c := range cases {
		t.Run(c.fn+" matches the unoptimized program on every start and trip count", func(t *testing.T) {
			p := optimized(t, string(src), optimize.O2)
			want := funcNamed(t, build(t, "speculate.py", string(src)), c.fn)
			got := funcNamed(t, p, c.fn)
			require.Contains(t, funcText(t, printed(t, p), c.fn), ".ovf", "the test needs a speculated loop")

			overflows = 0
			for _, s := range near {
				for _, n := range c.ns {
					args := c.args(s, n)

					w, werr := evaluateBig(want, args...)
					g, gerr := evaluateBig(got, args...)

					require.Equal(t, werr, gerr, "%s(%s, %d)", c.fn, s, n)
					if werr == nil {
						require.Zero(t, w.Cmp(g), "%s(%s, %d) = %s, want %s", c.fn, s, n, g, w)
					}
				}
			}
			require.Positive(t, overflows, "%s never took an overflow edge", c.fn)
		})
	}
}

// bigOf is the integer written in base 10.
func bigOf(t *testing.T, s string) *big.Int {
	t.Helper()
	n, ok := new(big.Int).SetString(s, 10)
	require.True(t, ok, s)
	return n
}

// funcText is the text of the function named name, up to the next function.
func funcText(t *testing.T, text, name string) string {
	t.Helper()
	from := strings.Index(text, "func @"+name+"(")
	require.GreaterOrEqual(t, from, 0, name)
	rest := text[from+1:]
	if to := strings.Index(rest, "\nfunc @"); to >= 0 {
		return text[from : from+1+to]
	}
	if to := strings.Index(rest, "\nmodule "); to >= 0 {
		return text[from : from+1+to]
	}
	return text[from:]
}

func optimized(t *testing.T, src string, level int) *ssa.Program {
	t.Helper()
	p := build(t, "speculate.py", src)
	require.NoError(t, optimize.Run(p, level, optimize.WithVerify()))
	return p
}
