# 0013: Backend and runtime model

- Status: Accepted

## Context

P3 connects the typed SSA IR to minivm and executes programs. Several shapes are open: what the compiler produces, who owns execution, how host functions are bound, how Python exceptions travel through minivm, and how an embedder sees Python values. Constraints:

- minivm's `program.Program` is code plus pools, with no linking. Functions are `*types.Function` constants called with `CONST_GET; CALL`. `interp.New` clones and verifies the program.
- A function and the top-level code may carry a source name and a table from ip to an opaque source ID (`types.Function.Name`, `Positions`, `instr.Position`). minivm's bytecode optimizer (`optimize.New(O1..O3)`) keeps that table through every rewrite, and its `CompactPass` removes unused and duplicate constants, so constant indices change.
- The JIT lends only local- or constant-backed callees; a callee read from a global pays a retain and release per call.
- A handler that catches a trap, a host error or a thrown `Error` reads the frames of its first raise through `types.Error.Frames`; a rethrow keeps them. A host function that returns an error raises an `Error` that keeps the Go cause. `THROW` of a value that is not an `Error` records nothing.
- minivm maps iterate in insertion order: an update keeps the key's place, and a key deleted and set again goes last. A reference key compares by identity, except a `String` (by content) and an `I64` cell (by its integer).
- minivm's codec (`interp.Registry`) copies VM arrays and structs into Go values and turns Go slices and maps into live host views. That fits scalars, strings and functions, not mutable Python objects with identity.

The references are CPython (the compiler produces code objects in `Objects/`, `Py_RunMain` runs `__main__` and prints uncaught exceptions with `PyErr_Print`, `PyObject*` handles with explicit reference counts) and WebAssembly (a module declares typed imports that the embedder binds by name).

## Decision

### Packages

- `compiler` lowers `*ssa.Program` to an `*interp.Program`. It imports `ssa`, `interp`, `builtins` and minivm.
- `interp` is the runtime: the program artifact (the code object), linking, execution, exceptions and tracebacks, value handles and monitoring. It imports `builtins`, `token` and minivm, never the compiler, so emitting, reloading and embedding do not pull in the front end.
- `builtins` is the Python object model on minivm: class descriptors, signatures, and host functions (bigint, `str`, `list`, `dict`, `print`, ...). It imports minivm only.
- `cli` connects the stages: parse, check, build, `optimize`, `compiler.Compile`, `interp.New`, `Run`.
- Files that import both spry `interp` and minivm `interp` alias the latter `vminterp`, as `vmtypes` is used for minivm `types`.

### Artifact

`interp.Program` holds the minivm program (unexported) with `Funcs` (one per function constant) and `Sources` (the source map of ADR 0014), `Classes` (`builtins.Class`), `Imports` and `Exports` (ADR 0016). One minivm program is produced per whole Python program; its top-level code runs the `Init` of `__main__`.

### Imports are placeholder constants

Every extern the program calls (a builtin, a shipped-module function, a foreign function) is a function constant with the extern's signature, its `module.name` as source name and an `UNREACHABLE` body, recorded in `Imports` by module, name and IR signature (overloads keep their `#k` name). Linking replaces each placeholder in the cloned program with the host function or foreign function that implements it, before minivm `interp.New`. Calls stay `CONST_GET; CALL`, which the JIT lends; the artifact holds no Go closures and is serializable. A missing or mistyped import is `interp.ErrLink` naming `module.name`.

### Two optimizers

spry optimizes at the SSA level (`optimize`), where Python types are known; then the compiler runs minivm's bytecode optimizer at the same level (`compiler.WithLevel`, `-X spry.opt`), which keeps source IDs (ADR 0014). Constant indices in `Funcs`, `Imports` and `Exports` are read after it, by function identity, since `CompactPass` renumbers the pool. `program.Verify` runs on the result (and again inside `interp.New`). `-m pdb` and `-X spry.dump=asm` at O0 compile without bytecode optimization, so locals and labels stay exact.

### Execution

`interp.New(p, opts...)` links and creates the minivm interpreter; `Run(ctx)` executes `__main__` and translates the error of an exception that escapes it on the Go side, as `Py_RunMain` does with `PyErr_Print`; a guest-side catch-all that calls an `excepthook` host function is added when a guest `sys.excepthook` needs it, without changing `Run`'s results. `Run` returns nil, `*interp.Exit` (`SystemExit` with its code) or `*interp.Exception` (class, message, traceback; `Format` writes `traceback.py` text). `interp` sets minivm frame and stack limits so that CPython's default recursion limit (1000) holds, and maps frame and stack overflow to `RecursionError`.

### Exceptions

- An exception instance is a class struct (below). `raise` wraps it in a minivm `Error` (`ERROR_NEW` with code `ErrorCodeUserBase` + class id, ADR 0016) and throws that, so every exception a handler sees is an `Error` with frames, whatever raised it.
- A handler block (`landingpad`) reads the instance from the `Error`. A host function raises a Python exception by returning a Go error that wraps the instance (the wrapper owns one reference); the landingpad helper recovers it from the error's cause, and an `Error` with no instance (a host failure by class and message, a trap) is turned into one by the host function `spry.exc.make`; the helper is built once per program and the user-raise path calls no host function. A VM trap is translated through the source map (ADR 0014): the faulting site decides the class and message (`IndexError: list index out of range`, `ZeroDivisionError: division by zero`, ...).
- Python semantics that the VM does not trap are explicit: negative indices are normalized before `ARRAY_GET`, a missing `dict` key is a `MAP_LOOKUP` and a `raise KeyError(key)`.
- Tracebacks come from `types.Error.Frames`, recorded by minivm when a handler catches the error or it escapes: the landingpad cuts them at the catching frame and stores them as `__traceback__`; `raise e` adds the re-raising frame and bare `raise` rethrows the same `Error`, which reproduces CPython's `tb_next` chain. `__context__` is set by the builder when raising inside a handler. The instance keeps the `Error` it was caught with in `__traceback__`, so a rethrow keeps its frames.

