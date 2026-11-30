package interp_test

import (
	"context"
	"math"
	"math/big"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/compiler"
	"github.com/siyul-park/spry/interp"
	"github.com/siyul-park/spry/optimize"
	"github.com/siyul-park/spry/parser"
	"github.com/siyul-park/spry/ssa"
	"github.com/siyul-park/spry/token"
	"github.com/siyul-park/spry/types"
)

// writerFunc is an io.Writer made of a func.
type writerFunc func(p []byte) (int, error)

const callSource = `
LIMIT = 10

def inc(x: int) -> int:
    return x + 1

def add(a: int, b: int) -> int:
    return a + b

def half(x: float) -> float:
    return x / 2.0

def flip(b: bool) -> bool:
    return not b

def shout(s: str) -> str:
    return s + "!"

def nothing(x: int) -> None:
    pass

def scaled(x: int, k: int = 3) -> int:
    return x * k

def limit(x: int) -> int:
    return x + LIMIT

def boom(x: int) -> int:
    return 1 // x

def leave(code: int) -> int:
    raise SystemExit(code)

def triple(a: int, b: int, c: int) -> int:
    return a + b + c

def deep(x):
    return 8 // x

def outer(x: int) -> int:
    return deep(x) // 4

def twice(x):
    return x * 2

def via(x: int) -> int:
    return twice(x) + 1

def unreadable(x: list[int]) -> int:
    return 0

LIMIT = 20
`

