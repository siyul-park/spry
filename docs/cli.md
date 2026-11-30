# CLI

`spry` is a drop-in for `python3.14` at the command line. Package `cli` is the command layer (no `os.Exit`, fully testable); `cmd/spry` is a thin `main`. spry-only features will use `-X spry.*` so they cannot collide with CPython options (ADR 0007, ADR 0010).

```text
spry [option] ... [-c cmd | -m mod | file | -] [arg] ...
```

## Structure

Each action a python3.14 command line can select is one `*cobra.Command` unit that owns its pflag flags. `cli.New(units...)` composes them under a `Root` with `AddCommand`; `cli.Default()` is the supported command line, one line per unit.

| Unit | Selected by | Behavior |
|---|---|---|
| `Help()` | `-h`, `-?`, `--help` | Immediate: runs the moment the flag is met |
| `Version()` | `-V`, `--version` | `-VV` prints build details |
| `Command()` | `-c cmd` | Everything after the value is `sys.argv[1:]` |
| `File()` | first operand other than `-` | Prints CPython's open-file errors |
| `Stdin()` | no operand, or `-` | |
| `XOptions()` | `-X opt` | Selects nothing; the program units read its values (see -X Options) |

| Need | Library use |
|---|---|
| Unit and composition | `*cobra.Command`, `root.AddCommand(unit)`; IO and context are inherited from the parent. Selection priority is the composition order kept by `Root` (cobra sorts subcommands by name) |
| Flags a unit owns | `unit.Flags()` (pflag): Count (`-V`, later `-O`, `-v`, `-b`), String (`-c`), StringArray (later `-W`, `-X`) |
| Recording values | The parser passes each `(flag, value)` to `Flag.Value.Set` (`"+1"` for Count). pflag's parser is not called |
| Is an option supported | `ShorthandLookup`/`Lookup` on the flags of all composed units |
| Operand units | `Command.Args` (PositionalArgs) validator; `nil` selects the unit |
| Running | `unit.RunE(unit, args)`; `args` are the operands after the options |
| Immediate units | `Annotations["spry.immediate"]` |
| Written here | `getopt.go` (port of CPython `Python/getopt.c`) and the CPython help text |

`Root` never calls cobra's `Execute`: `Execute` always registers the hidden `__complete` command, which would capture a script of that name, and no option disables it. A script named `__complete`, `completion` or `help` is therefore just a script.

## Option Grammar

