package conformance

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/siyul-park/spry/cli"
)

// Verdict is the status of a case with the reason a case failed or was skipped.
type Verdict struct {
	Status Status
	Reason string
}

// Status is the verdict on one case.
type Status string

// The verdicts of RunSpry.
const (
	Pass Status = "pass"
	Fail Status = "fail"
	Skip Status = "skip"
)

// gen is the start of the diagnostic spry prints for a construct the compiler
// does not lower yet.
const gen = ": error GEN: "

// optLevels are the -X spry.opt levels every case must pass at.
var optLevels = []string{"0", "1", "2", "3"}

// RunSpry runs the case through spry in process at every optimization level.
// A case that stops on a GEN diagnostic is skipped with the diagnostic as the
// reason; any other difference from CPython, at the first level it shows, is a
// failure. root is the directory the corpus was loaded from.
func RunSpry(ctx context.Context, root string, c Case) (Verdict, error) {
	path, err := filepath.Abs(filepath.Join(root, filepath.FromSlash(c.Path)))
	if err != nil {
		return Verdict{}, fmt.Errorf("conformance: %s: %w", c.ID(), err)
	}
	for _, level := range optLevels {
		var stdout, stderr bytes.Buffer
		code := cli.Run(ctx, cli.Process{Args: []string{"-X", "spry.opt=" + level, path}, Stdout: &stdout, Stderr: &stderr})
		if _, reason, ok := strings.Cut(stderr.String(), gen); ok && code == cli.ExitFailure {
			return Verdict{Skip, "GEN: " + strings.TrimSuffix(strings.TrimSpace(reason), " is not supported yet")}, nil
		}
		out := Outcome{Stdout: stdout.String(), Stderr: stderr.String(), ExitCode: code}
		if !out.Passed(c.Expected) {
			return Verdict{Fail, fmt.Sprintf("spry.opt=%s: exit %d stdout %q stderr %q", level, code, out.Stdout, out.Stderr)}, nil
		}
	}
	return Verdict{Status: Pass}, nil
}
