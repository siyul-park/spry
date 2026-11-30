# SSA IR

Package: `ssa`. Imports `ast` and `token` (constants and positions) and the standard library; never minivm. `optimize` operates on this IR, and the builder (`Build`, which also imports `types`) produces it.

Design reference: `golang.org/x/tools/go/ssa` (structure), Braun et al. "Simple and Efficient Construction of SSA Form" (builder). The data model has block parameters and no phi nodes; the text shows the same.

## Structure

```text
Program   → Modules, Classes, Entry
Module    → Name, Globals, Functions, Init
Global    → Name, Type, Module
Class     → Name, Bases, Fields [Name, Type, Owner], Methods [Name, Func], Extern
Function  → Name, Source, Module, Params, Captures, Result, Export, Generator, Yield, Send, Blocks (nil = extern)
Block     → Index, Params, Instrs, Preds, Succs
Value     → *Param | *Instr (defines a result) | *Const (inline operand)
Instr     → Op, ID, Typ, Args, Succs [Edge], Except *Edge, Callee, Global, Class, Attr, Pos, End
Edge      → Block, Args
```

- One `Instr` struct and an `Op` table (name, operand count, auxiliary kind, flags). Print, Parse and Verify are driven by the table.
- Globals belong to modules; the main module is `__main__`. Classes belong to the program and their names are unique in it. `Source` is the Python qualified name.
- A block ends in exactly one terminator or in an instruction with an exception edge. The entry block takes no parameters; function parameters and captures are visible everywhere.
- Constants are inline operands, there is no `const` op. `Pos` and `End` are `token.Position` values and are printed only with `WithPositions`. `Function.Pos` is the position of the `def`, `lambda` or module start. `Instr.Var` and `Param.Var` name the Python variable a definition, function parameter or block parameter stands for (the first variable a value is written to; compiler temporaries have none), for debugger locals (ADR 0014). `Function.Pos` and `Var` are also printed only with `WithPositions`.
- No maps appear in the data model. One unexported `finish()` per function numbers anonymous parameters, blocks and results in order and recomputes `Preds` and `Succs` (one entry per edge); Parse and the builder both end with it.

## IR Types

| IR type | Meaning | minivm target |
|---|---|---|
| `i1` | bool | `i1` |
| `i32` | narrowed machine integer (produced by `optimize` only) | `i32` |
| `i64` | narrowed machine integer (produced by `optimize` only) | `i64` |
| `int` | Python int, full Python semantics including values beyond 64 bits | `i64` fast path / `ref` (ADR 0004) |
| `f64` | float | `f64` |
| `str`, `bytes` | immutable sequences | `ref` |
| `none` | unit | no value |
| `any` | boxed dynamic value | `any` |
| `list<T>`, `dict<K,V>`, `set<T>` | containers | `ref` |
| `tuple<T1,...,Tn>`, `tuple<T...>` | fixed-size aggregate, or a variadic tuple whose elements all have type `T` | `ref` |
| `@C` | instance of class `C` | `ref` |
| `func(P1,...) -> R` | function value | closure `ref` |
| `cell<T>` | mutable cell shared by closures | `ref` |
| `gen<Y,S,R>` | generator that yields `Y`, receives `S`, returns `R` | coroutine `ref` |
| `iter<T>` | iterator over `T` | `ref` |
| `type<@C>` | the class object `C` | `ref` |
| `T?` | `T` or None, for every reference type (`@C?`, `list<int>?`, `str?`, `(func() -> int)?`) | `ref` |

There is no `bigint` type: `int` covers it, and the compiler splits fast and slow paths (ADR 0004). `i32` and `i64` are machine integers without Python overflow semantics; only the `intrange` pass of `optimize` produces them (ADR 0015) and the builder never does. Narrowed types appear only as the types of block parameters and of the results and operands of the operations in Narrowed Integers below. Types are structural except classes, which are nominal. `any` appears only where inference yielded `Any`.

## Instruction Set

