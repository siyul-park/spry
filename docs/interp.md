# Interp: Runtime and Embedding

Package: `interp` (imports `builtins`, `token` and minivm). It is spry's runtime: the program artifact the compiler produces, linking, execution, exceptions and tracebacks, values seen from Go, and monitoring. It plays the roles of CPython's code objects, `Py_RunMain`, `PyErr_Print`, `traceback` and `sys.monitoring`. Files that also import minivm's `interp` alias it `vminterp`.

Status: planned for P3 (docs/roadmap.md). Decisions: ADR 0013 (model), ADR 0014 (source map), ADR 0016 (module ABI), ADR 0017 (monitoring).

## Program

```go
type Program struct {
	Funcs   []Func           // one per function constant (ADR 0014)
	Sources []Source         // source map, indexed by source ID - 1 (ADR 0014)
	Classes []builtins.Class // class descriptors, indexed by class id
	Imports []Import         // placeholder constants bound at link time
	Exports []Export         // functions callable by name
	// the minivm program is unexported
}

func NewProgram(code *program.Program, funcs []Func, sources []Source, classes []builtins.Class, imports []Import, exports []Export) (*Program, error)
func (p *Program) Position(fn, ip int) (Func, Source, bool)
func (p *Program) Print(w io.Writer) error // -X spry.dump=asm
```

`NewProgram` is how `compiler` builds the artifact and the only exported signature with a minivm type; it belongs to the compiler boundary, not to the embedding API. It validates that every import and export names a function constant of the declared type and that every source ID in the program's positions names a `Source`. `Func`, `Source`, `Local`, `Label` and `Trap` are defined in ADR 0014; `Import` and `Export` carry `Const`, `Module`, `Name` and `builtins.Signature`.

## Interpreter

```go
func New(p *Program, opts ...Option) (*Interpreter, error)

func WithStdin(r io.Reader) Option
func WithStdout(w io.Writer) Option
func WithStderr(w io.Writer) Option
func WithArgs(args []string) Option // sys.argv
func WithEnv(env []string) Option   // os.environ
func WithModule(m *Module) Option   // import provider (ADR 0016)
func WithMonitor(m Monitor) Option  // PEP 669 events (ADR 0017)
func WithFuel(n uint64) Option

func (i *Interpreter) Run(ctx context.Context) error
func (i *Interpreter) Call(ctx context.Context, name string, args ...any) (any, error)
func (i *Interpreter) Close() error
```

- `New` links the imports (the `builtins` provider first, then each `WithModule`), sets minivm's frame and stack limits for CPython's recursion limit, and creates the minivm interpreter. A missing or mistyped import is `ErrLink`.
- `Run` executes `__main__` inside the entry trampoline (ADR 0013) and returns nil, `*Exit` or `*Exception`. Other errors (fuel exhausted, context cancelled, heap limit) are returned wrapped, with their minivm sentinel preserved.
- `Call` calls an export by `module.qualname` with Go values (below) and returns the result. It must not be called while `Run` is active on another goroutine; an `Interpreter` is owned by one goroutine, like minivm's.
- `Close` releases the minivm interpreter and all handles not yet released.

## Errors

```go
type Exception struct {
	Class     string  // qualified class name, e.g. "ZeroDivisionError"
	Message   string  // str(exc)
	Traceback []Frame // outermost first, as traceback.py prints
	Cause     *Exception // __cause__ or __context__ chain
}
type Exit struct{ Code int } // SystemExit, already reduced as CPython does
type Frame struct {
	File, Name string // co_filename, co_qualname
	Pos, End   token.Position
}

var ErrLink error
```

`(*Exception).Format(w)` writes what CPython's default `sys.excepthook` writes: the chained exceptions with `During handling of the above exception, another exception occurred:` or `The above exception was the direct cause of the following exception:`, `Traceback (most recent call last):`, one `File "...", line N, in name` entry per frame with the source line and the PEP 657 caret line (omitted when the range covers the whole line, as CPython does), and `Class: message`. `cli` prints it to stderr and exits 1.

## Values From Go

Go code never sees minivm types (ADR 0013).

| Python | Go |
|---|---|
| `int` | `int64` when it fits, else `*big.Int`; arguments may be any Go integer type |
| `float` | `float64` |
| `bool` | `bool` |
| `str` | `string` |
| `bytes` | `[]byte` (copied) |
| `None` | `nil` |
| `tuple` | `builtins.Tuple` (copied) |
| `list`, `dict`, `set` | `*List`, `*Dict`, `*Set` handles |
| class instance | `*Object` handle |
| exception | `*Exception` (copied) |

A handle holds the interpreter and one reference. It exposes Python-level operations (`Len`, `Get`, `Set`, `Append`, `Items`, `Attr`, ...) and must be released with `Release` (or at `Close`). Handles are only valid on the interpreter that made them.

## Modules

```go
func NewHostModule(name string, funcs map[string]any) (*Module, error)
```

A host module provides functions for a `.pyi` stub of the same module name (ADR 0016). Each function is a Go func with the value types above; a `context.Context` first parameter receives the run context and a trailing `error` result raises (a `*Exception` value keeps its class; any other error becomes `RuntimeError`). Foreign minivm functions bound by `FunctionType` use the same `Module` type.

## Monitoring

```go
type Event int // PY_START, PY_RESUME, PY_RETURN, PY_YIELD, PY_UNWIND, CALL, C_RETURN, C_RAISE, LINE, RAISE, RERAISE, EXCEPTION_HANDLED

type Monitor interface {
	Notify(ev Event, code Code, offset, line int, arg any)
}
type Code struct{ File, Name, QualName string; Line int }
```

Events fire only for programs compiled with `compiler.WithInstrument` (ADR 0017). `cli` implements `-m cProfile`, `-m profile` and `-m trace` as monitors; `-m pdb` compiles without bytecode optimization and uses minivm's hook at `WithTick(1)`.

## Related

- docs/compiler.md, docs/architecture.md, docs/cli.md
- ADR 0013, 0014, 0016, 0017
