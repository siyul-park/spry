# 0004: Integer representation

- Status: Proposed (encoding chosen; the P3 benchmark ran and did not meet the acceptance criterion; see Measurements)

## Context

Python `int` is unbounded. minivm has `i64` and no bigint. A minivm value is a NaN-boxed word with a 3-bit kind and a 49-bit payload: an `i64` that fits 49 bits is an inline `KindI64` word, a wider one is promoted to a heap `I64` object, and `I64_*` arithmetic wraps at 64 bits (minivm docs/value-representation.md). A slot declared `any` holds words of any kind, and `REF_TEST`/`REF_CAST` with a type index recover the kind without allocating. Most programs use small ints in hot loops; correctness requires bigint semantics on overflow.

The IR has one `int` type with Python semantics (docs/ssa.md). One representation must hold a small int and a bigint in the same local, block parameter, struct field and array element, because the IR cannot tell them apart.

## Decision

An `int` value the optimizer has not narrowed is an **int word**: a minivm `any` value that is either an `i64` word (inline, or a heap `I64` beyond 49 bits) or a ref to a bigint object owned by `builtins` (a Go `*big.Int` behind a host value). Locals, block parameters, fields and container elements of type `int` are declared `any`.

- **Fast path.** Each operation tests both operands with `REF_TEST $i64` and runs the checked operation on the unboxed values; for `add`:

    ```text
    local.get a; ref.test $i64; local.get b; ref.test $i64; i32.and; i32.eqz; br_if slow
    local.get a; local.get b; i64.add_ovf_s; br_if overflow
    ```

    The `overflow` edge drops the wrapped result and joins `slow`. A constant operand needs one `REF_TEST`. `sub` and `mul` use `i64.sub_ovf_s` and `i64.mul_ovf_s`; `//` and `%` add the floor sign correction and the `INT64_MIN // -1` test; `**`, shifts beyond 63 and `int(str)` always use the slow path.

- **Slow path.** A host function of `builtins` (`int.add`, `int.mul`, ...) takes two int words and returns one. A result that fits `i64` is returned as an `i64` word, so a bigint never stands for a small value and equality of small ints stays a word comparison.
- **Narrowing.** An `int` value that range analysis proves bounded is retyped `i32` or `i64` in the IR and compiles to bare `I32_*`/`I64_*` operations with no tests (ADR 0015). Narrowing is what makes hot integer code zero-cost; the int word is the representation of the rest.
- **Boundaries.** Converting a narrowed value to an int word emits nothing (the word is the same); the reverse is a `REF_CAST` the analysis has proven safe.
- **Acceptance.** The status moves to Accepted when the P3 benchmark measures the fast path threaded and under the ARM64 JIT, the numbers are recorded here, and (criterion fixed before measuring) the threaded loop is within 3x of the narrowed lower bound, the JIT compiles it, and no operation on the fast path bridges to Go.

## Consequences