`getopt.go` accepts the full CPython 3.14 grammar: short options `bBc:dEhiIm:OPqRsStuvVW:xX:?`, and long options `help`, `version`, `help-env`, `help-xoptions`, `help-all`, `check-hash-based-pycs` (needs a value). Long options match exactly (no abbreviations, no `--name=value`). `-c` and `-m` take the rest of the command line, `-W=x` has the value `=x`, `--` ends options and `-` is an operand. Errors use CPython's text and exit 2: `Unknown option: -z`, `Argument expected for the -W option`, `Argument expected for the --check-hash-based-pycs options`, followed by the usage line and `Try \`spry -h' for more information.`

## Run Order

1. Read options. A grammar error prints the message and usage, exit 2. A registered flag is recorded and marks its unit selected; an immediate unit (help) runs at once, so `-h -z` prints help while `-z -h` is an error. An option in the grammar that no unit registers is held as unsupported.
2. If an option was unsupported: `spry: option -O is not supported yet` (long: `spry: option --help-env is not supported yet`), exit 2, no usage line.
3. Run the first selected flag unit in composition order (`-V -c x` prints the version, as CPython does). Otherwise run the first operand unit whose validator accepts the operands.
4. `RunE` errors become exit codes: an `exitError` keeps its code, any other error prints `spry: <error>` and exits 1.

A program unit (`-c`, file, stdin) reads its source, then runs the stages in order with the filename CPython shows: `<string>` for `-c`, `<stdin>` for stdin, and for a file the path made absolute against the working directory (CPython prints it absolute too).

1. Parse (`parser.ParseFile`). A `SyntaxError` is printed as CPython does (below), exit 1. Dumps of `tokens` (before parsing) and `ast` (after a successful parse) are printed here. With `spry.dump.exit` and no later stage dumped (including no `spry.dump` at all), the program stops here with exit 0.
2. Check (`types.Check` with `WithFS`). The import directory is the directory of the script for a file, and the working directory of the process for `-c` and stdin. The `types` dump is printed even when checking failed, if the result is partial. A compile-stage `SyntaxError` of the main module (for example `nonlocal x` at module level) is printed like a parse error; for `-c` and stdin it has no source line, as in CPython. Type diagnostics print one per line as `file:line:col: error TYPnnn: message`, with no `spry:` prefix, exit 1. A type error stops the run before the build whatever `spry.dump.exit` says. With `spry.dump.exit` and `types` as the last dumped stage, the program stops here with exit 0.
3. Build (`ssa.Build`, which runs `ssa.Verify`). A failure is a bug in spry and prints `spry: internal error: <error>`, exit 1. The `ssa` dump (without positions) is printed here; with `spry.dump.exit` the program then exits 0.
4. Optimize and compile. `optimize.Run` rewrites the SSA at the `-X spry.opt` level (default 2; level 0 runs no pass), then `compiler.Compile` with `WithLevel` set to the same level lowers it. The `ssa` dump of stage 3 is the program before optimization. A construct the compiler does not lower yet (`compiler.ErrGen`) is a diagnostic printed like a type diagnostic, `file: error GEN: message`, with no `spry:` prefix, exit 1; there is no separate status, so tools tell it from an uncaught exception by the `error GEN` text; `GEN` stays an error whatever the `spry.fallback` policy. The `asm` dump (`interp.Program.Print`) is printed here, to stderr; with `spry.dump.exit` the program then exits 0 without running. Any other compile failure is `spry: internal error: <error>`, exit 1.
5. Run (`interp.New`, `Run`) with the process's stdin, stdout and stderr and `sys.argv`: `-c` gives `['-c', args...]`, a file gives the path as written then the args, stdin gives `['']` (or `['-', args...]` with an explicit `-`). `Run` returning nil or `*interp.Exit` with code 0 exits 0; `*interp.Exit` exits with its code mod 256; `*interp.Exception` prints its traceback to stderr and exits 1; any other error prints `spry: <error>` and exits 1.

## Syntax Errors

The first error of the parse is printed to stderr in the layout of `TracebackException._format_syntax_error` (`Lib/traceback.py`, 3.14), with no `spry:` prefix:

```text
  File "/path/x.py", line 1
    x = "é" + (
              ^
SyntaxError: '(' was never closed
```

- The source line is the line of the error as the tokenizer saw it (decoded, line breaks translated to `\n`), with leading spaces and form feeds removed. Tabs are kept, and the caret line copies each tab of the text before the caret so the caret stays aligned.
- Offsets are code points. They are converted from `scanner.Error` byte columns: `offset` is `Pos.Column` and `end_offset` is `End.Column-1` (docs/frontend.md). The caret run is `end_offset - offset` wide, at least 1. An error that ends on another line carets to the end of the line.
- The exception name is `TabError`, `IndentationError` or `SyntaxError` by the category of the error. An empty message prints `<no detail available>`.
- A position without a source line (line 0, or a line past the end of the text) prints the `File` line and the message only: `File "x.py", line 0` for `unknown encoding: nope`.
- Source that cannot be decoded is shown with U+FFFD for each bad byte.

The wording of a message belongs to the stage that produced it (docs/frontend.md); the layout is owned here.

## Boundary

- cli owns: argv grammar, unit composition, flag to stage-option mapping, help, usage and version text, opening the source and the `can't open file` messages (as in CPython `Modules/main.c`), mapping stage errors to output and exit codes, and the order stages are called in.
- cli does not own: the meaning of grammar, types, optimization or execution, nor the meaning of an option value (for example what `-O` removes). A policy that spans stages (such as import resolution over several modules) belongs to the stage that owns it (for example `types`).

## Options

| Option | Status | Behavior |
|---|---|---|
| `-c cmd` | supported | Run `cmd`; `sys.argv[0] = '-c'`. `-cprint(1)` (attached) works. Compiled and run |
| `file` | supported | Run a script file; `sys.argv[0]` is the path as given |
| `-` | supported | Read the program from stdin and run it |
| `-V`, `--version` | supported | Print `Python 3.14.0 (spry <version>)`; `-VV` prints extended build info. First token stays `Python` for tools that parse it |
| `-h`, `-?`, `--help` | supported | Usage |
| `--` | supported | End of options |
| `-m mod` | pending | Run a module as a script; `-m ast` and `-m tokenize` are reserved for CPython's stdlib CLIs. P3 adds `-m cProfile`, `-m profile`, `-m trace` and `-m pdb` as built-in units with CPython's options and output (ADR 0017) |
| `--help-env` | pending | Environment variable help |
| `--help-xoptions` | pending | `-X` option help, including `spry.*` |
| `--help-all` | pending | All help |
| `-B` | pending | Do not write `.pyc` (no-op: spry writes none) |
| `-b` | pending | Warn on str/bytes comparison (`-bb`: error) |
| `-d` | pending | Debug flag (accepted; no effect initially) |
| `-E` | pending | Ignore `PYTHON*` environment variables |
| `-I` | pending | Isolated mode: implies `-E -P -s` |
| `-i` | pending | Inspect interactively after running |
| `-O`, `-OO` | pending | Optimize: strip `assert` / also docstrings |
| `-P` | pending | Do not prepend script dir / cwd to `sys.path` |
| `-q` | pending | Quiet interactive banner |
| `-R` | pending | Hash randomization (accepted; spry has no hash seed to set) |
| `-s` | pending | No user site directory |
| `-S` | pending | Do not import `site` |
| `-t` | pending | Accepted by CPython 3.14 as a no-op (obsolete tab check) |
| `-u` | pending | Unbuffered stdout/stderr |
| `-v` | pending | Verbose imports (`-vv` more) |
| `-W arg` | pending | Warning filter (`action:message:category:module:lineno`) |
| `-X opt` | partial | Implementation option (below). Only `spry.dump=tokens\|ast\|types\|ssa\|asm`, `spry.dump.exit`, `spry.opt=0..3` and `spry.jit=N` are accepted; any other `-X` value prints `spry: option -X is not supported yet` and exits 2 |
| `-x` | pending | Skip first source line |
| `--check-hash-based-pycs mode` | pending | `default`, `always`, `never` |

Everything after the script, `-c cmd` or `-m mod` goes to `sys.argv`.

## Adding an Option

1. Add a `*cobra.Command` unit, or a flag on an existing unit, that registers the flag and (if it selects an action) a `RunE`. A unit that only changes settings (`-O`, `-W`, `-E`) has no `RunE`: it contributes its flags and is never selected; the unit that runs reads the value from the flags and maps it to a stage option.
2. Add the unit to `Default()` at its priority.
3. Add a unit test composed from that unit alone, and move its cases from `spryOnlyCases` to `goldenCases` in `cli/cli_test.go`, re-recorded from `python3.14`.
4. Change its row above to `supported`.

## -X Options

CPython options will be accepted and stored in `sys._xoptions` later. Today `-X` accepts the spry-only values marked "supported"; any other value, including a stage that is not implemented yet, is reported as unsupported like `-O` (the option error is held back, so `-X dev -h` prints help). `-X` is repeatable.

| Option | Values | Status | Meaning |
|---|---|---|---|
| `spry.dump` | `tokens`, `ast`, `types`, `ssa`, `asm` (comma list) | all supported | Print the stage output to stderr, then continue. The last `spry.dump` wins; stages print in pipeline order (tokens, ast, types, ssa, asm) whatever the order in the list |
| `spry.dump.exit` | (flag) | supported | Stop after the last stage that was dumped (after parse when none was) and exit 0 instead of continuing. A syntax or type error, or a fallback under `spry.fallback=error`, still exits 1 |
| `spry.opt` | `0`..`3` | supported | Optimization level of spry's SSA optimizer `optimize` and of minivm's bytecode optimizer after emission (default 2; `intrange` from 1, ADR 0015; `speculate` from 2, ADR 0018; ADR 0013). Level 0 skips both, so every `int` is an int word. The last `spry.opt` wins; level 0 keeps locals and labels for the `asm` dump, which shows the program after optimization |
| `spry.jit` | integer | supported | minivm's JIT threshold (`interp.WithThreshold`): `0` is automatic, `N > 0` compiles a function after N calls and a loop after N back edges, `N < 0` runs the threaded interpreter only. The default is `-1` (threaded) until minivm#400 and minivm#403, which make the JIT return wrong values for code spry emits, are fixed; `interp.DefaultThreshold` records it. The last `spry.jit` wins |
| `spry.fallback` | `warn`, `error` | supported | The last one wins; default silent. `warn` prints each fallback as `file:line:col: warning TYP200: <reason>: <message>` to stderr after the check (after the `types` dump) and runs on; if the check fails, the warnings are merged with the type errors in position order (a compile-stage `SyntaxError` is printed alone, as CPython does). `error` prints them as `error TYP200` and fails like a type error (exit 1, merged with type errors in position order) when there is at least one. See docs/typing.md |
| `spry.emit` | path | pending | Write the minivm text program and its `.map` (source map, classes, imports, exports) to the path (P5, ADR 0014) |
| `spry.verify` | (flag) | pending | Run `ssa.Verify` after every optimization pass |

Dump formats follow the CPython command line tools so that the oracle is `python3.14` itself:

- `tokens` is the output of `python3.14 -m tokenize < file` (the stdin form, so no `ENCODING` row): one line per token, `start-end:` padded to 20 columns, the tokenize type name (`NAME`, `OP`, `NEWLINE`, `NL`, `COMMENT`, `INDENT`, ...) padded to 15 and the `repr` of the text padded to 15, with 1-based lines and 0-based code point columns. The scanner runs with `WithExtraTokens` on the decoded text, line breaks untranslated. A scanner error ends the dump; the syntax error follows.
- `ast` is the output of `python3.14 -m ast file`: `ast.Dump` with a 3-space indent and no attributes, plus a newline. It is printed only when the parse succeeds.
- `types` is `types.Dump` (docs/typing.md): modules in import order with globals, classes and the specializations of each function, then `fallbacks N`. It is printed even when the check found errors.
- `ssa` is `ssa.Print` without positions (docs/ssa.md). CPython has no such stages, so there is no oracle; the format is stable and covered by goldens.
- `asm` is `interp.Program.Print` (docs/interp.md): the program as minivm text (`.mvm`, readable by `program.Parse`, which ignores the `;` comments), with source lines and SSA block labels as comments. The name stays `asm` for compatibility. It is printed after the program compiles, so a `GEN` failure prints no dump.

Goldens for `tokens` and `ast` are in `cli/testdata/dump` (`*.tokens`, `*.ast`), recorded from those commands (`go test ./cli -run TestXOptions -update`) and compared live when `python3.14` is installed.

## Environment Variables

Pending, together with `-E` and `-I`.

| Variable | Handling |
|---|---|
| `PYTHONPATH` | Module search path additions |
| `PYTHONSAFEPATH` | Same as `-P` |
| `PYTHONOPTIMIZE` | Same as `-O` (`=2` for `-OO`) |
| `PYTHONWARNINGS` | Comma-separated warning filters |
| `PYTHONUNBUFFERED` | Same as `-u` |
| `PYTHONDONTWRITEBYTECODE` | Same as `-B` |
| `PYTHONIOENCODING` | `encoding[:errors]` for stdio |
| `PYTHONUTF8` | UTF-8 mode |
| `PYTHONHASHSEED` | Hash randomization seed (`random` or integer) |
| `PYTHONINSPECT` | Same as `-i` |
| `PYTHONNOUSERSITE` | Same as `-s` |
| `SPRY_PYTHON` | Not read by `spry`; used by tooling to locate the python3.14 oracle |

## Exit Codes

| Code | Meaning |
|---|---|
| 0 | Success (`SystemExit(0)`/`None`, normal end) |
| 1 | Uncaught exception; spry-specific: a `GEN` diagnostic (a construct the compiler does not lower yet), a `TYP` diagnostic (the subset checker or an annotation mismatch), or `spry: internal error:` from the builder |
| 2 | Usage error, unsupported option, or script file cannot be opened: `spry: can't open file '/abs/path.py': [Errno 2] No such file or directory` |
| `n` | `SystemExit(n)` for integer `n` is honored (mod 256) |
| 130/143-style | Termination by signal follows the OS convention (128+signal) |

## Identity

- `sys.implementation.name == "spry"`, `sys.version` starts with `3.14.0`, `sys.version_info[:2] == (3, 14)`, `sys.platform` as CPython.
- `-V` output: `Python 3.14.0 (spry <version>)`.

## Phase Behavior

| Phase | Behavior |
|---|---|
| P0 | Grammar, help, version, usage errors, file-not-found are final; options other than the supported ones report "not supported yet" |
| P1 | `-X spry.dump=tokens\|ast` works (done), with `spry.dump.exit`; files, `-c` and stdin are parsed and report `SyntaxError` as CPython does (done); `-m ast` reserved |
| P2 | Done: `-X spry.dump=types\|ssa` works; type diagnostics are produced and exit 1; imports resolve against the script directory |
| P3 | Execution of files, `-c` and `-` (done, for what the compiler lowers; `-m` pending); `-X spry.dump=asm` and `spry.opt` (done); `spry.fallback` (done); `-m cProfile\|profile\|trace\|pdb` |
| P5 | Interactive mode (`-i`, REPL) and stdlib `-m` entry points |

## Testing

`cli/testdata/golden` holds stdout, stderr and exit code. Cases whose behavior equals `python3.14` (usage errors, help, missing files) are recorded from it and compared live when it is installed; cases that depend on an unsupported option or print spry-only text are recorded from spry. `syntax-*` cases (files, `-c`, stdin with a syntax error from the scanner) run both in a work directory and are compared live with `python3.14`; their messages come from the scanner, so they do not depend on parser wording. `cli/testdata/stages/*.py` hold programs with `.types` and `.ssa` goldens recorded from spry itself (`go test ./cli -update`), since CPython has no such stages; the absolute directory is written as `$DIR`. The test also requires that `-X spry.dump=ssa,types` prints the two goldens in pipeline order. The `exec-*` cases that equal CPython (`exec-command`, `exec-file`, `exec-stdin`) and `c-swallows-help` are recorded from `python3.14`. The `type-error-*`, `import-unknown-module` (a `GEN` diagnostic until exceptions are lowered) and `dump-ssa-exit` cases in `golden` print spry-only text and are recorded from spry. The `syntax-command-nonlocal` and `syntax-file-nonlocal` cases are compile-stage `SyntaxError`s recorded from `python3.14`; for `-c` and stdin they have no source line. Unit tests compose a root from one unit. See docs/testing.md.
