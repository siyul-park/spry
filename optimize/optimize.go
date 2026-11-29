package optimize

import (
	"errors"
	"fmt"

	"github.com/siyul-park/spry/ssa"
)

// Option configures Run.
type Option func(*options)

type options struct {
	verify bool
}

// pass is one SSA-to-SSA transformation that runs from level onwards.
type pass struct {
	name  string
	level int
	run   func(*ssa.Program) error
}

// Optimization levels. Level 0 runs no pass.
const (
	O0 = iota
	O1
	O2
	O3
)

// Error categories. Run wraps ErrLevel for a level outside O0 to O3, and
// ErrPass for a pass that fails or leaves an invalid program.
var (
	ErrLevel = errors.New("optimize: unknown level")
	ErrPass  = errors.New("optimize: pass failed")
)

var passes = []pass{
	{name: "intrange", level: O1, run: intrange},
	{name: "speculate", level: O2, run: speculate},
}

// WithVerify makes Run call ssa.Verify on the program after every pass.
func WithVerify() Option {
	return func(o *options) { o.verify = true }
}

// Run optimizes p in place with the passes of level, in order. The program
// must pass ssa.Verify; so does the result, and with WithVerify so does the
// program after each pass.
func Run(p *ssa.Program, level int, opts ...Option) error {
	if level < O0 || level > O3 {
		return fmt.Errorf("%w: %d", ErrLevel, level)
	}
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	for _, ps := range passes {
		if ps.level > level {
			continue
		}
		if err := ps.run(p); err != nil {
			return fmt.Errorf("%w: %s: %w", ErrPass, ps.name, err)
		}
		if o.verify {
			if err := ssa.Verify(p); err != nil {
				return fmt.Errorf("%w: %s: %w", ErrPass, ps.name, err)
			}
		}
	}
	return nil
}