Notation: `%v = op operands : type`. Every instruction that defines a value prints its result type. "Raises" marks operations that may carry an exception edge.

| Category | Instructions |
|---|---|
| Arithmetic | `add sub mul` (int or f64, raise-free); `floordiv mod pow` (int or f64) and `truediv` (int,int or f64,f64 → f64) raise; `lshift rshift` raise; `and or xor` (int); `neg` (int or f64), `invert` (int), `not` (i1) |
| Comparison | `eq ne lt le gt ge` on two operands of one scalar type; `is isnot in notin`; all → `i1` |
| Conversion | `int2f64`, `f642int`, `box` (T → any), `unbox` (any → T, raises TypeError), `cast` (reference to reference); between integer representations `int2i32`, `int2i64`, `i322int`, `i642int`, `i322i64`, `i642i32`, `clampi64` (see Narrowed Integers) |
| Checked | `add.ovf sub.ovf mul.ovf` (i64, i64 → i64), `neg.ovf` (i64 → i64), `int2i64.ovf` (int → i64): each carries an overflow edge (see Checked Operations) |
| Memory | `alloc @C`, `loadfield %o.f`, `storefield %o.f, %v`, `nonnull %o.name` (raises AttributeError on None; the result is the non-nullable type), `newlist`, `newtuple`, `newdict` (key, value, ...), `newset`, `index`, `setindex`, `delindex`, `slice %c, lo, hi, step` (bounds are int or none), `len`, `append`, `unpack %seq : tuple<...>` (checks the length, raises ValueError) |
| Calls | `call @f(args)` (static, never a generator), `callclosure %c(args)`, `callmethod %o.m(args)` (method found through the bases of the static class), `dyncall %f(args)` (all `any`) |
| Closures | `makeclosure @f [captures]` → `func(params) -> result`; `newcell %v`, `loadcell %c`, `storecell %c, %v` |
| Globals | `loadglobal @g`, `storeglobal @g, %v`, `delglobal @g` (the last two raise NameError) |
| Iteration | `iter %x` → `iter<T>`; `%ok = next %it : i1` advances; `%v = current %it : T` reads the value after a true `next` |
| Strings | `concat`, `format %v, %spec` |
| Exceptions | `raise %e`, `reraise %e` (terminators; they carry no edge), `landingpad : any` (first instruction of a handler block), `isinstance %v, @C` → `i1`, `typeof %v` → `any` (the class of a value, for `__exit__`), `classobj @C` → `type<@C>` (the class object, the `cls` of a classmethod) |
| Generators | `makegen @f(args)` → `gen<Y,S,R>`; `%s = yield %v : S`; `%ok = resume %g, %sent : i1`; `current %g` after `resume` reads `Y` after true and `R` after false |
| Dynamic | `dynbinop %a.op, %b`, `dyngetattr %o.name`, `dynsetattr %o.name, %v`, `dyncall`, all on `any` |
| Misc | `select %c, %a, %b`, `unreachable` |

Operations on typed values never dispatch at runtime. The builder picks the specific instruction from `types.Info`; only the `dyn*` operations work on `any`.

Callable values (ADR 0019): a `Callable[[A], R]` or a function signature lowers to `func(A) R` (`Type{KindFunc, Elems: params + result}`; a signature with no positional shape, or a generic one, is `any`). A call through it is `callclosure`. `conv` between two function types of different signatures makes an adapter closure (`adaptFunc`, cached) that converts the arguments and the result. A builtin class method or builtin function used as a value is a `makeclosure` over an extern (`methodValue`, `builtinValue`). A method that dispatch reaches through `dyngetattr` or `dynbinop` is entered into `Class.Methods` under its plain name (`completeMethods`) from its generalized specialization. An attribute read or write on a receiver that is not a class the spec knows becomes `dyngetattr`/`dynsetattr` on an `any`, or a raise of `AttributeError` when the receiver type cannot have it.