- Correct Python integer semantics everywhere, including `**`, `//`, `%` and conversions.
- An unnarrowed operation costs two kind tests, two casts, the checked operation and three branches: about 12 dispatches in the threaded tier, measured at 8x the bare `i64` loop (Measurements). On ARM64 the JIT checks `REF_TEST` by the NaN-box tag (minivm#356) and lowers `I64_ADD_OVF_S`/`SUB` to `ADDS`/`SUBS` with a flag test and `MUL` to an `SMULH` comparison (minivm#357). Measured: minivm's translator rejects the function today, so none of this runs natively yet (Measurements).
- minivm's verifier types a local of type `any` as a reference and rejects it as an `i64.*` operand, so the fast path casts each operand with `REF_CAST $i64` after the `REF_TEST` (it cannot fail there); scratch locals of unboxed words are declared `i64`. minivm#377 (a branching cast, `BR_ON_CAST_FAIL`) folds the test and the cast into one instruction per operand.
- Values between 2^48 and 2^63 allocate a heap `I64` on every operation (minivm's wide-i64 path). This cliff is documented, not hidden.
- Containers of `int` hold int words; `list[int]` is an array of `any`. Narrowed element types for containers are not in P3. As map keys, inline words and heap `I64` cells compare by value in minivm; bigints compare by value because `builtins` hash-conses them (ADR 0013).
- The encoding touches `compiler` and `builtins` only; docs/compiler.md isolates it.

## Measurements

`BenchmarkIntFastPath` (`compiler/int_bench_test.go`, docs/benchmarks.md) runs `s += i` (add) and `s += i * 3 + i // 7` (mix) in a Python function for 2,000,000 iterations, compiled by spry, against the same loop hand-assembled with bare `i64` locals and unchecked `I64_*` (the form ADR 0015 produces). Every value stays below 2^48, so each operation takes the fast path. Threaded is `interp.WithJIT(-1)`; JIT is `WithJIT(1)`, which compiles at the first back edge. Median of 5 runs, ns per loop iteration; the JIT figure for the hand loop includes its compile, amortized over 40,000,000 iterations. O0 compiles every `int` as an int word; O2 also runs `optimize` (`intrange`, ADR 0015), which narrows the index of the `while` loops (bounded by a clamped `n`) and of the `range` loops (`for i in range(2000000)`, an `i32`); the accumulator `s` is unbounded and stays an int word in all of them.

Machine: Apple M4 Pro, darwin/arm64, Go 1.26.2, minivm dc310dc2 (2026-11-28), CPython 3.14.10.

Before narrowing (step 7, no `optimize`):

| Loop | Variant | Threaded | JIT (arm64) |
|---|---|---|---|
| add | spry O0 | 108.1 | 107.2 |
| add | spry O2 | 107.0 | 108.9 |
| add | hand `i64` | 12.4 | 0.53 |
| add | CPython 3.14 | 18.8 | n/a |
| mix | spry O0 | 262.8 | 262.4 |
| mix | spry O2 | 262.9 | 262.7 |
| mix | hand `i64` | 31.4 | 0.60 |
| mix | CPython 3.14 | 35.7 | n/a |

With narrowing (`optimize.Run` before `Compile`, `isWord` operands untested; same machine, a second run of the hand loops in the same session):

| Loop | Variant | Threaded | JIT (arm64) |
|---|---|---|---|
| add (`while`) | spry O0 | 105.1 | 103.1 |
| add (`while`) | spry O2 narrowed | 51.6 | 51.6 |
| mix (`while`) | spry O0 | 251.4 | 251.6 |
| mix (`while`) | spry O2 narrowed | 163.7 | 163.9 |
| range-add | spry O0 | 87.4 | 87.6 |
| range-add | spry O2 narrowed | 53.2 | 53.2 |
| range-add | hand `i64` | 11.8 | 0.47 |
| range-mix | spry O0 | 234.4 | 234.5 |
| range-mix | spry O2 narrowed | 100.2 | 100.2 |
| range-mix | hand `i64` | 30.8 | 0.56 |

Findings:

- Threaded, the fast path is 8.6x (add) and 8.4x (mix) the narrowed lower bound, and about 5.7x and 7.4x slower than CPython, before narrowing. The loop body is about 45 dispatches against 12.
- Narrowing the index removes the index tests and casts: add falls from 105 to 52 ns (4.4x the lower bound), range-mix from 234 to 100 ns (3.3x). The remaining cost is the accumulator, whose update is one `REF_TEST`, two `REF_CAST`, a checked add and the store of the word (about 28 dispatches per iteration for range-add). The `while` mix loop narrows only the additions: `i * 3` can exceed 64 bits for a clamped `i`, so it stays an int-word operation (163 ns); the `range` loop with a constant stop bounds `i`, so its multiply and floor division are `I32_*` (100 ns).
- The JIT still does not compile the loops that keep an int-word accumulator: `vm_jit_compiles_total{outcome=unsupported}` is 1 per tier, no native entry, so JIT and threaded timings are equal. The translator fails at the first `i64.*` operation that consumes a `REF_CAST` result (`i64.add_ovf_s`): it gives the cast result its operand's kind, not the cast type's (minivm `internal/transform/walk.go`), filed as minivm#378. A function whose loop is fully narrowed does compile and run natively, with the check that matters here: `for i in range(2000000): x = i * 3 + 1` (an `i32` loop that returns one `i322int`) compiles, enters native code once and exits once by deopt, and the loop `for i in range(n)` with the clamped `i64` index (a `REF_TEST`/`REF_CAST` in the preheader only) compiles and exits only at safepoints, none bridging to Go. Native `REF_TEST`/`REF_CAST` (minivm#356, #361) lower the checks but not this typing, so `any` locals cannot feed `i64` operations in a compiled function. minivm#378 (a scalar cast result has the scalar kind, and a scalar and an `any` merge as `any` at a join) removes it; minivm#377 (`BR_ON_CAST_FAIL`) also shortens the threaded path.
- A second likely blocker, not yet reached: at each join the fast path leaves an `i64` on the stack and the slow path (a host call) leaves an `any`; minivm merges facts only of equal kind, so the join needs both paths in an `any` slot.

Result: the criterion (threaded within 3x of the narrowed lower bound, the JIT compiles the loop, nothing bridges) still fails: range-mix is 3.3x and range-add 4.5x threaded, and the accumulator keeps the loop out of the JIT. The status stays Proposed. The encoding is not changed. What remains of the cost is the int-word accumulator; it moves with minivm#378 and with an accumulator the analysis can bound (a `sum` of a narrowed range, interprocedural narrowing in P4).

## Alternatives

- Plain `i64` with wraparound: fast but incorrect; violates the compatibility goal.
- `i64` with an `OverflowError` trap: deviates from CPython; may be offered as an opt-in flag later.
- Tagged pair (`i64` plus a nullable bigint ref): two slots per value, and containers still need a boxed form, so there would be two representations of one IR type. Rejected.
- Always bigint-capable boxed ints with no narrowing: correct but defeats the zero-cost rule. The int word with narrowing keeps the boxed form off proven paths.
