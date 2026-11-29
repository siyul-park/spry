// Package splice replaces a generated section of a text file. The section is
// the text between the lines "<!-- BEGIN GENERATED name -->" and
// "<!-- END GENERATED name -->"; everything else is kept byte for byte.
//
// Input: a document, a section name and the new body. Output: the document, or
// the file rewritten in place. Allowed spry imports: none.
package splice

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// ErrMarkers reports a document without the section's markers in order.
var ErrMarkers = errors.New("splice: section markers not found")

// Section returns doc with the section name holding body, set off by blank
// lines. Splicing the same body twice gives the same document.
func Section(doc, name, body string) (string, error) {
	begin, end := "<!-- BEGIN GENERATED "+name+" -->", "<!-- END GENERATED "+name+" -->"
	i, j := strings.Index(doc, begin), strings.Index(doc, end)
	if i < 0 || j < i {
		return "", ErrMarkers
	}
	return doc[:i+len(begin)] + "\n\n" + strings.TrimSpace(body) + "\n\n" + doc[j:], nil
}

// File rewrites the section name of the existing file path with body. It
// replaces the file through a temporary file in the same directory, so a crash
// never leaves a half-written document, and leaves it untouched on error.
func File(path, name, body string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	doc, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	out, err := Section(string(doc), name, body)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(out); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), info.Mode().Perm()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
