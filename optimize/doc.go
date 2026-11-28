// Package optimize runs SSA-to-SSA passes selected by levels O0 to O3: Run
// applies the passes of a level to a program in place. Today the only pass is
// intrange, from O1, which retypes int values with bounded intervals to the
// machine types i32 and i64 (ADR 0015). SCCP, DCE, GVN, inlining,
// devirtualization and unboxing are P4.
//
// Input: an ssa program that passes ssa.Verify. Output: an equivalent program
// that passes it too, and with WithVerify after every pass.
// Allowed spry imports: ssa only. It never imports minivm.
package optimize