Every `int` operation has Python semantics; there are no `.chk`/`.nochk` variants. The `intrange` pass of `optimize` retypes bounded `int` values to the machine types `i32` and `i64` (Narrowed Integers), and the builder lowers `for x in range(...)` to a counted loop (Lowering Conventions, Counted loops). `switch` arrives with P4.

## Narrowed Integers

`i32` and `i64` hold the same mathematical integers as `int` but compute with machine arithmetic, so a program only contains them where `intrange` proved the interval of the value fits (ADR 0015).

- **Operations.** `add sub mul floordiv mod pow truediv lshift rshift and or xor neg invert` and the comparisons `eq ne lt le gt ge` take operands of one integer type (`int`, `i32` or `i64`) and return it (`i1` for comparisons); `select` and `truediv` likewise. Constants of a narrowed type print with a suffix (`0:i32`) and must fit. `floordiv`, `mod` and the shifts keep Python's meaning (floor rounding, negative count raises, zero divisor raises), so the compiler corrects the sign and tests the divisor; the pass does not narrow where the machine result could differ (`INT64_MIN // -1`, negation of `INT64_MIN`, a shift count of the width or more).
- **Length.** `len` returns `int`, or `i32` where `intrange` narrowed it at its definition: a length is in [0, 2^31-1] (minivm sequences are indexed by `i32`), so every use that needs an `int` gets an `i322int` and every compare with a narrowed index needs none. `len` is the only operation outside the list above that may return a narrowed type; its operand is a container.
- **Non-negative index.** `index` and `setindex` of a list, a variadic tuple, a `str` or `bytes` carry `!nonneg` when `intrange` proved the index operand is zero or more (`%3 = index %xs, %2 : f64 !nonneg`). The compiler then skips the normalization of a negative index; the bounds check stays, so an index at or past the length still raises `IndexError`. `Verify` rejects the mark on any other operation, on a dict, and on a negative constant index.
- **Conversions.** Every other operation takes and returns `int`. `int2i32`/`int2i64` (int to machine, the value must fit), `i322int`/`i642int` (free at run time), `i322i64`, `i642i32` (the value must fit). `%v = clampi64 %n : i64` converts an `int` to `i64` and saturates at plus or minus 2^62 instead of requiring that it fits; `intrange` puts it on the stop of a counted loop.
- **Where they never reach.** `Verify` (SSA017) rejects a narrowed type in a global, a class field, a function's parameters, captures, result, yield or send type, inside another type (container elements, cell, func, ...), as an exception-edge argument or handler parameter, and as operand or result of any operation outside the list above (`box`, `is`, `in`, calls, `index`, ...). Interprocedural narrowing (call arguments and results) is deferred.
- **One representation.** The operands of an operation and its result are of one type (SSA007); an edge argument has the type of the parameter it binds.

## Checked Operations

`add.ovf`, `sub.ovf`, `mul.ovf` and `neg.ovf` compute on `i64` and `int2i64.ovf` converts an `int` to `i64`; the `speculate` pass of `optimize` produces them (ADR 0018) and the builder never does. Each is modeled like an invoke: it ends its block and has a normal edge and an overflow edge.

```text
%2 = add.ovf %s, %i : i64 -> normal b3, ovf b5
b3:
  ... %2 is available here ...
b5:
  ... %2 is not ...
```

