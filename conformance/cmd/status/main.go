// Command status prints spry's compatibility status: for each category of the
// conformance corpus, how many cases pass, fail or are skipped.
//
//	go run ./conformance/cmd/status [-format text|markdown|json] [-dir conformance/testdata]
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/siyul-park/spry/conformance"
)

func main() {
	format := flag.String("format", conformance.FormatText, "output format: text, markdown or json")
	dir := flag.String("dir", "conformance/testdata", "corpus directory")
	flag.Parse()
	if err := run(context.Background(), *dir, *format); err != nil {
		fmt.Fprintln(os.Stderr, "status:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, dir, format string) error {
	switch format {
	case conformance.FormatText, conformance.FormatMarkdown, conformance.FormatJSON:
	default:
		return fmt.Errorf("unknown -format %q", format)
	}
	s, err := conformance.Summarize(ctx, os.DirFS(dir), dir)
	if err != nil {
		return err
	}
	return s.Write(os.Stdout, format)
}