func TestInterpreter_Call(t *testing.T) {
	ctx := context.Background()
	huge, _ := new(big.Int).SetString("340282366920938463463374607431768211456", 10)
	// each runs fn on a fresh, started interpreter at O0, O2 and O3.
	each := func(t *testing.T, name, src string, fn func(t *testing.T, i *interp.Interpreter)) {
		for _, level := range []int{0, 2, 3} {
			t.Run(name+" at O"+strconv.Itoa(level), func(t *testing.T) { fn(t, started(t, src, level)) })
		}
	}

	each(t, "calls with ints at the edges of int64", callSource, func(t *testing.T, i *interp.Interpreter) {
		cases := []struct {
			name string
			arg  any
			want any
		}{
			{"small", 41, int64(42)},
			{"negative", int8(-5), int64(-4)},
			{"unsigned", uint16(7), int64(8)},
			{"largest int64", int64(math.MaxInt64 - 1), int64(math.MaxInt64)},
			{"past int64", int64(math.MaxInt64), new(big.Int).Add(big.NewInt(math.MaxInt64), big.NewInt(1))},
			{"2**63 as uint64", uint64(1) << 63, new(big.Int).Add(new(big.Int).Lsh(big.NewInt(1), 63), big.NewInt(1))},
			{"smallest int64", int64(math.MinInt64), int64(math.MinInt64 + 1)},
			{"back to int64", new(big.Int).Sub(big.NewInt(math.MinInt64), big.NewInt(1)), int64(math.MinInt64)},
			{"below int64", new(big.Int).Sub(big.NewInt(math.MinInt64), big.NewInt(2)), new(big.Int).Sub(big.NewInt(math.MinInt64), big.NewInt(1))},
			{"a bigint", huge, new(big.Int).Add(huge, big.NewInt(1))},
			{"a bigint that fits int64", big.NewInt(5), int64(6)},
			{"2**48 boundary", int64(1)<<48 - 1, int64(1) << 48},
		}
		for _, c := range cases {
			got, err := i.Call(ctx, "__main__.inc", c.arg)

			require.NoError(t, err, c.name)
			require.Equal(t, c.want, got, c.name)
		}
	})

	each(t, "passes several arguments and returns a bigint sum", callSource, func(t *testing.T, i *interp.Interpreter) {
		got, err := i.Call(ctx, "__main__.add", int64(math.MaxInt64), int64(math.MaxInt64))

		require.NoError(t, err)
		require.Equal(t, new(big.Int).Mul(big.NewInt(math.MaxInt64), big.NewInt(2)), got)
	})

	each(t, "converts floats, bools and strings", callSource, func(t *testing.T, i *interp.Interpreter) {
		f, err := i.Call(ctx, "__main__.half", 5.0)
		require.NoError(t, err)
		require.Equal(t, 2.5, f)

		f, err = i.Call(ctx, "__main__.half", 3)
		require.NoError(t, err)
		require.Equal(t, 1.5, f)

		b, err := i.Call(ctx, "__main__.flip", true)
		require.NoError(t, err)
		require.Equal(t, false, b)

		s, err := i.Call(ctx, "__main__.shout", "héllo")
		require.NoError(t, err)
		require.Equal(t, "héllo!", s)
	})

	each(t, "returns nil for None", callSource, func(t *testing.T, i *interp.Interpreter) {
		got, err := i.Call(ctx, "__main__.nothing", 1)

		require.NoError(t, err)
		require.Nil(t, got)
	})

	each(t, "requires every argument also when a parameter has a default", callSource, func(t *testing.T, i *interp.Interpreter) {
		got, err := i.Call(ctx, "__main__.scaled", 2, 5)
		require.NoError(t, err)
		require.Equal(t, int64(10), got)

		_, err = i.Call(ctx, "__main__.scaled", 2)

		var exc *interp.Exception
		require.ErrorAs(t, err, &exc)
		require.Equal(t, "TypeError: scaled() missing 1 required positional argument: 'k'", exc.Error())
	})

	each(t, "reads a global that the top-level code set", callSource, func(t *testing.T, i *interp.Interpreter) {
		got, err := i.Call(ctx, "__main__.limit", 1)

		require.NoError(t, err)
		require.Equal(t, int64(21), got)
	})

	each(t, "raises TypeError for a wrong count or type", callSource, func(t *testing.T, i *interp.Interpreter) {
		cases := []struct {
			name string
			fn   string
			args []any
			want string
		}{
			{"too many", "inc", []any{1, 2}, "TypeError: inc() takes 1 positional argument but 2 were given"},
			{"two too many", "add", []any{1, 2, 3}, "TypeError: add() takes 2 positional arguments but 3 were given"},
			{"none given", "inc", nil, "TypeError: inc() missing 1 required positional argument: 'x'"},
			{"one of two given", "add", []any{1}, "TypeError: add() missing 1 required positional argument: 'b'"},
			{"two missing", "add", nil, "TypeError: add() missing 2 required positional arguments: 'a' and 'b'"},
			{"three missing", "triple", nil, "TypeError: triple() missing 3 required positional arguments: 'a', 'b', and 'c'"},
			{"str for int", "inc", []any{"1"}, "TypeError: inc() argument 1: expected int, got str"},
			{"float for int", "inc", []any{1.5}, "TypeError: inc() argument 1: expected int, got float"},
			{"nil for int", "inc", []any{nil}, "TypeError: inc() argument 1: expected int, got NoneType"},
			{"nil bigint", "inc", []any{(*big.Int)(nil)}, "TypeError: inc() argument 1: expected int, got *big.Int"},
			{"int for str", "shout", []any{3}, "TypeError: shout() argument 1: expected str, got int"},
			{"bytes for str", "shout", []any{[]byte("a")}, "TypeError: shout() argument 1: expected str, got bytes"},
			{"int for bool", "flip", []any{1}, "TypeError: flip() argument 1: expected bool, got int"},
			{"second argument", "add", []any{1, "x"}, "TypeError: add() argument 2: expected int, got str"},
		}
		for _, c := range cases {
			_, err := i.Call(ctx, "__main__."+c.fn, c.args...)

			var exc *interp.Exception
			require.ErrorAs(t, err, &exc, c.name)
			require.Equal(t, c.want, exc.Error(), c.name)
		}
	})

	each(t, "raises OverflowError for an int too large for a float", callSource, func(t *testing.T, i *interp.Interpreter) {
		huge := new(big.Int).Lsh(big.NewInt(1), 2000)

		_, err := i.Call(ctx, "__main__.half", huge)

		var exc *interp.Exception
		require.ErrorAs(t, err, &exc)
		require.Equal(t, "OverflowError: int too large to convert to float", exc.Error())
	})

	each(t, "returns an exception with the traceback of the call", callSource, func(t *testing.T, i *interp.Interpreter) {
		_, err := i.Call(ctx, "__main__.boom", 0)

		var exc *interp.Exception
		require.ErrorAs(t, err, &exc)
		require.Equal(t, "ZeroDivisionError: division by zero", exc.Error())
		require.Len(t, exc.Traceback, 1)
		require.Equal(t, "boom", exc.Traceback[0].Name)
		require.Equal(t, "    return 1 // x", exc.Traceback[0].Line)
	})

	each(t, "returns a traceback through a nested callee", callSource, func(t *testing.T, i *interp.Interpreter) {
		_, err := i.Call(ctx, "__main__.outer", 0)

		var exc *interp.Exception
		require.ErrorAs(t, err, &exc)
		require.Len(t, exc.Traceback, 2)
		require.Equal(t, "outer", exc.Traceback[0].Name)
		require.Equal(t, "deep", exc.Traceback[1].Name)
	})

	each(t, "calls a callee that only the export reaches", callSource, func(t *testing.T, i *interp.Interpreter) {
		got, err := i.Call(ctx, "__main__.via", 20)

		require.NoError(t, err)
		require.Equal(t, int64(41), got)
	})

	each(t, "returns SystemExit as an exit", callSource, func(t *testing.T, i *interp.Interpreter) {
		_, err := i.Call(ctx, "__main__.leave", 3)

		var exit *interp.Exit
		require.ErrorAs(t, err, &exit)
		require.Equal(t, 3, exit.Code)
	})

	each(t, "calls again after an exception", callSource, func(t *testing.T, i *interp.Interpreter) {
		_, err := i.Call(ctx, "__main__.boom", 0)
		require.Error(t, err)

		got, err := i.Call(ctx, "__main__.boom", 1)

		require.NoError(t, err)
		require.Equal(t, int64(1), got)
	})

	each(t, "refuses an unknown name and a function that is not exported", callSource, func(t *testing.T, i *interp.Interpreter) {
		for _, name := range []string{"__main__.nope", "m.inc", "inc", "__main__.unreadable"} {
			_, err := i.Call(ctx, name, 1)

			require.ErrorIs(t, err, interp.ErrNoExport, name)
			require.ErrorContains(t, err, name)
		}
	})

	t.Run("refuses a call before the program ran", func(t *testing.T) {
		i := compiled(t, callSource, 0)

		_, err := i.Call(ctx, "__main__.inc", 1)

		require.ErrorIs(t, err, interp.ErrNotRun)
	})

	t.Run("refuses a call after the program exited", func(t *testing.T) {
		i := compiled(t, "def f(x: int) -> int:\n    return x\nraise SystemExit(2)\n", 0)
		var exit *interp.Exit
		require.ErrorAs(t, i.Run(ctx), &exit)

		_, err := i.Call(ctx, "__main__.f", 1)

		require.ErrorIs(t, err, interp.ErrNotRun)
	})

	t.Run("calls many times", func(t *testing.T) {
		i := started(t, callSource, 2)

		for n := range 2000 {
			got, err := i.Call(ctx, "__main__.shout", "x")
			require.NoError(t, err)
			require.Equal(t, "x!", got)
			got, err = i.Call(ctx, "__main__.inc", huge)
			require.NoError(t, err)
			require.Equal(t, new(big.Int).Add(huge, big.NewInt(1)), got)
			got, err = i.Call(ctx, "__main__.add", n, n)
			require.NoError(t, err)
			require.Equal(t, int64(2*n), got)
		}
	})

	t.Run("keeps hiding its own frame when a call is made during a call", func(t *testing.T) {
		src := "def inc(x: int) -> int:\n    return x + 1\n\ndef talk(x: int) -> int:\n    print('hi')\n    return 1 // x\n"
		var i *interp.Interpreter
		inner := false
		w := writerFunc(func(p []byte) (int, error) {
			if !inner {
				inner = true
				got, err := i.Call(context.Background(), "__main__.inc", 1)
				require.NoError(t, err)
				require.Equal(t, int64(2), got)
			}
			return len(p), nil
		})
		i = compiled(t, src, 0, interp.WithStdout(w))
		require.NoError(t, i.Run(context.Background()))

		_, err := i.Call(ctx, "__main__.talk", 0)

		require.True(t, inner)
		var exc *interp.Exception
		require.ErrorAs(t, err, &exc)
		require.Len(t, exc.Traceback, 1)
		require.Equal(t, "talk", exc.Traceback[0].Name)
	})

	t.Run("stops at the context", func(t *testing.T) {
		i := started(t, "def spin(x: int) -> int:\n    while True:\n        x = x + 1\n    return x\n", 0)
		cancelled, cancel := context.WithCancel(ctx)
		cancel()

		_, err := i.Call(cancelled, "__main__.spin", 1)

		require.ErrorIs(t, err, context.Canceled)
	})
}

