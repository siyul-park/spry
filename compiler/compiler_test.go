package compiler_test

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/compiler"
	"github.com/siyul-park/spry/internal/cpython"
	"github.com/siyul-park/spry/interp"
	"github.com/siyul-park/spry/optimize"
	"github.com/siyul-park/spry/parser"
	"github.com/siyul-park/spry/ssa"
	"github.com/siyul-park/spry/token"
	"github.com/siyul-park/spry/types"
)

var update = flag.Bool("update", false, "rewrite the testdata goldens; the .expected files need python3.14")

var levels = []int{0, 2}

var (
	ipLine = regexp.MustCompile(`^(\d+):\t`)
	carets = regexp.MustCompile(`(?m)^[ ~^]+\n`)
)

// funcBody is the part of listing that belongs to the function named name.
func funcBody(listing, name string) string {
	start := strings.Index(listing, "func "+name+"\n")
	if start < 0 {
		return ""
	}
	rest := listing[start+1:]
	if end := strings.Index(rest, "\nfunc "); end >= 0 {
		return rest[:end]
	}
	return rest
}

func localNames(f interp.Func) []string {
	var out []string
	for _, l := range f.Locals {
		out = append(out, l.Name)
	}
	return out
}

// render is the .expected form: stdout, an exit line, then stderr without the
// caret lines, which CPython draws differently (docs/interp.md).
func render(stdout, stderr string, code int) string {
	return stdout + "exit: " + strconv.Itoa(code) + "\n" + carets.ReplaceAllString(stderr, "")
}

