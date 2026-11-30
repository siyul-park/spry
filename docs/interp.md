# Interp: Runtime and Embedding

Package: `interp` (imports `builtins`, `token` and minivm). It is spry's runtime: the program artifact the compiler produces, linking, execution, exceptions and tracebacks, values seen from Go, and monitoring. It plays the roles of CPython's code objects, `Py_RunMain`, `PyErr_Print`, `traceback` and `sys.monitoring`. Files that also import minivm's `interp` alias it `vminterp`.

Status: P3 (docs/roadmap.md). Implemented: Program, Interpreter (`New`, `Run`, `Call`, `Close`) and Errors. Planned: `WithModule`, `WithMonitor`, handles, `NewHostModule` and monitoring (the sections below say which). Decisions: ADR 0013 (model), ADR 0014 (source map), ADR 0016 (module ABI), ADR 0017 (monitoring).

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
func (p *Program) Print(w io.Writer) error // minivm text; -X spry.dump=asm

var ErrProgram error
```

`NewProgram` is how `compiler` builds the artifact and the only exported signature with a minivm type; it belongs to the compiler boundary, not to the embedding API. It retains `code` and does not copy it. It returns `ErrProgram` unless:

- every `Func.Const` is `-1` (the top-level code) or a function constant, and no constant is described twice;
- every `Source.Func` indexes `Funcs`, and every source ID in the positions of the top-level code and of every function constant is 0 or names a `Source`;
- every import and export names a function constant whose minivm `FunctionType` is `builtins.FunctionType` of its signature (a signature with a type that has no scalar mapping yet is rejected).

`Func`, `Source`, `Local`, `Label` and `Trap` are defined in ADR 0014 (`Trap` is a `uint8` enum, below); `Import` and `Export` carry `Const`, `Module`, `Name` and `Type builtins.Signature`.

`Position(fn, ip)` takes `fn`, an index into `Funcs` (not a heap address; `interp` maps heap addresses to indexes itself), and returns that `Func` whenever `fn` is valid, with the `Source` covering `ip` and whether there is one. A function whose positions do not cover `ip` gives `ok == false`.

`Print` writes the program as minivm text, the format `program.Parse` reads (the sections of `program.Program.String`): `.code` for the top-level code, `.constants` with each function's `name "module.qualname"` and `position ip=N source=M` lines (minivm docs/debugging.md, Source Positions), `.positions`, and the other sections. Spry's own annotations are `;` line comments: `; func module.qualname` before `.code`, and before an instruction, in this order, `; local slot name` lines (first instruction of a function, O0 only), `; @name` per SSA block that starts there (`Func.Labels`), minivm's own branch labels, and `; file:line` when the instruction begins a different source line from the previous one. `program.Parse` ignores `;` comments to the end of a line outside a quoted string.

```text
.constants
0000:	func() i32
	name "m.f"
	position ip=0 source=1
	; local 0 x
	; @entry
	; m.py:2
	0000:	i32.const 0x00000001
```

`Trap` values name the exception a VM trap at a source stands for, with CPython 3.14's text: `TrapZeroDivision` (`ZeroDivisionError: division by zero`), `TrapZeroPower` (`zero to a negative power`), `TrapListIndex`, `TrapListAssign`, `TrapTupleIndex`, `TrapStrIndex`, `TrapBytesIndex` (`IndexError` with `list index out of range`, `list assignment index out of range`, `tuple index out of range`, `string index out of range`, `index out of range`), `TrapPopEmpty` (`IndexError: pop from empty list`) and `TrapKey` (`KeyError`, no message). `TrapNone` is the zero value.

## Interpreter

Options that are passed through to minivm keep minivm's name and meaning (`WithFuel`, `WithProfiler`, `WithThreshold`, and later `WithTick` and `WithHeapLimit`); options with a Python meaning keep CPython's (`WithArgs` is `sys.argv`, `WithEnv` is `os.environ`).

```go
func New(p *Program, opts ...Option) (*Interpreter, error)

