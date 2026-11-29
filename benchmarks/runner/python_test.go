package runner_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/benchmarks/runner"
)

func TestPythonPath(t *testing.T) {
	t.Setenv(runner.PythonEnv, "definitely-not-an-interpreter")
	_, err := runner.PythonPath()
	require.Error(t, err)

	t.Setenv(runner.PythonEnv, "sh")
	path, err := runner.PythonPath()
	require.NoError(t, err)
	require.NotEmpty(t, path)
}
