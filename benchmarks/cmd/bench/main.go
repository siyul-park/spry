// Command bench measures the benchmark fixtures under every comparison group
// and prints one table.
//
//	go run ./cmd/bench [-format text|markdown|json] [-runner cpython,spry,minivm,pypy3,gpython]
//	                   [-fixture 'fib*'] [-reps 10] [-warmup 2]
//
// Groups are measured in process, so the microsecond kernels are not buried in
// interpreter start-up. A runner that is not installed is left out and named
// in the footer; a kernel spry cannot compile shows the reason in its status.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/siyul-park/spry/benchmarks/bench"
	"github.com/siyul-park/spry/benchmarks/runner"
)

func main() {
	if err := bench.Run(context.Background(), os.Args[1:], os.Stdout, os.Stderr, runner.All()); err != nil {
		fmt.Fprintln(os.Stderr, "bench:", err)
		os.Exit(1)
	}
}
