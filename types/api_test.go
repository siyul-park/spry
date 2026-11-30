package types_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/ast"
	"github.com/siyul-park/spry/internal/cpython"
	"github.com/siyul-park/spry/internal/cpython/corpus"
	"github.com/siyul-park/spry/parser"
	"github.com/siyul-park/spry/scanner"
	"github.com/siyul-park/spry/token"
	"github.com/siyul-park/spry/types"
)

type stubEntry struct {
	typ  types.Type
	text string
}

type checked struct {
	fset *token.FileSet
	file *ast.Module
	mod  *types.Module
	info *types.Info
	err  error
}

type anyWalker struct {
	t    *testing.T
	mod  *types.Module
	seen map[any]bool
	anys int
}

type probeAlt map[string]string

type probeSite struct {
	start, end int
	id         int
	pos        token.Position
	spec       []probeAlt
}

type probeReply struct {
	Original     string `json:"original"`
	Instrumented string `json:"instrumented"`
	Timeout      bool   `json:"timeout"`
	Probes       int    `json:"probes"`
	Unresolved   int    `json:"unresolved"`
	Failures     []struct {
		ID       int        `json:"id"`
		Expected []probeAlt `json:"expected"`
		Actual   string     `json:"actual"`
	} `json:"failures"`
}

const sharedStubSource = `
import math
import sys
import typing
from typing import Any, Callable

def f(x: Any, ys: list[Any], g: Callable[[Any], Any]) -> Any:
    return math.floor(x) + len(ys) + sys.maxsize

xs: list[Any] = [1, "a"]
d: dict[str, Any] = {"k": xs}
n = f(1, xs, lambda a: a)
t: typing.Optional[Any] = None
print(sorted(xs), str(n), d.get("k"))
`

const canonicalAnySource = `
from typing import Any, Callable, TypeVar

T = TypeVar("T", bound=Any, default=Any)
Alias = list[Any]

class Box:
    item: Any
    items: list[Any]

    def get(self, key: Any) -> Any:
        return self.item.attr(key)

def explicit(x: Any, ys: list[Any], f: Callable[[Any], Any]) -> Any:
    local: Any = x
    return local.field

def provenance(x: Any):
    return x.field

def generic(v: T) -> T:
    return v

g: Any = 1
r = provenance(g)
b = Box()
n = explicit(g, [g], lambda a: a)
`

// minProbes is the number of probes the corpus must reach, so that a broken
// rewriter cannot pass without checking anything.
const minProbes = 10000

// probeBuiltins are the builtin classes whose instances isinstance checks
// soundly. The specs are strict: int excludes bool, because spry represents
// them differently. The one leniency is float, which also accepts an int:
// a float annotation promotes an int (x: float = 1) and spry then keeps 1.0
// where CPython keeps 1, a known divergence the probes do not report.
var probeBuiltins = map[string]bool{
	"int": true, "float": true, "bool": true, "str": true, "bytes": true,
	"NoneType": true, "list": true, "dict": true, "set": true,
	"frozenset": true, "tuple": true,
}

// checkCompile parses the case as CPython's compile does and runs Check on
// the tree. Single-mode bodies are checked as a module body: CPython applies
// the same symbol table and code generator checks to both modes.
func checkCompile(c corpus.Case) error {
	fset := token.NewFileSet()
	var body []ast.Stmt
	switch c.Mode {
	case "single":
		tree, err := parser.ParseInteractive(fset, "<case>", strings.NewReader(c.Src))
		if err != nil {
			return err
		}
		body = tree.Body
	default:
		tree, err := parser.ParseFile(fset, "<case>", strings.NewReader(c.Src))
		if err != nil {
			return err
		}
		body = tree.Body
	}
	_, _, err := types.Check(fset, "<case>", &ast.Module{Body: body})
	return err
}

