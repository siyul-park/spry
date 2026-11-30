# Architecture Decision Records

MADR format. Each record has Status, Context, Decision, Consequences, Alternatives. Decisions that can be checked mechanically (dependency rules) are mirrored as lighthouse decisions (ADR 0005). To change a decision, add a new ADR that supersedes the old one.

| ADR | Title | Status |
|---|---|---|
| [0001](0001-own-ssa-ir.md) | Own SSA IR instead of minivm's internal SSA | Accepted |
| [0002](0002-whole-program-inference.md) | Whole-program type inference | Accepted |
| [0003](0003-python-3.14-grammar-baseline.md) | Python 3.14 grammar baseline | Accepted |
| [0004](0004-int-representation.md) | Integer representation | Proposed (loop kernels meet the criterion since 0018; `fib` does not) |
| [0005](0005-lighthouse-design-enforcement.md) | Lighthouse for design enforcement | Accepted |
| [0006](0006-baseline-benchmark-harness.md) | Baseline and benchmark harness | Accepted |
| [0007](0007-cpython-compatible-cli.md) | CPython-compatible CLI | Accepted; superseded in part by 0010 |
| [0008](0008-cpython-test-corpus.md) | CPython test corpus | Accepted |
| [0009](0009-frontend-api-shape.md) | Frontend API shape | Accepted |
| [0010](0010-cli-command-layer.md) | CLI command layer | Accepted |
| [0011](0011-types-and-ssa-api-shape.md) | Types and SSA API shape | Accepted; superseded in part by 0015 |
| [0012](0012-whole-program-import-resolution.md) | Whole-program import resolution | Accepted |
| [0013](0013-backend-and-runtime-model.md) | Backend and runtime model | Accepted |
| [0014](0014-source-map-and-debug-info.md) | Source map and debug information | Accepted |
| [0015](0015-integer-range-narrowing.md) | Integer range narrowing | Accepted |
| [0016](0016-module-abi.md) | Module ABI for minivm interoperation | Accepted |
| [0017](0017-monitoring-and-profiling.md) | Monitoring, profiling and debugging | Accepted |
| [0018](0018-speculative-integers.md) | Speculative integers | Accepted |
| [0019](0019-dynamic-operations.md) | Dynamic operations | Accepted |
