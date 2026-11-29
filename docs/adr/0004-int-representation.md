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
- **Acceptance.** The status moves to Accepted when the P3 benchmark measures the fast path threaded and under the ARM64 JIT, the numbers are recorded here, and (criterion fixed before measuring) the threaded loop is within 3x of the reference program (the hand-written best correct program for the kernel, docs/compiler.md), the JIT compiles it, and no operation on the fast path bridges to Go.

## Consequences

- Correct Python integer semantics everywhere, including `**`, `//`, `%` and conversions.
- An unnarrowed operation costs two kind tests, two casts, the checked operation and three branches: about 12 dispatches in the threaded tier, measured at 8x the bare `i64` loop (Measurements). On ARM64 the JIT checks `REF_TEST` by the NaN-box tag (minivm#356) and lowers `I64_ADD_OVF_S`/`SUB` to `ADDS`/`SUBS` with a flag test and `MUL` to an `SMULH` comparison (minivm#357). Measured: minivm's translator rejects the function today, so none of this runs natively yet (Measurements).
- minivm's verifier types a local of type `any` as a reference and rejects it as an `i64.*` operand, so the fast path casts each operand with `REF_CAST $i64` after the `REF_TEST` (it cannot fail there); scratch locals of unboxed words are declared `i64`. minivm#377 (a branching cast, `BR_ON_CAST_FAIL`) folds the test and the cast into one instruction per operand.
- Values between 2^48 and 2^63 allocate a heap `I64` on every operation (minivm's wide-i64 path). This cliff is documented, not hidden.
- Containers of `int` hold int words; `list[int]` is an array of `any`. Narrowed element types for containers are not in P3. As map keys, inline words and heap `I64` cells compare by value in minivm; bigints compare by value because `builtins` hash-conses them (ADR 0013).
- The encoding touches `compiler` and `builtins` only; docs/compiler.md isolates it.

## Measurements

`BenchmarkReference` (`compiler/reference_bench_test.go`, docs/benchmarks.md) runs each kernel of `compiler/testdata` that has a reference program as spry's O2 program and as the hand-written `<kernel>.mvm`: bare `I64_*`/`I32_*` for values with a proven range, an `i64` accumulator with `*_OVF_S` and a cold path into `spry.int.add` otherwise. Both print CPython's output (`TestReferences`). Threaded is `interp.WithJIT(-1)`; JIT is `WithJIT(1)`, which compiles at the first back edge; a fresh interpreter per run, so compile time is inside the figure. Median of 3 runs of `-benchtime 5x`; one run is the whole program (setup included).

Machine: Apple M4 Pro, darwin/arm64, Go 1.26.2, minivm dc310dc2 (2026-11-28).

| Kernel | Threaded spry (ms) | Threaded ref (ms) | spry/ref | JIT spry (ms) | JIT ref (ms) | spry/ref | JIT compiled (spry / ref) |
|---|---|---|---|---|---|---|---|
| range_sum | 105.7 | 37.1 | 2.86 | 105.3 | 2.29 | 45.7 | no / yes |
| range_mix | 197.5 | 58.4 | 3.38 | 197.6 | 2.72 | 72.6 | no / yes |
| while_count | 19.5 | 16.3 | 1.19 | 2.42 | 2.24 | 1.07 | yes / yes |
| dot_float | 35.8 | 19.9 | 1.79 | 4.96 | 4.85 | 1.02 | yes / yes |
| list_sum | 78.2 | 41.8 | 1.88 | 81.8 | 41.6 | 1.95 | no / no |
| word_count | 183.4 | 130.5 | 1.40 | 185.7 | 132.4 | 1.40 | no / no |
| string_build | 1.10 | 1.11 | 0.99 | 1.46 | 1.36 | 1.08 | yes / yes |
| fib | 59.9 | 12.3 | 4.87 | 59.3 | 2.16 | 27.3 | no / yes |

Findings:

- The int-word loops are 2.9x (range_sum) and 3.4x (range_mix) the reference threaded. The reference's loop is 13 and 19 instructions against spry's 26 and 49: spry tests and casts the accumulator and the widened index (`ref.test`, two `ref.cast`), and keeps the floor-division sign correction (`rem_s`, `select`) although the index of a `range` is non-negative.
- The gaps that the table shows beyond the int word are not int-word costs: `dot_float` was 5.3x while it converted the `len(xs)` int word with a `ref.cast` in the loop and normalized both indices for a negative value; `len` is now an i32 where it is made and an index proven non-negative is not normalized (ADR 0015), which leaves a bare loop, 1.8x threaded and 1.0x under the JIT; `fib` (4.9x) tests, casts and checks every operand of its three operations because its parameter is an int word (the reference proves `n` in [0, 27] from the single call site, interprocedural narrowing in P4). `while_count` and `string_build` are within 1.2x: their loops are already bare.
- Under the JIT the reference compiles every kernel but the two over `[]any` and `map[string]any` (`list_sum`, `word_count`), where minivm declines the function for both programs; spry's int-word loops and `fib` are declined; `dot_float` compiles. `while_count` and `string_build` compile and run natively for both. Only `string_build` bridges to Go (string concatenation), in spry and the reference alike. The decline of the int-word accumulator is minivm#378 (a scalar cast result has the scalar kind), as before.

Result: the criterion (threaded within 3x of the reference, the JIT compiles it, nothing bridges) is met by `while_count`, `string_build` and `dot_float`; `range_sum` is 2.9x but the JIT does not compile it, `range_mix` is 3.4x. The status stays Proposed. The encoding is not changed. What remains of the cost is the int-word accumulator and the index handling, which move with minivm#378 and with interprocedural narrowing.

## Alternatives

- Plain `i64` with wraparound: fast but incorrect; violates the compatibility goal.
- `i64` with an `OverflowError` trap: deviates from CPython; may be offered as an opt-in flag later.
- Tagged pair (`i64` plus a nullable bigint ref): two slots per value, and containers still need a boxed form, so there would be two representations of one IR type. Rejected.
- Always bigint-capable boxed ints with no narrowing: correct but defeats the zero-cost rule. The int word with narrowing keeps the boxed form off proven paths.