func BenchmarkInterpreter_Call(b *testing.B) {
	ctx := context.Background()
	i := started(b, callSource, 2)
	b.Run("int", func(b *testing.B) {
		b.ReportAllocs()
		for n := 0; b.Loop(); n++ {
			if _, err := i.Call(ctx, "__main__.add", n, 1); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("str", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := i.Call(ctx, "__main__.shout", "abc"); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// started compiles src with exports, runs its top-level code and returns the
// interpreter.
func started(t testing.TB, src string, level int) *interp.Interpreter {
	t.Helper()
	i := compiled(t, src, level)
	require.NoError(t, i.Run(context.Background()))
	return i
}

func compiled(t testing.TB, src string, level int, opts ...interp.Option) *interp.Interpreter {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "m.py", strings.NewReader(src))
	require.NoError(t, err)
	mod, info, err := types.Check(fset, "m.py", file, types.WithExports())
	require.NoError(t, err)
	prog, err := ssa.Build(fset, mod, info)
	require.NoError(t, err)
	require.NoError(t, optimize.Run(prog, level, optimize.WithVerify()))
	p, err := compiler.Compile(prog, compiler.WithLevel(level))
	require.NoError(t, err)
	i, err := interp.New(p, append([]interp.Option{interp.WithSource(func(string) ([]byte, bool) { return []byte(src), true })}, opts...)...)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, i.Close()) })
	return i
}

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }
