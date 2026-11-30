package compiler_test

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/program"
	vmtypes "github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/builtins"
	"github.com/siyul-park/spry/compiler"
	"github.com/siyul-park/spry/internal/cpython"
	"github.com/siyul-park/spry/interp"
	"github.com/siyul-park/spry/optimize"
	"github.com/siyul-park/spry/parser"
	"github.com/siyul-park/spry/ssa"
	"github.com/siyul-park/spry/token"
	"github.com/siyul-park/spry/types"
)

// kernel is one program of compiler/testdata that has a reference program
// (docs/testing.md, Compiler goldens): <name>.py is the Python source,
// <name>.mvm the hand-written reference, <name>.expected what CPython prints.
// loop names the function whose hot loop (the whole body when whole is set)
// the structural comparison reads, and forbid the opcode prefixes that no
// instruction of that loop may have, in spry's O2 output and in the reference
// alike. A prefix is listed only when spry meets it today, so the table
// guards regressions; the gaps are in the log of TestReferenceStructure.
type kernel struct {
	name   string
	fn     string
	whole  bool
	forbid []string
}

// opcodes are the mnemonics of the instructions of one function.
type opcodes []string

var update = flag.Bool("update", false, "rewrite the testdata goldens; the .expected files need python3.14")

var levels = []int{0, 2}

var (
	ipLine    = regexp.MustCompile(`^(\d+):\t`)
	carets    = regexp.MustCompile(`(?m)^[ ~^]+\n`)
	labelLine = regexp.MustCompile(`^L\d+:$`)
)

var kernels = []kernel{
	{"range_sum", "__main__.total", false, []string{"ref.", "call"}},
	{"range_mix", "__main__.total", false, []string{"ref.", "call"}},
	{"while_count", "__main__.count", false, []string{"ref.", "call"}},
	{"dot_float", "__main__.dot", false, []string{"call"}},
	{"list_sum", "__main__.total", false, []string{"call"}},
	{"word_count", "__main__.count", false, []string{"call"}},
	{"string_build", "__main__.build", false, []string{"ref.", "call"}},
	{"fib", "__main__.fib", true, nil},
}

var branchLine = regexp.MustCompile(`^(\d+):\t(br|br_if) L(\d+)$`)

