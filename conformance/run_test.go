package conformance_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/cli"
	"github.com/siyul-park/spry/conformance"
	"github.com/siyul-park/spry/internal/cpython"
)

// gen is the start of the diagnostic spry prints for a construct the compiler
// does not lower yet.
const gen = ": error GEN: "

func TestRunErrors(t *testing.T) {
	_, err := conformance.Run(context.Background(), nil, corpusDir, conformance.Case{})
	require.Error(t, err)
	_, err = conformance.Run(context.Background(), []string{"/nonexistent/interpreter"}, corpusDir, conformance.Case{Category: "a", Name: "b", Path: "a/b.py"})
	require.Error(t, err)
}

func TestOutcomePassed(t *testing.T) {
	require.True(t, conformance.Outcome{Stdout: "1\n"}.Passed("1\n"))
	require.False(t, conformance.Outcome{Stdout: "1\n", ExitCode: 1}.Passed("1\n"))
	require.False(t, conformance.Outcome{Stdout: "2\n"}.Passed("1\n"))
}

// TestCPythonSelfCheck proves the recorded .expected files are what CPython
// 3.14 prints now.
func TestCPythonSelfCheck(t *testing.T) {
	python, err := cpython.Lookup()
	if err != nil {
		t.Skip("python 3.14 unavailable: ", err)
	}
	cases, err := conformance.Load(os.DirFS(corpusDir))
	require.NoError(t, err)
	for _, c := range cases {
		t.Run(c.ID(), func(t *testing.T) {
			out, err := conformance.Run(context.Background(), []string{python}, corpusDir, c)
			require.NoError(t, err)
			require.True(t, out.Passed(c.Expected), "stdout %q stderr %q", out.Stdout, out.Stderr)
		})
	}
}

// TestSpry runs the corpus through spry in-process. A case that stops on a
// GEN diagnostic is skipped with the diagnostic as the reason; every other
// difference from CPython fails.
func TestSpry(t *testing.T) {
	cases, err := conformance.Load(os.DirFS(corpusDir))
	require.NoError(t, err)
	for _, c := range cases {
		t.Run(c.ID(), func(t *testing.T) {
			path, err := filepath.Abs(filepath.Join(corpusDir, filepath.FromSlash(c.Path)))
			require.NoError(t, err)
			for _, level := range []string{"0", "1", "2", "3"} {
				var stdout, stderr bytes.Buffer
				code := cli.Run(context.Background(), cli.Process{Args: []string{"-X", "spry.opt=" + level, path}, Stdout: &stdout, Stderr: &stderr})
				if _, reason, ok := strings.Cut(stderr.String(), gen); ok && code == cli.ExitFailure {
					t.Skip("GEN: ", strings.TrimSpace(reason))
				}
				out := conformance.Outcome{Stdout: stdout.String(), Stderr: stderr.String(), ExitCode: code}
				require.True(t, out.Passed(c.Expected), "spry.opt=%s: exit %d stdout %q stderr %q", level, code, out.Stdout, out.Stderr)
			}
		})
	}
}
