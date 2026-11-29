package runner_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/benchmarks"
	"github.com/siyul-park/spry/benchmarks/runner"
)

const tinyMVM = ".code\n0000:\ti32.const 0x0000002A\n.locals\n"

var tiny = benchmarks.Fixture{Name: "tiny", Source: "def run():\n    return 6 * 7\n", MVM: tinyMVM, Expected: "42\n"}

var quick = runner.Options{Warmup: 1, Reps: 2}

func TestAll(t *testing.T) {
	var names []string
	for _, r := range runner.All() {
		names = append(names, r.Name())
	}
	require.Equal(t, []string{"cpython", "spry", "minivm", "pypy3", "gpython"}, names)
	require.Len(t, runner.Default(), 3)
}

func TestSpry(t *testing.T) {
	r := runner.Spry()
	require.NoError(t, r.Available())
	for _, mode := range r.Modes() {
		res, err := r.Run(context.Background(), tiny, mode, quick)
		require.NoError(t, err, mode)
		require.Equal(t, tiny.Expected, res.Output, mode)
		require.Positive(t, res.Best, mode)
	}
}

func TestSpryUnsupported(t *testing.T) {
	bad := benchmarks.Fixture{Name: "bad", Source: "import math\n\ndef run():\n    return math.sqrt(4.0)\n"}
	_, err := runner.Spry().Run(context.Background(), bad, "threaded", quick)
	require.ErrorIs(t, err, runner.ErrUnsupported)
	require.Contains(t, err.Error(), "GEN")
}

func TestMiniVM(t *testing.T) {
	r := runner.MiniVM()
	for _, mode := range r.Modes() {
		res, err := r.Run(context.Background(), tiny, mode, quick)
		require.NoError(t, err, mode)
		require.Equal(t, tiny.Expected, res.Output, mode)
	}
	_, err := r.Run(context.Background(), benchmarks.Fixture{Name: "bad", MVM: "not a program"}, "threaded", quick)
	require.Error(t, err)
}

func TestPythonRunnersMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, r := range []runner.Runner{runner.PyPy3(), runner.GPython()} {
		require.ErrorIs(t, r.Available(), runner.ErrUnavailable, r.Name())
		_, err := r.Run(context.Background(), tiny, "", quick)
		require.ErrorIs(t, err, runner.ErrUnavailable, r.Name())
	}
}

func TestCPython(t *testing.T) {
	r := runner.CPython()
	if err := r.Available(); err != nil {
		t.Skip(err)
	}
	require.Contains(t, r.Version(context.Background()), "Python")
	res, err := r.Run(context.Background(), tiny, "", quick)
	require.NoError(t, err)
	require.Equal(t, tiny.Expected, res.Output)
	require.Positive(t, res.Best)

	_, err = r.Run(context.Background(), benchmarks.Fixture{Name: "bad", Source: "def run():\n    raise ValueError('x')\n"}, "", quick)
	require.ErrorContains(t, err, "ValueError")
}

func TestCPythonEnvOverride(t *testing.T) {
	t.Setenv(runner.PythonEnv, "definitely-not-an-interpreter")
	require.ErrorIs(t, runner.CPython().Available(), runner.ErrUnavailable)

	fake := filepath.Join(t.TempDir(), "fakepy")
	require.NoError(t, os.WriteFile(fake, []byte("#!/bin/sh\ncat <<'EOF'\n{\"output\": \"42\\n\", \"best\": 0.000001}\nEOF\n"), 0o755))
	t.Setenv(runner.PythonEnv, fake)
	res, err := runner.CPython().Run(context.Background(), tiny, "", quick)
	require.NoError(t, err)
	require.Equal(t, "42\n", res.Output)
	require.Equal(t, 1000, int(res.Best))
}