func TestCompile(t *testing.T) {
	t.Run("golden listings at O0 and O2", func(t *testing.T) {
		files, err := filepath.Glob("testdata/*.py")
		require.NoError(t, err)
		require.NotEmpty(t, files)
		for _, file := range files {
			src, err := os.ReadFile(file)
			require.NoError(t, err)
			var got strings.Builder
			for _, level := range levels {
				got.WriteString("; O" + strconv.Itoa(level) + "\n")
				got.WriteString(listing(t, filepath.Base(file), string(src), level))
			}
			golden := strings.TrimSuffix(file, ".py") + ".asm"
			if *update {
				require.NoError(t, os.WriteFile(golden, []byte(got.String()), 0o644))
			}
			want, err := os.ReadFile(golden)
			require.NoError(t, err)
			require.Equal(t, string(want), got.String(), file)
		}
	})

	t.Run("runs like CPython 3.14", func(t *testing.T) {
		files, err := filepath.Glob("testdata/exec/*.py")
		require.NoError(t, err)
		require.NotEmpty(t, files)
		for _, file := range files {
			src, err := os.ReadFile(file)
			require.NoError(t, err)
			golden := strings.TrimSuffix(file, ".py") + ".expected"
			if *update {
				require.NoError(t, os.WriteFile(golden, []byte(recorded(t, file)), 0o644))
			}
			want, err := os.ReadFile(golden)
			require.NoError(t, err)
			for _, level := range []int{0, 1, 2, 3} {
				stdout, stderr, code := execute(t, filepath.Base(file), string(src), level)
				require.Equal(t, string(want), render(stdout, stderr, code), "%s at O%d", file, level)
			}
		}
	})

	t.Run("resolves every instruction to a source", func(t *testing.T) {
		files, err := filepath.Glob("testdata/exec/*.py")
		require.NoError(t, err)
		for _, file := range files {
			src, err := os.ReadFile(file)
			require.NoError(t, err)
			for _, level := range []int{0, 1, 2, 3} {
				p, err := compiler.Compile(optimized(t, filepath.Base(file), string(src), level), compiler.WithLevel(level))
				require.NoError(t, err, "%s at O%d", file, level)
				var text bytes.Buffer
				require.NoError(t, p.Print(&text))
				fn := -1
				for _, line := range strings.Split(text.String(), "\n") {
					if strings.HasPrefix(line, "func ") {
						fn++
						continue
					}
					m := ipLine.FindStringSubmatch(line)
					if m == nil {
						continue
					}
					ip, _ := strconv.Atoi(m[1])
					_, _, ok := p.Position(fn, ip)
					require.True(t, ok, "%s at O%d: func %d ip %d has no source", file, level, fn, ip)
				}
			}
		}
	})

	t.Run("keeps locals and labels at O0 only", func(t *testing.T) {
		src := "def f(a):\n    i = 0\n    while i < a:\n        i = i + 1\n    return i\n\nprint(f(3))\n"
		o0, err := compiler.Compile(build(t, "m.py", src))
		require.NoError(t, err)
		o2, err := compiler.Compile(optimized(t, "m.py", src, 2), compiler.WithLevel(2))
		require.NoError(t, err)

		f0, f2 := funcNamed(t, o0, "f"), funcNamed(t, o2, "f")

		require.Contains(t, localNames(f0), "a")
		require.Contains(t, localNames(f0), "i")
		require.NotEmpty(t, f0.Labels)
		require.Equal(t, 1, f0.Line)
		require.Equal(t, "m.py", f0.File)
		require.Equal(t, "__main__", f0.Module)
		require.Empty(t, f2.Locals)
		require.Empty(t, f2.Labels)
	})

	t.Run("binds the host functions it calls as imports", func(t *testing.T) {
		p, err := compiler.Compile(build(t, "m.py", "def f(a):\n    return a // 3 + a * a\n\nprint(f(2**64))\n"))
		require.NoError(t, err)

		var names []string
		for _, imp := range p.Imports {
			names = append(names, imp.Module+"."+imp.Name)
		}

		require.Contains(t, names, "spry.int.floordiv")
		require.Contains(t, names, "spry.int.mul")
		require.Contains(t, names, "spry.str.write")
	})

	t.Run("rejects what it does not lower yet with ErrGen", func(t *testing.T) {
		for _, tt := range []struct{ name, src, want string }{
			{"tuple keys", "x = {(1, 2): 3}\nprint(len(x))\n", "minivm#374"},
			{"exception", "raise ValueError('x')\n", "not supported yet"},
			{"closure", "def f(a):\n    def g():\n        return a\n    return g()\n\nprint(f(1))\n", "closures"},
			{"generator", "def g():\n    yield 1\n\nfor x in g():\n    print(x)\n", "generators"},
			{"dict views as values", "x = {1: 2}\nprint(len(x.keys()))\n", "dict.keys"},
			{"heterogeneous tuple loop", "for c in (1, 'a'):\n    print(c)\n", "iter over tuple<int,str>"},
		} {
			_, err := compiler.Compile(build(t, "m.py", tt.src))

			require.ErrorIs(t, err, compiler.ErrGen, tt.name)
			require.ErrorContains(t, err, tt.want, tt.name)
		}
	})

	t.Run("rejects a program without an entry and a bad level", func(t *testing.T) {
		_, err := compiler.Compile(&ssa.Program{})
		require.ErrorIs(t, err, compiler.ErrGen)
		_, err = compiler.Compile(build(t, "m.py", "x = 1\n"), compiler.WithLevel(4))
		require.ErrorIs(t, err, compiler.ErrGen)
	})

	t.Run("zero cost: a static call is a function constant and CALL", func(t *testing.T) {
		out := asm0(t, "def f(a):\n    return a\n\nprint(f(1))\n")

		require.Regexp(t, `const\.get 0x[0-9A-F]{4}\n\d+:\tcall\n`, out)
		require.NotContains(t, out, "closure")
	})

	t.Run("zero cost: an int add tests two words, adds checked and joins a cold slow path", func(t *testing.T) {
		out := asm0(t, "def f(a, b):\n    return a + b\n\nprint(f(1, 2))\n")

		body := funcBody(out, "__main__.f")
		require.Equal(t, 2, strings.Count(body, "ref.test"))
		require.Equal(t, 1, strings.Count(body, "i64.add_ovf_s"))
		require.Contains(t, body, "i32.and")
		require.Less(t, strings.Index(body, "i64.add_ovf_s"), strings.Index(body, "call"), "the host call is after the fast path")
		require.Equal(t, 1, strings.Count(body, "call"), "one host call: the slow path")
	})

	t.Run("zero cost: a dict counting loop is map operations with host calls only on cold paths", func(t *testing.T) {
		src := "def f(ws: list[str]) -> dict[str, int]:\n    d: dict[str, int] = {}\n    for w in ws:\n        if w in d:\n            d[w] += 1\n        else:\n            d[w] = 1\n    return d\n\nprint(len(f(['a'])))\n"
		body := funcBody(listing(t, "m.py", src, 2), "__main__.f")

		for _, op := range []string{"map.new", "map.lookup", "map.set"} {
			require.Contains(t, body, op)
		}
		require.Equal(t, 2, strings.Count(body, "call"), "two host calls: the KeyError and the int add slow path")
		require.NotContains(t, body, "map.iter")
	})

	t.Run("zero cost: a dict iteration keeps coroutine operations out of the user function", func(t *testing.T) {
		src := "def f(d: dict[str, int], s: set[int]) -> int:\n    n = 0\n    for k in d:\n        n += len(d)\n    for k, v in d.items():\n        n += v\n    for x in s:\n        n += x\n    return n\n\nprint(f({'a': 1}, {1}))\n"
		out := listing(t, "m.py", src, 2)
		body := funcBody(out, "__main__.f")

		for _, op := range []string{"map.iter", "map.len"} {
			require.Contains(t, body, op)
		}
		for _, op := range []string{"resume", "coro.value", "coro.done"} {
			require.NotContains(t, body, op, "minivm's JIT and optimizer decline a function with it")
		}
	})

	t.Run("zero cost: a constant operand needs one type test", func(t *testing.T) {
		out := asm0(t, "def f(a):\n    return a + 1\n\nprint(f(1))\n")

		require.Equal(t, 1, strings.Count(funcBody(out, "__main__.f"), "ref.test"))
	})

	t.Run("zero cost: f64 arithmetic is unboxed and has no reference operation", func(t *testing.T) {
		out := asm0(t, "def f(x, y):\n    return x * y + x - y\n\nprint(f(1.5, 2.5))\n")

		body := funcBody(out, "__main__.f")
		require.Contains(t, body, "f64.mul")
		require.NotContains(t, body, "ref.")
		require.NotContains(t, body, "call")
		require.NotContains(t, body, "local.set", "values used once stay on the stack")
	})

	t.Run("zero cost: a comparison that feeds a branch is the branch condition", func(t *testing.T) {
		out := asm0(t, "def f(x, y):\n    if x < y:\n        return 1.5\n    return 2.5\n\nprint(f(1.5, 2.5))\n")

		require.Regexp(t, `f64\.lt\n\d+:\t(i32\.eqz\n\d+:\t)?br_if`, funcBody(out, "__main__.f"))
	})

	t.Run("zero cost: a constant divisor needs no zero test", func(t *testing.T) {
		out := asm0(t, "def f(a):\n    return a // 3\n\nprint(f(10))\n")

		body := funcBody(out, "__main__.f")
		require.Contains(t, body, "i64.div_s")
		require.NotContains(t, body, "i64.le_u")
	})

	t.Run("zero cost: a narrowed loop is bare i32 operations", func(t *testing.T) {
		out := listing(t, "m.py", "def f():\n    x = 0\n    for i in range(10):\n        x = i * i + 3\n    return x\n\nprint(f())\n", 2)

		body := funcBody(out, "__main__.f")
		for _, op := range []string{"i32.mul", "i32.add", "i32.lt_s"} {
			require.Contains(t, body, op)
		}
		require.NotContains(t, body, "ref.", "no kind test, cast or box inside the loop")
		require.NotContains(t, body, "_ovf_", "no overflow test")
		require.NotContains(t, body, "call", "no host call")
	})

	t.Run("zero cost: only the accumulator of a narrowed loop is an int word", func(t *testing.T) {
		out := listing(t, "m.py", "def f():\n    s = 0\n    for i in range(10):\n        s += i\n    return s\n\nprint(f())\n", 2)

		body := funcBody(out, "__main__.f")
		require.Contains(t, body, "i32.lt_s", "the index compares as i32")
		require.Contains(t, body, "i32.add", "the index steps as i32")
		require.Equal(t, 1, strings.Count(body, "ref.test"), "one test: the accumulator")
		require.Equal(t, 1, strings.Count(body, "i64.add_ovf_s"))
		require.Equal(t, 1, strings.Count(body, "i32.to_i64_s"), "the index becomes a word")
	})

	t.Run("narrowed floor division tests a variable divisor and not a constant one", func(t *testing.T) {
		variable := funcBody(listing(t, "m.py", "def f(n):\n    t = 0\n    for d in range(-3, 4):\n        t += 100 // d\n    return t\n\nprint(f(1))\n", 2), "__main__.f")
		constant := funcBody(listing(t, "m.py", "def f():\n    t = 0\n    for i in range(-3, 4):\n        t += i // 3\n    return t\n\nprint(f())\n", 2), "__main__.f")

		require.Contains(t, variable, "i32.div_s")
		require.Contains(t, variable, "unreachable", "the cold block raises through the host")
		require.Contains(t, constant, "i32.div_s")
		require.NotContains(t, constant, "unreachable")
		require.Contains(t, constant, "select", "the sign correction has no branch")
	})

	t.Run("a counted loop with an unbounded stop clamps it to i64 once", func(t *testing.T) {
		body := funcBody(listing(t, "m.py", "def f(n):\n    k = 0\n    for i in range(n):\n        k = i + 1\n    return k\n\nprint(f(3))\n", 2), "__main__.f")

		require.Equal(t, 2, strings.Count(body, "select"), "two saturating selects, in the preheader")
		require.Contains(t, body, "i64.lt_s", "the index compares as i64")
		require.Equal(t, 1, strings.Count(body, "call"), "the bigint stop is clamped by the host")
	})
}

