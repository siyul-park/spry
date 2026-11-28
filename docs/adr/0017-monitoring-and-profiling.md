# 0017: Monitoring, profiling and debugging

- Status: Accepted

## Context

Python tooling is built on standard event models: `sys.settrace`/`sys.setprofile` and, since 3.12, `sys.monitoring` (PEP 669), with events such as `PY_START`, `PY_RETURN`, `LINE`, `CALL` and `RAISE`. `cProfile`, `trace` and `pdb` are clients of those models, and their output formats (the `pstats` report and `marshal` file, `trace` listings, `pdb` commands) are what users and tools (snakeviz, IDEs) expect.

minivm offers a hook called every `WithTick(n)` instructions and a sampling profiler of `(function, ip, opcode)`. With `WithTick(1)` the hook sees every instruction but fused and native code are disabled, and raise, unwind and handled events would have to be inferred from frame-depth differences; VM traps have no opcode to observe. CPython 3.12 solved the same problem for PEP 669 by instrumenting bytecode: events are compiled in only when a tool asks for them.

## Decision

- **Events.** `interp.Monitor` is a consumer-supplied interface with PEP 669 event names: `PY_START`, `PY_RESUME`, `PY_RETURN`, `PY_YIELD`, `PY_UNWIND`, `CALL`, `C_RETURN`, `C_RAISE`, `LINE`, `RAISE`, `RERAISE`, `EXCEPTION_HANDLED`. Each event carries the code information of the source map (file, qualified name, first line) and the offset and line (ADR 0014). `interp.WithMonitor(m)` installs it.
- **Instrumentation.** `compiler.WithInstrument(events)` compiles the program with host calls for the requested events: at function entry and resume, before returns and yields, at the first instruction of each line, around calls (including builtins lowered to single opcodes, so `list.append` still produces a `CALL` as in CPython), at raise sites and handler entry, plus a function-wide handler that reports `PY_UNWIND` and rethrows. Without instrumentation nothing is emitted; with it the JIT stays enabled.
- **Debugger.** `pdb` needs exact locals and stepping, so it compiles the program without bytecode optimization and runs it on minivm's hook with `WithTick(1)` (JIT off, exact locals), with breakpoints resolved from the source map (ADR 0014) and locals named from `Func.Locals`.
- **Command line.** `spry -m cProfile [-s key] [-o file] script` (and `-m profile`) prints CPython's report layout (`ncalls tottime percall cumtime percall filename:lineno(function)`, built-ins as `{built-in method builtins.print}`) and writes `pstats` files in CPython's `marshal` format. `spry -m trace --trace|--count script` prints `trace` module output. `spry -m pdb script` supports `break` (`file:line` or function), `continue`, `step`, `next`, `return`, `where`, `list`, `p name` and `quit`; `p` with an expression is a `# spry-divergence` (no `eval` until P5).
- **Guest API.** `sys.settrace`, `sys.setprofile` and `sys.monitoring` called from Python code are P5: they need run-time instrumentation changes and calls back into Python from the event source.

## Consequences

- Monitoring has zero cost when off, and moderate cost when on, as in CPython 3.12.
- One source map serves tracebacks, profiles, traces and the debugger.
- A profile needs a recompile with instrumentation; `cli` does this for `-m cProfile` and `-m trace`, and embedders pass `compiler.WithInstrument`.
- Times differ from CPython; the report format and the `pstats` file do not.

## Alternatives

- Events synthesized from minivm's hook at `WithTick(1)`: disables fused and native code for every profile, and cannot see traps or handler entry. Kept for `pdb` only.
- minivm's sampling profiler mapped to Python frames: useful for low-overhead profiling but not what `cProfile` reports. May be added later as a separate option.
- Guest `sys.monitoring` in P3: needs Python callbacks from the event source and dynamic re-instrumentation. Deferred to P5.
