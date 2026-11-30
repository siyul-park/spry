# Roadmap

Each phase has exit criteria that are mechanically checkable by `make check` or a named command.

| Phase | Theme | Status |
|---|---|---|
| P0 | Bootstrap | In progress |
| P1 | Frontend identical to CPython 3.14 | Done |
| P2 | Types and SSA build | Done |
| P3 | minivm backend, end-to-end execution | In progress |
| P4 | Optimizer | Planned |
| P5 | Toward full compatibility | Planned |

## P0 Bootstrap

Scope: design docs, ADRs, tooling (Makefile, CI, lighthouse), package stubs with `doc.go`, CPython-compatible CLI argument handling, conformance and benchmark harness skeletons.

Exit criteria:

- `make check` is green.
- `spry -V` and `--help` work (`--help-xoptions` pending); usage errors and exit codes match recorded `python3.14` goldens.
- `spry nonexist.py` matches CPython's message and exits 2; `spry -c 'print(1)'` exits 1 naming the missing phase.
- Lighthouse decisions encode the dependency rules and pass `lighthouse decision test`.
- `benchmarks` runs the cpython runner on one fixture; unavailable runners are reported as skipped.

## P1 Syntax

Scope: `token`, `scanner`, `ast`, `parser`, `ast.Dump`; full Python 3.14 grammar including match statements, PEP 695 type parameters and `type` statements, PEP 701 f-strings, PEP 750 t-strings, exception groups (`except*`), `async`, walrus, positional-only parameters, decorators.

Exit criteria:

- `ast.Dump` of every file in the corpus equals CPython 3.14 `ast.dump(tree, include_attributes=True, indent=1)`. Corpus: repo testdata, the conformance corpus, and CPython `Lib/test` samples (valid files; files that CPython rejects must also be rejected with a `SYN` diagnostic at the same line/column).
- Scanner/parser fuzz targets run clean for the smoke budget; no panics on arbitrary bytes.
- Positions (`lineno`, `col_offset`, `end_lineno`, `end_col_offset`) match CPython on the full corpus.

Status: done. Every `testdata/cpython/xfail.txt` is empty: the token, scanner, `ast` and `parser` corpora, the cache-backed `Lib/test` files and the hand-written goldens agree with CPython 3.14 on dumps, positions and `SyntaxError` type, message and offsets, and the fuzz targets run clean. The documented divergences and deferrals that remain are:

- `WithTypeComments` is accepted and has no effect: the scanner emits no comments to the parser, so `type_comment` fields stay empty and `TypeIgnores` is nil (docs/frontend.md).
- `SyntaxWarning`s (for example invalid escape sequences, `is` with a literal) are not produced; the parser reports errors only.
- A `-c` string is read as bytes, so a coding cookie in it is honored where CPython ignores the cookie of a `str` (`test_source_encoding/call/0001`, skipped as a documented divergence).

## P2 Types and SSA

Scope: `types` (scopes, whole-program inference, specialization, diagnostics), `ssa` (IR, builder, verifier, printer/parser).

Exit criteria (with the evidence that shows each):

- All of the phase-1 subset (docs/subset.md) infers or reports a `TYP` diagnostic; every rejected construct has a diagnostic test. Evidence: `go test ./types/...` (`subset_test.go`, goldens).
- SSA goldens exist for each supported statement/expression category; `ssa.Verify` passes on all builder output. Evidence: `go test ./ssa/...` and `make conformance` (parse, check, build, verify of each corpus file).
- Text IR round-trips: `Parse(Print(p))` equals `p`. Evidence: `go test ./ssa/...`, `go test ./ssa -run '^$' -fuzz FuzzSSA -fuzztime 30s`.
- `-X spry.dump=types|ssa` produce stable output. Evidence: `go test ./cli/...` (stage goldens).

Status: done. `types` checks whole programs with imports resolved through `WithFS`, and `ssa.Build` lowers them to verified SSA; the CLI runs parse, check and build and stops at `spry: execution not implemented yet (phase P3)`. The documented divergences and deferrals that remain are:

- The soundness property test of inference (`TestInfo` in `types`, docs/typing.md) runs the checked corpus under CPython with `isinstance` probes; it needs `python3.14` and is skipped without it.
- Conformance has only the `basics`, `control` and `functions` categories; `.expected` cases for the others arrive with P3.
- `__context__` chaining of exceptions, and `gen.throw()`/`gen.close()` and `yield` inside `try`/`finally` or `with` (`TYP150`), are deferred to P3 and P5.
- P3 (ADR 0015): counted `range` loops and narrowed `i32`/`i64` integers, replacing the planned `.nochk` operations. P4: index loops and `switch`.
- P4/P5: namespace packages, and multiple inheritance with fields in more than one base.
- `-X spry.fallback` is not wired yet; fallbacks are counted in the `types` dump.

