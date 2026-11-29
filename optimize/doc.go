// Package optimize runs SSA-to-SSA passes selected by levels O0 to O3: Run
// applies the passes of a level to a program in place. Today there are two:
// intrange, from O1, which retypes int values with bounded intervals to the
// machine types i32 and i64 (ADR 0015), and speculate, from O2, which carries
// the unbounded ints of innermost loops as i64 with overflow exits and keeps
// the int-word loop for after an overflow (ADR 0018). SCCP, DCE, GVN,
// inlining, devirtualization and unboxing are P4.
//
// Input: an ssa program that passes ssa.Verify. Output: an equivalent program
// that passes it too, and with WithVerify after every pass.
// Allowed spry imports: ssa only. It never imports minivm.
package optimize
