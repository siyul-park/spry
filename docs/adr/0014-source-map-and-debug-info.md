# 0014: Source map and debug information

- Status: Accepted

## Context

A minivm `RuntimeError` and a caught `types.Error` report frames as `(function heap address, ip)`; the debugger and the profiler use the same pair. Python needs more at run time: tracebacks name the file, line, function and the source columns of the failing expression (PEP 657 carets), `pdb` sets breakpoints by line and prints locals by name, `cProfile` reports `filename:lineno(function)`, and `-X spry.dump=asm` should show which source and which SSA block each instruction came from.

CPython keeps this in each code object: `co_name`, `co_qualname`, `co_firstlineno`, `co_varnames` and the location table read by `co_positions()` (start and end line and column per instruction). JavaScript source maps key generated positions to indices into `sources` and `names` tables that the consumer resolves. minivm takes the second shape: a function (and the top-level code) may carry `Name` and `Positions`, a run-length table from ip to an opaque `uint32` source ID (0 is none), which its bytecode optimizer keeps through every rewrite (a merged operation keeps the first source, an inlined body its callee's, an emitted support instruction the one it serves). Execution never reads it.

## Decision

The compiler emits source IDs into the minivm program and the tables that resolve them into `interp.Program`.

```go
type Func struct {
	Const                        int    // constant index of the function; -1 for the top-level code
	Name, QualName, Module, File string // co_name, co_qualname, module name, file name
	Line                         int    // co_firstlineno
	Locals                       []Local // unoptimized code only
	Labels                       []Label // unoptimized code only
}
type Source struct {
	Func     int            // index into Program.Funcs
	Pos, End token.Position // source range of the SSA instruction
	Trap     Trap           // the Python exception a VM trap here stands for; TrapNone if none
}
type Local struct { Name string; Slot int }
type Label struct { Name string; IP int } // SSA block name → ip
```

- **Source IDs.** Source ID `n` names `Program.Sources[n-1]`. Each SSA instruction gets one ID, and one more for each trapping operation whose Python meaning differs from the instruction's first (an index normalization and its `ARRAY_GET` share one); every emitted instruction carries the ID of the SSA instruction it was selected from, so every ip of every function resolves, before and after minivm's optimizer.
- **Functions.** `types.Function.Name` is `module.qualname` (with the `#k` suffix of a specialization), for minivm's own dumps. `Const` is read after bytecode optimization, by function identity (ADR 0013). After minivm `interp.New`, `interp` maps the heap address of each function constant (`Const(i).Ref()`, stable after the snapshot clone) to its entry; heap address 0 is the top-level code. Closures report the address of their function and coroutines keep theirs, so one lookup serves every frame.
- **ip convention.** The innermost frame reports the faulting instruction; caller frames report return addresses, so lookups for callers use `ip - 1`. A host call pushes no frame: for a host-raised exception the innermost frame is the `CALL`. A frame that a host function's call into the VM adds has no call site of its own.
- **Lookup.** `Program.Position(fn, ip)` takes `fn`, an index into `Funcs`, finds that entry, reads the ID with `instr.Find` on its `Positions` and returns the `Func` and the `Source`.
- **Names.** `Name`, `QualName`, `Module` and `File` come from `ssa.Function` (`Source` is the qualified name); `Line` comes from a new `ssa.Function.Pos`. `Locals` maps the local slots that hold a Python variable to its name, from the variable name the SSA builder records on block parameters and definitions (`ssa.Instr.Var`); compiler temporaries have no entry. Bytecode optimization renumbers slots and moves blocks, so `Locals` and `Labels` are recorded only when it is off (`-m pdb`, O0).
- **Traps.** A site that can trap with a Python meaning records the exception it stands for (`IndexError` with the container kind, `ZeroDivisionError` with the operator, ...), so trap translation does not guess from the trap code alone (ADR 0013).
- **Text.** `Program.Print` writes the minivm disassembly with source lines interleaved, and labels when present (`-X spry.dump=asm`). The minivm text program carries the positions; the tables serialize as JSON beside it, versioned with a `version` field.

## Consequences

- Tracebacks, `pdb`, `cProfile`, `trace` and the assembly dump share one table and one lookup.
- A lookup is a binary search on the function's positions and an index into `Sources`; it costs nothing at run time unless something asks.
- Optimized code stays mappable: a fault inside a fused or merged instruction reports the first source it came from, a column range CPython might draw one expression wider.
- `ssa` gains `Function.Pos` and `Instr.Var`; they print only with `WithPositions`, so SSA goldens without positions do not change.

## Alternatives

- Positions inside the bytecode (no-op marker instructions): costs dispatches on the hot path and changes JIT eligibility. Rejected.
- Line numbers only, without columns: loses PEP 657 carets that CPython 3.14 prints. Rejected.
- A spry-side table keyed by `(function, ip)`: invalid after minivm's optimizer, which would then have to stay off. Rejected now that minivm keeps source IDs.
- Keying functions by `*types.Function` pointer at run time: the snapshot clone in minivm `interp.New` replaces every function object. Rejected.
