# AGENTS.md

## Scope and Precedence

This file is the repo contract for `github.com/siyul-park/spry`. Precedence:

1. System, developer, and user instructions.
2. This file.

Keywords MUST/SHOULD/MAY are normative.

Delegation: agents SHOULD delegate broad investigation and multi-file or large code changes to suitable sub-agents when the environment provides them, while the coordinating agent stays responsible for task framing, integration, validation and accurate reporting.

## Setup (fresh clone)

- Go: install the version in `.go-version`; Node: the version in `.node-version`.
- `make init`: installs the git pre-commit hook (`.githooks`), lighthouse at the version in `.lighthouse-version`, and the lint tools lighthouse runs (markdownlint-cli2 and prettier from `package.json`, ruff, lychee), each release archive verified against the SHA-256 pinned in the Makefile. Tools go to `$(PREFIX)/bin` (default `~/.local/bin`).
- Run `lighthouse trust` once so lighthouse may run those tools locally; CI sets `LIGHTHOUSE_TRUST=1`.
- CPython oracle: Python 3.14 as `python3.14` (for example `uv python install 3.14`), or point `SPRY_PYTHON` at it. Needed only to regenerate goldens and run conformance/benchmark baselines.
- Optional benchmark baselines: `pypy3`, gpython (https://github.com/go-python/gpython).

## Workflow

1. Read the doc named in the Task Router row for your task before touching code, and follow docs/coding-patterns.md for code design.
2. Design changes land in `docs/` (and an ADR if a decision changes) in the same change as the code.
3. Write the failing test first, then the implementation, following docs/testing.md.
4. For non-trivial changes, finish with the structural review in docs/refactoring.md.
5. Run the package test command, then `lighthouse check --changed`, then `make check` before reporting success.
6. Report only checks that actually passed. Say what was not run.

## Task Router

| Task | Read | Package | Test command |
|---|---|---|---|
| Token kinds, positions, FileSet | docs/frontend.md | `token` | `go test ./token/...` |
| Tokenizer, indentation, f-/t-strings | docs/frontend.md | `scanner` | `go test ./scanner/...` |
| AST nodes, Walk, Dump | docs/frontend.md | `ast` | `go test ./ast/...` |
| Parsing, error recovery | docs/frontend.md | `parser` | `go test ./parser/...` |
| Regenerate AST goldens | docs/testing.md | `internal/cpython`, `parser` | `go test ./parser/... -update` (needs python3.14) |
| CPython test corpus | docs/testing.md | `internal/cpython` | `make corpus && make corpus-extract` |
| Structural review | docs/refactoring.md | n/a | n/a |
| Scopes, inference, specialization, stubs | docs/typing.md, docs/subset.md | `types` | `go test ./types/...` |
| Regenerate type goldens | docs/testing.md | `types` | `go test ./types/... -update` |
| Regenerate stdlib module list | docs/adr/0012-whole-program-import-resolution.md | `types` | `cd types && go run gen_stdlib.go` (needs python3.14) |
| Regenerate `typerepr.jsonl` | docs/testing.md | `internal/cpython`, `types` | `make corpus-extract` (needs python3.14) |
| SSA IR, builder, verifier, printer | docs/ssa.md | `ssa` | `go test ./ssa/...` |
| Regenerate SSA goldens | docs/testing.md | `ssa` | `go test ./ssa/... -update` |
| Fuzz the SSA pipeline | docs/testing.md | `ssa` | `go test ./ssa -run '^$' -fuzz FuzzSSA -fuzztime 30s` |
| Optimization passes, int narrowing | docs/ssa.md, docs/adr/0015-integer-range-narrowing.md | `optimize` | `go test ./optimize/...` |
| Bytecode emission, source map | docs/compiler.md, docs/adr/0014-source-map-and-debug-info.md | `compiler` | `go test ./compiler/...` |
| Regenerate compiler goldens | docs/testing.md | `compiler` | `go test ./compiler/... -update` |
| Runtime, linking, tracebacks, monitoring | docs/interp.md | `interp` | `go test ./interp/...` |
| Python object model, builtins | docs/compiler.md, docs/interp.md, docs/subset.md | `builtins` | `go test ./builtins/...` |
| Command line | docs/cli.md | `cli`, `cmd/spry` | `go test ./cli/... ./cmd/...` |
| Conformance corpus | docs/testing.md | `conformance` | `make conformance` |
| Compatibility status | docs/status.md | `conformance` | `make status` |
| Benchmarks | docs/benchmarks.md | `benchmarks` | `make bench` |
| Re-vendor benchmark fixtures | docs/benchmarks.md | `benchmarks` | `make fixtures` (needs network and python3.14) |
| Regenerate benchmark and status docs | docs/benchmarks.md, docs/status.md | `benchmarks`, `conformance`, `internal/cmd/splice` | `make generate` |
| New or changed decision | docs/adr/README.md | n/a | `lighthouse decision test` |

## Dependency Rules

Enforced by lighthouse decisions; see docs/architecture.md.

- `token`, `scanner`, `ast`, `parser` (frontend) import nothing else in spry besides each other (`scanner`→`token`; `ast`→`token`; `parser`→`token`,`scanner`,`ast`).
- `types` depends on the frontend only.
- `ssa` imports `ast`, `token` and `types` (builder input) and never minivm.
- `optimize` imports `ssa` only.
- `compiler` imports `ssa`, `interp` and `builtins`.
- `interp` imports `builtins` and `token`; `builtins` imports no spry package.
- Only `compiler`, `interp`, `builtins`, `cli`, `cmd/spry` and the `benchmarks` module (its minivm runner) import minivm.
- Code importing both spry `types` and minivm `types` aliases minivm as `vmtypes`; both spry `interp` and minivm `interp`, as `vminterp`.
- `internal/cpython` is a test/tooling helper and imports nothing from spry.
- These rules cover non-test imports: tests of `types` and `ssa` import `parser` (and `ssa` tests import `types`) to build inputs.

## Verification Gate

`make check` runs fmt, vet, lighthouse, `go test -race ./...`, conformance, and a short fuzz pass. It MUST be green before a change is reported done. Use `lighthouse check --changed` while iterating.

## Conventions

Code design, naming, errors, file order, comments and test structure follow docs/coding-patterns.md and docs/testing.md. Spry-specific items:

- Goldens (`.ast`, `.ssa`, `.expected`) are generated, never hand-edited; regenerate with `-update` or `cmd/genexpected`.
- Each package has a `doc.go` stating role, inputs/outputs, allowed imports.
- Files split by responsibility following the Go standard library layout (for example one `scanner.go`, one `parser.go`), never by size; there is no line limit.
- Commits: `<type>: <description>` (feat, fix, refactor, docs, test, chore, perf, ci).
- CLI behavior mirrors `python3.14`; deviations need a `# spry-divergence:` note or an ADR.