func WithStdin(r io.Reader) Option
func WithStdout(w io.Writer) Option
func WithStderr(w io.Writer) Option
func WithArgs(args []string) Option // sys.argv
func WithEnv(env []string) Option   // os.environ
func WithFuel(n uint64) Option      // 0 is unlimited
func WithThreshold(n int) Option    // minivm's JIT threshold: 0 automatic, n > 0 compile after n calls/back edges, n < 0 threaded only; default DefaultThreshold (-1 until minivm#400/#403 are fixed)
func WithProfiler(p *prof.Profiler) Option // minivm profiler: samples, JIT compiles, native entries and exits
func WithSource(read func(file string) ([]byte, bool)) Option // traceback source text

func WithModule(m *Module) Option   // planned: import provider (ADR 0016)
func WithMonitor(m Monitor) Option  // planned: PEP 669 events (ADR 0017)

func (i *Interpreter) Run(ctx context.Context) error
func (i *Interpreter) Call(ctx context.Context, name string, args ...any) (any, error)
func (i *Interpreter) Close() error
```

- `New` clones the minivm program, replaces the placeholder constant of each import with the host function that the `builtins` runtime provides for `module.name` (a later step adds `WithModule` providers after it), sets minivm's frame limit to `RecursionLimit` (1000, CPython's default; the top-level code is a frame) and its operand stack to 2^18 slots, creates the minivm interpreter, and maps the heap address of each function constant (`Const(i).Ref()`; address 0 is the top-level code) to its `Funcs` entry. A missing or mistyped import is `ErrLink` naming `module.name`; a nil program is `ErrProgram`. The `Program` is not modified, so several interpreters may share one. Defaults: stdin empty, stdout and stderr discard, no fuel limit, source text read from disk. `WithStdout` is the writer of `print`; `WithStderr` receives the text of `sys.exit("message")`. `WithArgs` and `WithEnv` are recorded for `sys` and `os` (not read yet).
- `Run` executes the top-level code and returns nil, `*Exit` or `*Exception`. Other errors (fuel exhausted, context cancelled, heap limit) are returned wrapped (`interp: run: ...`), with their minivm sentinel (`ErrFuelExhausted`, `ErrHeapExhausted`, the context's error) preserved for `errors.Is`. `Run` translates on the Go side (ADR 0013), from the error minivm returns when the exception escapes (below). The compiler may add the trampoline later without changing `Run`'s results.
- `Call` calls an export by `module.qualname` (`__main__.f`) with Go values (below) and returns the result; see Calls below. It must not be called while `Run` is active on another goroutine; an `Interpreter` is owned by one goroutine, like minivm's.
- `Close` releases the minivm interpreter (and, once handles exist, all handles not yet released). It is idempotent.

## Calls

```go
var ErrNotRun, ErrNoExport error
```

`Call` runs the guest function of an `Export` (ADR 0016) as the root of a minivm run, outside `Run`. The program must have been compiled from a checker run with `types.WithExports`.

- **Before `Run`.** A `Call` before a `Run` that returned nil is an error wrapping `ErrNotRun`: the top-level code defines the globals an export may read, as CPython's import does. A `Run` that ended in `*Exit` or `*Exception` does not count. An unknown name, or a function that is not exported, wraps `ErrNoExport` and names the function.
- **Arguments.** Every parameter is passed: `Call` does not apply defaults, so omitting a parameter that has one raises the missing-argument `TypeError` below. That is a `# spry-divergence`: CPython fills the default in, and says `takes from 1 to 2 positional arguments` where `Call` says `takes 2`. `int` takes any Go integer type or a `*big.Int`, `float` any Go float or integer (an integer too large for a float is `OverflowError: int too large to convert to float`), `bool` a `bool` and `str` a `string`. Anything else, or a wrong count, is an `*Exception` of class `TypeError` with CPython's text for the count (`f() takes 2 positional arguments but 3 were given`, `f() takes 1 positional argument but 2 were given`; too few: `f() missing 1 required positional argument: 'x'`, `f() missing 2 required positional arguments: 'a' and 'b'`, `f() missing 3 required positional arguments: 'a', 'b', and 'c'`, naming the parameters from the first one not given) and `f() argument 2: expected int, got str` for a type (`float`, `bool`, `str`, `bytes`, `NoneType`, `tuple`, or the Go type for a value with no Python type). `bool` is not accepted for `int`. `Export.Params` carries the parameter names.
- **Results.** `int64` or `*big.Int` (a fresh value), `float64`, `bool`, `string`, `nil` for `None`.
- **Failures.** A Python exception that escapes is the `*Exception` of `Run`, with its traceback (the frames of the function and what it called); `SystemExit` is `*Exit`; fuel, heap and context errors are wrapped as for `Run`. The interpreter can be called again after any of them.
- **Not yet.** An export whose parameters or result are `list`, `dict`, `set`, `bytes`, tuples or instances is not exported (ADR 0016); handles arrive with them. `bytes` is also not lowered by the compiler yet.

