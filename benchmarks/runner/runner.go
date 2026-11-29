// Package runner measures benchmark fixtures under one implementation in
// process: spry, minivm, or a Python interpreter driven by a harness. Every
// runner times only the kernel's run(), never process start or compilation.
package runner

import (
	"context"
	"errors"
	"time"

	"github.com/siyul-park/spry/benchmarks"
)

// Options say how many unmeasured and measured runs a runner takes.
type Options struct {
	Warmup int
	Reps   int
}

// Result is one measured cell.
type Result struct {
	Output string        // what print(run()) prints
	Best   time.Duration // fastest measured run of the kernel
}

// Runner measures fixtures under one implementation.
type Runner interface {
	// Name identifies the implementation in reports.
	Name() string
	// Modes lists the execution tiers measured separately; an implementation
	// with one tier returns {""}.
	Modes() []string
	// Available returns nil, or an error wrapping ErrUnavailable that says why not.
	Available() error
	// Version describes the implementation for the report's environment block.
	Version(ctx context.Context) string
	// Run measures the fixture in mode. An error wrapping ErrUnsupported means
	// the implementation cannot run the kernel at all and says why.
	Run(ctx context.Context, fixture benchmarks.Fixture, mode string, o Options) (Result, error)
}

// budget bounds the time one cell may take, so a slow kernel does not
// multiply by the repetition count.
const budget = time.Second

var (
	// ErrUnavailable is wrapped by Available when an implementation cannot run.
	ErrUnavailable = errors.New("runner unavailable")
	// ErrUnsupported is wrapped by Run when the kernel is outside what the
	// implementation can compile.
	ErrUnsupported = errors.New("kernel unsupported")
)

// Default returns the runners a plain `bench` measures, in column order.
func Default() []Runner {
	return []Runner{CPython(), Spry(), MiniVM()}
}

// All returns every known runner, available or not.
func All() []Runner {
	return append(Default(), PyPy3(), GPython())
}

// best calls run Warmup+Reps times and returns the shortest duration among the
// last Reps. Once the budget is spent it skips the remaining warmups and stops
// after the first measured run.
func best(o Options, run func() (time.Duration, error)) (time.Duration, error) {
	deadline := time.Now().Add(budget)
	var fastest time.Duration
	for i := 0; i < o.Warmup+o.Reps; i++ {
		d, err := run()
		if err != nil {
			return 0, err
		}
		over := time.Now().After(deadline)
		switch {
		case i < o.Warmup && over:
			i = o.Warmup - 1
		case i >= o.Warmup:
			if fastest == 0 || d < fastest {
				fastest = d
			}
			if over {
				return fastest, nil
			}
		}
	}
	return fastest, nil
}