- The normal edge is taken when the exact result fits an `i64` (for `int2i64.ovf`, when the int word is an `i64` word and not a bigint); the result is defined on that edge only, as for an exception edge, and the normal successor has exactly one predecessor.
- The overflow edge is taken otherwise, with no result. It is stored in `Instr.Except` and printed `ovf`; its target is an ordinary block (never a `landingpad`), its arguments obey the rules of any edge (types match the target's parameters, narrowed values are allowed) and may not use the result.
- Operands are `i64` (an `int` for `int2i64.ovf`) and the result is `i64`; SSA007 checks it, SSA001 requires the overflow edge, SSA009 and SSA010 apply as for exception edges, and SSA017 treats the operations as machine operations.
- The compiler lowers them to `I64_*_OVF_S` and a branch to a cold block (docs/compiler.md).

## Lowering Conventions

What the builder (`ssa.Build`) emits, which the verifier cannot check but the compiler and optimizer rely on:

- **Modules.** Each module has a function `<module>` (its `Init`) that starts with a guard on the hidden global `$init : i1`: it returns at once if set, and otherwise sets it, stores `__name__` and `__file__`, then runs the module body. Importing a module calls the `Init` of the module and of its parent packages, parents first. `Entry` is the `Init` of `__main__`. Shipped modules appear as modules of externs and of the prelude functions a call used.
- **Hidden globals.** Names containing `$` are never Python identifiers: `<qualname>$default$<param>` holds a default value that is not a constant, for a def of a module (stored where the function is defined; the defaults of a nested def or a lambda are per function object, below); `name$bound : i1` tells whether a module object that may be unbound has been bound; `<qualname>$decorated` holds the result of decorating a module-level function; class variables are `@C.attr` globals.
- **Specializations.** Each `types.Spec` is a function. A function with more than one specialization is named `name#k` (`k` counts in specialization order); `Source` stays the qualified Python name. Two functions with the same qualified name in a module (lambdas) get `$n` suffixes. With `types.WithExports` the declared specialization of each function in `Info.Exports` has `Export` set (`!export`), as `Module.Source`; no pass removes it or changes its signature, which SSA017 and SSA018 keep to `int`, `f64`, `i1` and `str`.
- **Closures and cells.** A variable captured by a nested function lives in a `cell<T>` created by `newcell undef` and passed as a capture parameter. A variable that may be unbound when read has a second `cell<i1>` named `x$bound`; a read of an unbound free variable raises `NameError: cannot access free variable ...`.
- **isinstance.** The builder folds `isinstance(x, C)` where the static type of `x` decides it. A class that is `NoneType` is `is %v, None`, and a second argument whose type does not name its classes (a class chosen at run time) calls the `isinstance` helper and is never folded.
- **Per-object defaults.** A nested def or a lambda is made each time it runs, and Python evaluates its defaults then, so a default that is not a constant (constants are inlined by the calls) belongs to the closure, not to a global. The function takes, after its own parameters, one `i1` parameter `p$omitted` for each such parameter `p`, in parameter order, and its closure captures, after its other captures, a cell `p$default` that holds the default, made (`newcell`) where the def or lambda runs. A call that leaves `p` out passes `undef` for it and `True` for the flag (`False` when it gives `p`); at entry the function branches on the flag and binds `p` to the argument or `loadcell` of the cell. The function type of the closure therefore has the flags as its last parameters (`func(int,i1) -> int`). A def of a module keeps the global, since its calls are static and have no closure.
- **Types.** The empty tuple type has `Elems` nil, so it prints and reads back equal. Big integer constants are canonical (`big.Int` normalized), so `Parse(Print(p))` equals `p`.
- **Counted loops.** A `for` statement or comprehension generator whose iterable is a call of the builtin `range` (the name resolves to the builtin, no keywords, one to three arguments of type `int`) has no iterator. The arguments are evaluated once, in order, before the loop. The shape is

  ```text
  b0:   jump H(start)
  H(%i: int):   %c = lt %i, stop ; br %c, body, done      (gt for a negative step)
  body: <assign target from %i> ... jump L
  L:    %n = add %i, step ; jump H(%n)
  done: <else clause> ... exit
  ```

  `H` is the only loop header and `%i` is its first parameter, so `%i` is the induction variable, bounded by `stop` on the body edge and stepped by `step` on the one back edge from the latch `L`; `continue` jumps to `L`, `break` to the exit. Any other parameter of `H` is a Python variable carried around the loop. The target is assigned `%i` on each entry to the body, so after the loop it keeps the last value (unbound if the body never ran). A constant step fixes the comparison (`lt` for positive, `gt` for negative); a step of 0 raises `ValueError: range() arg 3 must not be zero` where `range` is called and no loop is built. A step known only at run time is tested for 0 once before the loop, and the header computes `select (gt step, 0), lt, gt` as its condition. A comprehension over `range` uses the same shape (its `if` conditions branch to `L`); the first generator of a generator expression is passed in as an iterator and keeps `iter`.
- **Iteration.** Every other `for`, comprehension and unpacking goes through `iter` / `next` / `current`. An iterator of a class of the program is advanced by calling its `__next__` inside a handler region for `StopIteration`; builtin iterators and generators use the extern or `resume`.
- **Virtual calls and bridges.** A call of an overridable method is a `callmethod` on the slot; every implementation in a slot takes the parameters of the first and returns the join of the results. An override whose IR signature differs is entered through a generated bridge function that converts.
- **User `__eq__`/`__hash__`.** A container operation whose items are instances of a class that defines `__eq__` or `__hash__` is built as a `dyn*` call (host containers compare by identity), and the site is noted as a fallback.
- **`finally` and `with`.** The `finally` body is built again for each way out (fall through, `return`, `break`, `continue`, exception); `with` calls `__exit__` from the exception edge and, if the result is truthy, swallows the exception (`jump` to the end) and otherwise `reraise`s it.
- **Unreachable code.** An expression of type `Never` ends its block and nothing after it is built; a statement in `Spec.Dead` is not built.

## Terminators

| Terminator | Meaning |
|---|---|
| `jump bN(args)` | Unconditional, with block arguments |
| `br %c, bT(args), bF(args)` | Conditional on `i1` |
| `ret` / `ret %v` | Return; no operand when the function returns `none` |
| `raise %e`, `reraise %e` | Unwind; no successor and no exception edge |
| `unreachable` | Never reached |

## Exception Edges

An instruction that can raise may carry an exception edge, invoke-style:

```text
b0:
  %0 = call @g(%x) : int -> normal b1(%0), except b2(%x)
b1(%r: int):
  ret %r
b2(%y: int):
  %1 = landingpad : any
  %2 = isinstance %1, @ValueError : i1
  br %2, b3, b4(%1)
```

Rules:

- The instruction is the last of its block, and `Succs[0]` is its normal edge; `Except` is the handler edge.
- The normal successor has exactly one predecessor.
- The result exists only on the normal edge: it may be an argument of the normal edge and is available in blocks dominated by the normal successor, but it is not an operand of the instruction and not an argument of the exception edge.
- A handler block starts with `landingpad`, is reached only by exception edges, and `landingpad` appears only there. Handler parameters are passed by the edge; the exception value comes from `landingpad`.
- Instructions that cannot raise (add/sub/mul, comparisons of scalars, `loadfield` on a non-nullable class, `len`) never split blocks. `loadfield` on a nullable `C?` is invalid; use `nonnull` first.
- `try`/`finally` is lowered by the builder: the `finally` body is duplicated per exit (or selected by a block parameter). `with` calls `__exit__` from the exception edge. A `raise` caught in the same function is lowered to a `jump` to the handler's code.
- `compiler` copies edge arguments into the handler's block-parameter locals when it lowers the edge (docs/compiler.md).

## Generators

A generator function has `Generator`, `Yield` and `Send`; its `Result` is the type of the returned value (`StopIteration(v)`).

- `%s = yield %v : S` is a value instruction: it yields `v` and the sent value is its result. It may carry an exception edge for an exception raised while the generator is resumed. `gen.throw()` and `gen.close()` are not supported (`TYP150`).
- `return v` ends the generator.
- `yield from` is lowered to a loop that resumes the delegate with what the caller sent and yields what it gives; the value of the expression is the delegate's return value (`None` for any other iterable). `throw` and `close` are not delegated.
- The caller creates the generator with `makegen`, drives it with `resume` and reads `current`. `compiler` maps this to a minivm coroutine (docs/compiler.md).
- Generator expressions are synthesized generator functions. A generator consumed by a `for` in the same function may be inlined by `optimize` (`genfuse`).

## Text Format

Stable and parseable; used for goldens and `-X spry.dump=ssa`. `Print` writes a canonical form and `Parse(Print(p))` equals `p` (round-trip tested), which lets optimizer tests start from text.

```text
class @Point : @Base {
  field x : int from @Base
  field y : int
  method norm -> @geo:norm
}

module geo
global @origin : @Point?
init @$init

func @norm(%self: @Point) -> int {
b0:
  %0 = loadfield %self.x : int
  ret %0
}

extern func @sqrt(%x: f64) -> f64

module __main__

func @<module>() -> none {
b0:
  %0 = alloc @Point : @Point
  %1 = call @geo:norm(%0) : int
  ret
}

entry @__main__:<module>
```

Grammar (line oriented; blank lines and lines starting with `;` are ignored):

```text
program  := decl*
decl     := class | 'module' NAME | 'global' '@'NAME ':' type | 'init' ref | func | 'entry' qref
class    := ['extern'] 'class' '@'NAME [':' cref (',' cref)*] '{' member* '}'
member   := 'field' NAME ':' type ['from' cref] | 'method' NAME '->' qref
func     := ['extern'] 'func' '@'NAME '(' params ')' ['[' params ']'] '->' type
            ['yield' type 'send' type] ['source' STRING] ['!pos' pos] ['{' block+ '}']
block    := 'b'N ['(' params ')'] ':' instr*
params   := [ param (',' param)* ]
param    := '%'NAME ':' type ['!var' STRING]
instr    := ['%'N '='] OP body [':' type] ['->' 'normal' edge ',' ('except' | 'ovf') edge] ['!nonneg'] ['!pos' pos pos] ['!var' STRING]
edge     := 'b'N ['(' operand,* ')']
operand  := '%'NAME | constant
constant := INT | FLOAT | 'True' | 'False' | 'None' | STRING | BYTES | 'undef'  [':' type]
```

- `module NAME` starts a module; the functions, globals and `init` that follow belong to it. A function or global defined in another module is `@mod:name`; inside its own module it is `@name`. Methods, `entry` and class references outside a module context are qualified. Class names are program-wide: a class reference is `@Name` and never has a module, so the builder names each class by its module-qualified Python name (`@__main__.C`, `@pkg.mod.Outer.Inner`, builtins unqualified as `@int`), which is unique across modules.
- Operand forms by op: `add %a, %b`; `call @f(%a)`; `makeclosure @f [%c]`; `callclosure %c(%a)`; `callmethod %o.m(%a)`; `loadfield %o.x`; `storefield %o.x, %v`; `loadglobal @g`; `storeglobal @g, %v`; `alloc @C`; `isinstance %v, @C`; `jump b1(%a)`; `br %c, b1, b2(%a)`.
- Values are `%name`. Instruction results are numbered `%0, %1, ...` in block order; parameters have non-numeric names. Blocks are `b0, b1, ...`.
- `ret` takes no operand for a `none` function. A function with `extern` has no body.
- Name quoting: a name made only of `[A-Za-z0-9_.$#<>]` with balanced `<>` is written bare, anything else (spaces, `:`, `-`, non-ASCII, empty) as `@"..."` with Python repr escapes. `:` separates the module and is not part of a bare name. The same applies to module, field, method and attribute names. A variadic tuple of a non-nullable class writes the class quoted: `tuple<@"C"...>`.
- Constants: ints are decimal big integers (`-17`, `340282366920938463463374607431768211456`). Floats print so that they read back exactly and never look like ints (`1.0`, `1e+21`, `-0.0`, `inf`, `-inf`, `nan`). Strings are Python reprs (`ast.Repr`, either quote on input) and bytes are `b'...'` reprs. A constant is typed by its literal (`2` int, `2.5` f64, `True` i1, `None` none, `'x'` str, `b'x'` bytes); any other type is suffixed without spaces: `0:i32`, `None:@C?`, `'x':any`. `undef:T` is an undefined value of type `T`; `undef:T!"why"` is a value the builder could not make, which the compiler refuses with a `GEN` naming `why` when it is live. `unboxchk` is `unbox` that raises `TypeError: expected K, got 'T'` for a value of another kind (the dynamic paths use it where a cast would trap). A function that collects its arguments in a tuple (`*args`) has `!collects` after its position. A function that a host calls by name has `!export` before its position (`Function.Export`, below). A class whose `__eq__` is user-defined has `!eq` (printed with positions): the dynamic paths use it to refuse or to compare instances inside containers.
- Positions print as `!pos "file" offset:line:col "file" offset:line:col` after the instruction and only with `WithPositions`. `!pos "file" offset:line:col` after the function header's `source` is `Function.Pos`. `!var "x"` is the Python variable of an instruction (after `!pos`) or of a parameter (after its type), also only with `WithPositions`.

`ssa.Parse` accepts what `ssa.Print` produces and resolves forward references; it does not verify.

## Verifier Invariants

`ssa.Verify(p)` returns an error wrapping `ErrInvalid` that lists every violation as `SSAnnn where: message`:

| Code | Invariant |
|---|---|
| SSA001 | Every instruction is well formed: operand count, auxiliary fields the op needs, edge count, no nil operands, no constant as operand 0 of dotted or indirect forms |
| SSA002 | Every block ends in one terminator or an instruction with an exception edge, with nothing after it; the entry block has no parameters |
| SSA003 | The entry block has no predecessors; every block is reachable from it |
| SSA004 | Values are defined once; every operand is defined in the function; parameter names are unique, non-numeric names of `[A-Za-z0-9_$]` |
| SSA005 | Every use is dominated by its definition (block parameters and function parameters dominate their block; an invoke result is defined at the start of its normal successor) |
| SSA006 | Edge arguments match the target block parameters in count and type |
| SSA007 | Operand and result types match the operation: arithmetic, comparison, containers, memory, cells, globals, iteration, `select`, `ret`, conditions are `i1` |
| SSA008 | `call`, `callclosure`, `callmethod` match the callee signature; `makeclosure` matches the captures |
| SSA009 | Exception edges target blocks whose first instruction is `landingpad`, and only exception edges target them (an overflow edge never does); `landingpad` appears only first in a block |
| SSA010 | An instruction with an exception or overflow edge ends its block, its normal successor has one predecessor, and its result is not an operand or an argument of that edge |
| SSA011 | `yield` only in generator functions, with the yield and send types; only generators have `Yield` and `Send` |
| SSA012 | `Block.Index` is the position; `Preds` and `Succs` match the edges |
| SSA013 | Types are well formed: element counts, `Nullable` only on reference types, `Variadic` only on one-element tuples, class types name a class |
| SSA014 | Membership: every referenced `*Function`, `*Class` and `*Global` (operands, types, methods, `Entry`, `Init`) is a member of the program; names are unique and non-empty; the class hierarchy is acyclic; field owners are the class or a base |
| SSA015 | Constants fit their type; `undef` has no value |
| SSA016 | `loadfield`/`storefield` receivers are non-nullable classes with the field |
| SSA017 | Narrowed integers appear only where Narrowed Integers allows (the checked operations take and return `i64` only) |
| SSA018 | An exported function (`Function.Export`) has a body, no captures, is not a generator, takes only `int`, `f64`, `i1` and `str` parameters and returns one of those or `none` |

`Build` verifies its result. `optimize.Run` with `optimize.WithVerify()` runs `Verify` after each pass; tests always do. `-X spry.verify` is pending.

## Related

- `optimize.Run(p, level, opts...)` runs the passes of level `O0` to `O3` in place (`O0` none, `intrange` from `O1`, `speculate` from `O2`); `ssa.Function.Renumber` and `ssa.Function.Dominators` are the hooks a pass needs.
- docs/typing.md, docs/compiler.md, docs/adr/0001-own-ssa-ir.md
