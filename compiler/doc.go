// Package compiler lowers an optimized ssa program to an interp program:
// minivm bytecode (out-of-SSA, liveness-based locals, stack scheduling, type
// mapping), its source map, class descriptors, imports and exports. It runs
// minivm's bytecode optimizer, which keeps source IDs, and program.Verify on
// its output, and is the only compiler backend (ADR 0013).
//
// Input: an ssa program. Output: an interp program.
// Allowed spry imports: ssa, interp and builtins, and github.com/siyul-park/minivm.
package compiler
