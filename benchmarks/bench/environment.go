package bench

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/siyul-park/spry/benchmarks/runner"
)

// Environment records where a report was measured.
type Environment struct {
	Date    string   `json:"date"`
	Commit  string   `json:"commit"`
	System  string   `json:"system"`
	CPU     string   `json:"cpu"`
	Go      string   `json:"go"`
	Runners []string `json:"runners"`
}

// capture describes the machine, the commit and the version of each runner.
func capture(ctx context.Context, runners []runner.Runner) Environment {
	env := Environment{
		Date:   time.Now().UTC().Format("2006-01-02 15:04 UTC"),
		Commit: output(ctx, "git", "rev-parse", "--short", "HEAD"),
		System: runtime.GOOS + "/" + runtime.GOARCH,
		CPU:    fmt.Sprintf("%s (%d threads)", cpuModel(ctx), runtime.NumCPU()),
		Go:     runtime.Version(),
	}
	for _, r := range runners {
		if r.Available() == nil {
			env.Runners = append(env.Runners, r.Name()+" "+r.Version(ctx))
		}
	}
	return env
}

func (e Environment) render(markdown bool) string {
	bullet := ""
	if markdown {
		bullet = "- "
	}
	rows := [][2]string{{"Date", e.Date}, {"Commit", e.Commit}, {"System", e.System}, {"CPU", e.CPU}, {"Go", e.Go}, {"Runners", strings.Join(e.Runners, ", ")}}
	var b strings.Builder
	for _, r := range rows {
		fmt.Fprintf(&b, "%s%s: %s\n", bullet, r[0], r[1])
	}
	return b.String()
}

func cpuModel(ctx context.Context) string {
	if runtime.GOOS == "darwin" {
		return output(ctx, "sysctl", "-n", "machdep.cpu.brand_string")
	}
	data, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return "unknown"
	}
	for _, line := range strings.Split(string(data), "\n") {
		if key, value, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(key) == "model name" {
			return strings.TrimSpace(value)
		}
	}
	return "unknown"
}

// output is the trimmed stdout of a command, or "unknown" when it fails.
func output(ctx context.Context, name string, args ...string) string {
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil || len(strings.TrimSpace(string(out))) == 0 {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}