func compileError(c corpus.Case, err error) error {
	var list scanner.ErrorList
	if !errors.As(err, &list) || len(list) == 0 {
		if c.Expect.Error == nil {
			return nil
		}
		return fmt.Errorf("accepted; CPython: %s", c.Expect.Error.Msg)
	}
	e := list[0]
	if c.Expect.Error == nil {
		return fmt.Errorf("rejected: %s", e.Msg)
	}
	want := c.Expect.Error
	text := []byte(strings.ReplaceAll(c.Src, "\r\n", "\n"))
	offset, end := charColumn(text, e.Pos), charColumn(text, e.End)-1
	switch {
	case e.Msg != want.Msg:
		return fmt.Errorf("message %q, want %q", e.Msg, want.Msg)
	case e.Pos.Line != want.Lineno || offset != want.Offset:
		return fmt.Errorf("%q: position (%d, %d), want (%d, %d)", e.Msg, e.Pos.Line, offset, want.Lineno, want.Offset)
	case e.End.Line != want.EndLineno || end != want.EndOffset:
		return fmt.Errorf("%q: end (%d, %d), want (%d, %d)", e.Msg, e.End.Line, end, want.EndLineno, want.EndOffset)
	}
	return nil
}

func charColumn(src []byte, p token.Position) int {
	if p.Column == 0 {
		return 0
	}
	end := min(p.Offset, len(src))
	return utf8.RuneCount(bytes.Clone(src[p.Offset-(p.Column-1):end])) + 1 + p.Offset - end
}

// withoutSubsetErrors drops the diagnostics of the subset (TYP110, TYP112,
// TYP150) from err: the tests of the type system build classes the checker
// does not compile.
func withoutSubsetErrors(err error) error {
	var list types.ErrorList
	if !errors.As(err, &list) {
		return err
	}
	var rest types.ErrorList
	for _, e := range list {
		if !slices.Contains([]string{"TYP110", "TYP112", "TYP150"}, e.Code) {
			rest = append(rest, e)
		}
	}
	return rest.Err()
}

func stubSnapshot(mod *types.Module) map[string]stubEntry {
	out := map[string]stubEntry{}
	var scope func(prefix string, s *types.Scope, depth int)
	scope = func(prefix string, s *types.Scope, depth int) {
		for _, name := range s.Names() {
			o := s.Lookup(name)
			key := prefix + name
			if _, dup := out[key]; dup {
				continue
			}
			if t := o.Type(); t != nil && !reflect.ValueOf(t).IsNil() {
				out[key] = stubEntry{o.Type(), o.Type().String()}
			}
			if depth == 0 {
				continue
			}
			if _, ok := o.(*types.TypeName); ok {
				if n, ok := o.Type().(*types.Named); ok && n.Origin() == n {
					if c, ok := n.Underlying().(*types.Class); ok && c != nil {
						scope(key+".", c.Members(), depth-1)
					}
				}
			}
		}
	}
	scope("builtins.", types.Universe, 1)
	for _, name := range []string{"math", "typing", "sys"} {
		if mn, ok := mod.Scope().Lookup(name).(*types.ModuleName); ok && mn.Imported() != nil {
			scope(name+".", mn.Imported().Scope(), 1)
		}
	}
	return out
}

// normalizeSource returns src as the parser reads it: positions count the
// bytes of the text without a byte order mark and with every newline as \n.
func normalizeSource(src string) string {
	src = strings.TrimPrefix(src, "\ufeff")
	return strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(src)
}