The arguments reach the function as words in globals that a one-call shim function reads: minivm's codec would box a small int as a heap cell, where an int word is an inline `i64`, so the shim is the only call the codec makes, and it passes no parameters. After the call the reference arguments are replaced (an int by the word 0, a str by a shared empty string), so a finished call retains none. Calling needs minivm's reflection-based function decoding (`Interpreter.Unmarshal` into a Go func); the public `Invoke` of minivm#405 would remove the shim and the globals.

The shim is one more frame, so a `Call` allows 998 Python frames where `Run` allows the `<module>` frame and 999 more. A `Call` made while a Python function runs (from a host function, such as the writer of `WithStdout`) nests on the same interpreter.

## Errors

```go
type Exception struct {
	Class     string     // qualified class name, e.g. "ZeroDivisionError"
	Message   string     // str(exc)
	Traceback []Frame    // outermost first, as traceback.py prints
	Cause     *Exception // __cause__ or __context__ chain
	Direct    bool       // Cause is __cause__ (`raise ... from`), not __context__
}
type Exit struct{ Code int } // SystemExit, already reduced as CPython does
type Frame struct {
	File, Name string // co_filename, co_qualname
	Pos, End   token.Position
	Line       string // text of line Pos.Line, empty when unavailable
}

var ErrLink error
```

`Exception.Error()` is `Class: Message` (`Class` alone when the message is empty); `Exit.Error()` is `exit status N`. The class name omits the module for `builtins` and `__main__` classes and is `module.Name` otherwise.

### Where an exception comes from

`Run` translates the error minivm returns, first match wins:

1. A `*builtins.Raise` (a host function raised a builtin by class and message): that class and message.
2. A `*builtins.Exception` (a host function raised an instance built by compiled code): the instance below; the reference it owns is released.
3. A thrown `*types.Error` with code at or above `ErrorCodeUserBase` (`raise`: `ERROR_NEW` of the instance with code `ErrorCodeUserBase` + class ID, then `THROW`): its payload is the instance below.
4. Frame or stack overflow: `RecursionError: maximum recursion depth exceeded`.
5. Any other VM trap (a negative minivm error code other than the host-error and uncaught codes): the `Trap` of the `Source` at the innermost frame's ip, as in the table under Program. A trap whose site records `TrapNone`, and every other error (a foreign code below `ErrorCodeUserBase`), is `RuntimeError` with minivm's message.

`*builtins.RaiseArgs` is a `Raise` with explicit `args` (the key of a `KeyError`). The same rules run inside compiled code through two host functions that `interp` registers (`bindExceptions`): `spry.exc.make(err) -> instance`, which the landing helper calls for an `Error` that carries no instance (rules 1, 2, 4 and 5 above, plus any other host error as `RuntimeError`), and `spry.exc.record(instance)`, which a raise caught in its own function calls to store the frames in `__traceback__`. Both keep the original `Error` in `__traceback__`, with the instance as its payload.

### Exception instances

An instance is a class struct (ADR 0013): field 0 is the class ID (`i32`), an index into `Program.Classes`; the other fields follow `Class.Fields` in order, so `Class.Fields[k]` is struct field `k+1`. The runtime reads these fields by name, all optional (a missing one reads as empty or None):