func TestCompileContainers(t *testing.T) {
	t.Run("zero cost: a loop over list<f64> has no boxing and no host call", func(t *testing.T) {
		out := listing(t, "m.py", "def f(xs: list[float]) -> float:\n    s = 0.0\n    for x in xs:\n        s += x * x\n    return s\n\nprint(f([1.5]))\n", 2)

		body := funcBody(out, "__main__.f")
		require.Contains(t, body, "array.get")
		require.Contains(t, body, "array.len")
		require.Contains(t, body, "f64.mul")
		require.NotContains(t, body, "ref.")
		require.NotContains(t, body, "call", "no host call per iteration")
	})

	t.Run("zero cost: a loop over list<int> calls the host only on the slow path of the add", func(t *testing.T) {
		out := listing(t, "m.py", "def f(xs: list[int]) -> int:\n    t = 0\n    for x in xs:\n        t += x\n    return t\n\nprint(f([1]))\n", 2)

		body := funcBody(out, "__main__.f")
		hot := body[:strings.Index(body, "return")]
		require.Contains(t, hot, "array.get")
		require.NotContains(t, hot, "call", "the iteration has no host call; the add's slow path is after the return")
		require.Equal(t, 1, strings.Count(body, "call"))
	})

	t.Run("zero cost: a narrowed index is the operand of ARRAY_GET", func(t *testing.T) {
		out := listing(t, "m.py", "def f(xs: list[float]) -> float:\n    s = 0.0\n    for i in range(10):\n        s += xs[i]\n    return s\n\nprint(f([1.0] * 10))\n", 2)

		body := funcBody(out, "__main__.f")
		require.Contains(t, body, "array.get")
		require.Contains(t, body, "select", "a negative index is normalized without a branch")
		require.NotContains(t, body, "ref.")
		require.NotContains(t, body, "i64.")
		require.NotContains(t, body, "call")
	})

	t.Run("zero cost: unpacking a list reads the items from the list", func(t *testing.T) {
		out := listing(t, "m.py", "def f(xs: list[float]) -> float:\n    a, b = xs\n    return a + b\n\nprint(f([1.0, 2.0]))\n", 2)

		body := funcBody(out, "__main__.f")
		require.Equal(t, 2, strings.Count(body, "array.get"))
		require.NotContains(t, body, "struct.new")
		require.NotContains(t, body, "array.new")
	})

	t.Run("a fixed tuple is a struct", func(t *testing.T) {
		out := asm0(t, "def f(a: int, b: str):\n    t = (a, b)\n    return t[1]\n\nprint(f(1, 'x'))\n")

		body := funcBody(out, "__main__.f")
		require.Contains(t, body, "struct.new")
		require.Contains(t, body, "struct.get")
	})

	t.Run("a list index records the IndexError a VM trap stands for", func(t *testing.T) {
		p, err := compiler.Compile(optimized(t, "m.py", "xs = [1]\nxs[0] = xs[0]\n", 2), compiler.WithLevel(2))
		require.NoError(t, err)

		var got []interp.Trap
		for _, s := range p.Sources {
			if s.Trap != interp.TrapNone {
				got = append(got, s.Trap)
			}
		}
		require.ElementsMatch(t, []interp.Trap{interp.TrapListIndex, interp.TrapListAssign}, got)
	})

	t.Run("a str iterates over its code points through an array", func(t *testing.T) {
		out := asm0(t, "for c in 'añ':\n    print(c)\n")

		require.Contains(t, out, "string.encode_utf32")
		require.Contains(t, out, "array.get")
	})
}

