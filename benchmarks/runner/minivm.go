package runner

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/optimize"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/benchmarks"
)

type minivm struct{}

// MiniVM runs the hand-written minivm program of each fixture: the upper
// bound for a compiler that targets minivm.
func MiniVM() Runner {
	return minivm{}
}

func (minivm) Name() string {
	return "minivm"
}

func (minivm) Modes() []string {
	return tiers()
}

func (minivm) Available() error {
	return nil
}

func (minivm) Version(context.Context) string {
	return moduleVersion("github.com/siyul-park/minivm")
}

func (minivm) Run(ctx context.Context, fixture benchmarks.Fixture, mode string, o Options) (Result, error) {
	prog, err := program.Parse(strings.NewReader(fixture.MVM))
	if err != nil {
		return Result{}, fmt.Errorf("runner: parse %s.mvm: %w", fixture.Name, err)
	}
	if prog, err = optimize.New(optimize.O2).Optimize(prog); err != nil {
		return Result{}, fmt.Errorf("runner: optimize %s.mvm: %w", fixture.Name, err)
	}
	var output string
	fastest, err := best(o, func() (time.Duration, error) {
		vm, err := interp.New(prog, interp.WithThreshold(threshold(mode)))
		if err != nil {
			return 0, err
		}
		defer vm.Close()
		start := time.Now()
		err = vm.Run(ctx)
		elapsed := time.Since(start)
		if err != nil {
			return 0, err
		}
		got, err := vm.PopBoxed()
		output, err = format(vm, got)
		return elapsed, err
	})
	return Result{Output: output, Best: fastest}, err
}

// format renders a result as print(run()) renders the kernel's int. An i64
// outside the inline range comes back as a reference.
func format(vm *interp.Interpreter, v types.Boxed) (string, error) {
	val := types.Unbox(v)
	if v.Kind() == types.KindRef {
		var err error
		if val, err = vm.Load(v.Ref()); err != nil {
			return "", err
		}
	}
	switch n := val.(type) {
	case types.I32:
		return fmt.Sprintln(int32(n)), nil
	case types.I64:
		return fmt.Sprintln(int64(n)), nil
	}
	return fmt.Sprintln(val), nil
}
