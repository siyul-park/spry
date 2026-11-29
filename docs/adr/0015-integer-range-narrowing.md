# 0015: Integer range narrowing

- Status: Accepted. Supersedes the `.nochk` plan of ADR 0011 and docs/ssa.md.

## Context

ADR 0004 represents an unnarrowed `int` as an int word: every operation pays kind tests and an overflow test. The zero-cost rule (docs/architecture.md) asks that statically resolved integer code compile to bare machine operations. ADR 0011 planned `.nochk` instruction variants for P4: the same `int` type with an unchecked operation. An operation flag cannot change how a value is stored, though: the local, block parameter or field that holds a proven-small int would still be declared `any` and still be tested on every read. The representation has to be in the type.

minivm's own constraints point the same way. Array indices and lengths (`ARRAY_GET`, `ARRAY_LEN`, `MAP_LEN`) are `i32`. The ARM64 JIT handles `i32` everywhere but restricts `i64` (entry unboxing of 49-bit payloads, on-stack replacement, tail-call groups and generic call returns).

Range analysis also needs loops whose induction variables it can see. Today every `for` lowers to `iter`/`next`/`current`, so `for i in range(n)` hides `i` behind an opaque `current`.

## Decision

- **Narrowed types.** The IR gains `i64` beside `i32`. Both are machine integers without Python overflow semantics; the builder never produces them for `int`. Only the `intrange` pass of `optimize` retypes an `int` value to `i32` or `i64`. Conversions are `int2i32`/`i322int` and `int2i64`/`i642int`; widening to `int` emits no code (the int word of an `i64` is the same word).
- **Counted loops.** The SSA builder lowers `for x in range(...)` (with `range` resolved to the builtin, not shadowed) to a counted loop with an explicit induction variable, instead of `iter`/`next`/`current`. The behavior, including a step of 0 raising `ValueError` and the loop variable after the loop, is unchanged.
- **Analysis.** `intrange` computes intervals over SSA with per-edge facts for block parameters (a branch on `i < n` narrows `i` on the true edge), widening at loop headers. Sources of bounds: constants, `len()`, counted-loop induction variables bounded by `range` arguments, `ord()`, masks (`x & c`), `%` by a constant, `min`/`max` of bounded values, and comparisons.
- **Narrowing rule.** A value is narrowed to `i32` when its interval fits 32 bits, else to `i64` when it fits 64 bits, and each operation is checked on its result interval (no blanket margin). `//` and `%` keep floor semantics (sign correction on `I64_DIV_S`/`I64_REM_S`); `INT64_MIN // -1`, negation of `INT64_MIN` and shifts by 64 or more are never narrowed; division by zero still raises.
- **Counted loops with an unbounded stop.** `for i in range(n)` with `n` an int word (a parameter, a call result) has no bound for `i`. `intrange` puts `%s = clampi64 %n : i64` in the preheader, which saturates `n` at plus or minus 2^62, and compares `i` against it, so `i` is bounded and narrows to `i64`. Conditions: the step is a constant with 0 < |step| <= 4, the start is proven within plus or minus 2^61, and the stop is fixed before the loop (a constant, a parameter, or defined in a block that dominates the preheader). Then `i` stays within plus or minus (2^62 + 4), which fits `i64`. The clamped loop runs exactly like the original until `i` reaches 2^62; they differ only for a loop that iterates at least (2^62 - 2^61)/4 = 2^59 times (about 18 years at 1 ns per iteration), which cannot be observed. The same holds for a negative step. A loop with a larger constant step is narrowed only when its stop is itself bounded, with no clamp; a non-constant step or an unbounded start is not narrowed. Values that grow without a bound (accumulators like `s += i`) stay int words, with `i642int` where a narrowed value meets one (free at run time).
- **Lengths and indices.** `len()` is bounded by [0, 2^31-1] and is retyped `i32` at its definition (`ARRAY_LEN` and `MAP_LEN` already give an `i32`, so the round trip through the int word is gone, and with it the `ref.cast` that made minivm's JIT decline the function). A use that needs an `int` converts there. An `index` or `setindex` on a sequence whose index interval is non-negative is marked `!nonneg`; the compiler omits the normalization of a negative index (`SELECT`) and keeps the VM bounds trap. Conversions are still placed at their uses; hoisting loop-invariant ones to the preheader is not done, because the interval a conversion needs may come from a fact of the block that uses it.
- **Never narrowed.** Globals, cells, parameters and results of exported, virtual or closure-called functions, except-edge arguments, and container elements. Their representation is part of a contract other code relies on. Interprocedural narrowing (a parameter of a function called only from narrowed call sites, narrowed with its callers in the same specialization) is deferred to P4; `intrange` works on one function at a time.
- **Pass manager.** `optimize.Run(p, level, opts...)` runs the passes of a level in order; `optimize.WithVerify()` verifies after each pass, which tests always do.
- **Levels.** `intrange` runs at `-X spry.opt=1` and above; the default level is 2. Level 0 keeps every `int` as an int word, which tests use to compare narrowed and unnarrowed output.
- **Text.** `i32` and `i64` print and parse like other types; `ssa.Verify` checks that `int2*`/`*2int` connect the representations and that narrowed values never reach a never-narrowed position.

## Consequences

- Typical hot loops (`for i in range(len(xs))`, counters, index arithmetic, masked hashing) compile to bare `I32_*`/`I64_*` operations with no tests and no boxing, and `i32` indices feed `ARRAY_GET` directly.
- The P4 items "counted loops" and "`.nochk` operations" move into P3; `.nochk` is not added at all.
- `optimize` exists in P3 with a pass manager, `intrange` and the verifier after each pass in tests; the other passes stay in P4.
- Narrowing is an optimization: correctness never depends on it, and the property test compares programs at O0 and O2.

## Alternatives

- `.nochk` operation variants (ADR 0011): cannot change storage, so locals and block parameters stay boxed. Rejected.
- Narrowing in the compiler: the analysis would live outside the SSA tools (printer, verifier, goldens) and could not be tested as an SSA pass. Rejected.
- Deferring narrowing to P4: P3's benchmark comparison would measure the boxed path only. Rejected by the zero-cost goal.