| Field | Type | Meaning |
|---|---|---|
| `args` | `tuple<any...>` | the arguments; `str(exc)` and `Exception.Message` derive from them as CPython's `BaseException_str` does (none: empty; one: its `str`; several: the tuple; `KeyError`: the `repr` of the only one) |
| `__cause__` | instance ref | becomes `Exception.Cause` with `Direct` |
| `__context__` | instance ref | used when there is no `__cause__` and `__suppress_context__` is false |
| `__suppress_context__` | `i1` | set by `raise ... from` |
| `__traceback__` | `any` | the `Error` the instance was caught with; its frames are the traceback of a chained exception |
| `code` | `any` | on `SystemExit` and its subclasses: the exit code |

A user `__str__` is used best-effort: the instance text hook of the runtime calls it only when the program was compiled with the method; otherwise `args` decides.

The chain is followed to depth 32, since Python code can make it cyclic; a chained exception's traceback is its `__traceback__` frames cut at the outermost frames it shares with its parent. `SystemExit` (the class or a subclass, found through `Class.Bases`) becomes `*Exit`: `code` None or absent is 0; a bool or an int that fits `int` is its value; a bigint is 1; anything else is printed with a newline to stderr, as `Py_RunMain` does, and is 1. The process exit status is `Code` reduced by the operating system (`cli`).

### Tracebacks

The frames are the escaped error's own: `types.Error.Frames` when it has them (those of its first raise), else `RuntimeError.Frames`. They are innermost first; `Traceback` is outermost first. Each frame's heap address selects its `Func` (a frame of a function with no `Funcs` entry is skipped); its ip is used as is for the innermost frame and as `ip - 1` for a caller (ADR 0014). `Frame.File` and `Name` are `Func.File` and `Func.QualName`; `Pos` and `End` come from the `Source`; `Line` is that line of `Source.Pos.Filename` (else `Func.File`) as `WithSource` reads it (default: the file on disk), with line breaks normalized and invalid UTF-8 replaced. A frame whose ip has no `Source` has zero positions and no `Line`.

### Format

`(*Exception).Format(w)` writes what CPython 3.14's default `sys.excepthook` writes (`Lib/traceback.py`): the chained exceptions first, each followed by a blank line, `The above exception was the direct cause of the following exception:` (`Direct`) or `During handling of the above exception, another exception occurred:` and a blank line; `Traceback (most recent call last):` when there are frames; one `File "...", line N, in name` entry per frame (`name` is `co_name`, the last component of `Frame.Name`: `g` for `f.<locals>.g`) (indented two spaces) with the source line indented by four spaces and without its own indentation, then the caret line; three identical consecutive frames at most, then `[Previous line repeated N more times]` (indented two spaces); and `Class: message`. A frame without `Line` prints only its `File` line, and one without columns prints the stripped line without carets. Divergences from CPython, recorded here:

- Carets are `^` over `[Pos, End)` in code points and only on the first line of a multi-line range. They are drawn when the line has text outside the range, as CPython decides; CPython's `~` anchors under the operator of a binary operation, subscript or call are not drawn, and CPython's exception for a `return f(x)` or `y = f(x)` statement that is one call is not applied.
- Display width of wide characters is not considered.

`cli` prints it to stderr and exits 1.

## Values From Go

Go code never sees minivm types (ADR 0013).

| Python | Go |
|---|---|
| `int` | `int64` when it fits, else `*big.Int`; arguments may be any Go integer type (`Call`) |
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

### Dynamic operations

The `spry.dyn` host functions (ADR 0019) classify an `any` word (None, bool, int, float, str, bytes, list, fixed tuple, dict, function or an instance) and raise the `TypeError` and `AttributeError` of CPython. They quote an instance by the name of its class, which `bindExceptions` hands to the runtime by class id (`Runtime.SetClassNames`) when the program is bound.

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

## Dynamic Values

The interpreter tells the host the module of each class and whether it defines `__str__` or `__repr__` (`SetClassTexts`), which the default repr of an instance in an `any` needs; the traceback leaves out the adapter functions the compiler synthesizes for function values (ADR 0019).

## Related

- docs/compiler.md, docs/architecture.md, docs/cli.md
- ADR 0013, 0014, 0016, 0017