// probeSites lists the expressions of the main module to probe, outermost
// first, with the isinstance spec of the type inferred for each.
func probeSites(fset *token.FileSet, mod *ast.Module, main *types.Module, info *types.Info) []probeSite {
	skip := map[ast.Node]bool{}
	skipTree := func(n ast.Node) {
		if n == nil {
			return
		}
		ast.Inspect(n, func(c ast.Node) bool {
			if c != nil {
				skip[c] = true
			}
			return true
		})
	}
	var sites []probeSite
	seen := map[[2]int]bool{}
	ast.Inspect(mod, func(n ast.Node) bool {
		switch n := n.(type) {
		case nil:
			return true
		case *ast.JoinedStr, *ast.TemplateStr:
			// Spans inside f-strings are not source spans of the expression.
			return false
		case *ast.Arg:
			// Annotations are not evaluated values.
			return false
		case *ast.FunctionDef:
			skipTree(n.Returns)
			skipTypeParams(skipTree, n.TypeParams)
		case *ast.AsyncFunctionDef:
			skipTree(n.Returns)
			skipTypeParams(skipTree, n.TypeParams)
		case *ast.ClassDef:
			skipTypeParams(skipTree, n.TypeParams)
		case *ast.TypeAlias:
			return false
		case *ast.AnnAssign:
			skipTree(n.Annotation)
		case *ast.ExprStmt:
			// Wrapping a docstring would change __doc__.
			if c, ok := n.Value.(*ast.Constant); ok {
				if _, isStr := c.Value.(ast.Str); isStr {
					skip[n.Value] = true
				}
			}
		case *ast.Call:
			// A zero-argument super() needs its callee untouched.
			skip[n.Func] = true
			// The checker types super() as the instance whose attributes it
			// resolves; at runtime it is a proxy object, not an instance.
			if name, ok := n.Func.(*ast.Name); ok && name.ID == "super" {
				skip[n] = true
			}
		case *ast.Subscript:
			if tup, ok := n.Slice.(*ast.Tuple); ok && slices.ContainsFunc(tup.Elts, isSliceOrStarred) {
				skip[n.Slice] = true
			}
		case *ast.MatchValue:
			// Patterns take no wrapped expression.
			skipTree(n.Value)
		case *ast.MatchClass:
			skipTree(n.Cls)
		case *ast.MatchMapping:
			for _, k := range n.Keys {
				skipTree(k)
			}
		}
		e, ok := n.(ast.Expr)
		if !ok || skip[n] || !probeable(e) {
			return true
		}
		tv, ok := info.Types[e]
		if !ok || !tv.IsValue() {
			return true
		}
		spec, ok := specOf(tv.Type, main)
		if !ok {
			return true
		}
		start, end := fset.Position(e.Pos()), fset.Position(e.End())
		key := [2]int{start.Offset, end.Offset}
		if seen[key] || end.Offset <= start.Offset {
			return true
		}
		seen[key] = true
		sites = append(sites, probeSite{start: start.Offset, end: end.Offset, id: len(sites), pos: start, spec: spec})
		return true
	})
	return sites
}

func skipTypeParams(skipTree func(ast.Node), ps []ast.TypeParam) {
	for _, p := range ps {
		skipTree(p)
	}
}

func isSliceOrStarred(e ast.Expr) bool {
	switch e.(type) {
	case *ast.Slice, *ast.Starred:
		return true
	}
	return false
}

// probeable reports whether wrapping e in a call keeps the program valid and
// means the same: a Store or Del context is a target, yield needs its own
// parentheses, a sole generator argument shares its span with the call's
// parentheses, a slice is not a value, and a starred operand is not an
// expression of its own.
func probeable(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.Name:
		return e.Ctx == ast.CtxLoad
	case *ast.Attribute:
		return e.Ctx == ast.CtxLoad
	case *ast.Subscript:
		return e.Ctx == ast.CtxLoad
	case *ast.List:
		return e.Ctx == ast.CtxLoad
	case *ast.Tuple:
		return e.Ctx == ast.CtxLoad
	case *ast.Starred, *ast.Yield, *ast.YieldFrom, *ast.GeneratorExp, *ast.Slice,
		*ast.FormattedValue, *ast.Interpolation, *ast.JoinedStr, *ast.TemplateStr:
		return false
	}
	return true
}

// specOf maps t to the classes an instance may have, or false when
// isinstance cannot check t soundly: Any, Never, type variables, callables,
// modules, functions, classes not declared at module level and literal
// detail beyond the class.
func specOf(t types.Type, main *types.Module) ([]probeAlt, bool) {
	switch t := types.Unalias(t).(type) {
	case *types.Named:
		obj := t.Obj()
		if m := obj.Module(); m == nil || m.Name() == "builtins" {
			if probeBuiltins[obj.Name()] {
				return []probeAlt{{"b": obj.Name()}}, true
			}
			return nil, false
		}
		cls, ok := t.Underlying().(*types.Class)
		if !ok || cls.Kind() != types.OrdinaryClass || obj.Module() != main ||
			obj.Parent() == nil || obj.Parent().Kind() != types.ModuleScope {
			return nil, false
		}
		return []probeAlt{{"c": obj.Name()}}, true
	case *types.Tuple:
		return []probeAlt{{"b": "tuple"}}, true
	case *types.Literal:
		switch t.Value().(type) {
		case ast.Int:
			return []probeAlt{{"b": "int"}}, true
		case ast.Bool:
			return []probeAlt{{"b": "bool"}}, true
		case ast.Str:
			return []probeAlt{{"b": "str"}}, true
		case ast.Bytes:
			return []probeAlt{{"b": "bytes"}}, true
		case ast.None:
			return []probeAlt{{"b": "NoneType"}}, true
		}
	case *types.Basic:
		if t.Kind() == types.LiteralString {
			return []probeAlt{{"b": "str"}}, true
		}
	case *types.Union:
		var out []probeAlt
		for i := range t.Len() {
			alts, ok := specOf(t.Term(i), main)
			if !ok {
				return nil, false
			}
			out = append(out, alts...)
		}
		return out, true
	}
	return nil, false
}

