// Package interp is spry's runtime: the program artifact the compiler produces
// (minivm program, source map, classes, imports and exports), linking of
// imports, execution of __main__, Python exceptions and tracebacks, Go value
// handles and PEP 669 monitoring. minivm types do not appear in its embedding
// API (NewProgram, the compiler's entry, is the one exception); files that
// also import minivm's interp alias it vminterp.
//
// Input: an interp program. Output: program output, an Exit or an Exception.
// Allowed spry imports: builtins and token, and github.com/siyul-park/minivm.
//
// Implemented: Program (NewProgram, Position, Print), Interpreter (New, Run,
// Close and the options), and Exception, Exit and Frame with Format. Call,
// handles, host modules and monitoring are planned (docs/interp.md).
package interp
