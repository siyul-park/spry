package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/siyul-park/spry/compiler"
	"github.com/siyul-park/spry/interp"
	"github.com/siyul-park/spry/optimize"
	"github.com/siyul-park/spry/ssa"
)

// exitStatus ends the run with a status and prints nothing more: the program
// already reported itself (SystemExit, an uncaught exception).
type exitStatus int

// genPrefix is what compiler.ErrGen's text starts with; the diagnostic keeps
// the code and message after it.
const genPrefix = "compiler: "

func (e exitStatus) Error() string {
	return fmt.Sprintf("exit status %d", int(e))
}

// execute runs the last stages of a program whose SSA is built: optimize it
// (optimize.Run) and compile it at the -X spry.opt level, print the asm dump,
// and run it with sys.argv set to argv. Level 0 skips both optimizers.
//
// A construct the compiler does not lower yet is reported like a type
// diagnostic, "file: error GEN: message", exit 1. SystemExit exits with its
// code (mod 256) and any other uncaught exception prints its traceback to
// stderr, exit 1.
func execute(cmd *cobra.Command, name string, prog *ssa.Program, argv []string, x *xoptions) error {
	level := x.optLevel()
	if err := optimize.Run(prog, level); err != nil {
		return fmt.Errorf("internal error: %w", err)
	}
	out, err := compiler.Compile(prog, compiler.WithLevel(level))
	if err != nil {
		return genFailure(name, err)
	}
	if x.dumps(dumpASM) {
		if err := out.Print(cmd.ErrOrStderr()); err != nil {
			return fmt.Errorf("internal error: %w", err)
		}
	}
	if x.exits() {
		return nil
	}

	p := processOf(cmd.Context())
	opts := []interp.Option{
		interp.WithStdout(cmd.OutOrStdout()),
		interp.WithStderr(cmd.ErrOrStderr()),
		interp.WithArgs(argv),
		interp.WithEnv(p.Env),
		interp.WithThreshold(x.jitThreshold()),
	}
	if p.Stdin != nil {
		opts = append(opts, interp.WithStdin(p.Stdin))
	}
	vm, err := interp.New(out, opts...)
	if err != nil {
		return fmt.Errorf("internal error: %w", err)
	}
	defer vm.Close()
	return runFailure(cmd, vm.Run(cmd.Context()))
}

// runFailure maps the result of Interpreter.Run to what the command line
// reports.
func runFailure(cmd *cobra.Command, err error) error {
	var exit *interp.Exit
	var exc *interp.Exception
	switch {
	case err == nil:
		return nil
	case errors.As(err, &exit):
		if exit.Code&0xff == 0 {
			return nil
		}
		return exitStatus(exit.Code & 0xff)
	case errors.As(err, &exc):
		if ferr := exc.Format(cmd.ErrOrStderr()); ferr != nil {
			return ferr
		}
		return exitStatus(ExitFailure)
	}
	return err
}

// genFailure reports a compiler.ErrGen as a diagnostic in the layout of the
// type diagnostics. Any other compile failure is a bug in spry.
func genFailure(name string, err error) error {
	if !errors.Is(err, compiler.ErrGen) {
		return fmt.Errorf("internal error: %w", err)
	}
	msg := strings.TrimPrefix(err.Error(), genPrefix)
	msg = strings.TrimPrefix(msg, "GEN")
	msg = strings.TrimPrefix(msg, ":")
	return &syntaxError{text: fmt.Sprintf("%s: error GEN: %s\n", name, strings.TrimSpace(msg))}
}