// instrument wraps each site of src as `__spry_probe__((expr), id)`. Inserts
// apply from one pass over sorted events: at one offset the closes come first,
// innermost first, then the opens, outermost first.
func instrument(src string, sites []probeSite) string {
	type event struct {
		off   int
		open  bool
		other int // the far end of the span, to order nested spans
		id    int
	}
	var events []event
	for _, s := range sites {
		events = append(events,
			event{off: s.start, open: true, other: s.end, id: s.id},
			event{off: s.end, other: s.start, id: s.id})
	}
	slices.SortFunc(events, func(a, b event) int {
		switch {
		case a.off != b.off:
			return a.off - b.off
		case a.open != b.open:
			if a.open {
				return 1
			}
			return -1
		default:
			return b.other - a.other
		}
	})
	var b strings.Builder
	last := 0
	for _, ev := range events {
		b.WriteString(src[last:ev.off])
		last = ev.off
		if ev.open {
			b.WriteString("__spry_probe__((")
		} else {
			fmt.Fprintf(&b, "), %d)", ev.id)
		}
	}
	b.WriteString(src[last:])
	return b.String()
}

func TestSite(t *testing.T) {
	c := check(t, "x = 1\n")
	stmt := c.file.Body[0]

	site := types.Site{Node: stmt, Kind: types.SiteTruth}

	require.Equal(t, stmt.Pos(), site.Pos())
	require.Equal(t, stmt.End(), site.End())
}

func TestWithExports(t *testing.T) {
	names := func(c *checked) []string {
		var out []string
		for _, e := range c.info.Exports {
			out = append(out, e.Func.FullName())
		}
		return out
	}

	t.Run("exports an uncalled annotated function", func(t *testing.T) {
		c := mustCheck(t, "def f(x: int) -> int:\n    return x + 1\n", types.WithExports())

		require.Equal(t, []string{"f"}, names(c))
		e := c.info.Exports[0]
		require.Contains(t, c.info.Specs[e.Func], e.Spec)
		require.Equal(t, "int", e.Spec.Signature.Result().String())
	})

	t.Run("builds nothing without the option", func(t *testing.T) {
		c := mustCheck(t, "def f(x: int) -> int:\n    return x + 1\n")

		require.Nil(t, c.info.Exports)
		require.Empty(t, c.info.Specs[c.mod.Scope().Lookup("f").(*types.Func)])
	})

	t.Run("infers a static result", func(t *testing.T) {
		c := mustCheck(t, "def f(x: float, y: bool, s: str):\n    return x * 2.0\n", types.WithExports())

		require.Equal(t, []string{"f"}, names(c))
		require.Equal(t, "float", c.info.Exports[0].Spec.Signature.Result().String())
	})

	t.Run("exports a function with defaults and a None result", func(t *testing.T) {
		c := mustCheck(t, "def f(x: int, y: int = 2) -> None:\n    pass\n", types.WithExports())

		require.Equal(t, []string{"f"}, names(c))
	})

	t.Run("shares the specialization of a call", func(t *testing.T) {
		c := mustCheck(t, "def f(x: int) -> int:\n    return x\nprint(f(1))\n", types.WithExports())

		require.Equal(t, []string{"f"}, names(c))
		require.Len(t, c.info.Specs[c.info.Exports[0].Func], 1)
	})

	t.Run("a declined function does not change inference", func(t *testing.T) {
		src := "X = 1\ndef f(a: int) -> list[int]:\n    global X\n    X = \"s\"\n    return []\nprint(X + 1)\n"

		c := mustCheck(t, src, types.WithExports())

		require.Empty(t, names(c))
		require.Equal(t, "int", c.mod.Scope().Lookup("X").Type().String())
	})

	t.Run("declines what a host cannot call", func(t *testing.T) {
		c := mustCheck(t, `
def deco(f):
    return f

def unannotated(x) -> int:
    return 1

def partly(x: int, y) -> int:
    return 1

def varargs(*xs: int) -> int:
    return 1

def kwargs(**kw: int) -> int:
    return 1

def keyword(x: int, *, y: int) -> int:
    return 1

def lists(x: list[int]) -> int:
    return 1

def listresult(x: int) -> list[int]:
    return [x]

def generic[T](x: T) -> T:
    return x

def gen(x: int):
    yield x

def inferred_any(x: int):
    return [x]

@deco
def decorated(x: int) -> int:
    return x

class C:
    def method(self, x: int) -> int:
        return x

def outer(x: int) -> int:
    def inner(y: int) -> int:
        return y
    return inner(x)
`, types.WithExports())

		require.Equal(t, []string{"outer"}, names(c))
	})
}

