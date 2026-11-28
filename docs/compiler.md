# Compiler: SSA to minivm

Package: `compiler` (imports `ssa`, `interp`, `builtins` and minivm). Entry point:

```go
func Compile(p *ssa.Program, opts ...Option) (*interp.Program, error)
func WithLevel(level int) Option                    // minivm bytecode optimizer level, 0..3 (-X spry.opt)
func WithInstrument(events ...interp.Event) Option // PEP 669 instrumentation (ADR 0017)
```

The result is an `interp.Program` (ADR 0013): a minivm program built with `program.Builder` and `vmtypes.FunctionBuilder`, its source map (ADR 0014), class descriptors, imports and exports (ADR 0016). `program.Verify` runs on the output; a failure is a `GEN` error with a dump of the offending function. SSA-level optimization is `optimize`; after emission the compiler runs minivm's bytecode optimizer at `WithLevel`, which keeps source IDs (ADR 0013, ADR 0014). `-X spry.opt` sets both levels. Opcode names are minivm's ([instruction set](https://github.com/siyul-park/minivm/blob/main/docs/instruction-set.md)).

Status: planned for P3 (docs/roadmap.md). This document is the design the implementation follows.

## Pipeline

```text
ssa.Program (optimized)
  → classes, imports, exports, function constants
  → per function: liveness, local allocation, block order, stack scheduling
  → instruction selection, with the source map recorded per instruction
  → FunctionBuilder (labels, Try ranges, long-branch fallback, source IDs) → program.Builder
  → minivm optimize at WithLevel → constant indices by function identity
  → program.Verify → interp.Program
```

## Type Mapping

| SSA type | minivm | Notes |
|---|---|---|
| `i1` | `i1` | comparisons, `bool` |
| `i32`, `i64` | `i32`, `i64` | narrowed `int` (ADR 0015) and internal counters |
| `int` | `any` (int word) | `i64` word or bigint ref (ADR 0004) |
| `f64` | `f64` | |
| `str` | string | UTF-8; `STRING_*` ops |
| `bytes` | `[]i8` | |
| `none` | null `ref` | |
| `list<T>` | array of the mapped `T` | `list<f64>` is `[]f64`; `list<int>` is `[]any` |
| `tuple<...>` | struct | one field per element |
| `dict<K,V>`, `set<T>` | map `K → V`, map `K → i1` | insertion-ordered minivm map; structural keys use the hashed table (ADR 0013) |
| `@C` | struct `{classid i32, fields...}` | prefix layout, base fields first |
| `func(...)` | function or closure ref | |
| `cell<T>` | `REF_NEW` cell | |
| `gen<Y,S,R>` | coroutine ref | |
| `iter<T>` | iterator struct or host iterator | |
| `any` | `any` | |
| `T?` | the mapped reference type, null for `None` | |

## Integers

ADR 0004 fixes the representation and ADR 0015 the narrowing.

- **Narrowed** (`i32`, `i64`): bare `I32_*`/`I64_*` operations, `I32_*` for array indices and lengths. Floor division and modulo add the sign correction to `I*_DIV_S`/`I*_REM_S`; a zero divisor still raises `ZeroDivisionError` (an explicit test, recorded as a trap site).
- **Int words**: the fast path of ADR 0004 (two `REF_TEST $i64`, the operation, an overflow test) and a slow path calling the `builtins` int host function. A comparison of an int word with a narrowed value tests one operand only. `int2i64` is a `REF_CAST` the analysis proved; `i642int` emits nothing.
- The fast path's overflow test is `I64_ADD_OVF_S`/`SUB_OVF_S`/`MUL_OVF_S`, and `REF_TEST $i64` is native on ARM64, so the fast path never bridges.

## Locals and Scheduling

- SSA values used once by the next instruction stay on the operand stack; others get a local. A definition followed by its use is `LOCAL_TEE`.
- Locals are allocated by liveness (interference over the block order), so module initializers stay under minivm's 256-local limit; block parameters share a local with their incoming values when they do not interfere, else edges get parallel copies resolved with temporaries.
- A compare that only feeds a branch becomes `BR_IF`; `select` becomes `SELECT`.
- The operand stack is empty across every instruction that can raise into a handler, and the arguments of an exception edge are stored to the handler's locals before the raising instruction, because nothing runs after the throw on that edge. A protected range is `FunctionBuilder.Try(start, end, catch, 0)`.
- Branches beyond minivm's signed 16-bit offset use a long-branch fallback (an inverted short branch over a jump through an intermediate block); there is no size error.

## Instruction Selection

| SSA | minivm |
|---|---|
| constants | `I32_CONST`, `I64_CONST`, `F64_CONST`, `CONST_GET` (strings, functions) |
| `add sub mul neg` on `f64` | `F64_ADD`, `F64_SUB`, `F64_MUL`, `F64_NEG` |
| `truediv` | `F64_DIV` after `I64_TO_F64_S` for narrowed ints; zero test raises `ZeroDivisionError` |
| `pow` | `builtins` host function; small constant exponents on `f64` unrolled |
| `and or xor lshift rshift invert` | `I*_AND/OR/XOR/SHL/SHR_S`, `I*_XOR -1`; shift counts checked |
| comparisons | `I*_EQ/NE/LT_S/GT_S/LE_S/GE_S`, `F64_*`, `STRING_EQ/LT/...` |
| `is`, `isnot` | `REF_EQ`, `REF_NE` (word equality for scalars) |
| `int2f64`, `f642int` | `I64_TO_F64_S`; host function with truncation checks |
| `box`, `unbox`, `cast` | none (an `any` slot holds the word), `REF_TEST` + `REF_CAST` with a `TypeError` raise, `REF_CAST` |
| `alloc @C`, `loadfield`, `storefield` | `STRUCT_NEW_DEFAULT` + class id, `STRUCT_GET`, `STRUCT_SET` |
| `nonnull` | `REF_IS_NULL` + `BR_IF` to an `AttributeError` raise |
| `newlist`, `index`, `setindex`, `len`, `append`, `slice` | `ARRAY_NEW`, negative-index normalization + `ARRAY_GET`/`ARRAY_SET`, `ARRAY_LEN`, `ARRAY_APPEND`, `ARRAY_SLICE` |
| `newtuple`, `unpack` | `STRUCT_NEW`, `STRUCT_GET` with a length check for sequences |
| `newdict`, dict `index`, `setindex`, `delindex`, `len` | `MAP_NEW`, `MAP_LOOKUP` + `KeyError` raise on a miss, `MAP_SET`, `MAP_DELETE`, `MAP_LEN`; hashed-table helpers for structural keys |
| `concat` on `str` | `STRING_CONCAT` |
| `len` on `str` | `builtins` host function (code points; `STRING_LEN` is bytes) |
| `call @f` | `CONST_GET f; CALL`; `RETURN_CALL` in tail position for self and mutual recursion |
| `call` of an extern | `CONST_GET` of the import placeholder; `CALL` |
| `callclosure` | `CALL` on the closure ref |
| `callmethod` | exact receiver: static `CALL`; otherwise method table of the receiver's class id |
| `makeclosure` | captured values, `CONST_GET f`, `CLOSURE_NEW`; inside, `UPVAL_GET`/`UPVAL_SET` |
| `newcell`, `loadcell`, `storecell` | `REF_NEW`, `REF_GET`, `REF_SET` |
| `loadglobal`, `storeglobal`, `delglobal` | `GLOBAL_GET`, `GLOBAL_SET`; bound flags for `NameError` |
| `iter`, `next`, `current` | per iterable kind: index loop state for lists, strings and tuples, `MAP_ITER` for dicts and sets, the shared resume helper for generators, `builtins` iterators otherwise |
| `makegen`, `yield`, `resume` | `CALL` of the coroutine function, `YIELD`, the shared resume helper (`RESUME`, `CORO_DONE`, `CORO_VALUE`) |
| `raise`, `reraise`, `landingpad` | `ERROR_NEW` around the instance + `THROW`; `THROW` of the caught `Error`; handler entry + landingpad helper (below) |
| `isinstance %v, @C` | class id from field 0, compared with the class and subclass id range or ancestor table |
| `typeof`, `classobj` | class object table indexed by class id |
| `format`, `dyn*` | `builtins` host functions |
| `unreachable` | `UNREACHABLE` |

Operations without a direct opcode (hashing, `repr`, bigint, formatting, sorting, most `str` methods) are host functions bound through imports.

## Calls and Classes

- Every SSA function with a body is one function constant. Externs are import placeholders (ADR 0013, ADR 0016).
- A class is a minivm struct with the class id in field 0 and the fields in the order `ssa.Class.Fields` gives (prefix layout is valid because the checker admits one field-carrying base chain, docs/subset.md). Method tables are constant arrays of function refs indexed by method slot, one per class, reached from a constant table indexed by class id.
- Default and keyword arguments are resolved by the builder; `dyncall` goes through `builtins`.

## Generators

A generator function is a minivm coroutine function: calling it returns a coroutine ref, `yield` is `YIELD`. Consumers never contain `RESUME`: they call one shared helper function per generator signature that resumes, tests `CORO_DONE` and reads `CORO_VALUE`. minivm's JIT declines functions containing `YIELD`/`RESUME`, so this keeps loops over generators eligible. `StopIteration` is materialized only when the program catches it. `gen.throw()` and `gen.close()` follow minivm's lowering guide: a pending-throw slot that the generator tests after each `YIELD`, emitted only for generators the program throws into or closes.

## Exceptions

ADR 0013 fixes the model.

- `raise %e`: `ERROR_NEW` with the instance as payload and code `ErrorCodeUserBase` + class id, then `THROW`. Frames are recorded by minivm when the error is caught or escapes, not at the raise.
- A handler block starts with the landingpad helper, which reads the `Error`: a payload instance passes through; a host-raised instance is recovered from the error's cause; a VM trap is translated through the source of the faulting frame (ADR 0014), which names the class and message. The helper cuts `Error.Frames` at the catching frame for `__traceback__`.
- `isinstance` on the landingpad value and `select`/`br` implement `except` clauses; there is no `excmatch` op.
- `finally` and `with` are explicit in the CFG (`landingpad` … `reraise`).
- `RecursionError` comes from minivm's frame and stack overflow traps; `interp` sets the limits to CPython's recursion limit.

## Builtins

`builtins` provides the host functions the imports bind to (ADR 0013): bigint operations, `str`, `bytes`, `list`, `dict` and `set` methods without opcodes, `print`, `repr`, `hash`, formatting, exceptions, `dynbinop`/`dyngetattr`/`dynsetattr`/`dyncall`. Hot ones are written directly against minivm's host-function interface; others are plain Go functions converted by the codec. The prelude functions of the `builtins` stub (`__sorted__`, `__min__`, `__max__`, `__sum__`, docs/typing.md) are Python and compiled with the program, because a host function cannot resume a coroutine and is slower than compiled code.

| Item | Contract |
|---|---|
| `builtins.Runtime` | `NewRuntime(stdout)` is the per-interpreter state: the bigint table and the writer of `print`. `Lookup(module, name)` returns an `Extern`: the `builtins.Signature` and the `*interp.HostFunction` of an import. |
| Reserved modules | Typed fast paths and the int slow path are not Python-visible and use `spry.int` (`add sub mul floordiv mod pow lshift rshift and or xor neg abs invert eq ne lt le gt ge str parse hash tofloat`), `spry.str` (`len print`), `spry.float`, `spry.bool` and `spry.none` (`str`). |
| Int word | A parameter or result of `int` is `any`: an i64 word (inline, or a heap `I64` beyond 49 bits) or a ref to a `*builtins.Bigint`. `builtins.Int` reads one; `Runtime.NewInt` makes one, as an i64 word whenever the value fits int64 and otherwise as the bigint hash-consed in the table, which `Bigint.Close` leaves when the VM frees it. |
| Ownership | Parameters are borrowed; each `KindRef` result is one reference owned by the VM. |
| Failure | `*builtins.Raise{Class, Message}` raises a builtin exception that `interp` turns into an instance; `*builtins.Exception` carries an instance built by compiled code and owns one reference that the recovering code releases with `Release`. |

## Instrumentation

With `WithInstrument`, the compiler adds host calls for the requested PEP 669 events at the points ADR 0017 lists, and a function-wide handler for `PY_UNWIND`. Without it, nothing is added.

## Output and Dumps

- `-X spry.dump=asm` prints `Program.Print`: the disassembly of each function with its qualified name, the source line before the first instruction of each line, and labels (`b3:`) when bytecode optimization is off.
- `-X spry.emit=<path>` (P5) writes the minivm text program (with positions) and `<path>.map` (functions, sources, classes, imports, exports).

## Testing

- Golden tests: `compiler/testdata/*.py` compiled at O0 and O2 to `.asm` listings (generated with `-update`). They assert the zero-cost contract: a loop over narrowed ints has no `REF_*`, a typed `list<f64>` loop has no boxing, a static call is `CONST_GET` + `CALL`, a generator consumer has no `RESUME`.
- Execution tests compile a snippet, run it with `interp` and compare stdout, stderr and exit code with CPython-recorded output.
- Every ip of every function resolves to a source, at every level; `program.Verify` passes on all output.

## Related

- docs/interp.md, docs/ssa.md, docs/architecture.md
- ADR 0001, 0004, 0013, 0014, 0015, 0016, 0017
