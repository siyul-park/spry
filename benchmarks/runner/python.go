package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/siyul-park/spry/benchmarks"
)

type python struct {
	name   string
	lookup func() (string, error)
}

// PythonEnv overrides CPython discovery, like internal/cpython in the main module.
const PythonEnv = "SPRY_PYTHON"

// uvTimeout bounds the `uv python find` fallback so discovery cannot hang.
const uvTimeout = 10 * time.Second

// harness execs the fixture, prints run()'s result as print would, then times
// batches of run() with timeit. A batch is sized to take at least 2 ms so the
// clock resolution does not dominate a microsecond kernel.
const harness = `
import contextlib, io, json, sys, time, timeit
path, warmup, reps, budget = sys.argv[1], int(sys.argv[2]), int(sys.argv[3]), float(sys.argv[4])
ns = {"__name__": "__main__"}
with open(path) as f:
    exec(compile(f.read(), path, "exec"), ns)
run = ns["run"]
out = io.StringIO()
with contextlib.redirect_stdout(out):
    print(run())
timer = timeit.Timer(run)
n = 1
while timer.timeit(n) < 0.002:
    n *= 2
best = None
deadline = time.perf_counter() + budget
for i in range(warmup + reps):
    d = timer.timeit(n) / n
    over = time.perf_counter() > deadline
    if i < warmup:
        if over:
            warmup = i + 1
        continue
    best = d if best is None else min(best, d)
    if over:
        break
print(json.dumps({"output": out.getvalue(), "best": best}))
`

// CPython measures with $SPRY_PYTHON, python3.14, or `uv python find 3.14`.
func CPython() Runner {
	return python{name: "cpython", lookup: lookupCPython}
}

// PyPy3 measures with pypy3 from PATH.
func PyPy3() Runner {
	return python{name: "pypy3", lookup: func() (string, error) { return exec.LookPath("pypy3") }}
}

// GPython measures with the gpython binary from PATH.
func GPython() Runner {
	return python{name: "gpython", lookup: func() (string, error) { return exec.LookPath("gpython") }}
}

// PythonPath resolves the CPython interpreter or explains why there is none.
func PythonPath() (string, error) {
	return lookupCPython()
}

func (p python) Name() string {
	return p.name
}

func (p python) Modes() []string {
	return []string{""}
}

func (p python) Available() error {
	if _, err := p.lookup(); err != nil {
		return fmt.Errorf("%w: %s: %v", ErrUnavailable, p.name, err)
	}
	return nil
}

func (p python) Version(ctx context.Context) string {
	exe, err := p.lookup()
	if err != nil {
		return "unavailable"
	}
	out, err := exec.CommandContext(ctx, exe, "-V").CombinedOutput()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}

func (p python) Run(ctx context.Context, fixture benchmarks.Fixture, _ string, o Options) (Result, error) {
	exe, err := p.lookup()
	if err != nil {
		return Result{}, fmt.Errorf("%w: %s: %v", ErrUnavailable, p.name, err)
	}
	dir, err := os.MkdirTemp("", "spry-bench-")
	if err != nil {
		return Result{}, fmt.Errorf("runner: temp dir: %w", err)
	}
	defer os.RemoveAll(dir)
	script := filepath.Join(dir, fixture.Name+".py")
	if err := os.WriteFile(script, []byte(fixture.Source), 0o600); err != nil {
		return Result{}, fmt.Errorf("runner: write fixture: %w", err)
	}
	args := []string{"-c", harness, script, strconv.Itoa(o.Warmup), strconv.Itoa(o.Reps), strconv.FormatFloat(budget.Seconds(), 'f', -1, 64)}
	cmd := exec.CommandContext(ctx, exe, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return Result{}, fmt.Errorf("runner: %s on %s: %w: %s", p.name, fixture.Name, err, lastLine(stderr.String()))
	}
	var report struct {
		Output string  `json:"output"`
		Best   float64 `json:"best"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		return Result{}, fmt.Errorf("runner: %s on %s: bad harness report: %w", p.name, fixture.Name, err)
	}
	return Result{Output: report.Output, Best: time.Duration(report.Best * float64(time.Second))}, nil
}

func lookupCPython() (string, error) {
	if override := os.Getenv(PythonEnv); override != "" {
		return exec.LookPath(override)
	}
	if path, err := exec.LookPath("python3.14"); err == nil {
		return path, nil
	}
	uv, err := exec.LookPath("uv")
	if err != nil {
		return "", errors.New("python3.14 not on PATH and uv not installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), uvTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, uv, "python", "find", "3.14").Output()
	if err != nil {
		return "", errors.New("python3.14 not on PATH and `uv python find 3.14` failed")
	}
	return strings.TrimSpace(string(out)), nil
}

// lastLine is the final non-empty line of a traceback: the exception.
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return lines[len(lines)-1]
}