## P3 Backend

Scope: `compiler`, `interp` and `builtins` (ADR 0013); the source map (ADR 0014); counted `range` loops in the SSA builder and the `intrange` pass of `optimize` (ADR 0015, moved from P4); the module ABI with `.pyi` extern modules and host modules (ADR 0016); PEP 669 instrumentation with `-m cProfile`, `-m profile`, `-m trace` and `-m pdb` (ADR 0017); `cli` connects the stages and executes files.

Exit criteria:

- `spry file.py` runs the conformance corpus: stdout and exit code equal CPython's except for cases tagged `# spry-divergence:`.
- All emitted programs pass `program.Verify`, and every emitted ip resolves in the source map.
- Uncaught exceptions print a CPython-format traceback (with PEP 657 carets) to stderr and exit 1; `SystemExit` codes are honored.
- Benchmark fixtures run on the `spry` runner and match expected output; results against CPython are recorded, and ADR 0004 records the int fast-path measurements.
- Compiler goldens show bare `I32_*`/`I64_*` code with no `REF_*` for loops over narrowed ints at O2.
- `-m cProfile -o` files load in CPython's `pstats`; monitoring event sequences match `sys.monitoring` recordings for each construct.
- A `.pyi`-declared host module is linked and called from Python.

minivm features P3 builds on (landed): frames on caught errors (minivm#355), native scalar `REF_TEST` (minivm#356), checked `*_OVF` arithmetic (minivm#357), source IDs kept by the bytecode optimizer (minivm#358) and insertion-ordered maps (minivm#359).

Open minivm dependencies; P3 does not wait for them and each lands as a follow-up commit:

- minivm#374: value-keyed maps. Until then `tuple` keys of `dict` and `set` use the hashed table (ADR 0013).
- minivm#378: the translator types a scalar `REF_CAST` result as its operand's kind, so neither the JIT nor minivm's bytecode optimizer compiles functions with the int word fast path; ADR 0004 acceptance waits for it.
- minivm#377: branching cast. Until then the int word fast path tests and casts each operand separately (ADR 0004).

## P4 Optimize

Scope: `optimize` passes (SCCP, DCE, GVN/CSE, inline, devirtualize, unbox/escape, narrowed container elements); `intrange` and `-X spry.opt` wiring arrive in P3.

Exit criteria:

- Every pass has unit tests and SSA goldens; the verifier runs after each pass in tests.
- Conformance results are identical at O0 and O3.
- On the benchmark suite, spry at O3 is not slower than CPython on any fixture, and the report publishes the geometric mean against CPython, PyPy and gpython. (Targets are recorded in the results; regressions fail the benchmark check once a baseline is committed.)
- Range analysis extends to container elements and across calls, eliding more int-word checks (asserted by SSA goldens).

Performance backlog (not scheduled):

- B1: the i64 to i32 index clamp costs 16 ops per array access.
- B2: unannotated parameters are `any`; call-site specialization and leaf inlining.
- B3: the spry JIT tier is slower than the threaded tier on small kernels.
- B4: no CSE or hoisting of repeated loads, and no loop-invariant unboxing.
- A3: int lists are `[]any`; typed int prelude variants depend on B2.
- B5: CSE/GVN of `unbox`, and `box(unbox x)` to `x` (`indirect-recursive-fib` does 9 `REF_TEST`/`REF_CAST` per frame where the hand-written .mvm does none).
- B6: a call through the specialized self recurses through the generic entry.
- B7: `struct.new` with all fields instead of `new_default` plus sets.
- B8: identical specializations are emitted twice (`g#0`, `g#1`).
- B9: the reflected-operand-first rule of dynamic binary operators uses the static types, so it misses a runtime subclass of an equal static type.
- B10: prelude frames of the dynamic helpers show in some tracebacks.

## P5 Compatibility Widening

Scope: move constructs from Restricted/Rejected/Planned (docs/subset.md) into Supported, in order of corpus coverage: dynamic attribute access, `eval`/`exec` through an embedded interpreter tier, metaclasses, `__getattr__` hooks, C-extension-free stdlib, `-m` modules (`ast`, `tokenize`), asyncio.

Exit criteria (per feature, not per phase):

- docs/subset.md row updated; `TYP` rejection removed; conformance cases added.
- The zero-cost rule holds: programs not using the feature produce identical bytecode to before.
- An ADR records any semantic compromise.

Phase P5 completes when the CPython `Lib/test` subset chosen in an ADR passes with no `spry-divergence` tags.