func TestWithLevel(t *testing.T) {
	src := "def f(a, b):\n    return a * b + 1\n\nprint(f(6, 7))\n"

	o0 := listing(t, "m.py", src, 0)
	o3 := listing(t, "m.py", src, 3)

	require.NotEqual(t, o0, o3)
	for _, level := range []int{0, 1, 2, 3} {
		stdout, _, code := execute(t, "m.py", src, level)
		require.Equal(t, "43\n", stdout)
		require.Zero(t, code)
	}
}

// asm0 is the O0 listing of src.
func asm0(t *testing.T, src string) string {
	t.Helper()
	return listing(t, "m.py", src, 0)
}

// listing is the Program.Print text of src compiled at level.
func listing(t *testing.T, name, src string, level int) string {
	t.Helper()
	p, err := compiler.Compile(optimized(t, name, src, level), compiler.WithLevel(level))
	require.NoError(t, err)
	var out bytes.Buffer
	require.NoError(t, p.Print(&out))
	return out.String()
}

// execute compiles src at level and runs it, returning its stdout and the
// text CPython's excepthook would write to stderr (empty when it finishes).
func execute(t *testing.T, name, src string, level int) (stdout, stderr string, code int) {
	t.Helper()
	p, err := compiler.Compile(optimized(t, name, src, level), compiler.WithLevel(level))
	require.NoError(t, err)
	var out bytes.Buffer
	vm, err := interp.New(p, interp.WithStdout(&out), interp.WithSource(func(string) ([]byte, bool) { return []byte(src), true }))
	require.NoError(t, err)
	defer vm.Close()
	err = vm.Run(context.Background())
	var exc *interp.Exception
	if errors.As(err, &exc) {
		var errOut bytes.Buffer
		require.NoError(t, exc.Format(&errOut))
		return out.String(), errOut.String(), 1
	}
	var exit *interp.Exit
	if errors.As(err, &exit) {
		return out.String(), "", exit.Code
	}
	require.NoError(t, err)
	return out.String(), "", 0
}

