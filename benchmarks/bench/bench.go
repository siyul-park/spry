// Package bench measures the benchmark fixtures under every comparison group
// (CPython, spry, minivm, optionally PyPy and gpython) and prints one table:
// one row per kernel, one column per runner and execution tier, the ratios
// between groups, and the reason a kernel could not run. The command is
// cmd/bench.
package bench

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/siyul-park/spry/benchmarks"
	"github.com/siyul-park/spry/benchmarks/runner"
)

type config struct {
	format   string
	runners  []string
	fixtures []string
	opts     runner.Options
}

type list []string

// Output formats of a Report.
const (
	FormatText     = "text"
	FormatMarkdown = "markdown"
	FormatJSON     = "json"
)

// Defaults of the measurement flags.
const (
	defaultWarmup = 2
	defaultReps   = 10
)

// Run parses args (the flags of cmd/bench), measures the selected fixtures
// under the selected runners among all, and writes the report to stdout.
// Progress goes to stderr. A runner that is not available is left out of the
// table and named in its footer, never a failure.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer, all []runner.Runner) error {
	cfg, err := parseFlags(args, stderr)
	if err != nil {
		return err
	}
	runners, err := selectRunners(all, cfg.runners)
	if err != nil {
		return err
	}
	every, err := benchmarks.Fixtures()
	if err != nil {
		return err
	}
	fixtures, err := benchmarks.Select(every, cfg.fixtures)
	if err != nil {
		return err
	}
	report := measure(ctx, cfg, runners, fixtures, stderr)
	return report.Write(stdout, cfg.format)
}

func (l *list) Set(v string) error {
	*l = append(*l, strings.Split(v, ",")...)
	return nil
}

func (l *list) String() string {
	return strings.Join(*l, ",")
}

func parseFlags(args []string, stderr io.Writer) (config, error) {
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var runners, fixtures list
	cfg := config{}
	fs.StringVar(&cfg.format, "format", FormatText, "output format: text, markdown or json")
	fs.Var(&runners, "runner", "runner to measure, repeatable (default: cpython, spry, minivm; also pypy3, gpython)")
	fs.Var(&fixtures, "fixture", "fixture glob or name prefix, repeatable (default: all)")
	fs.IntVar(&cfg.opts.Reps, "reps", defaultReps, "measured runs per cell")
	fs.IntVar(&cfg.opts.Warmup, "warmup", defaultWarmup, "unmeasured runs per cell")
	if err := fs.Parse(args); err != nil {
		return config{}, err
	}
	if cfg.opts.Reps < 1 || cfg.opts.Warmup < 0 {
		return config{}, errors.New("-reps must be at least 1 and -warmup at least 0")
	}
	switch cfg.format {
	case FormatText, FormatMarkdown, FormatJSON:
	default:
		return config{}, fmt.Errorf("unknown -format %q", cfg.format)
	}
	cfg.runners, cfg.fixtures = runners, fixtures
	return cfg, nil
}

// selectRunners returns the runners named by names, or the default set.
func selectRunners(all []runner.Runner, names []string) ([]runner.Runner, error) {
	if len(names) == 0 {
		return runner.Default(), nil
	}
	var out []runner.Runner
	seen := map[string]bool{}
	for _, n := range names {
		if seen[n] {
			continue
		}
		seen[n] = true
		found := false
		for _, r := range all {
			if r.Name() == n {
				out = append(out, r)
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("unknown runner %q", n)
		}
	}
	return out, nil
}

func measure(ctx context.Context, cfg config, runners []runner.Runner, fixtures []benchmarks.Fixture, stderr io.Writer) Report {
	report := Report{Environment: capture(ctx, runners), Reps: cfg.opts.Reps, Warmup: cfg.opts.Warmup}
	var active []runner.Runner
	for _, r := range runners {
		if err := r.Available(); err != nil {
			report.Skipped = append(report.Skipped, err.Error())
			continue
		}
		active = append(active, r)
		for _, m := range r.Modes() {
			report.Columns = append(report.Columns, Column{Runner: r.Name(), Mode: m})
		}
	}
	report.Ratios = ratiosOf(report.Columns)
	for i, f := range fixtures {
		fmt.Fprintf(stderr, "[%d/%d] %s\n", i+1, len(fixtures), f.Name)
		report.Rows = append(report.Rows, measureRow(ctx, cfg.opts, active, f, report))
	}
	report.Geomean = geomean(report)
	return report
}

func measureRow(ctx context.Context, o runner.Options, runners []runner.Runner, f benchmarks.Fixture, report Report) Row {
	row := Row{Kernel: f.Name}
	var problems []string
	for _, r := range runners {
		for _, m := range r.Modes() {
			cell, problem := measureCell(ctx, o, r, m, f)
			row.Cells = append(row.Cells, cell)
			if problem != "" && !slices.Contains(problems, problem) {
				problems = append(problems, problem)
			}
		}
	}
	row.Ratios = rowRatios(report, row.Cells)
	row.Status = "ok"
	if len(problems) > 0 {
		row.Status = strings.Join(problems, "; ")
	}
	return row
}

// measureCell runs one cell. The second result is the status text of a cell
// that produced no time: the reason a kernel is unsupported or the failure.
func measureCell(ctx context.Context, o runner.Options, r runner.Runner, mode string, f benchmarks.Fixture) (Cell, string) {
	res, err := r.Run(ctx, f, mode, o)
	switch {
	case errors.Is(err, runner.ErrUnsupported):
		return Cell{}, r.Name() + ": " + strings.TrimPrefix(err.Error(), runner.ErrUnsupported.Error()+": ")
	case err != nil:
		return Cell{}, fmt.Sprintf("%s: FAIL %s", r.Name(), oneLine(err.Error()))
	case res.Output != f.Expected:
		return Cell{}, fmt.Sprintf("%s: FAIL printed %q, want %q", r.Name(), oneLine(res.Output), oneLine(f.Expected))
	}
	return Cell{Micros: float64(res.Best) / float64(time.Microsecond)}, ""
}

func oneLine(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
}
