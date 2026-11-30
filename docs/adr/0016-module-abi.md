# 0016: Module ABI for minivm interoperation

- Status: Accepted

## Context

minivm runs programs from several front ends (spry, minipy, hand-written assembly) but has no notion of modules, names or linking: a program is code plus pools, and functions are anonymous constants. spry programs already need named imports for their own builtins (ADR 0013). The same mechanism can let a Python program call a function written in another minivm language or in Go, and let other hosts call Python functions, if the names, signatures and value conventions are fixed.

WebAssembly is the reference: a module declares typed imports by `module.name`, exports functions by name, and the embedder links them; values at the boundary are the core value types.

## Decision

### Module

A minivm module is a minivm program plus two tables:

- **Imports**: `(module, name, signature) → constant index` of a placeholder function (`UNREACHABLE` body with the import's `FunctionType`). Linking replaces the placeholder before the program runs.
- **Exports**: `(module, name, signature) → constant index` of the implementing function.

spry produces modules (`interp.Program.Imports`/`Exports`) and links them in `interp.New`. Names are `module` (dotted Python module name) and `name` (qualified name inside it; extern overloads keep their `#k` suffix). Signatures are compared structurally on the minivm `FunctionType` and, between spry modules, also on `builtins.Signature`; a mismatch is `interp.ErrLink`.

### Exports of a spry program

Only with `types.WithExports` (and so `compiler` and `interp.Call`), a module-level function of the main module is exported as `module.qualname`: a plain `def` (not a method, nested function, decorated function or generator) whose parameters are all annotated, positional and typed `int`, `float`, `bool` or `str`, and whose result, annotated or inferred, is one of those or `None`. Only its declared specialization, the one its annotations determine, is exported; any other specialization of it is internal and has no export. A function that does not qualify is not exported and not reported, and without the option the program has no exports and its code is unchanged. A parameter default does not make the argument optional at the boundary: a caller passes every argument. `list`, `dict`, `set`, `bytes`, tuple and instance parameters and results are not exported yet (handles, then the other types, come later).

### Declaring foreign functions in Python

A foreign module is declared by a stub file `name.pyi` on a `types.WithFS` entry: functions with annotated parameters and result and a `...` body, nothing else (anything else is a `TYP` diagnostic). The checker types calls against the stub; the builder lowers them to extern calls; the linker binds them to the provider registered for that module.

### Providers

- `interp.NewHostModule(name, funcs)`: Go functions, converted through the minivm codec configured by `interp` (Python-level parameter types only).
- A foreign minivm function with a matching `FunctionType`, bound by constant.
- Loading a foreign minivm text program with its export table (`interp.LoadModule`) and reloading spry's own emitted artifacts are deferred to P5.

### Boundary values

There are two boundaries, and `int` crosses them differently.

- **Exports of a spry program** (`interp.Call`, above): `int` is spry's int word, an `any` that holds an `i64` word or a bigint. The host converts `int64`, any Go integer or `*big.Int`.
- **Foreign functions bound through a `.pyi` stub** (host providers and minivm functions; planned, steps 26 and 27): `int` crosses as `i64`. The link adds an adapter that unboxes the word and raises `OverflowError` for a bigint argument, and boxes the result.

| Python | minivm | Rule |
|---|---|---|
| `int` | `any` (export), `i64` (foreign, planned) | As above; a bigint argument to a foreign function raises `OverflowError` |
| `float` | `f64` | |
| `bool` | `i1` | |
| `str` | string | UTF-8 |
| `bytes` | `[]i8` | |
| `list[T]` | `[]T` | Elements by the same rules |
| `None` | null `ref` | |
| class instance | `any` | Opaque to the foreign side |

Errors cross as minivm errors. A code at or above minivm's `ErrorCodeUserBase` is `UserBase + class id` of a Python exception class; any other code from a foreign function surfaces as `RuntimeError` with the foreign message.

## Consequences

- One mechanism binds builtins, Go host modules and foreign minivm functions; spry's own builtins are just the always-present provider.
- Other front ends can call Python functions by name through the export table, and Python can call theirs through a `.pyi` stub, without either side knowing the other's object model.
- Exported `int` values keep bigint range because they cross as the int word. A foreign function that takes an `i64` is declared `int` in its stub; the planned adapter unboxes the word for it and raises `OverflowError` rather than truncate.

## Alternatives

- Globals set before `Run` as the binding mechanism: slower calls under the JIT (ADR 0013). Rejected.
- Sharing spry's object layouts with other languages: couples every front end to Python's class model. Rejected; classes are opaque.
- A spry-specific binary module format: minivm already has a text program format; a JSON table beside it is enough until minivm grows a container format.
