package cli

import (
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/siyul-park/spry/interp"
)

// xoptions records the values of every -X given, in order.
type xoptions struct {
	values []string
}

const (
	xoptionFlag = "xoption"

	dumpTokens = "tokens"
	dumpAST    = "ast"
	dumpTypes  = "types"
	dumpSSA    = "ssa"
	dumpASM    = "asm"

	optionDump     = "spry.dump"
	optionDumpExit = "spry.dump.exit"
	optionOpt      = "spry.opt"
	optionJIT      = "spry.jit"
	optionFallback = "spry.fallback"

	fallbackWarn  = "warn"
	fallbackError = "error"

	// defaultOptLevel is the level of -X spry.opt when none is given.
	defaultOptLevel = 2
	maxOptLevel     = 3
)

// dumpStages are the spry.dump stages the front end can print.
var dumpStages = map[string]bool{dumpTokens: true, dumpAST: true, dumpTypes: true, dumpSSA: true, dumpASM: true}

// pipeline is the order in which the stages print.
var pipeline = []string{dumpTokens, dumpAST, dumpTypes, dumpSSA, dumpASM}

// XOptions is -X. It only contributes the flag: it selects no action, and the
// units that run a program read the spry-only options from it. An option or
// value spry does not implement yet is reported as unsupported, as for -O.
func XOptions() *cobra.Command {
	cmd := &cobra.Command{Use: "xoptions"}
	cmd.Flags().VarP(&xoptions{}, xoptionFlag, "X", "set implementation-specific option")
	return cmd
}

// Accepts reports whether spry implements the option value: spry.dump with
// the stages it can print, spry.dump.exit, spry.opt with a level 0..3,
// spry.jit with an integer threshold and spry.fallback with warn or error.
func (x *xoptions) Accepts(value string) bool {
	if value == optionDumpExit {
		return true
	}
	if level, ok := strings.CutPrefix(value, optionOpt+"="); ok {
		_, ok := parseOptLevel(level)
		return ok
	}
	if n, ok := strings.CutPrefix(value, optionJIT+"="); ok {
		_, err := strconv.Atoi(n)
		return err == nil
	}
	if policy, ok := strings.CutPrefix(value, optionFallback+"="); ok {
		return policy == fallbackWarn || policy == fallbackError
	}
	list, ok := strings.CutPrefix(value, optionDump+"=")
	if !ok {
		return false
	}
	for _, stage := range strings.Split(list, ",") {
		if !dumpStages[stage] {
			return false
		}
	}
	return true
}

func (x *xoptions) Set(value string) error {
	x.values = append(x.values, value)
	return nil
}

func (x *xoptions) Type() string {
	return "stringArray"
}

func (x *xoptions) String() string {
	return "[" + strings.Join(x.values, ",") + "]"
}

// lastStage is the latest pipeline stage the last spry.dump option names, or
// "" when there is none.
func (x *xoptions) lastStage() string {
	last := ""
	for _, stage := range pipeline {
		if x.dumps(stage) {
			last = stage
		}
	}
	return last
}

// dumps reports whether the last spry.dump option names the stage.
func (x *xoptions) dumps(stage string) bool {
	if x == nil {
		return false
	}
	for i := len(x.values) - 1; i >= 0; i-- {
		if list, ok := strings.CutPrefix(x.values[i], optionDump+"="); ok {
			for _, name := range strings.Split(list, ",") {
				if name == stage {
					return true
				}
			}
			return false
		}
	}
	return false
}

// optLevel is the level of the last spry.opt option, or the default.
func (x *xoptions) optLevel() int {
	if x == nil {
		return defaultOptLevel
	}
	for i := len(x.values) - 1; i >= 0; i-- {
		if text, ok := strings.CutPrefix(x.values[i], optionOpt+"="); ok {
			level, _ := parseOptLevel(text)
			return level
		}
	}
	return defaultOptLevel
}

// jitThreshold is the argument of the last spry.jit option, which is minivm's
// threshold (0 automatic, n > 0 compile after n calls or back edges, n < 0
// the threaded interpreter), or interp.DefaultThreshold when there is none.
func (x *xoptions) jitThreshold() int {
	if x == nil {
		return interp.DefaultThreshold
	}
	for i := len(x.values) - 1; i >= 0; i-- {
		if text, ok := strings.CutPrefix(x.values[i], optionJIT+"="); ok {
			n, _ := strconv.Atoi(text)
			return n
		}
	}
	return interp.DefaultThreshold
}

// fallbackPolicy is the argument of the last spry.fallback option (warn or
// error), or "" when there is none.
func (x *xoptions) fallbackPolicy() string {
	if x == nil {
		return ""
	}
	for i := len(x.values) - 1; i >= 0; i-- {
		if policy, ok := strings.CutPrefix(x.values[i], optionFallback+"="); ok {
			return policy
		}
	}
	return ""
}

// exits reports whether spry.dump.exit was given.
func (x *xoptions) exits() bool {
	if x == nil {
		return false
	}
	for _, value := range x.values {
		if value == optionDumpExit {
			return true
		}
	}
	return false
}

// parseOptLevel parses one digit 0..3.
func parseOptLevel(text string) (int, bool) {
	if len(text) != 1 || text[0] < '0' || text[0] > '0'+maxOptLevel {
		return 0, false
	}
	return int(text[0] - '0'), true
}

// xoptionsOf returns the -X values of the root that cmd is composed under, or
// nil when no XOptions unit is composed.
func xoptionsOf(cmd *cobra.Command) *xoptions {
	if cmd.Parent() == nil {
		return nil
	}
	for _, sibling := range cmd.Parent().Commands() {
		if flag := sibling.Flags().Lookup(xoptionFlag); flag != nil {
			x, _ := flag.Value.(*xoptions)
			return x
		}
	}
	return nil
}
