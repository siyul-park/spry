package splice_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/internal/splice"
)

const doc = "intro\n\n<!-- BEGIN GENERATED a -->\n\nold\n\n<!-- END GENERATED a -->\n\n<!-- BEGIN GENERATED b -->\nkeep\n<!-- END GENERATED b -->\n"

func TestSection(t *testing.T) {
	got, err := splice.Section(doc, "a", "new\n\n")
	require.NoError(t, err)
	require.Equal(t, "intro\n\n<!-- BEGIN GENERATED a -->\n\nnew\n\n<!-- END GENERATED a -->\n\n<!-- BEGIN GENERATED b -->\nkeep\n<!-- END GENERATED b -->\n", got)

	again, err := splice.Section(got, "a", "new")
	require.NoError(t, err)
	require.Equal(t, got, again, "splicing twice is a no-op")

	_, err = splice.Section(doc, "c", "x")
	require.ErrorIs(t, err, splice.ErrMarkers)
	_, err = splice.Section("<!-- END GENERATED a -->\n<!-- BEGIN GENERATED a -->", "a", "x")
	require.ErrorIs(t, err, splice.ErrMarkers)
}

func TestFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "doc.md")
	require.NoError(t, os.WriteFile(path, []byte(doc), 0o640))
	require.NoError(t, splice.File(path, "a", "fresh"))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Contains(t, string(data), "\nfresh\n")
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o640), info.Mode().Perm())

	require.ErrorIs(t, splice.File(path, "zzz", "x"), splice.ErrMarkers)
	after, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, string(data), string(after), "a failed splice leaves the file alone")
	require.Error(t, splice.File(filepath.Join(t.TempDir(), "missing.md"), "a", "x"))
}
