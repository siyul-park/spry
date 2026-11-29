// Command fixtures re-vendors the benchmark fixtures from minivm.
//
//	go run ./cmd/fixtures [-dir fixtures] [-gomod ../go.mod]
//
// It downloads the minivm commit that the main module's go.mod pins, copies
// every kernel that has both a <name>.py and a <name>.mvm into dir, and writes
// dir/SOURCE. It does not write .expected files; cmd/genexpected does.
package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	module      = "github.com/siyul-park/minivm"
	archiveURL  = "https://codeload.github.com/siyul-park/minivm/tar.gz/"
	fixturesDir = "benchmarks/fixtures/"
	timeout     = 2 * time.Minute
)

// excluded kernels have no meaning outside minivm. host-call calls a Go
// function the VM host registers; its .py is not a runnable Python program.
var excluded = map[string]string{"host-call": "calls a host function that only minivm provides"}

var pseudoVersion = regexp.MustCompile(`^v\d+\.\d+\.\d+-(?:[0-9A-Za-z.]+\.)?\d{14}-([0-9a-f]{12})$`)

func main() {
	dir := flag.String("dir", "fixtures", "fixture directory")
	gomod := flag.String("gomod", "../go.mod", "go.mod that pins minivm")
	flag.Parse()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := run(ctx, *dir, *gomod); err != nil {
		fmt.Fprintln(os.Stderr, "fixtures:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, dir, gomod string) error {
	version, commit, err := pinned(gomod)
	if err != nil {
		return err
	}
	files, err := download(ctx, commit)
	if err != nil {
		return err
	}
	kernels := kernelsOf(files)
	if len(kernels) == 0 {
		return fmt.Errorf("minivm %s has no kernel with both .py and .mvm", commit)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := removeVendored(dir, kernels); err != nil {
		return err
	}
	for _, k := range kernels {
		for _, ext := range []string{".py", ".mvm"} {
			if err := os.WriteFile(filepath.Join(dir, k+ext), files[k+ext], 0o644); err != nil {
				return err
			}
		}
	}
	source := fmt.Sprintf("module: %s\nversion: %s\ncommit: %s\nkernels: %d\nexcluded: %s\n", module, version, commit, len(kernels), excludedNames())
	if err := os.WriteFile(filepath.Join(dir, "SOURCE"), []byte(source), 0o644); err != nil {
		return err
	}
	fmt.Printf("vendored %d kernels from minivm %s\n", len(kernels), commit)
	return nil
}

// pinned returns the minivm version in gomod and the commit its pseudo-version names.
func pinned(gomod string) (version, commit string, err error) {
	data, err := os.ReadFile(gomod)
	if err != nil {
		return "", "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), "require "))
		if len(fields) == 2 && fields[0] == module {
			version = fields[1]
			m := pseudoVersion.FindStringSubmatch(version)
			if m == nil {
				return "", "", fmt.Errorf("%s: %s is not a pseudo-version", gomod, version)
			}
			return version, m[1], nil
		}
	}
	return "", "", fmt.Errorf("%s does not require %s", gomod, module)
}

// download returns the benchmark fixtures of the commit, keyed by file name.
func download(ctx context.Context, commit string) (map[string][]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, archiveURL+commit, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download minivm %s: %s", commit, resp.Status)
	}
	zr, err := gzip.NewReader(resp.Body)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	files := map[string][]byte{}
	tr := tar.NewReader(zr)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if hdr.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		root, rel, _ := strings.Cut(hdr.Name, "/")
		if !strings.Contains(root, commit) {
			return nil, fmt.Errorf("archive root %q does not name commit %s", root, commit)
		}
		name, ok := strings.CutPrefix(rel, fixturesDir)
		if !ok || hdr.Typeflag != tar.TypeReg || path.Dir(name) != "." {
			continue
		}
		if ext := path.Ext(name); ext != ".py" && ext != ".mvm" {
			continue
		}
		if files[name], err = io.ReadAll(tr); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// kernelsOf lists the kernels that have both a .py and a .mvm file and are not excluded.
func kernelsOf(files map[string][]byte) []string {
	var out []string
	for name, src := range files {
		k, ok := strings.CutSuffix(name, ".py")
		if _, skip := excluded[k]; !ok || skip || files[k+".mvm"] == nil || !strings.Contains(string(src), "def run(") {
			continue
		}
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// removeVendored deletes the files a previous run wrote, so a kernel dropped
// upstream does not linger. The .expected file of a kernel that stays is
// kept: cmd/genexpected rewrites it, and the benchmarks package it imports
// embeds fixtures/*.expected, so it cannot build with none left.
func removeVendored(dir string, kernels []string) error {
	keep := map[string]bool{}
	for _, k := range kernels {
		keep[k+".expected"] = true
	}
	for _, ext := range []string{"*.py", "*.mvm", "*.expected"} {
		old, err := filepath.Glob(filepath.Join(dir, ext))
		if err != nil {
			return err
		}
		for _, f := range old {
			if keep[filepath.Base(f)] {
				continue
			}
			if err := os.Remove(f); err != nil {
				return err
			}
		}
	}
	return nil
}

func excludedNames() string {
	var names []string
	for k := range excluded {
		names = append(names, k)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}
