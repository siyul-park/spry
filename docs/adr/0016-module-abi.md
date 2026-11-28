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

A module-level function whose specialization has a fully static signature (no `any`) is exported as `module.qualname`. Functions with several specializations export each as `qualname#k`.

### Declaring foreign functions in Python

A foreign module is declared by a stub file `name.pyi` on a `types.WithFS` entry: functions with annotated parameters and result and a `...` body, nothing else (anything else is a `TYP` diagnostic). The checker types calls against the stub; the builder lowers them to extern calls; the linker binds them to the provider registered for that module.

### Providers

- `interp.NewHostModule(name, funcs)`: Go functions, converted through the minivm codec configured by `interp` (Python-level parameter types only).
- A foreign minivm function with a matching `FunctionType`, bound by constant.
- Loading a foreign minivm text program with its export table (`interp.LoadModule`) and reloading spry's own emitted artifacts are deferred to P5.

### Boundary values

| Python | minivm | Rule |
|---|---|---|
| `int` | `i64` | A bigint argument raises `OverflowError` at the boundary |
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
- `int` values crossing the boundary lose bigint range by design; the rule is explicit and raises instead of truncating.

## Alternatives

- Globals set before `Run` as the binding mechanism: slower calls under the JIT (ADR 0013). Rejected.
- Sharing spry's object layouts with other languages: couples every front end to Python's class model. Rejected; classes are opaque.
- A spry-specific binary module format: minivm already has a text program format; a JSON table beside it is enough until minivm grows a container format.
