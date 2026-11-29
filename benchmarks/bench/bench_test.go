package bench_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/benchmarks"
	"github.com/siyul-park/spry/benchmarks/bench"
	"github.com/siyul-park/spry/benchmarks/runner"
)

// fake is a runner with scripted times and failures.
type fake struct {
	name  string
	times map[string]time.Duration // by mode
	err   error                    // returned for every fixture
	skip  bool
}

func (f fake) Name() string {
	return f.name
}

func (f fake) Modes() []string {
	var modes []string
	for _, m := range []string{"", "threaded", "jit"} {
		if _, ok := f.times[m]; ok {
			modes = append(modes, m)
		}
	}
	return modes
}

func (f fake) Version(context.Context) string {
	return "v0"
}

func (f fake) Available() error {
	if f.skip {
		return fmt.Errorf("%w: %s: absent", runner.ErrUnavailable, f.name)
	}
	return nil
}

func (f fake) Run(_ context.Context, fx benchmarks.Fixture, mode string, _ runner.Options) (runner.Result, error) {
	return runner.Result{Output: fx.Expected, Best: f.times[mode]}, f.err
}

func runners(spryErr error) []runner.Runner {
	return []runner.Runner{
		fake{name: "cpython", times: map[string]time.Duration{"": 100 * time.Microsecond}},
		fake{name: "spry", times: map[string]time.Duration{"threaded": 40 * time.Microsecond, "jit": 30 * time.Microsecond}, err: spryErr},
		fake{name: "minivm", times: map[string]time.Duration{"threaded": 10 * time.Microsecond, "jit": 5 * time.Microsecond}},
		fake{name: "pypy3", times: map[string]time.Duration{"": time.Microsecond}, skip: true},
	}
}

func TestRunJSON(t *testing.T) {
	var stdout, stderr bytes.Buffer
	args := []string{"-runner", "cpython,spry", "-runner", "minivm,pypy3", "-fixture", "sieve", "-fixture", "tail-*", "-format", "json"}
	require.NoError(t, bench.Run(context.Background(), args, &stdout, &stderr, runners(nil)))
	require.Contains(t, stderr.String(), "[1/3] sieve")

	var r bench.Report
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &r))
	require.Len(t, r.Columns, 5)
	require.Len(t, r.Rows, 3)
	require.Len(t, r.Ratios, 2)
	require.Len(t, r.Skipped, 1)
	row := r.Rows[0]
	require.Equal(t, "sieve", row.Kernel)
	require.Equal(t, "ok", row.Status)
	require.InDelta(t, 0.3, row.Ratios[0], 1e-9, "spry's fastest tier (30) over CPython (100)")
	require.InDelta(t, 6.0, row.Ratios[1], 1e-9, "spry's fastest tier is jit: 30 over minivm jit 5")
	require.NotNil(t, r.Geomean)
	require.Equal(t, "geomean (3 of 3 kernels)", r.Geomean.Kernel)
	require.InDelta(t, 30, r.Geomean.Cells[2].Micros, 1e-9)
	require.InDelta(t, 6.0, r.Geomean.Ratios[1], 1e-9)
}

func TestRunUnsupported(t *testing.T) {
	var stdout bytes.Buffer
	unsupported := fmt.Errorf("%w: GEN: nope", runner.ErrUnsupported)
	require.NoError(t, bench.Run(context.Background(), []string{"-runner", "cpython,spry,minivm", "-fixture", "sieve", "-format", "markdown"}, &stdout, &bytes.Buffer{}, runners(unsupported)))
	out := stdout.String()
	require.Contains(t, out, "| sieve ")
	require.Contains(t, out, "spry: GEN: nope")
	require.NotContains(t, out, "geomean (", "no kernel ran in every column")
}

func TestRunFailures(t *testing.T) {
	boom := []runner.Runner{fake{name: "cpython", times: map[string]time.Duration{"": time.Microsecond}, err: errors.New("boom")}}
	var stdout bytes.Buffer
	require.NoError(t, bench.Run(context.Background(), []string{"-runner", "cpython", "-fixture", "sieve"}, &stdout, &bytes.Buffer{}, boom))
	require.Contains(t, stdout.String(), "cpython: FAIL boom")

	for _, args := range [][]string{{"-runner", "nope"}, {"-format", "xml"}, {"-reps", "0"}, {"-fixture", "nope"}, {"-bogus"}} {
		require.Error(t, bench.Run(context.Background(), args, &stdout, &bytes.Buffer{}, boom), args)
	}
}