// funcBody is the instructions and labels of the function named name in a
// Program.Print text, one per line, without their indentation, comments and
// header lines.
func funcBody(listing, name string) string {
	lines := strings.Split(listing, "\n")
	var out strings.Builder
	for i, line := range lines {
		if strings.TrimSpace(line) != "name "+strconv.Quote(name) {
			continue
		}
		for _, l := range lines[i+1:] {
			if !strings.HasPrefix(l, "\t") {
				break
			}
			if l = strings.TrimPrefix(l, "\t"); ipLine.MatchString(l) || labelLine.MatchString(l) {
				out.WriteString(l + "\n")
			}
		}
		return out.String()
	}
	return ""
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

// diff lists the mnemonics whose count differs, as `op got/want`.
func (o opcodes) diff(want opcodes) string {
	a, b := o.count(), want.count()
	var keys []string
	for op := range a {
		keys = append(keys, op)
	}
	for op := range b {
		if _, ok := a[op]; !ok {
			keys = append(keys, op)
		}
	}
	sort.Strings(keys)
	var out []string
	for _, op := range keys {
		if a[op] != b[op] {
			out = append(out, op+" "+strconv.Itoa(a[op])+"/"+strconv.Itoa(b[op]))
		}
	}
	return strings.Join(out, ", ")
}

func (o opcodes) count() map[string]int {
	m := map[string]int{}
	for _, op := range o {
		m[op]++
	}
	return m
}

func TestCompile(t *testing.T) {
	t.Run("golden programs at O0 and O2", func(t *testing.T) {
		files, err := filepath.Glob("testdata/*.py")
		require.NoError(t, err)
		require.NotEmpty(t, files)
		for _, file := range files {
			src, err := os.ReadFile(file)
			require.NoError(t, err)
			for _, level := range levels {
				got := listing(t, filepath.Base(file), string(src), level)
				golden := strings.TrimSuffix(file, ".py") + ".O" + strconv.Itoa(level) + ".mvm"
				if *update {
					require.NoError(t, os.WriteFile(golden, []byte(got), 0o644))
				}
				want, err := os.ReadFile(golden)
				require.NoError(t, err)
				require.Equal(t, string(want), got, golden)
				parseMVM(t, golden, got)
			}
		}
	})

	t.Run("records what CPython 3.14 prints for the kernels with a reference", func(t *testing.T) {
		if !*update {
			t.Skip("only with -update")
		}
		for _, k := range kernels {
			golden := filepath.Join("testdata", k.name+".expected")
			require.NoError(t, os.WriteFile(golden, []byte(recorded(t, filepath.Join("testdata", k.name+".py"))), 0o644))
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

	t.Run("speculates the accumulators of the overflow programs at O2 and keeps int words at O1", func(t *testing.T) {
		src := readFile(t, "exec/speculate.py")
		o2, o1 := listing(t, "speculate.py", src, 2), listing(t, "speculate.py", src, 1)

		for _, fn := range []string{"total", "accumulate", "shrink", "triple", "flip", "counted", "branchy", "early", "nested"} {
			require.Contains(t, funcBody(o2, "__main__."+fn), "_ovf_", fn)
			require.Contains(t, funcBody(o1, "__main__."+fn), "ref.test", fn+" keeps int words at O1")
		}
		require.Equal(t, 2, strings.Count(funcBody(o2, "__main__.accumulate"), "ref.test"), "the stop is clamped and the start checked, once each, in front of the loop")
		require.Equal(t, 1, strings.Count(funcBody(o2, "__main__.total"), "ref.test"), "the zero and the index enter without a check: only the stop is clamped")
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
				code := parseMVM(t, file, printed(t, p))
				for fn, f := range p.Funcs {
					body := code.Code
					if f.Const >= 0 {
						body = code.Constants[f.Const].(*vmtypes.Function).Code
					}
					for _, line := range strings.Split(instr.Format(body), "\n") {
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

	t.Run("calls a Callable parameter through a typed function ref without boxing or a host call", func(t *testing.T) {
		out := listing(t, "dyn_callable.py", readFile(t, "dyn_callable.py"), 2)
		body := funcBody(out, "__main__.apply_all")

		require.Contains(t, body, "ref.cast", "the callee is cast to its function type once, before the loop")
		require.Regexp(t, `local\.get 0x00\n\s*\d+:\s*call\n`, body, "CALL on the typed ref in the loop")
		require.NotContains(t, out, "spry.dyn", "no dispatch helper")
		require.NotContains(t, body, "box", "the int argument is an any word already")
	})

	t.Run("tries the inline i64 and f64 paths of a dynamic operation before the dispatch", func(t *testing.T) {
		out := listing(t, "dyn_binop.py", readFile(t, "dyn_binop.py"), 2)
		body := funcBody(out, "__main__.add")

		fast, slow := strings.Index(body, "i64.add_ovf_s"), strings.LastIndex(body, "const.get")
		require.Positive(t, fast)
		require.Less(t, fast, strings.Index(body, "f64.add"))
		require.Less(t, strings.Index(body, "f64.add"), slow, "the host dispatch is the last resort")
		require.Contains(t, out, "spry.dyn.__add__")
	})

	t.Run("leaves no dispatch code in a statically typed kernel", func(t *testing.T) {
		for _, level := range []int{0, 2} {
			out := listing(t, "typed_kernel.py", readFile(t, "typed_kernel.py"), level)

			require.NotContains(t, out, "spry.dyn", "O%d", level)
			require.NotContains(t, out, "br_table", "O%d", level)
		}
	})

	t.Run("rejects what it does not lower yet with ErrGen", func(t *testing.T) {
		for _, tt := range []struct{ name, src, want string }{
			{"tuple keys", "x = {(1, 2): 3}\nprint(len(x))\n", "minivm#374"},
			{"generator passed to a host function", "def g():\n    yield 1\n\nxs = [0]\nxs.extend(g())\nprint(xs)\n", "minivm#390"},
			{"dict views as values", "x = {1: 2}\nprint(len(x.keys()))\n", "dict.keys"},
			{"heterogeneous tuple loop", "for c in (1, 'a'):\n    print(c)\n", "iter over tuple<int,str>"},
			{"repr of a list of instances", "class C:\n    pass\n\nprint([C()])\n", "__repr__"},
			{"== of lists of instances with __eq__", "class Q:\n    def __eq__(self, o: object) -> bool:\n        return True\n\nprint([Q()] == [Q()])\n", "== of containers"},
			{"membership in a list of instances with __eq__", "class Q:\n    def __eq__(self, o: object) -> bool:\n        return True\n\nprint(Q() in [Q()])\n", "membership test"},
			{"abs of a value of unknown type", "from typing import Any\n\ndef f(y: Any):\n    return abs(y)\n\nprint(f(-2.5))\n", "abs of a value of unknown type"},
			{"round of a value of unknown type", "from typing import Any\n\ndef f(y: Any):\n    return round(y)\n\nprint(f(2.5))\n", "round of a value of unknown type"},
			{"divmod of a value of unknown type", "from typing import Any\n\ndef f(y: Any):\n    return divmod(y, 2)\n\nprint(f(2.5))\n", "divmod of a value of unknown type"},
			{"type() of a float", "print(type(2.0))\n", "type() of a value"},
			{"a set as a value of unknown type", "from typing import Any\n\nxs: list[Any] = [{1, 2}]\nprint(len(xs))\n", "set"},
			{"a method of a builtin type through any", "from typing import Any\n\ndef f(x: Any):\n    return x.upper()\n\nprint(f('a'))\n", "upper"},
			{"type() of an any", "from typing import Any\n\ndef f(x: Any):\n    return type(x)\n\nprint(f(1))\n", "type() of a value"},
			{"a class object as a value", "class C:\n    pass\n\nxs = [C]\nprint(len(xs))\n", "class"},
			{"keyword arguments to an unknown callee", "from typing import Any\n\ndef f(g: Any):\n    return g(a=1)\n\nprint(f(len))\n", "keyword"},
			{"a function with a default used as a value", "from typing import Callable\n\ndef d(a: int, b: int = 1) -> int:\n    return a + b\n\ndef ap(f: Callable[[int], int]) -> int:\n    return f(1)\n\nprint(ap(d))\n", "default"},
			{"instances with __eq__ as keys", "class V:\n    def __eq__(self, o: 'V') -> bool:\n        return True\n\nx = {V(): 1}\nprint(len(x))\n", "__setitem__ on a value of unknown type"},
		} {
			_, err := compiler.Compile(build(t, "m.py", tt.src))

			require.ErrorIs(t, err, compiler.ErrGen, tt.name)
			require.ErrorContains(t, err, tt.want, tt.name)
		}
	})

	t.Run("checks what an annotation does not promise and keeps the identity of a tuple per conversion", func(t *testing.T) {
		const objs = "from typing import Any\n\nclass A:\n    def __init__(self) -> None:\n        self.v = 1\n    def m(self) -> str:\n        return 'A.m'\n\nclass E:\n    def __init__(self) -> None:\n        self.v = 1\n    def m(self) -> str:\n        return 'E.m'\n\nclass H:\n    def __init__(self) -> None:\n        self.p: A = A()\n\ndef setp(h: Any, v: Any) -> None:\n    h.p = v\n\nh = H()\n"
		for _, tt := range []struct{ name, src, want string }{
			{"a field of another class with the same layout", objs + "try:\n    setp(h, E())\nexcept TypeError as e:\n    print(e)\nprint(h.p.m())\n", "expected A, got 'E'\nA.m\n"},
			{"a field of another type", objs + "try:\n    setp(h, 3)\nexcept TypeError as e:\n    print(e)\nprint(h.p.m())\n", "expected A, got 'int'\nA.m\n"},
			{"a tuple of ints out of strings", "from typing import Any\n\ndef back(v: Any) -> tuple[int, ...]:\n    return v\n\ntry:\n    print(back(('a', 'b')))\nexcept TypeError as e:\n    print(e)\n", "expected int, got 'str'\n"},
			{"a tuple of ints out of bools", "from typing import Any\n\ndef back(v: Any) -> tuple[int, ...]:\n    return v\n\nu = back((True, 2))\nprint(u[0] + 1, u)\n", "2 (1, 2)\n"},
			{"the same variadic tuple through two anys", "from typing import Any\n\ndef mk(n: int) -> tuple[int, ...]:\n    return tuple(range(n))\n\nt = mk(3)\nx: Any = t\ny: Any = t\nprint(x is y, x == y)\n", "False True\n"},
		} {
			for _, level := range []int{0, 2} {
				stdout, stderr, code := execute(t, "m.py", tt.src, level)

				require.Equal(t, tt.want, stdout, "%s at O%d (%s)", tt.name, level, stderr)
				require.Zero(t, code, tt.name)
			}
		}
	})

	t.Run("typed Optional narrowing and dict.get call no spry.dyn function", func(t *testing.T) {
		src := "def sget(d: dict[int, str], k: int) -> str:\n    v = d.get(k)\n    if v is not None:\n        return v + '!'\n    return ''\n\nclass AppError(Exception):\n    pass\n\ndef run() -> str:\n    try:\n        raise AppError('x')\n    except AppError as e:\n        return str(e)\n\nprint(sget({1: 'a'}, 1), run())\n"
		for _, level := range []int{0, 2} {
			require.NotContains(t, listing(t, "m.py", src, level), "spry.dyn", level)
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

	t.Run("zero cost: math and the builtins that loop are instructions and compiled loops", func(t *testing.T) {
		out := listing(t, "aggregates.py", readFile(t, "aggregates.py"), 2)

		require.Contains(t, funcBody(out, "__main__.hypot"), "f64.sqrt")
		require.NotContains(t, funcBody(out, "__main__.hypot"), "ref.test")
		require.Contains(t, funcBody(out, "__main__.whole"), "f64.floor")
		require.Contains(t, funcBody(out, "__main__.whole"), "f64.ceil")
		for _, op := range []string{"array.new", "array.append", "call"} {
			require.NotContains(t, funcBody(out, "__main__.energy"), op, "the sum of a generator expression is its loop: no list, no call")
		}
		require.Contains(t, funcBody(out, "__main__.energy"), "f64.mul")
		require.Regexp(t, `array\.append\n\d+:\tdrop`, funcBody(out, "__main__.collect"), "array.append leaves the array on the stack (minivm#392)")
		require.Contains(t, out, `name "builtins.__min__"`)
		for _, op := range []string{"resume", "coro.value", "coro.done", "yield"} {
			require.NotContains(t, out, op, "no coroutine is made for a sum or a min over a list")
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
		for _, op := range []string{"i32.mul", "i32.add", "i32.ge_s"} {
			require.Contains(t, body, op)
		}
		require.NotContains(t, body, "ref.", "no kind test, cast or box inside the loop")
		require.NotContains(t, body, "_ovf_", "no overflow test")
		require.NotContains(t, body, "call", "no host call")
	})

	t.Run("zero cost: the accumulator of a narrowed loop is an i64 with a checked add and an int-word loop after the overflow", func(t *testing.T) {
		out := listing(t, "m.py", "def f():\n    s = 0\n    for i in range(10):\n        s += i\n    return s\n\nprint(f())\n", 2)

		body := funcBody(out, "__main__.f")
		require.Contains(t, body, "i32.ge_s", "the index compares as i32, negated into the exit branch")
		require.Contains(t, body, "i32.add", "the index steps as i32")
		require.NotContains(t, body, "ref.", "no kind test and no cast, in the loop or after the overflow")
		require.Equal(t, 1, strings.Count(body, "i64.add_ovf_s"))
		require.Equal(t, 3, strings.Count(body, "i32.to_i64_s"), "the index becomes an i64 in the loop and a word in the slow ones")
		require.Equal(t, 2, strings.Count(body, "call"), "the slow loop and the rest of the overflowing iteration add through the host")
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
		require.Regexp(t, `i64\.(lt|ge)_s`, body, "the index compares as i64")
		require.Equal(t, 1, strings.Count(body, "call"), "the bigint stop is clamped by the host")
	})
}

func TestCompileClasses(t *testing.T) {
	src := readFile(t, "classes.py")

	t.Run("a virtual call is a jump table on the class ID of the receiver", func(t *testing.T) {
		body := funcBody(listing(t, "classes.py", src, 2), "__main__.virtual")

		require.Contains(t, body, "struct.get")
		require.Contains(t, body, "br_table")
		require.Equal(t, 3, strings.Count(body, "\tcall\n"), "one static call per implementation")
		require.NotContains(t, body, "ref.")
	})

	t.Run("a receiver with one possible implementation is a static call", func(t *testing.T) {
		out := listing(t, "classes.py", src, 2)

		exact, fresh := funcBody(out, "__main__.exact"), funcBody(out, "__main__.fresh")

		for fn, body := range map[string]string{"exact": exact, "fresh": fresh} {
			require.NotContains(t, body, "br_table", fn)
			require.NotContains(t, body, "struct.get", fn)
		}
		require.Equal(t, 1, strings.Count(exact, "\tcall\n"), "the one implementation of a leaf")
		require.Equal(t, 2, strings.Count(fresh, "\tcall\n"), "the constructor and the area of the allocated class")
	})

	t.Run("isinstance is a range test of the class ID", func(t *testing.T) {
		body := funcBody(listing(t, "classes.py", src, 2), "__main__.kind")

		require.Contains(t, body, "i32.lt_u")
		require.Contains(t, body, "ref.test")
	})

	t.Run("class IDs are preorder numbers of the tree of first bases", func(t *testing.T) {
		p, err := compiler.Compile(build(t, "classes.py", src))
		require.NoError(t, err)

		var names []string
		for _, c := range p.Classes {
			names = append(names, c.Name)
			require.Equal(t, len(names)-1, c.ID)
		}
		require.Equal(t, []string{"Shape", "Square", "Rect", "Leaf"}, names)
		require.Equal(t, []int{2}, p.Classes[3].Bases)
		require.Equal(t, "__main__", p.Classes[3].Module)
		require.Equal(t, []builtins.Field{{Name: "n", Type: "int"}}, p.Classes[3].Fields)
	})

	t.Run("an instance is a struct with the class ID in field 0", func(t *testing.T) {
		out := asm0(t, "class C:\n    def __init__(self) -> None:\n        self.x = 1\n\nc = C()\nprint(c.x)\n")

		require.Contains(t, out, "struct.new_default")
		require.Contains(t, out, "struct {i32; any}")
		require.Regexp(t, `i32\.const 0x00000000\n\d+:\ti32\.const 0x00000000\n\d+:\tstruct\.set`, out)
	})
}

func TestCompileClosures(t *testing.T) {
	src := readFile(t, "closures.py")

	t.Run("a closure that captures nothing is a function constant and its call is static", func(t *testing.T) {
		body := funcBody(listing(t, "closures.py", src, 2), "__main__.twice")

		require.NotContains(t, body, "closure.new")
		require.NotContains(t, body, "ref.")
		require.Equal(t, 2, strings.Count(body, "\tcall\n"), "double(double(3)): two static calls")
	})

	t.Run("a captured variable is a one-field struct cell, passed to CLOSURE_NEW", func(t *testing.T) {
		out := listing(t, "closures.py", src, 0)

		maker := funcBody(out, "__main__.make_counter")
		require.Contains(t, maker, "struct.new ")
		require.Contains(t, maker, "struct.set")
		require.Contains(t, maker, "closure.new")
		inc := funcBody(out, "__main__.make_counter.<locals>.inc")
		require.Contains(t, inc, "upval.get 0x00")
		require.Contains(t, inc, "struct.get")
		require.Contains(t, inc, "struct.set")
		require.Contains(t, out, "struct {any}")
	})

	t.Run("a closure passed as a value is called through its ref", func(t *testing.T) {
		out := listing(t, "closures.py", src, 2)

		apply := funcBody(out, "__main__.apply")
		require.Equal(t, 1, strings.Count(apply, "\tcall\n"))
		require.NotContains(t, apply, "const.get", "the callee is the argument, not a constant")
		require.Contains(t, funcBody(out, "__main__.scaled"), "closure.new")
	})

	t.Run("a function value prints as CPython does, with a fixed address", func(t *testing.T) {
		const prog = "def f():\n    pass\n\n\ndef outer(n):\n    def inner():\n        return n\n\n    return inner, lambda: n\n\n\nprint(f)\nprint(outer(1))\nprint([f])\n"
		want := "<function f at 0x7f0000000000>\n" +
			"(<function outer.<locals>.inner at 0x7f0000000000>, <function outer.<locals>.<lambda> at 0x7f0000000000>)\n" +
			"[<function f at 0x7f0000000000>]\n"
		for _, level := range []int{0, 2} {
			stdout, stderr, code := execute(t, "m.py", prog, level)
			require.Equal(t, want, stdout, "O%d", level)
			require.Empty(t, stderr)
			require.Zero(t, code)
		}
	})
}

func TestCompileGenerators(t *testing.T) {
	src := readFile(t, "generators.py")

	t.Run("a generator function is a coroutine function that starts suspended", func(t *testing.T) {
		count := funcBody(listing(t, "generators.py", src, 2), "__main__.count")

		require.Regexp(t, `^\d+:\tref\.null\n\d+:\tyield\n\d+:\tdrop\n`, count, "the lazy start: the call runs no source")
		require.Equal(t, 2, strings.Count(count, "\tyield\n"), "the start and the source yield")
		require.Contains(t, count, "return")
	})

	t.Run("zero cost: user functions never hold a coroutine operation, only the shared helpers", func(t *testing.T) {
		for _, level := range []int{0, 2} {
			out := listing(t, "generators.py", src, level)
			for _, fn := range []string{"__main__.total", "__main__.first", "__main__.squares"} {
				body := funcBody(out, fn)
				require.NotEmpty(t, body, fn)
				for _, op := range []string{"resume", "coro.value", "coro.done", "yield"} {
					require.NotContains(t, body, op, "%s at O%d: minivm's JIT and optimizer decline a function with it", fn, level)
				}
			}
			resume, value := funcBody(out, "spry.gen.resume"), funcBody(out, "spry.gen.value")
			require.Contains(t, resume, "coro.done")
			require.Contains(t, resume, "resume")
			require.Contains(t, value, "coro.value")
		}
	})

	t.Run("a consumer loop is a call of the resume helper with None and a call of the value helper", func(t *testing.T) {
		body := funcBody(listing(t, "generators.py", src, 2), "__main__.total")

		require.Equal(t, 4, strings.Count(body, "\tcall\n"), "makegen, resume, value and the slow path of the add")
		require.Contains(t, body, "ref.null")
	})

	t.Run("the helpers are shared by every generator of the program", func(t *testing.T) {
		out := listing(t, "generators.py", src, 2)

		require.Equal(t, 1, strings.Count(out, `name "spry.gen.resume"`))
		require.Equal(t, 1, strings.Count(out, `name "spry.gen.value"`))
	})
}

func TestCompileExceptions(t *testing.T) {
	src := readFile(t, "exceptions.py")

	t.Run("zero cost: a function without a handler or a raise has no exception machinery", func(t *testing.T) {
		for _, level := range []int{0, 2} {
			out := listing(t, "exceptions.py", src, level)
			body := funcBody(out, "__main__.plain")

			require.NotEmpty(t, body)
			for _, op := range []string{"throw", "error.", "spry.exc"} {
				require.NotContains(t, body, op, "plain at O%d", level)
			}
			require.NotContains(t, listing(t, "m.py", "def f(a):\n    return a\n\nprint(f(1))\n", level), "spry.exc", "a program with no handler imports nothing of it")
		}
	})

	t.Run("a handler is a protected range that enters the landing helper", func(t *testing.T) {
		out := listing(t, "exceptions.py", src, 2)

		require.Equal(t, 1, strings.Count(out, `name "spry.exc.landing"`), "the helper is shared by every handler")
		require.Equal(t, 1, strings.Count(out, `name "spry.exc.make"`))
		require.Contains(t, out, "; handler start=", "the functions that catch have a handler table")
		helper := funcBody(out, "spry.exc.landing")
		require.Contains(t, helper, "error.code")
		require.Contains(t, helper, "error.get", "an Error that carries an instance needs no host call")
		require.Contains(t, funcBody(out, "__main__.fail"), "error.new", "raise wraps the instance in an Error")
		require.Contains(t, funcBody(out, "__main__.fail"), "throw")
	})

	t.Run("the raise of an uncaught exception emits no handler machinery", func(t *testing.T) {
		out := listing(t, "m.py", "def f(n: int) -> int:\n    raise ValueError('x')\n\nprint(f(1))\n", 2)

		require.Contains(t, funcBody(out, "__main__.f"), "throw")
		require.NotContains(t, out, "spry.exc")
		require.NotContains(t, out, "; handler")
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
		require.NotContains(t, body, "select", "an index proven non-negative is not normalized")
		require.NotContains(t, body, "ref.")
		require.NotContains(t, body, "i64.")
		require.NotContains(t, body, "call")
	})

	t.Run("a negative index is normalized without a branch", func(t *testing.T) {
		out := listing(t, "m.py", "def f(xs: list[float], i: int) -> float:\n    return xs[i]\n\nprint(f([1.0], -1))\n", 2)

		body := funcBody(out, "__main__.f")
		require.Contains(t, body, "array.get")
		require.Contains(t, body, "select")
		require.Contains(t, body, "local.tee")
	})

	t.Run("a len that bounds a loop stays an i32 and is not converted in the loop", func(t *testing.T) {
		out := listing(t, "m.py", "def f(xs: list[float]) -> float:\n    s = 0.0\n    for i in range(len(xs)):\n        s += xs[i]\n    return s\n\nprint(f([1.0]))\n", 2)

		body := funcBody(out, "__main__.f")
		require.NotContains(t, body, "ref.")
		require.NotContains(t, body, "select")
		require.NotContains(t, body, "i64.")
		require.NotContains(t, body, "to_i32")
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

func TestReferences(t *testing.T) {
	t.Run("every golden and reference parses and verifies", func(t *testing.T) {
		files, err := filepath.Glob("testdata/*.mvm")
		require.NoError(t, err)
		require.NotEmpty(t, files)
		for _, file := range files {
			parseMVM(t, file, readFile(t, filepath.Base(file)))
		}
	})

	t.Run("a reference prints what CPython 3.14 prints", func(t *testing.T) {
		for _, k := range kernels {
			p := referenceKernel(t, k.name)

			got := output(t, p)

			require.Equal(t, recordedKernel(t, k.name), got+"exit: 0\n", k.name)
		}
	})

	t.Run("spry's O0 and O2 programs print what CPython 3.14 prints", func(t *testing.T) {
		for _, k := range kernels {
			for _, level := range levels {
				got := output(t, compileKernel(t, k.name, level))

				require.Equal(t, recordedKernel(t, k.name), got+"exit: 0\n", "%s at O%d", k.name, level)
			}
		}
	})
}

func TestReferenceStructure(t *testing.T) {
	for _, k := range kernels {
		t.Run(k.name, func(t *testing.T) {
			o2 := hotLoop(t, parseMVM(t, k.name+".O2.mvm", readFile(t, k.name+".O2.mvm")), k.fn, k.whole)
			ref := hotLoop(t, parseMVM(t, k.name+".mvm", readFile(t, k.name+".mvm")), k.fn, k.whole)

			t.Logf("%s: loop of %d instructions in spry O2, %d in the reference; spry/reference by opcode: %s",
				k.name, len(o2), len(ref), o2.diff(ref))
			for _, prefix := range k.forbid {
				for _, op := range o2 {
					require.NotContains(t, op, prefix, "spry O2 loop of %s: %s", k.name, op)
				}
				for _, op := range ref {
					require.NotContains(t, op, prefix, "reference loop of %s: %s", k.name, op)
				}
			}
		})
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
	var out, exitOut bytes.Buffer
	vm, err := interp.New(p, interp.WithStdout(&out), interp.WithStderr(&exitOut), interp.WithSource(func(string) ([]byte, bool) { return []byte(src), true }))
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
		return out.String(), exitOut.String(), exit.Code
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

// compileKernel is the O-level program of testdata/<name>.py.
func compileKernel(tb testing.TB, name string, level int) *interp.Program {
	tb.Helper()
	p, err := compiler.Compile(optimized(tb, name+".py", readFile(tb, name+".py"), level), compiler.WithLevel(level))
	require.NoError(tb, err)
	return p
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

// referenceKernel is the linked reference program of testdata/<name>.mvm.
func referenceKernel(tb testing.TB, name string) *interp.Program {
	tb.Helper()
	return referenceProgram(tb, parseMVM(tb, name+".mvm", readFile(tb, name+".mvm")), name+".py")
}

// parseMVM parses and verifies minivm text, comments included.
func parseMVM(tb testing.TB, name, text string) *program.Program {
	tb.Helper()
	p, err := program.Parse(strings.NewReader(text))
	require.NoError(tb, err, name)
	require.NoError(tb, program.Verify(p), name)
	return p
}

// referenceProgram links a parsed reference program as spry's output is
// linked: a function constant named like a host function of builtins, whose
// body is the placeholder, is an import; every other function constant is a
// function of module __main__.
func referenceProgram(tb testing.TB, code *program.Program, file string) *interp.Program {
	tb.Helper()
	rt := builtins.NewRuntime(nil)
	funcs := []interp.Func{{Const: -1, Name: "<module>", QualName: "<module>", Module: "__main__", File: file}}
	var imports []interp.Import
	for i, c := range code.Constants {
		fn, ok := c.(*vmtypes.Function)
		if !ok {
			continue
		}
		dot := strings.LastIndexByte(fn.Name, '.')
		if dot < 0 {
			continue
		}
		module, name := fn.Name[:dot], fn.Name[dot+1:]
		if ext, ok := rt.Lookup(module, name); ok {
			imports = append(imports, interp.Import{Const: i, Module: module, Name: name, Type: ext.Signature})
			continue
		}
		funcs = append(funcs, interp.Func{Const: i, Name: name, QualName: name, Module: module, File: file})
	}
	p, err := interp.NewProgram(code, funcs, nil, nil, imports, nil)
	require.NoError(tb, err)
	return p
}

// printed is the Program.Print text of p.
func printed(tb testing.TB, p *interp.Program) string {
	tb.Helper()
	var out bytes.Buffer
	require.NoError(tb, p.Print(&out))
	return out.String()
}

// output runs p once and returns what it printed.
func output(tb testing.TB, p *interp.Program, opts ...interp.Option) string {
	tb.Helper()
	var out bytes.Buffer
	vm, err := interp.New(p, append(opts, interp.WithStdout(&out))...)
	require.NoError(tb, err)
	defer vm.Close()
	require.NoError(tb, vm.Run(context.Background()))
	return out.String()
}

// recordedKernel is the CPython-recorded output of testdata/<name>.py in the
// .expected form.
func recordedKernel(tb testing.TB, name string) string {
	tb.Helper()
	return readFile(tb, name+".expected")
}

// readFile is the text of a testdata file.
func readFile(tb testing.TB, name string) string {
	tb.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(tb, err)
	return string(b)
}

// hotLoop is the opcodes of the loop of the function named name in code: the
// instructions from the target of its first back edge to the last back edge to
// that target, or the whole function when whole is set. The slow paths that
// spry and a reference place after the loop are outside it.
func hotLoop(tb testing.TB, code *program.Program, name string, whole bool) opcodes {
	tb.Helper()
	var fn *vmtypes.Function
	for _, c := range code.Constants {
		if f, ok := c.(*vmtypes.Function); ok && f.Name == name {
			fn = f
		}
	}
	require.NotNil(tb, fn, name)
	type line struct {
		ip int
		op string
	}
	var lines []line
	start, end := -1, -1
	for _, text := range strings.Split(instr.Format(fn.Code), "\n") {
		if m := branchLine.FindStringSubmatch(text); m != nil {
			ip, _ := strconv.Atoi(m[1])
			target, _ := strconv.Atoi(m[3])
			if target <= ip && start < 0 {
				start, end = target, ip
			} else if target == start && ip > end {
				end = ip
			}
		}
		if m := ipLine.FindStringSubmatch(text); m != nil {
			ip, _ := strconv.Atoi(m[1])
			fields := strings.Fields(text[len(m[0]):])
			lines = append(lines, line{ip, fields[0]})
		}
	}
	if whole {
		start, end = 0, 1<<30
	}
	require.GreaterOrEqual(tb, start, 0, "%s has no loop", name)
	var out opcodes
	for _, l := range lines {
		if l.ip >= start && l.ip <= end {
			out = append(out, l.op)
		}
	}
	return out
}

func TestCompileExports(t *testing.T) {
	const src = `
def total(n: int, step: int) -> int:
    s = 0
    for i in range(n):
        s += i * step
    return s

def ratio(x: float, flag: bool, name: str) -> float:
    return x

def hidden(xs: list[int]) -> int:
    return 0

def used(x: int) -> int:
    return x

print(used(1))
`
	compile := func(t *testing.T, opts []types.Option, level int) *interp.Program {
		t.Helper()
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "m.py", strings.NewReader(src))
		require.NoError(t, err)
		mod, info, err := types.Check(fset, "m.py", file, opts...)
		require.NoError(t, err)
		prog, err := ssa.Build(fset, mod, info)
		require.NoError(t, err)
		require.NoError(t, optimize.Run(prog, level, optimize.WithVerify()))
		p, err := compiler.Compile(prog, compiler.WithLevel(level))
		require.NoError(t, err)
		return p
	}

	for _, level := range []int{0, 1, 2, 3} {
		t.Run("exports the declared signature that survives minivm at level "+strconv.Itoa(level), func(t *testing.T) {
			p := compile(t, []types.Option{types.WithExports()}, level)

			var got []string
			for _, e := range p.Exports {
				got = append(got, e.Module+"."+e.Name+" "+e.Type.String())
				require.Equal(t, e.Name, p.Funcs[funcIndex(t, p, e.Const)].QualName)
			}
			require.Equal(t, []string{
				"__main__.total func(int,int) -> int",
				"__main__.ratio func(f64,i1,str) -> f64",
				"__main__.used func(int) -> int",
			}, got)
		})
	}

	t.Run("emits no export without the option", func(t *testing.T) {
		p := compile(t, nil, 2)

		require.Empty(t, p.Exports)
		require.NotContains(t, printedProgram(t, p), "total")
	})

	t.Run("leaves the code of the program unchanged", func(t *testing.T) {
		with := compile(t, []types.Option{types.WithExports()}, 2)
		without := compile(t, nil, 2)

		require.Equal(t, funcBody(printedProgram(t, without), "__main__.used"), funcBody(printedProgram(t, with), "__main__.used"))
	})
}

func funcIndex(t *testing.T, p *interp.Program, c int) int {
	t.Helper()
	for i, f := range p.Funcs {
		if f.Const == c {
			return i
		}
	}
	require.FailNow(t, "no function for the constant")
	return -1
}

func printedProgram(t *testing.T, p *interp.Program) string {
	t.Helper()
	var out bytes.Buffer
	require.NoError(t, p.Print(&out))
	return out.String()
}