// recorded runs file with python3.14 from its directory.
func recorded(t *testing.T, file string) string {
	t.Helper()
	python, err := cpython.Lookup()
	require.NoError(t, err)
	res, err := cpython.Run(context.Background(), python, filepath.Dir(file), nil, filepath.Base(file))
	require.NoError(t, err)
	dir, err := filepath.Abs(filepath.Dir(file))
	require.NoError(t, err)
	return render(res.Stdout, strings.ReplaceAll(res.Stderr, dir+"/", ""), res.ExitCode)
}

func funcNamed(t *testing.T, p *interp.Program, name string) interp.Func {
	t.Helper()
	for _, f := range p.Funcs {
		if f.Name == name {
			return f
		}
	}
	require.FailNow(t, "no function "+name)
	return interp.Func{}
}

// optimized is build followed by the SSA optimizer at level, verified after
// every pass, as the command line runs them.
func optimized(t testing.TB, name, src string, level int) *ssa.Program {
	t.Helper()
	prog := build(t, name, src)
	require.NoError(t, optimize.Run(prog, level, optimize.WithVerify()))
	return prog
}

// build parses, checks and builds the SSA of src as the file name.
func build(t testing.TB, name, src string) *ssa.Program {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, strings.NewReader(src))
	require.NoError(t, err)
	mod, info, err := types.Check(fset, name, file)
	require.NoError(t, err)
	prog, err := ssa.Build(fset, mod, info)
	require.NoError(t, err)
	return prog
}
