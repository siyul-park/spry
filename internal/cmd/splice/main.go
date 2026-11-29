// Command splice replaces a generated section of a file with its standard input.
//
//	go run ./internal/cmd/splice -file docs/benchmarks.md -name results < table.md
//
// The section is the text between "<!-- BEGIN GENERATED name -->" and
// "<!-- END GENERATED name -->". The file is never created and is left
// untouched when the markers are missing.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/siyul-park/spry/internal/splice"
)

func main() {
	file := flag.String("file", "", "file holding the markers")
	name := flag.String("name", "", "name in the markers")
	flag.Parse()
	if *file == "" || *name == "" {
		fmt.Fprintln(os.Stderr, "splice: -file and -name are required")
		os.Exit(2)
	}
	body, err := io.ReadAll(os.Stdin)
	if err == nil {
		err = splice.File(*file, *name, string(body))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "splice:", err)
		os.Exit(1)
	}
}
