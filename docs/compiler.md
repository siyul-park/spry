# Compiler: SSA to minivm

Package: `compiler` (imports `ssa`, `interp`, `builtins` and minivm). Entry point:

```go
func Compile(p *ssa.Program, opts ...Option) (*interp.Program, error)
func WithLevel(level int) Option                    // minivm bytecode optimizer level, 0..3 (-X spry.opt)
func WithInstrument(events ...interp.Event) Option // planned: PEP 669 instrumentation (ADR 0017)

var ErrGen error // an unsupported construct, or output minivm rejects
```

The result is an `interp.Program` (ADR 0013): a minivm program built with `program.Builder` and `vmtypes.FunctionBuilder`, its source map (ADR 0014), class descriptors, imports and exports (ADR 0016). `program.Verify` runs on the output; a failure is a `GEN` error (wrapping `ErrGen`) with a dump of the program. SSA-level optimization is `optimize`; after emission the compiler runs minivm's bytecode optimizer at `WithLevel`, which keeps source IDs (ADR 0013, ADR 0014). `-X spry.opt` sets both levels. Opcode names are minivm's ([instruction set](https://github.com/siyul-park/minivm/blob/main/docs/instruction-set.md)).

Status: P3 (docs/roadmap.md), in progress. Implemented: scalar SSA (`i1`, `int` words, narrowed `i32`/`i64`, `f64`, `str`, `none`), control flow, static calls, globals, the source map and the host calls of `print`, `str`, `repr`, `int`, `float`, `abs`, `ord`, `chr` and `len`, the `math` functions, `sum`, `min`, `max`, `any`, `all`, `sorted`, `enumerate` and `zip` (below, Python builtins and Builtins loops), lists, tuples, `str`, dicts and sets (below, Containers), and iteration over them, classes (below, Calls and Classes: instances, fields, methods with virtual dispatch, `isinstance`, class methods, `None` attribute errors), and closures and function values (below, Closures), and generators (below, Generators: generator functions, `for`, `list()`, `next`, `send`, `yield from`, generator expressions). Everything else fails with an error wrapping `ErrGen` that names the operation or type: dicts and sets with tuple keys (the hashed table waits for minivm#374), `list(d.values())` and the other uses of a dict view that are not an iteration, `repr` of a container that holds instances, instances of a class that defines `__eq__` or `__hash__` as keys or items of a container (`dyn*`, the hashed table), iteration over anything but a list, a tuple, a `str`, a dict, a set and `d.keys()`/`values()`/`items()` (`for x in range(...)` is a counted loop and compiles), `dyn*`, a generator or iterator passed to a host function that is not a builtin loop (`list.extend`, `set.update`: the builtins `sum`, `min`, `max`, `any`, `all`, `sorted`, `list`, `tuple`, `set` and `dict` over a generator are compiled loops at the call site, and host-side resume waits on minivm#390), `gen.throw()`/`gen.close()` (not in the subset), `format` with a spec, and `WithInstrument`. Sections below say which parts are planned. The rest of this document is the design the implementation follows.

## Pipeline

```text
ssa.Program (optimized)
  → classes (ids, descriptors), imports, exports (functions of `ssa.Function.Export`), function constants
  → per function: liveness, local allocation, block order, stack scheduling
  → instruction selection, with the source map recorded per instruction
  → FunctionBuilder (labels, Try ranges (planned), source IDs) → program.Builder
  → minivm optimize at WithLevel → constant indices by function name
  → program.Verify → interp.Program
```

The entry function of the program (`Init` of `__main__`) is the top-level code of the minivm program, not a function constant: it is `interp.Func` 0 with `Const` -1, so Python shows no trampoline frame and the recursion limit counts the module frame once. Its `ret` is a jump to the end of the code (the top-level code cannot `RETURN`). Every other function with a body is one function constant named `module.name` (with the `#k` of a specialization), which is also the identity the compiler uses to find its constant index after minivm's optimizer renumbers the pool.

Files: `compiler.go` (entry, options, program assembly, type mapping), `lower.go` (per-function emission: blocks, edges, constants), `sched.go` (use counts, stack scheduling, liveness and local allocation), `select.go` (instruction selection for `f64`, `str`, `i1`, calls, globals), `int.go` (int words), `narrow.go` (narrowed integers and their conversions), `class.go` (classes), `builtin.go` (the Python builtins), `source.go` (source IDs and the position table).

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
| `dict<K,V>`, `set<T>` | map `K → V`, map `K → i1` | insertion-ordered minivm map keyed by `any` (int words), `i1`, `f64` or `string`; tuple keys are a `GEN` error until the hashed table (ADR 0013, minivm#374) |
| `@C` | struct `{classid i32, fields...}` | prefix layout, base fields first |
| `func(...)` | function or closure ref | the minivm function type of its signature; `any` when it has none |
| `cell<T>` | struct with one field | the field is the storage type of `T` (as a class field); `REF_NEW` cells hold scalars only |
| `gen<Y,S,R>` | coroutine ref | |
| `iter<T>` | iterator struct or host iterator | |
| `any` | `any` | |
| `T?` | the mapped reference type, null for `None` | |

## Integers

ADR 0004 fixes the representation and ADR 0015 the narrowing.

- **Narrowed** (`i32`, `i64`; ADR 0015): bare `I32_*`/`I64_*` operations on locals and block parameters declared `i32` or `i64`: no kind test, no overflow test, no `REF_*`. `add sub mul and or xor`, comparisons, `neg` (`0 - x`), `invert` (`x ^ -1`) and `select` map one to one. Shifts keep Python's meaning: a count that is not a nonnegative constant is tested (`count < 0`) and the cold block calls the int host function, which raises `ValueError`; the optimizer proved that the count is below the width, so the machine shift is Python's. `//` and `%` are `I*_DIV_S`/`I*_REM_S` plus the sign correction as a `SELECT` (`q - 1` or `r + b` when the remainder is nonzero and its sign differs from the divisor's; with a constant divisor the test is one comparison of the remainder with 0), so there is no branch. A divisor that is not a nonzero constant is tested (`b == 0`) and the cold block calls `spry.int.floordiv` or `spry.int.mod`, which raises `ZeroDivisionError` at the source position of the operation; a nonzero constant needs no test. `pow` and `truediv` are never narrowed (`optimize` does not produce them) and fail with `GEN`.
- **Conversions.** The word of an `i64` is the int word, so `i642int` emits nothing but the store into the `any` slot; `i322int` and `i322i64` are `I32_TO_I64_S`, `i642i32` is `I64_TO_I32`, and `int2i64` is the `REF_CAST $i64` the analysis proved (`int2i32` adds `I64_TO_I32`). minivm computes an `i64` result as an inline word and promotes it to a heap `I64` cell beyond 49 bits at the operation that produces it, not at the conversion, so a narrowed `i64` above 2^48 costs an allocation per operation, as an int word does; an `i32` never allocates. `clampi64` is `REF_TEST $i64`, a `REF_CAST` and two compare-and-`SELECT` pairs that saturate at plus or minus 2^62, and a bigint (the test fails) calls `spry.int.clamp62`, which returns the limit of its sign; it runs once, in the preheader of the loop.
- **Int words**: the fast path of ADR 0004 and a slow path calling the `builtins` int host function. A constant operand that fits `i64` needs no test. A constant that does not fit (a bigint literal) is built with `spry.int.parse` and the whole operation takes the host function. An operand that is the `i322int` or `i642int` of a narrowed value is known to be a word and is not tested, so `s += i` with a narrowed `i` tests one operand (the accumulator).
- The fast path's overflow test is `I64_ADD_OVF_S`/`SUB_OVF_S`/`MUL_OVF_S`, and `REF_TEST $i64` is native on ARM64, so the fast path never bridges once minivm compiles it. Today minivm's JIT rejects a function that applies `i64.*` operations to `REF_CAST` results, so int-word code runs threaded, while a function whose loop is fully narrowed (including an `i64` index clamped from a parameter) compiles natively (ADR 0004, Measurements).

Shape of `a + b` with both operands in locals (every int-word operand is a local or a constant: a value that the fast path reads three times is never left on the stack):

```text
local.get a; ref.test $i64; local.get b; ref.test $i64; i32.and; i32.eqz; br_if slow
local.get a; ref.cast $i64; local.get b; ref.cast $i64; i64.add_ovf_s
br_if ovf                       ; the wrapped result stays below the flag
done:  local.set r              ; (the result is stored, or consumed where the value is used)
...
ovf:   drop                     ; after the last block (cold)
slow:  local.get a; local.get b; const.get spry.int.add; call; br done
```

The `REF_CAST` is there for minivm's verifier: it types a local of type `any` as a reference, which `i64.*` operands do not accept, and `REF_CAST` yields the unknown kind that they do. It never fails after the `REF_TEST`. Scratch locals that hold unboxed words are declared `i64`. The slow path of every operation is emitted after the last block, so the fast path has no jump over it, and it leaves one result on the stack at the join, whatever lies below.

- `+ - *`: as above. `& | ^`, comparisons: no overflow branch. Unary `-` is `0 - a` checked; `~a` is `a ^ -1`.
- `//` and `%`: the divisor is tested for 0 and -1 (`b + 1` unsigned at most 1; a constant other than those needs no test), then `I64_DIV_S`/`I64_REM_S` and the floor correction with `SELECT`, with no branch. Both ZeroDivisionError and `INT64_MIN // -1` go to the host function, so no VM trap stands for a Python exception yet and the compiler records no `Trap` source.
- `<<`, `>>`: the count is tested in 0..62 (0..63 for `>>`), `<<` checks the result by shifting back; anything else is the host's.
- `/` on ints: both operands within 2**53 and a nonzero divisor convert exactly, so `F64_DIV` is correctly rounded; otherwise `spry.int.truediv`. `**` on ints is always `spry.int.pow`.
- `f64` `/` tests the divisor against 0.0 and the zero case calls `spry.float.truediv`, which raises; `//`, `%` and `**` on `f64` are `spry.float` host calls.

## Containers

- **Layout.** `list<T>` is a minivm array of the mapped `T` (`list<f64>` is `[]f64`, `list<int>` and `list<any>` are `[]any`, `list<str>` an array of strings, `list<none>` an array of `any`). A variadic `tuple<T...>` is the same array. A fixed `tuple<A, B>` is a struct with a field per item. A `str` is a minivm string (UTF-8); every operation counts code points, so index, slice, `len`, `find` and the others are host functions (`spry.str`), with an ASCII fast path. Locals check kinds only, so a `list<any>` slot may hold the `[]f64` that a host function returned for a `list<f64>`; `cast` is free except for a fixed tuple viewed as a variadic one, which gathers its fields into an array.
- **Checked operations.** `add.ovf`, `sub.ovf` and `mul.ovf` (ADR 0018) are `I64_ADD_OVF_S`, `I64_SUB_OVF_S` and `I64_MUL_OVF_S` on `i64` operands (`neg.ovf` subtracts from `I64_CONST 0`), then `BR_IF` on the flag to a cold block that drops the wrapped result, copies the arguments of the overflow edge and branches to its target; the hot path stores the result and takes the normal edge. `int2i64.ovf` is `REF_TEST $i64`, `BR_IF` to the cold block and `REF_CAST $i64`. A block that no path from the entry reaches without an overflow edge is the slow loop of a speculated loop: its int operations take the host function (`spry.int.add`, ...) without the inline kind test, as the reference programs' spill does, so that no `REF_TEST` or `REF_CAST` is in the function and minivm's JIT can compile the fast loop.
- **Index.** `index` and `setindex` on a list or variadic tuple are `ARRAY_GET`/`ARRAY_SET` with an i32 index: a narrowed `i32` (or `i64`, saturated) is used as it is and the `i322int` that produced it emits nothing; an int word is tested and saturated, a bigint calls `spry.int.index`, which raises `IndexError: cannot fit 'int' into an index-sized integer`. A negative index is normalized with `SELECT (i + len, i, i < 0)` (the index is kept with `LOCAL_TEE`), so the hot path has no branch, and an instruction marked `!nonneg` by `intrange` (docs/ssa.md) pushes its i32 index without it; an index that is still out of range makes the VM trap, and the `Trap` of the instruction's `Source` (`TrapListIndex`, `TrapListAssign`, `TrapTupleIndex`) names the `IndexError`. A constant index needs no select. `index` of a fixed tuple is `STRUCT_GET`.
- **Unpack.** An `unpack` whose users are all indices by a constant is not materialized: it checks the length (`ARRAY_LEN`, a cold block calls `spry.seq.unpack`, which raises the `ValueError`) and the items are `ARRAY_GET`s of the sequence.
- **Iteration.** The iterator of a list, variadic tuple, uniform fixed tuple (gathered into an array once) or `str` (`STRING_ENCODE_UTF32`, once) is two locals: the array and an i32 position that starts at -1. `next` is `pos += 1; pos < ARRAY_LEN`, so a list that grows during the loop is read as Python does, and `current` is `ARRAY_GET` (plus `spry.str.chr` for a `str`). There is no allocation per iteration and no host call for a list.
- **Dicts and sets.** `newdict` and `newset` push the entries and `MAP_NEW` gathers them (it takes the count from the stack). `d[k]` is `MAP_LOOKUP` and a branch on the presence flag whose cold block calls `spry.dict.missing(key)`, which raises `KeyError` with `repr(key)`; `del d[k]` and `s.remove(x)` compare `MAP_LEN` around `MAP_DELETE`; `k in d` is `MAP_LOOKUP`, `SWAP`, `DROP`; `d.get(k, default)` branches on the presence flag; `s.add` is `MAP_SET` with `true`. A bool used as a key of an int- or any-keyed table is converted to an int word first, so `True` and `1` are one key. The other methods (`setdefault`, `pop`, `update`, `copy`, `__eq__`, set `pop`, `union`, `intersection`, `difference`, `update`, `set(iterable)`) are `spry.dict` host functions on the map. A walk over a dict, a set or a view is `MAP_ITER` (one local) and two small helper functions compiled into the program, `spry.iter.done.<iterator type>` (`CORO_DONE`) and `spry.iter.take.<iterator type>` (`CORO_VALUE`, then `RESUME`, returning the key): minivm's JIT and bytecode optimizer decline a function that holds `RESUME` or `CORO_VALUE`, so no user function does (the zero-cost contract of ADR 0013). `current` calls `take` (and `MAP_GET` for values and items; items build the pair struct), and `next` compares `MAP_LEN` with the size kept in the second local, calls `spry.dict.changed` (`RuntimeError: dictionary changed size during iteration`) when they differ, and calls `done`. minivm#380 (iteration operations without `RESUME`) removes the helper calls. `list(d)` is `MAP_KEYS`. Views are never materialized: `dict.keys`, `values` and `items` are elided when only an iteration or `list` reads them.
- **Host functions.** `spry.seq` (`slice add mul eq contains count index pop insert extend reverse unpack`) works on any array or tuple representation, `spry.str` has the `str` methods, `spry.repr.value(x, type)` prints a list, tuple, dict or set from the IR type text of the operand and `spry.fmt` formats `int`, `float` and `str` with a spec.

## Locals and Scheduling

- A value stays on the operand stack when it is used once, by an operation in the same block that reads each operand once in order, and cannot raise (`f64`/`i1`/`str` arithmetic, comparisons, `select`, `concat`, `not`, `neg`; never an `int`, whose operands the fast path reads several times). The operation is emitted where it is used. Every other value gets a local, stored right after its definition (`LOCAL_SET`; a result nothing reads is dropped). `LOCAL_TEE` is not used yet.
- Locals are allocated by liveness: a dataflow over the blocks gives, for each value, the hull of the positions where it is live, and a linear scan over those intervals shares a slot between values of one type that never overlap. A function that needs more than 256 locals is a `GEN` error. Block parameters get locals of their own; an edge assigns them with a parallel copy (every argument is pushed, then the parameters are set in reverse order, so no temporary is needed), leaving out copies that are already in place.
- A compare that only feeds a branch is left on the stack and consumed by `BR_IF`; `select` becomes `SELECT`. A branch to the next block is a fall-through.
- The operand stack is empty across every instruction that can raise into a handler, and the arguments of an exception edge are stored to the handler's locals before the raising instruction, because nothing runs after the throw on that edge. A protected range is `FunctionBuilder.Try(start, end, catch, 0)`.
- Branches beyond minivm's signed 16-bit offset are not handled yet: such a function is a `GEN` error. The design is an inverted short branch over a chain of jumps through intermediate blocks.

## Instruction Selection

| SSA | minivm |
|---|---|
| constants | `I32_CONST`, `I64_CONST`, `F64_CONST`, `CONST_GET` (strings, functions) |
| `add sub mul neg` on `f64` | `F64_ADD`, `F64_SUB`, `F64_MUL`, `F64_NEG` |
| `truediv` | `F64_DIV` after `I64_TO_F64_S` for narrowed ints; zero test raises `ZeroDivisionError` |
| `pow` | `builtins` host function; small constant exponents on `f64` unrolled |
| `and or xor lshift rshift invert` | `I*_AND/OR/XOR/SHL/SHR_S`, `I*_XOR -1`; shift counts checked |
| comparisons | `I*_EQ/NE/LT_S/GT_S/LE_S/GE_S`, `F64_*`, `STRING_EQ/LT/...` |
| `is`, `isnot` | `REF_EQ`, `REF_NE` on instances and functions; against `None`, `REF_IS_NULL` (exact on an `any`: a scalar word is never null), then `I32_EQZ` for `isnot`; two non-`None` `any` operands are a `GEN` error, because minivm defines no identity for scalar words |
| `int2f64`, `f642int` | `I64_TO_F64_S`; host function with truncation checks |
| `box`, `unbox`, `cast` | none (an `any` slot holds the word), `REF_TEST` + `REF_CAST` with a `TypeError` raise, `REF_CAST` |
| `alloc @C`, `loadfield`, `storefield` | `STRUCT_NEW_DEFAULT` + class id, `STRUCT_GET`, `STRUCT_SET` |
| `nonnull` | `REF_IS_NULL` + `BR_IF` to a cold block that calls `spry.object.noattr(name)`, which raises `AttributeError: 'NoneType' object has no attribute 'name'`; then `REF_CAST` to the class struct |
| `newlist`, `index`, `setindex`, `len`, `append`, `slice` | `ARRAY_NEW`, negative-index normalization + `ARRAY_GET`/`ARRAY_SET`, `ARRAY_LEN`, `ARRAY_APPEND`, `ARRAY_SLICE` |
| `newtuple`, `unpack` | `STRUCT_NEW`, `STRUCT_GET` with a length check for sequences |
| `newdict`, dict `index`, `setindex`, `delindex`, `len` | `MAP_NEW`, `MAP_LOOKUP` + `KeyError` raise on a miss, `MAP_SET`, `MAP_DELETE`, `MAP_LEN`; hashed-table helpers for structural keys |
| `concat` on `str` | `STRING_CONCAT` |
| `len` on `str` | `spry.str.len` (code points; `STRING_LEN` is bytes) |
| `call @f` | `CONST_GET f; CALL`. `RETURN_CALL` is not used: a Python tail call keeps its frame in tracebacks and counts toward `RecursionError` |
| `call` of an extern | the typed host function chosen from the operand types (Builtins, below): `CONST_GET` of the import placeholder; `CALL` |
| `callclosure` | arguments, the closure ref, `CALL`; a callee that is a closure over nothing is the static `CONST_GET f`; `CALL` |
| `callmethod` | one possible implementation (exact receiver, or every class in the receiver's cone resolves the slot to one function): static `CONST_GET`; `CALL`. Otherwise the receiver's class id (`STRUCT_GET` 0) feeds a `BR_TABLE` to one block per implementation, each `CONST_GET`; `CALL` |
| `makeclosure` | captured cells, `CONST_GET f`, `CLOSURE_NEW`; a closure that captures nothing is `CONST_GET f` alone |
| `newcell`, `loadcell`, `storecell` | `STRUCT_NEW` (one field), `STRUCT_GET 0` (+ `REF_CAST`), `STRUCT_SET 0` |
| `loadglobal`, `storeglobal`, `delglobal` | `GLOBAL_GET`, `GLOBAL_SET`; bound flags for `NameError` |
| `iter`, `next`, `current` | per iterable kind: index loop state for lists, strings and tuples, `MAP_ITER` for dicts and sets, the shared resume helper for generators, `builtins` iterators otherwise |
| `makegen`, `yield`, `resume` | `CALL` of the coroutine function, `YIELD`, the shared resume helper (`RESUME`, `CORO_DONE`, `CORO_VALUE`) |
| `raise`, `reraise`, `landingpad` | `ERROR_NEW` around the instance + `THROW`; `THROW` of the caught `Error`; handler entry + landingpad helper (below) |
| `isinstance %v, @C` | class id from field 0 tested against the id ranges of the classes that derive from `C` (`id - lo` unsigned below the range length; one range for single inheritance); a value of unknown type is first matched by `REF_TEST` against the struct type of each class under `C` |
| `classobj @C` | the class object `type<@C>` is the class id, an `i32` constant; `typeof` is not lowered yet |
| `format %v, ''` | the `str` conversion of the operand type; a constant is converted at compile time |
| `dyn*` | `builtins` host functions (planned) |
| `unreachable` | `UNREACHABLE` |

Operations without a direct opcode (hashing, `repr`, bigint, formatting, sorting, most `str` methods) are host functions bound through imports.

## Closures

- A variable that a nested function reads or writes lives in a cell (docs/ssa.md): a struct with one field holding the variable (`fieldStorage`, so a cell holds any type; a `REF_NEW` cell holds scalars only, and `REF_SET` traps on the rest). The builder passes the cells as the captures of the nested function: they are minivm captures (`Function.Captures`), and a use of a capture parameter is `UPVAL_GET i`, never a local. `CLOSURE_NEW` copies the cells' refs into the closure, so the closures of one variable share it, and a loop variable captured by lambdas is read late as in CPython.
- A function value is the function constant when it captures nothing (`f = g`, passing a `def`, a list of functions) and a closure otherwise. A call whose callee is the former is a static call (and JIT-friendly); the call of any other value pushes the arguments and the ref and `CALL`s.
- A free variable that may not be bound yet has a `cell<i1>` flag; its `NameError` raise, when no handler is around it, is `spry.object.raise("NameError", msg)` and `UNREACHABLE` (a recursive nested `def` reads itself through such a flag). Every other raise is still a `GEN` error.
- The repr of a function is `<function qualname at 0x7f0000000000>` (the qualified name of `Func.QualName`, a fixed address as for instances: docs/subset.md).

## Calls and Classes

- Every SSA function with a body is one function constant. Externs are import placeholders (ADR 0013, ADR 0016).
- A class is a minivm struct with the class id in field 0 and the fields in the order `ssa.Class.Fields` gives (prefix layout is valid because the checker admits one field-carrying base chain, docs/subset.md), so a base-typed value holds an instance of any subclass (`REF_CAST` to a base struct accepts an extension of it). Scalar fields (`i1`, `f64`, `str`, `int` words, `any`) have their own type; a field of a class, container or nullable type is an `any` slot (struct types never name each other) and is read back with a `REF_CAST` to its type. A nullable class `C?` is an `any` slot; `nonnull` casts it to the struct.
- Class ids are the preorder numbers of the tree of first bases (every class of `Program.Classes`, builtin ones included, appears in `interp.Program.Classes` at its id with module, bases and fields), so the classes that derive from `C` have one contiguous run of ids and `isinstance` is a range test; a class reached through a later base adds a run.
- A method slot is dispatched by the analysis of the whole program: the classes that can be the receiver are the class and its subclasses, and a slot that resolves to one function in all of them is a static call. Otherwise it is a `BR_TABLE` on the class id (see the table). Every implementation of a slot has the parameters of the first (ADR 0013), so the blocks of one table share the call signature.
- `alloc @C` is `STRUCT_NEW_DEFAULT` with the struct of `C` and a `STRUCT_SET` of the class id; the constructor is the `__init__` call the builder emits after it. An instance is a key of a dict or set by identity (`any` keys, `REF_EQ`-like map identity); a class with `__eq__`/`__hash__` takes the `dyn*` path and is a `GEN` error until the hashed table exists.
- Exceptions: a user exception class is a class struct that starts with the `BaseException` fields (Exceptions below); `interp` reads them by name in `Class.Fields` (docs/interp.md).
- Default and keyword arguments are resolved by the builder; a `dyncall` is the dynamic call of Dynamic operations below, which applies no defaults.

## Exports

A function with `ssa.Function.Export` (`types.WithExports`, ADR 0016) becomes an `interp.Export{Const, Module, Name, Type}`: `Module` is its module name (`__main__`), `Name` its qualified name and `Params` the Python names of the parameters (for the errors of `interp.Call`) and `Type` the `builtins.Signature` of its IR parameters and result (`int`, `f64`, `i1`, `str`, and `none` for the result), which is the signature at the boundary and the type of its constant. The compiler adds the constant of each export to the pool, since no call site does for a function nothing calls. minivm's `CompactPass` drops a function constant that no code names, whatever the program wants to call by name, and has no option to keep one. After the optimizer the compiler puts the export constants back at the end of the pool (a workaround until minivm#404 adds optimizer roots; a program with no exports does nothing here): compaction counts what every function of the pool refers to, so an export's own constants are kept and renumbered, and the restored function is valid as is. A program without exports compiles as before.

## Dynamic operations

ADR 0019. Statically typed code never reaches any of this; each operation has an inline fast path where one exists and a cold dispatch.

- `Callable[[A], R]` is a minivm function type. A call is `CALL` on the typed ref; `unbox` to it is `REF_TEST` and `REF_CAST` with `spry.dyn.callfail` on the cold failure edge (`TypeError: 'int' object is not callable`). A builtin or method used as a value is a wrapper function constant (`len`, `abs`, `str`, `repr`, `int`, `float` and `bool` dispatch on the class id first). A function value converted to another signature goes through an adapter (`adaptFunc`), never `REF_CAST` (minivm's verifier rejects it); defaults, `*args`, keyword-only parameters, starred and keyword calls of an unknown callee, `type(x)` of an `any` and class objects as values are `GEN` errors. An `any` callee is one inline test and cast when the program makes one function type of that arity into a value, else the helper `spry.dyn.call.<n>`.
- `dynbinop` tries the inline `i64` path (overflow and any non-`i64` operand leave for the slow path), then `f64`, then the mixed int/float path, then `spry.dyn.<dunder>(a, b)`; `a += b` tries `__i*__` first. With user classes the helper finds both class ids (`spry.dyn.classid`, `REF_TEST` per struct layout) and calls the `__op__` methods in CPython's order (subclass priority, reflected method, `NotImplemented` falls through) before the host function, which implements the builtin cases and the `TypeError` messages. Without user classes the helper is the host function. The methods it calls are the entries of `ssa.Class.Methods` under their plain dunder names, built from the generalized specialization.
- `dyngetattr` and `dynsetattr` are `spry.dyn.getattr.<name>` and `spry.dyn.setattr.<name>`: `BR_TABLE` on the class id to a block per class with the attribute (field access after `REF_CAST`, or a bound method closure), `spry.dyn.attrfail` otherwise. A builtin container operation reaching `dynGetAttr` (`__setitem__` on an `any`) is a `GEN` error, because no class provides it.
- `is` of two non-None `any`, container or str operands is `REF_EQ`; against None it is `REF_IS_NULL`. A None-typed field, global or parameter is an `any` slot holding the null ref.
- Every dynamic path tests before it casts (`spry.dyn.to.<type>`, host `spry.dyn.coerce`); `print`, `str` and `repr` of an `any` call a class's `__str__`/`__repr__` through the dispatch helper (`dynText`). `dyngetattr` of a name that one class has is a test and a field read.
- `isinstance` of an `any` against `int`, `bool`, `float`, `str`, `bytes`, `list`, `tuple` or `dict` is `spry.dyn.isinstance(v, name)`.
- Sequences: `<`, `<=`, `>`, `>=` of two lists or two tuples and `+`, `*` of tuples are `spry.seq` host functions; a fixed tuple operand whose elements share one type is gathered into an array. `divmod` is the floor quotient and the modulo from the host in a struct; `round(x)` and `round(x, n)` of a float are `spry.float.roundint` and `spry.float.round` (exact, ties to even).

## Generators

A generator function is a minivm coroutine function: calling it returns a coroutine ref, `yield` is `YIELD`. Consumers never contain `RESUME`: they call shared helper functions that resume, test `CORO_DONE` and read `CORO_VALUE`. minivm's JIT declines functions containing `YIELD`/`RESUME`, so this keeps loops over generators eligible. `StopIteration` is materialized only when the program catches it. `gen.throw()` and `gen.close()` follow minivm's lowering guide (a pending-throw slot that the generator tests after each `YIELD`, emitted only for generators the program throws into or closes); the subset has neither (`TYP150`), so the slot is not emitted yet.

- **Calling.** The declared result of a generator function is `any` (the handle), whatever it returns, and a handle is an `any` slot. `makegen` is a `CALL`. Items, sent values and the returned value travel as `any`; the reader casts back as for a dict value.
- **Lazy start.** A coroutine function runs to its first `YIELD` when called, so the body starts with `ref.null; yield; drop` (the lazy start of the guide) and the first resume enters the source. `ret %v` is `RETURN` of the value (null for none), which becomes the value of the finished coroutine.
- **Helpers.** `spry.gen.resume(g, sent) -> i1` (a generator that is done stays done and answers false: Python raises `StopIteration` again where minivm traps `RESUME`; otherwise `RESUME`, then `not CORO_DONE`) and `spry.gen.value(g) -> any` (`CORO_VALUE`: the item after true, the returned value after false). `resume` and `current` are calls of them, `current` followed by the cast of its type. All generator types are `any` handles, so the signatures coincide and one pair serves the program (`unit.helper` builds each shared helper once; the dict iteration helpers use it too).
- **Iterators that leave a function.** A generator expression takes the iterator of its first iterable as a parameter. An `iter` that anything but `next` and `current` reads is a coroutine handle with the same protocol: `iter` over a list, a variadic tuple, a uniform tuple or a `str` calls `spry.iter.array.<type>` / `spry.iter.str`, and `range(a, b, c)` as a value is `spry.iter.range` (i64 words; a zero step raises `ValueError`). `next` and `current` on such an iterator, on a parameter or on a call result are the resume and value helpers; an iterator that stays in its function keeps its two locals. An iterator over a dict view that leaves its function is a `GEN` error.
- **`next(g)`.** The builder emits the `StopIteration` raise on the empty path; it is an ordinary `raise` of a `StopIteration` built inline.

## Exceptions

ADR 0013 fixes the model.

- **Layout.** Every exception class has the `BaseException` fields first, in one prefix layout: class id, `args`, `__cause__`, `__context__`, `__suppress_context__`, `__traceback__`. Builtin exception classes get them from the stub members (`ssa/extern.go`); a user subclass adds its own fields after them, so any instance can be cast to `BaseException` to read them. `__traceback__` holds the `Error` the instance was caught with (its payload is the instance) and is opaque to Python code.
- **Construction.** A builtin exception built by user code (`ValueError("x")`, a `super().__init__(...)`) is a `STRUCT_NEW` inline, with `args` and the fields CPython derives (`SystemExit.code`, `StopIteration.value`); no host call. A user class without `__init__` stores its arguments as `args`.
- `raise %e`: `ERROR_NEW` with the instance as payload and code `ErrorCodeUserBase` + class id, then `THROW`. Frames are recorded by minivm when the error is caught or escapes, not at the raise. A raise caught in its own function is a plain jump to the handler, and calls `spry.exc.record` first so the instance still carries the frames.
- **Handler tables.** A function with a handler has `instr.Handler` entries (`Start`, `End`, `Catch`, `Depth` = params + locals) built from the SSA exception edges; adjacent ranges that share a catch are merged, and a range is split around the cold blocks the lowerer emits later. `Catch` is a small stub that stores the `Error` to a local and jumps to the landing code of the block. `Depth` restores the operand stack, so nothing but the locals is live across a raising instruction. The disassembly prints `; handler start=... end=... catch=... depth=...` for each entry. A function without a handler has no table and no extra code (zero cost).
- **Landing helper.** `landingpad` calls the shared helper `spry.exc.landing(err) -> instance`, built once per program with `unit.helper`. A payload `Error` of a user code is the instance itself, so the fast path reads `ERROR_GET` and returns it with no host call. Any other `Error` (a host failure, a `builtins.Raise`, a VM trap) goes to the import `spry.exc.make`, which builds the instance and records the `Error` in `__traceback__`. The original `Error` is kept so that `reraise` throws it again and the frames of the first raise survive.
- **`except`.** `isinstance` on the landing value against the class-id runs of the class table (one preorder id space for builtin and user classes, so a class and its subclasses are one range) and `br` implement the clauses; there is no `excmatch` op. `except (A, B) as e` is one test per class.
- **Chaining.** The builder stores `__context__` of an exception raised inside a handler (the exception being handled is pushed and popped by `caughtAs`); `raise ... from` stores `__cause__` and `__suppress_context__`. `interp` follows both when it prints the chain and cuts each traceback at the frames the chained exception shares with its parent, as CPython does.
- `finally` and `with` are explicit in the CFG (`landingpad` ... `reraise`). `reraise` throws the stored `Error`, or a new one for an instance that was never caught.
- **Traps and host errors.** A VM trap or a host function that fails is turned into an instance only where a handler catches it, by `spry.exc.make` through the source map (ADR 0014). A handler-free path still raises through `interp.translate`.
- `RecursionError` comes from minivm's frame and stack overflow traps; `interp` sets the limits to CPython's recursion limit.
- Known gap: a module-level `except ... as e` whose name is reused by a later handler makes `e` an `any` global, and reading `e.args` through it yields an undefined value. Tests use distinct names until the builder unbinds the name at the end of each handler, as CPython does.

## Python builtins

The stubs declare `print`, `repr`, `int`, `float`, `abs` and the like with `any` parameters and tuples, which the compiler does not materialize for scalars. It selects the typed host function from the static type of each operand instead of adding Python-level externs to the `builtins` table: the table keeps one function per operand type in the reserved modules, and the compiler owns the dispatch on `ssa.Function.Source`. `box` emits nothing (an `any` slot holds the word of the value), so the compiler looks through it.

| Python | Lowering |
|---|---|
| `print(a, b, sep=, end=)` | the tuple of the call is not built; each item becomes a `str` (below), items and separators known at compile time are joined at compile time, the parts are joined with `STRING_CONCAT`, and one `spry.str.write` call writes them. A computed `sep` or `end` (a `str`, or `str?` that is `None`) is read through `spry.str.dflt` at run time. `print(*items)` and a tuple that is not a literal call `spry.str.writeall` with the tuple, `sep` and `end`. `flush` has no effect (every write goes straight to the writer of the interpreter); `file` must be `None`, otherwise a `GEN` error |
| `str(x)`, `format(x, '')`, f-string field | `str` is the value, `spry.int.str`, `spry.float.str`, `spry.bool.str` or `spry.none.str` |
| `repr(x)` | `spry.str.repr` for `str`, the `str` conversion for the other scalars |
| `int(x)` | `str`: `spry.int.parse`; `f64`: `spry.float.toint`; `i1`: `I32_TO_I64_S`; `int`: the value |
| `int(s, base)` | `spry.int.parsebase` (`str` operand; base 0 reads the prefix) |
| `float(x)` | `int`: `spry.int.tofloat`; `f64`: the value; `i1`: `I32_TO_F64_S`; `str`: `spry.float.parse` |
| `abs(x)` | `int`: an i64 word is tested and negated inline with the overflow check (`I64_SUB_OVF_S`, `SELECT`), a bigint and `-2**63` take `spry.int.abs`; `f64`: `F64_ABS` |
| `ord(c)`, `chr(i)` | `spry.str.ord` (a `str` of one character), `spry.str.chrint` |
| `math.sqrt(x)` | `F64_SQRT`; a NaN result of a non-NaN operand (a negative one) takes the cold path `spry.math.sqrt`, which raises CPython 3.14's `ValueError: expected a nonnegative input, got -1.0` |
| `math.floor(x)`, `math.ceil(x)` | `F64_FLOOR`/`F64_CEIL` then `F64_TO_I64_S` when the magnitude is below 2**62; otherwise the cold path `spry.math.floor`/`ceil` (a bigint, or `OverflowError`/`ValueError` for infinity and NaN) |
| `math.fabs`, `math.isnan`, `math.isinf` | `F64_ABS`, `F64_NE x x`, `F64_ABS` then `F64_EQ inf` |
| `math.pi`, `e`, `tau`, `inf`, `nan` | `F64_CONST` at each read |
| `math.sin`, `cos`, `tan`, `atan`, `atan2`, `exp`, `log` (with an optional base), `log2`, `log10`, `pow`, `isqrt` | `spry.math.*` host functions (minivm has no such instruction); `gcd` and `hypot` (variadic) are not lowered |
| `sum`, `min`, `max`, `any`, `all`, `sorted` | prelude functions compiled with the program (below, Builtins loops); no host function walks the operand |
| `for ... in enumerate(...)` / `zip(...)`, and the same in a comprehension or as the argument of `list`, `tuple`, `set`, `dict` | one loop over the iterables themselves, with a counter for `enumerate`; the items go to the target without a tuple. `enumerate` or `zip` used as a value anywhere else is not lowered |
| `len(s)` on `str` | `spry.str.len` |

## Builtins loops

`sum`, `min`, `max`, `any`, `all` and `sorted` resolve in the checker to prelude functions (`types/lib/builtins.py`, docs/typing.md) that loop over the operand once, so a generator is consumed as CPython does and nothing is handed to a host function. A call of `sum`, `min`, `max`, `any` or `all` whose only argument is a generator expression is folded by the SSA builder at the call site (`ssa/buildfold.go`): the accumulator is a synthetic variable of the enclosing function, the loop is the generator's own loop, no list is built, and the callee (`__sum__`, `__sumf__`, `__min__`, `__max__`, `__any__`, `__all__`) is then unused and left out of the program (`link` tolerates a function the optimizer removed). `any` and `all` leave the loop at the first hit, so the side effects of the generator stop where CPython's do. Other generator expressions (`sorted`, `list`, `tuple`, `set`, `join`) are evaluated into a list first (`inline`). `sum` of floats is `__sumf__`, which uses CPython's Neumaier compensation (`sum([0.1] * 10)` is `1.0`); `sum` of strs raises CPython's `TypeError`. `min` and `max` have a variant per `key=`, `default=`, two operands and more: they take one pass with the best item, and with `key=` the best key, so `key` runs once per item and, in the two-operand form, `key(a)` runs before `key(b)`. Two ordering rules follow CPython: `min(nan, 1.0)` is `nan` and `min(1.0, nan)` is `1.0`, so floats are never lowered to `F64_MIN`. `sorted` of floats, ints and strs without `key=` is `spry.seq.sort`, a stable host sort; the rest is the compiled merge sort over two buffers. Not lowered: `key=` given a builtin or method as a value (`key=len`, a `dyncall`, step 17b), `sorted` of tuples (the `<` of tuples).

## Builtins

`builtins` provides the host functions the imports bind to (ADR 0013): bigint operations, `str`, `bytes`, `list`, `dict` and `set` methods without opcodes, `print`, `repr`, `hash`, formatting, exceptions, `dynbinop`/`dyngetattr`/`dynsetattr`/`dyncall`. Hot ones are written directly against minivm's host-function interface; others are plain Go functions converted by the codec. The prelude functions of the `builtins` stub (`__sorted__`, `__min__`, `__max__`, `__sum__`, `__sumf__`, `__any__`, `__all__`, docs/typing.md) are Python and compiled with the program: a generator operand is consumed by a compiled loop (a host function resumes a coroutine only after minivm#390) and compiled code is faster than a nested host-to-VM call.

| Item | Contract |
|---|---|
| `builtins.Runtime` | `NewRuntime(stdout)` is the per-interpreter state: the bigint table and the writer of `print`. `Lookup(module, name)` returns an `Extern`: the `builtins.Signature` and the `*interp.HostFunction` of an import. |
| Reserved modules | Typed fast paths and the int slow path are not Python-visible and use `spry.int` (`add sub mul floordiv mod pow lshift rshift and or xor neg abs invert eq ne lt le gt ge str parse hash tofloat truediv`), `spry.str`, `spry.seq`, `spry.dict` (`missing changed setchanged eq copy update setupdate setdefault pop setpop intersect difference`), `spry.repr` and `spry.fmt` (Containers above; `spry.str` also has `len print write repr`), `spry.float` (`str truediv floordiv mod pow toint`), `spry.bool` and `spry.none` (`str`). |
| Int word | A parameter or result of `int` is `any`: an i64 word (inline, or a heap `I64` beyond 49 bits) or a ref to a `*builtins.Bigint`. `builtins.Int` reads one; `Runtime.NewInt` makes one, as an i64 word whenever the value fits int64 and otherwise as the bigint hash-consed in the table, which `Bigint.Close` leaves when the VM frees it. |
| Ownership | Parameters are borrowed; each `KindRef` result is one reference owned by the VM. |
| Failure | `*builtins.Raise{Class, Message}` raises a builtin exception that `interp` turns into an instance; `*builtins.Exception` carries an instance built by compiled code and owns one reference that the recovering code releases with `Release`. |

## Instrumentation

Planned (ADR 0017; `WithInstrument` is not implemented yet). With `WithInstrument`, the compiler adds host calls for the requested PEP 669 events at the points ADR 0017 lists, and a function-wide handler for `PY_UNWIND`. Without it, nothing is added.

## Output and Dumps

- `-X spry.dump=asm` prints `Program.Print`: the program as minivm text: function names and positions in the format's `name` and `position` lines, the source line (`; file:line`) before the first instruction of each line, and block labels (`; @b3`) and local names when bytecode optimization is off.
- `-X spry.emit=<path>` (P5) writes the minivm text program (with positions) and `<path>.map` (functions, sources, classes, imports, exports).

## Source Map

Every emitted instruction carries the source ID of the SSA instruction it was selected from, including the slow paths and the edge copies of a `jump` or `br`; `Program.Sources` has one entry per SSA instruction that emitted code (`Trap` is `TrapNone` until the lowering of VM traps lands: ZeroDivisionError comes from host functions). `Func` has `Name` (the last component of the qualified name), `QualName` (`ssa.Function.Source`), `Module`, `File` and `Line` (from `ssa.Function.Pos`); at level 0 also `Locals` (the names of `Param.Var` and `Instr.Var`, with the slot each value was given; several names may share a slot) and `Labels` (`bN` at the ip of the first instruction of each block).

## Testing

- Golden tests: each `compiler/testdata/<kernel>.py` is compiled at O0 and O2 to `<kernel>.O0.mvm` and `<kernel>.O2.mvm` (minivm text from `Program.Print`), generated with `go test ./compiler/... -update`. Every golden parses (after comment stripping) and passes `program.Verify`. Assertions on the listings state the zero-cost contract: a static call is `CONST_GET` + `CALL`, an int add has two `REF_TEST`, one checked add and one cold host call, `f64` code has no `REF_*` and no `LOCAL_SET` for single-use values, a constant divisor has no zero test. They run the SSA optimizer at the level of the listing (O0 runs none, O2 runs `optimize.Run` with verification after each pass): a loop over narrowed ints (`for i in range(10)`) has no `REF_*`, no overflow test and no host call, and the accumulator of such a loop is the only int word it tests; a variable divisor has one zero test and a constant one none.
- Reference programs: eight kernels (`range_sum`, `range_mix`, `while_count`, `dot_float`, `list_sum`, `word_count`, `string_build`, `fib`) have a hand-written `<kernel>.mvm`, never generated: the best correct program for the kernel. Values with a proven range are bare `I64_*`/`I32_*`; an accumulator is an `i64` local with `*_OVF_S` and a cold path into the `spry.int.add` host function. A reference links against the same builtins imports as spry's output (a function constant named like a host function, with an `unreachable` body, is an import). `<kernel>.expected` is CPython's recorded stdout (`-update`). Tests: the reference prints the `.expected` text, as do spry's O0 and O2; `TestReferenceStructure` logs the loop length and opcode difference between spry O2 and the reference and fails only on the per-kernel rules of its table (no `call`, and no `ref.*` where spry achieves it today, in the hot loop of either); `TestReferenceJIT` logs what the JIT compiled for each; `BenchmarkReference` times both (docs/benchmarks.md).
- Execution tests (`compiler/testdata/exec/*.py` with `.expected`) compile each program at levels 0 to 3, run it with `interp` and compare stdout, the exit code (1 for an uncaught exception) and the traceback with `python3.14`. `.expected` is stdout, a line `exit: N`, then stderr; `-update` records it from python3.14 with the script directory stripped from paths. Caret lines (`^` and `~`) are dropped from both sides because `Exception.Format` draws only `^` (docs/interp.md).
- Every ip of every function resolves to a source, at every level; `program.Verify` passes on all output.

## Related

- docs/interp.md, docs/ssa.md, docs/architecture.md
- ADR 0001, 0004, 0013, 0014, 0015, 0016, 0017