### Object layout

- A class instance is a minivm struct whose field 0 is the class id (`i32`), followed by the fields in prefix layout (base fields first). Class checks read this id (nominal), not the struct type, which minivm compares structurally. The header is always present: `isinstance`, exceptions, the codec and tracebacks read it.
- `list` is a minivm array, `tuple` a struct (a variadic tuple is an array in typed code and is converted to its fixed struct when it enters an `any`, so a list and a tuple differ there), `str` a minivm string, `bytes` an `i8` array.
- `dict` is a minivm map and `set` a minivm map to `i1`; both iterate in insertion order, which is CPython's `dict` order (`set` order is a documented divergence). Keys whose VM equality is Python equality (`int` words, `float`, `str`, `bytes`, instances without `__eq__`) are used directly; `bool` keys of an `any`-keyed table are stored as `int`. `builtins` hash-conses bigints (equal bigints are one object while alive), so identity is value equality for them.
- Keys whose equality is structural (`tuple`, instances of classes that define `__eq__` and `__hash__`) go through a hashed table: a minivm map from the Python hash to the entries with that hash, beside an insertion-ordered entries array. minivm#374 (value-keyed maps) moves tuples to the direct form; classes with Python-level `__eq__` keep the hashed table.

### Values seen from Go

The embedding API never exposes minivm types. Immutable values are copied through the minivm codec, configured inside `interp`: `int` as `int64` or `*big.Int`, `float64`, `bool`, `string`, `[]byte`, `nil` for `None`, and `builtins.Tuple`. Mutable objects are handles (`*interp.List`, `*interp.Dict`, `*interp.Set`, `*interp.Object`) that hold the interpreter and one retained reference, expose Python-level methods and are released with `Release`, as `PyObject*` is with `Py_DECREF`. `Interpreter.Call(ctx, name, args...)` calls an export with these values.

### Zero-cost contract

- `i1`, `i32`, `i64` (narrowed int, ADR 0015), `f64` and `str` stay unboxed in locals, parameters, fields and arrays; only `any` and unnarrowed `int` use words.
- Static calls are `CONST_GET; CALL`, tail self and mutual calls `RETURN_CALL`; a call whose receiver can only be one implementation (an exact receiver, or a class whose subclasses all inherit the method) is devirtualized; virtual dispatch is a `BR_TABLE` on the class id of the receiver to blocks that call the implementation, a method table made of code, so each callee stays a function constant (minivm's optimizer moves a function that only a constant array names out of the constant pool, where `interp.Func` cannot find it).
- Values used once by the next instruction stay on the operand stack; locals are allocated by liveness; a compare feeding a branch becomes `BR_IF`.
- Generators are minivm coroutine functions; consumers resume them through one shared helper, so `RESUME` (which the JIT declines) stays out of user functions.
- Hot host functions (`len`, int slow path, `str` and container helpers, typed `print`) are written directly against minivm's host-function interface; the codec is used where a reflective call is cheap enough.
- The compiler links only reachable machinery: a program without exceptions, generators or bigints carries none of their imports.
- Goldens of emitted code assert the contract (docs/compiler.md).

## Consequences

- The compiler, the runtime and the object model have one owner each, and the runtime can load an artifact without the front end.
- Programs can be serialized (minivm text with its positions, plus a JSON map) because nothing in them is a Go closure.
- Both optimizers run by default: Python-level rewrites in `optimize`, and minivm's bytecode passes and JIT below them.
- Python exceptions need no side state in the interpreter, so they survive nested host-to-VM calls and coroutines. A raise allocates one `Error` beside the instance; frames are recorded only when the error is caught or escapes.
- `dict` and `set` with scalar and string keys are bare minivm maps; `tuple` keys pay a hash and a probe of the hashed table until minivm#374.
- The prelude functions (`__sorted__`, `__min__`, ...) stay compiled Python: minivm allows nested host-to-VM calls, but they cannot cross coroutines and they are slower than compiled code.

## Alternatives

- Host functions as program constants (minipy): the artifact cannot be serialized or linked against other modules. Rejected.
- Imports as typed globals set before `Run`: the JIT does not lend global callees, so every call pays a retain and release. Rejected.
- Artifact types in `compiler` with `interp` importing `compiler`: reloading and embedding would import the whole front end. Rejected.
- A pending-exception slot in the interpreter (CPython's thread state): breaks across nested host-to-VM calls and coroutines, and leaks when no handler fetches it. Rejected in favor of the error's cause.
- Throwing the bare instance and capturing frames with a host call at each raise site: a host call on every raise path, and traps would still need `Error.Frames`. Rejected; one mechanism for all three sources.
- A compact table (entries array plus index map) for every `dict`: one more indirection on every access, now that minivm maps keep insertion order. Kept only for structural keys.
- The codec for mutable objects: identity and mutation are lost across the boundary. Rejected in favor of handles.
- Bytecode optimization off: the source map no longer requires it (ADR 0014), and the JIT's baseline tier starts from better code. Rejected.