// TestCheck runs the checks of Check: symbol tables, compile-stage syntax
// errors, the loader, annotation evaluation and the CPython corpus.
func TestCheck(t *testing.T) {
	t.Run("symtable", checkSymtable)
	t.Run("syntax errors", checkSyntaxErrors)
	t.Run("load", checkLoad)
	t.Run("annotations", checkAnnotations)
	t.Run("subset", checkSubset)
	t.Run("fallbacks", checkFallbacks)
	t.Run("rejections", checkRejections)
	t.Run("redefined name", checkRedefinedName)
	t.Run("class inheriting itself", checkClassInheritingItself)
	t.Run("self-containing list", checkSelfContainingList)
	t.Run("class subset", checkClassSubset)
	t.Run("canonical any", checkCanonicalAny)
	t.Run("shared stubs", checkSharedStubs)
	t.Run("corpus", checkCorpus)
}

// TestInfo runs programs under CPython with an isinstance probe around each
// expression whose inferred type Info.Types records and that isinstance can
// check; no probe may fail. Each program also runs uninstrumented, and the
// two runs must end alike so that a rewrite that kills the program cannot
// pass.
func TestInfo(t *testing.T) {
	t.Run("sites span byte offsets of the source", func(t *testing.T) {
		src := normalizeSource("\ufeff# \u00e9\r\nx = '\u00e9'\r\n\fy = [x]\r\n")
		fset := token.NewFileSet()
		mod, err := parser.ParseFile(fset, "/m.py", strings.NewReader(src))
		require.NoError(t, err)
		m, info, err := types.Check(fset, "/m.py", mod)
		require.NoError(t, err)
		var texts []string
		for _, s := range probeSites(fset, mod, m, info) {
			texts = append(texts, src[s.start:s.end])
		}
		require.Equal(t, []string{"'\u00e9'", "[x]", "x"}, texts)
		require.Equal(t,
			"# \u00e9\nx = __spry_probe__(('\u00e9'), 0)\n\fy = __spry_probe__(([__spry_probe__((x), 2)]), 1)\n",
			instrument(src, probeSites(fset, mod, m, info)))
	})

	python, err := cpython.Lookup()
	if err != nil {
		t.Skip("python 3.14 unavailable: ", err)
	}
	files, err := filepath.Glob("testdata/*.py")
	require.NoError(t, err)
	require.NoError(t, filepath.WalkDir("../conformance/testdata", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(path, ".py") {
			files = append(files, path)
		}
		return err
	}))
	require.NotEmpty(t, files)

	total := 0
	for _, file := range files {
		t.Run(filepath.ToSlash(strings.TrimPrefix(file, "../")), func(t *testing.T) {
			raw, err := os.ReadFile(file)
			require.NoError(t, err)
			src := []byte(normalizeSource(string(raw)))
			abs, err := filepath.Abs(file)
			require.NoError(t, err)
			fset := token.NewFileSet()
			mod, err := parser.ParseFile(fset, abs, strings.NewReader(string(src)))
			require.NoError(t, err)
			m, info, err := types.Check(fset, abs, mod, types.WithFS(os.DirFS(filepath.Dir(abs)), filepath.Dir(abs)))
			require.NoError(t, err)
			sites := probeSites(fset, mod, m, info)
			if len(sites) == 0 {
				t.Skip("no probe site")
			}
			specs := map[string][]probeAlt{}
			for _, s := range sites {
				specs[fmt.Sprint(s.id)] = s.spec
			}
			req, err := json.Marshal(map[string]any{
				"filename": abs, "dir": filepath.Dir(abs), "original": string(src),
				"source": instrument(string(src), sites), "specs": specs, "timeout": 20,
			})
			require.NoError(t, err)
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			res, err := cpython.RunDriver(ctx, python, "probe.py", req)
			require.NoError(t, err)
			var reply probeReply
			require.NoError(t, json.Unmarshal([]byte(res.Stdout), &reply))
			require.False(t, reply.Timeout, "the program timed out")
			require.Equal(t, reply.Original, reply.Instrumented, "the instrumented program ended differently")
			require.Zero(t, reply.Unresolved, "a class spec did not resolve")
			require.Positive(t, reply.Probes, "no probe was reached")
			total += reply.Probes
			for _, f := range reply.Failures {
				s := sites[f.ID]
				text := string(src[s.start:s.end])
				t.Errorf("%s:%d:%d: %s inferred as %v but is %s", file, s.pos.Line, s.pos.Column, text, f.Expected, f.Actual)
			}
		})
	}
	t.Logf("%d probes reached", total)
	require.GreaterOrEqual(t, total, minProbes, "the corpus must exercise enough probes")
}

