# 0004: Integer representation

- Status: Proposed (encoding chosen; acceptance waits for the fast-path benchmark in P3)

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
- **Acceptance.** The status moves to Accepted when the P3 benchmark step measures the fast path threaded and under the ARM64 JIT, and the numbers are recorded here.

## Consequences

- Correct Python integer semantics everywhere, including `**`, `//`, `%` and conversions.
- An unnarrowed operation costs two kind tests, the checked operation and two branches: about nine dispatches in the threaded tier. On ARM64 the JIT checks `REF_TEST` by the NaN-box tag (minivm#356) and lowers `I64_ADD_OVF_S`/`SUB` to `ADDS`/`SUBS` with a flag test and `MUL` to an `SMULH` comparison (minivm#357), so no operation bridges to Go.
- minivm's verifier types a local of type `any` as a reference and rejects it as an `i64.*` operand, so the fast path casts each operand with `REF_CAST $i64` after the `REF_TEST` (it cannot fail there); scratch locals of unboxed words are declared `i64`. minivm#377 (a branching cast, `BR_ON_CAST_FAIL`) folds the test and the cast into one instruction per operand.
- Values between 2^48 and 2^63 allocate a heap `I64` on every operation (minivm's wide-i64 path). This cliff is documented, not hidden.
- Containers of `int` hold int words; `list[int]` is an array of `any`. Narrowed element types for containers are not in P3. As map keys, inline words and heap `I64` cells compare by value in minivm; bigints compare by value because `builtins` hash-conses them (ADR 0013).
- The encoding touches `compiler` and `builtins` only; docs/compiler.md isolates it.

## Alternatives

- Plain `i64` with wraparound: fast but incorrect; violates the compatibility goal.
- `i64` with an `OverflowError` trap: deviates from CPython; may be offered as an opt-in flag later.
- Tagged pair (`i64` plus a nullable bigint ref): two slots per value, and containers still need a boxed form, so there would be two representations of one IR type. Rejected.
- Always bigint-capable boxed ints with no narrowing: correct but defeats the zero-cost rule. The int word with narrowing keeps the boxed form off proven paths.
