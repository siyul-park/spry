# 0018: Speculative integers

- Status: Accepted. Builds on ADR 0004 (int words) and ADR 0015 (range narrowing).

## Context

ADR 0015 narrows every int whose interval it can bound. What it cannot bound is an accumulator (`s += i`, `x = x * 3 + 1`): it stays an int word (ADR 0004), and every iteration pays `REF_TEST`, `REF_CAST` and `I64_ADD_OVF_S` plus the branches around them. Measured against the hand-written reference programs (`compiler/testdata/<kernel>.mvm`, ADR 0004 Measurements), the unbounded accumulator is the whole gap of the integer kernels:

| Kernel | Threaded spry/ref | JIT spry/ref | JIT compiles spry |
|---|---|---|---|
| range_sum | 2.9x | 46x | no |
| range_mix | 3.4x | 73x | no |
| fib | 4.9x | 27x | no |
| list_sum | 1.9x | 2.0x | no (reference neither) |

The `REF_CAST` also makes minivm's JIT decline the function (minivm#378), so the 46x and 73x are the cost of staying in the interpreter. The references show the target: the accumulator is an `i64` local, the add is `I64_ADD_OVF_S`, and the overflow edge leaves for a cold path that runs the rest of the loop on int words.

Everything needed is a property of the program, not of a value: a loop-carried int that only meets constants, narrowed values and other such ints through `+`, `-`, `*` and `-x` is an `i64` until an operation overflows, and CPython's answer for the overflowing iteration onward is the int-word loop that ADR 0004 already describes.

## Decision

Speculate unbounded ints as `i64` with overflow exits, in a new `optimize` pass `speculate` that runs from O2, after `intrange`.

**IR.** Five checked operations on `i64` with an overflow edge, modeled like the exception edge (docs/ssa.md): `add.ovf`, `sub.ovf`, `mul.ovf`, `neg.ovf` take `i64` operands and return `i64`; `int2i64.ovf` takes an `int` and returns `i64`. The normal edge continues with the result; the overflow edge (`Instr.Except`, printed `ovf`) is taken instead, without a result, when the machine result is not the mathematical one (for `int2i64.ovf`, when the int word is a bigint).

```text
%2 = add.ovf %s, %i : i64 -> normal b3(%2), ovf b5
```

**Pass.** For an innermost loop (no cycle inside it but the back edges to its header) without exception edges:

1. Speculated set V: the greatest set of `add`/`sub`/`mul`/`neg` results of type `int` and block parameters of type `int` in the loop such that each operand is in V or a leaf (a constant that fits `i64`, the int of a narrowed value, or an int defined before the loop) and every argument of a parameter is in V or a leaf. An int read inside the loop (a list element, a call result, a floor division) is not a leaf: it would need a kind test in every iteration, so a loop whose accumulator adds such a value (`s += x` over a list) keeps int words. The loop is skipped unless V holds a loop-carried parameter and an operation.
2. Versions: the original loop stays as the slow loop on int words. A fast copy carries V as `i64`, uses `*.ovf` for the operations of V, compares V with leaves as `i64`, and meets every other use of a V value with `i642int` (free at run time).
3. Entry: the edges that enter the loop go to a new preheader. A leaf that is an int word (a parameter, an earlier result) is checked once with `int2i64.ovf` whose overflow edge enters the slow loop at its header; a constant and the int of a narrowed value enter without a check.
4. Overflow: each `*.ovf` of the fast copy has its own overflow block. It converts the live V values to int, recomputes the operation on int words, and enters a clone of the rest of the iteration (the blocks reachable from the operation without passing the header), which runs on int words and jumps to the header of the slow loop. The clone is the "corresponding point of the slow loop": entering the slow blocks themselves in the middle of an iteration would break SSA dominance, because their values would have no definition on that path.
5. Exits: every edge that leaves the loop goes through a new block per exit target that joins the fast copy, the slow loop and the clones, and that carries the values the code after the loop reads. The fast copy passes `i642int` of its V values there.

Skipped: a loop with more than 64 instructions, or whose clones (one per operation of V) would add more than 512 instructions, or that holds an exception edge, or with an exit whose target is also reached from elsewhere while it reads a value of the loop. A loop that contains an inner loop is skipped; the inner loop is speculated on its own. A loop is never speculated twice (its fast copy holds exception edges).

**Compiler.** `*.ovf` lowers to `I64_*_OVF_S` and `BR_IF` to a cold block that drops the wrapped result, copies the edge arguments and branches; `int2i64.ovf` to `REF_TEST $i64`, `BR_IF` to the cold block and `REF_CAST $i64`. The fast loop holds no `REF_*`.

**Correctness.** CPython's result is unchanged: the fast copy computes exactly what the int words compute while no operation overflows (the same mathematical values), and the first overflow transfers to code that is the int-word program from that operation on. Bigint inputs never enter the fast copy. The optimizer tests evaluate programs with accumulators that start near 2^63 and overflow mid-loop, and compare with the unoptimized program.

## Consequences

- The integer kernels run the loop of the reference programs: an `i64` accumulator with one checked add and no tests or casts. Measured (ADR 0004): `range_sum` 2.9x to 2.3x threaded and 46x to 1.14x under the JIT, `range_mix` 3.4x to 3.0x and 73x to 1.7x, and the JIT compiles both. The slow loop takes the host function for each int operation instead of the inline kind test, so the function holds no `REF_TEST` or `REF_CAST` when no leaf needs a check (constants and narrowed values only, as in `range_sum`), which is what lets minivm's JIT compile it; a leaf that is an int word adds its one `REF_TEST` and `REF_CAST` in front of the loop, and minivm may decline that function until minivm#378 is fixed (not measured).
- Code size: one fast copy, plus one clone of the rest of the iteration per speculated operation, plus a preheader and exit blocks; bounded by the thresholds above. Loops over the thresholds keep int words.
- A value above 2^48 allocates a heap `I64` where it is converted to an int word (ADR 0004); inside the fast copy it is a bare `i64`.
- `i64` is now a type that can be a loop-carried accumulator: ADR 0015's rule that `intrange` is the only producer of narrowed types gives way to "`optimize` is"; the builder still never produces them.
- A loop with an inner loop gets no speculation of its own accumulators (the inner loop does); an accumulator carried by both is checked once per outer iteration.
- Optimization, not correctness: O0 and O1 keep int words and the property test compares levels.

## Alternatives

- Deoptimization in minivm (an overflow trap that rebuilds the int-word frame): the cleanest, but needs frame reconstruction in the interpreter and the JIT, and a minivm change this repository does not own.
- Keep int words and wait for minivm#378/#377 (a branching cast): removes the cast but not the kind test per operand or the `any` accumulator; the measured gap against the reference stays above 2x.
- A cold path per operation without versioning (the old int word with `i64` inside): the accumulator still lives in an `any` slot, so each iteration unboxes and reboxes it. Rejected.
- Entering the slow copy mid-iteration: needs SSA repair of the original loop (every value live across the entry becomes a parameter). Rejected for the clone of the iteration's tail, which keeps the slow loop unchanged.