// checkCanonicalAny checks that no public value exposes the Any that the
// checker uses to remember an explicit annotation: every Any reachable from
// the declared objects and the facts is Typ[Any] itself.
func checkCanonicalAny(t *testing.T) {
	c := check(t, canonicalAnySource)
	w := &anyWalker{t: t, mod: c.mod, seen: map[any]bool{}}
	w.scope(c.mod.Scope())
	for _, tv := range c.info.Types {
		w.typ("expression", tv.Type)
	}
	for _, o := range c.info.Defs {
		w.object(o)
	}
	for _, o := range c.info.Uses {
		w.object(o)
	}
	for f, specs := range c.info.Specs {
		w.object(f)
		for _, s := range specs {
			if s.Signature != nil {
				w.typ("spec signature", s.Signature)
			}
			for v, vt := range s.Vars {
				w.object(v)
				w.typ("spec var", vt)
			}
			for _, tv := range s.Types {
				w.typ("spec expression", tv.Type)
			}
			for _, vt := range s.Cells {
				w.typ("spec cell", vt)
			}
			for i := range s.TypeArgs.Len() {
				w.typ("spec type argument", s.TypeArgs.At(i))
			}
		}
	}
	require.NotZero(t, w.anys, "the program must reach some Any")
}

func checkSharedStubs(t *testing.T) {
	t.Run("second check sees identical stub types", func(t *testing.T) {
		first := mustCheck(t, sharedStubSource)
		before := stubSnapshot(first.mod)
		require.NotEmpty(t, before)
		second := mustCheck(t, sharedStubSource)
		after := stubSnapshot(second.mod)
		require.Equal(t, len(before), len(after))
		for k, b := range before {
			require.Same(t, b.typ, after[k].typ, k)
			require.Equal(t, b.text, after[k].text, k)
		}
	})
	t.Run("concurrent checks", func(t *testing.T) {
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				fset := token.NewFileSet()
				file, err := parser.ParseFile(fset, "/app/main.py", strings.NewReader(sharedStubSource))
				if err != nil {
					t.Error(err)
					return
				}
				_, _, err = types.Check(fset, "/app/main.py", file)
				if err != nil {
					t.Error(err)
				}
			}()
		}
		wg.Wait()
	})
}

func checkCorpus(t *testing.T) {
	xfail, err := corpus.LoadXFail("testdata/cpython/xfail.txt")
	require.NoError(t, err)
	for _, manifest := range []string{"snippets.jsonl", "syntax.jsonl"} {
		cases, err := corpus.Load("../parser/testdata/cpython/" + manifest)
		require.NoError(t, err)
		for _, c := range cases {
			if c.Mode != "exec" && c.Mode != "single" {
				continue
			}
			if c.Expect.Error != nil && c.Expect.Stage != "compile" || c.ID == "test_source_encoding/call/0001" {
				continue
			}
			t.Run(c.ID, func(t *testing.T) {
				xfail.Check(t, c.ID, compileError(c, checkCompile(c)))
			})
		}
	}
}

func mustCheck(t *testing.T, src string, opts ...types.Option) *checked {
	t.Helper()
	c := check(t, src, opts...)
	require.NoError(t, withoutSubsetErrors(c.err))
	return c
}

func check(t *testing.T, src string, opts ...types.Option) *checked {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "/app/main.py", strings.NewReader(src))
	require.NoError(t, err)
	mod, info, err := types.Check(fset, "/app/main.py", file, opts...)
	return &checked{fset: fset, file: file, mod: mod, info: info, err: err}
}

