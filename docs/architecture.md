# Architecture

spry compiles Python 3.14 to minivm bytecode through a typed SSA IR.

```text
source → scanner → parser → ast → types → ssa (build) → optimize → compiler → interp.Program → interp (minivm)
```

## Packages

Module: `github.com/siyul-park/spry`.

| Package | Role | Modeled on |
|---|---|---|
| `token` | Token kinds, `Pos`/`File`/`FileSet`, keywords, soft keywords (`match`, `case`, `type`, `_`) | go/token |
| `scanner` | Tokenizer: INDENT/DEDENT, implicit line joining, PEP 701 f-string and PEP 750 t-string tokens | go/scanner, CPython tokenizer |
| `ast` | Node set 1:1 with CPython `ast`; `Walk`/`Inspect`; `Dump` in `ast.dump` format | Python `ast`, go/ast |
| `parser` | Hand-written recursive descent following `Grammar/python.gram` (3.14); error recovery; `ParseFile`/`ParseExpr` | python.gram, go/parser |
| `types` | Scopes and symbols, whole-program inference, specialization, `Any` fallback, diagnostics | go/types, CPython symtable |
| `ssa` | Typed SSA IR, builder from typed AST, verifier, text printer/parser | x/tools/go/ssa |
| `optimize` | Pass manager (`Run`, `O0`..`O3`), SSA→SSA passes (`intrange`, `speculate` in P3) | minivm `optimize` |
| `compiler` | SSA → `interp.Program`: minivm bytecode (the only backend), source map, imports and exports; minivm's bytecode optimizer, which keeps source IDs; `program.Verify` (ADR 0013) | n/a |
| `interp` | Runtime: program artifact, linking, execution, exceptions and tracebacks, Go value handles, PEP 669 monitoring | CPython code objects, `Py_RunMain`, `traceback`, `sys.monitoring` |
| `builtins` | Python object model on minivm: class descriptors and signatures, int (bigint slow path), str, list, dict, tuple, set, exception hierarchy, builtin functions as host functions; mirrors Python's `builtins` module | Python `builtins` |
| `cli` | CPython-compatible command layer: cobra command units (help, version, `-c`, file, stdin) composed under a root, CPython `getopt` port; calls the stages in order and maps results to output and exit codes; no `os.Exit` | CPython `Modules/main.c` |
| `cmd/spry` | Thin `main` calling `cli` | n/a |
| `internal/cpython` | Invokes `python3.14` for golden/conformance generation; tooling only | n/a |

Both `types` packages exist: spry `types` and minivm `types`; code importing both aliases minivm's as `vmtypes`. Likewise spry `interp` and minivm `interp`: code importing both aliases minivm's as `vminterp`.

## Dependency Rules

Enforced by lighthouse decisions (ADR 0005).

1. `token`, `scanner`, `ast`, `parser` (the frontend) import nothing else in spry. Within the frontend: `scanner`→`token`; `ast`→`token`; `parser`→`token`,`scanner`,`ast`.
2. `types` depends on the frontend only.
3. `ssa` imports `ast`, `token` and `types` (builder input) but never minivm.
4. `optimize` imports `ssa` only.
5. `compiler` imports `ssa`, `interp` and `builtins`.
6. `interp` imports `builtins` and `token`; `builtins` imports no spry package.
7. Only `compiler`, `interp`, `builtins`, `cli` and `cmd/spry` import minivm.
8. `internal/cpython` imports nothing from spry.

The rules apply to non-test imports: tests of `ssa` and `types` import `parser` to build their inputs.

Consequences (derived): `cli` is the only place that connects the stages, so it is where `optimize`, `compiler` and `interp` meet. The runtime never imports the compiler, so loading an artifact or embedding does not pull in the front end. There is no package named `runtime` or `codegen`.

```text
token ◄─ scanner ◄─ parser ─► ast ─► token
                     ast ◄─ types ◄─ ssa ◄─ optimize
                                      ▲        ▲
     builtins ◄─ interp ◄─ compiler ──┘        │
                   ▲          ▲                │
                   └──────────┴─ cli ──────────┘
                                  ▲
                              cmd/spry
```

## Stage Contracts

| Stage | Input | Output | Invariants |
|---|---|---|---|
| scanner | `[]byte`, `*token.File` | token stream | Positions are offsets into the file; INDENT/DEDENT balanced; errors are tokens or diagnostics, never panics |
| parser | token stream | `*ast.Module` (or `Expression`, `Interactive`) | Dump equals CPython `ast.dump` on valid input; invalid input yields a diagnostic list with partial AST |
| types | `*ast.Module` of the main module and `fs.FS` entries (`types.WithFS`) | `(*types.Module, *types.Info)` and an `ErrorList`: scopes and objects, type per expression, specializations, fallbacks | Every expression has a type (possibly `Any`); every `Any` site carries a reason from a closed set |
| ssa build | `ssa.Build(fset, main, info)` | `*ssa.Program` | Passes `ssa.Verify`; no AST references retained except source positions |
| optimize | `*ssa.Program` | `*ssa.Program` | Semantics-preserving; output passes `ssa.Verify` after every pass in debug mode |
| compiler | `*ssa.Program` | `*interp.Program` | Passes `program.Verify`; unboxed types stay unboxed; every ip resolves in the source map |
| interp | `*interp.Program` | program output, `*interp.Exit` or `*interp.Exception` | Imports linked by name and signature; tracebacks and exit codes as CPython |
| builtins | n/a | host functions and class descriptors bound through imports | Python-visible semantics match CPython for supported features |

Whole-program means the compiler sees all reachable modules before inference. Import resolution over the reachable modules is owned by `types`; the file system is fixed by `types.WithFS` (ADR 0012).

## Zero-Cost Rule

- A statically resolved `float`/`bool` lowers to `f64`/`i1` operations with no boxing. An `int` that range analysis bounds lowers to bare `i32`/`i64` operations (ADR 0015); any other `int` is an int word with a checked fast path (ADR 0004).
- Boxed `any` paths and dynamic dispatch are emitted only where inference yields `Any`.
- Builtins machinery (bigint, exceptions, generators) is linked in only when reachable from the entry module.
- Monitoring events cost nothing unless the program is compiled with instrumentation (ADR 0017).
- The compiler reports every fallback with source position and reason; `-X spry.fallback=warn|error` surfaces or forbids them.

## Diagnostics

One `Diagnostic{Pos, Severity, Code, Message}` type per stage, collected not thrown. Codes are namespaced: `SYN` (syntax), `TYP` (types/subset), `SSA` (internal verifier), `GEN` (compiler). Subset rejections use `TYP` codes listed in docs/subset.md.

## Backend Boundary

minivm's SSA lives in `internal/ssa` and cannot be imported (ADR 0001). spry emits bytecode through `program.Builder` and `types.FunctionBuilder` (minivm), tagged with source IDs, then runs minivm's bytecode optimizer, which keeps them, and `program.Verify` (ADR 0013, ADR 0014). Python-aware optimization happens at SSA level, where Python types are still known. minivm types never appear in the embedding API (docs/interp.md).

## Related

- docs/frontend.md, docs/typing.md, docs/ssa.md, docs/compiler.md, docs/interp.md
- docs/adr/README.md
