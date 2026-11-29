// Command genexpected regenerates fixtures/<name>.expected from CPython 3.14:
// what print(run()) prints for each fixtures/<name>.py.
//
//	go run ./cmd/genexpected [-dir fixtures]
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/siyul-park/spry/benchmarks/runner"
)

func main() {
	dir := flag.String("dir", "fixtures", "fixture directory")
	flag.Parse()
	if err := run(context.Background(), *dir); err != nil {
		fmt.Fprintln(os.Stderr, "genexpected:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, dir string) error {
	python, err := runner.PythonPath()
	if err != nil {
		return err
	}
	sources, err := filepath.Glob(filepath.Join(dir, "*.py"))
	if err != nil {
		return err
	}
	for _, src := range sources {
		body, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		cmd := exec.CommandContext(ctx, python, "-")
		cmd.Stdin = strings.NewReader(string(body) + "\n\nprint(run())\n")
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s: %w: %s", src, err, strings.TrimSpace(stderr.String()))
		}
		name := strings.TrimSuffix(filepath.Base(src), ".py") + ".expected"
		if err := os.WriteFile(filepath.Join(dir, name), stdout.Bytes(), 0o644); err != nil {
			return err
		}
		fmt.Println("wrote", name)
	}
	return nil
}