// node returns the first node named name in the tree: a function, class,
// lambda, "listcomp" or "genexpr".
func (c *checked) node(t *testing.T, name string) ast.Node {
	t.Helper()
	var found ast.Node
	ast.Inspect(c.file, func(n ast.Node) bool {
		if found != nil {
			return false
		}
		switch n := n.(type) {
		case *ast.FunctionDef:
			if n.Name == name {
				found = n
			}
		case *ast.AsyncFunctionDef:
			if n.Name == name {
				found = n
			}
		case *ast.ClassDef:
			if n.Name == name {
				found = n
			}
		case *ast.Lambda:
			if name == "lambda" {
				found = n
			}
		case *ast.ListComp:
			if name == "listcomp" {
				found = n
			}
		case *ast.GeneratorExp:
			if name == "genexpr" {
				found = n
			}
		}
		return true
	})
	require.NotNil(t, found, "no %s in the tree", name)
	return found
}

// scope returns the scope of the first node named name in the tree.
func (c *checked) scope(t *testing.T, name string) *types.Scope {
	t.Helper()
	s := c.info.Scopes[c.node(t, name)]
	require.NotNil(t, s, "no scope for %s", name)
	return s
}

func (c *checked) typeOf(t *testing.T, name string) types.Type {
	t.Helper()
	obj := c.mod.Scope().Lookup(name)
	require.NotNil(t, obj, "%s is not declared", name)
	return obj.Type()
}

func syntaxError(t *testing.T, err error) *scanner.Error {
	t.Helper()
	var list scanner.ErrorList
	require.True(t, errors.As(err, &list), "error %v is not a scanner.ErrorList", err)
	return list[0]
}

func (w *anyWalker) scope(s *types.Scope) {
	if s == nil || w.seen[s] {
		return
	}
	w.seen[s] = true
	for _, name := range s.Names() {
		w.object(s.Lookup(name))
	}
}

func (w *anyWalker) object(o types.Object) {
	if o == nil || w.seen[o] {
		return
	}
	w.seen[o] = true
	w.typ(o.Name(), o.Type())
	switch o := o.(type) {
	case *types.Func:
		if sig := o.Signature(); sig != nil {
			w.typ(o.Name()+" signature", sig)
		}
	case *types.Var:
		if v := o.Origin(); v != o {
			w.object(v)
		}
	}
}

func (w *anyWalker) typ(what string, t types.Type) {
	switch t := t.(type) {
	case nil:
		return
	case *types.Basic:
		if t.Kind() == types.Any {
			w.anys++
			require.Same(w.t, types.Typ[types.Any], t, "%s exposes a provenance Any", what)
		}
		return
	}
	if w.seen[t] {
		return
	}
	w.seen[t] = true
	switch t := t.(type) {
	case *types.Alias:
		w.typ(what, t.Rhs())
		w.list(what, t.TypeArgs())
	case *types.Named:
		w.list(what, t.TypeArgs())
		if t.Obj().Module() == w.mod {
			w.typ(what, t.Underlying())
		}
	case *types.Class:
		for _, b := range t.Bases() {
			w.typ(what+" base", b)
		}
		for _, f := range t.Fields() {
			w.object(f)
		}
		w.scope(t.Members())
	case *types.Union:
		for i := range t.Len() {
			w.typ(what, t.Term(i))
		}
	case *types.Tuple:
		for i := range t.Len() {
			w.object(t.At(i))
		}
	case *types.Signature:
		w.typ(what+" params", t.Params())
		w.typ(what+" result", t.Result())
		for i := range t.TypeParams().Len() {
			w.typ(what, t.TypeParams().At(i))
		}
	case *types.Overload:
		for i := range t.Len() {
			w.typ(what, t.At(i))
		}
	case *types.Meta:
		w.typ(what, t.Elem())
	case *types.Guard:
		w.typ(what, t.Type())
	case *types.TypeParam:
		w.typ(what+" bound", t.Bound())
		w.typ(what+" default", t.Default())
		for _, c := range t.Constraints() {
			w.typ(what+" constraint", c)
		}
	}
}

func (w *anyWalker) list(what string, l *types.TypeList) {
	for i := range l.Len() {
		w.typ(what, l.At(i))
	}
}
