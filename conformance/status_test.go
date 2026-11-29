package conformance_test

import (
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/conformance"
)

func TestSummarize(t *testing.T) {
	s, err := conformance.Summarize(context.Background(), os.DirFS(corpusDir), corpusDir)
	require.NoError(t, err)
	require.NotEmpty(t, s.Categories)
	total := 0
	for _, c := range s.Categories {
		require.Equal(t, c.Cases, c.Pass+c.Fail+c.Skip, c.Category)
		total += c.Cases
	}
	require.Equal(t, total, s.Total.Cases)
	require.Zero(t, s.Total.Fail, "a failing case must be fixed or tagged")
	require.Len(t, s.Skipped, s.Total.Skip)

	var text, md, js bytes.Buffer
	require.NoError(t, s.Write(&text, conformance.FormatText))
	require.NoError(t, s.Write(&md, conformance.FormatMarkdown))
	require.NoError(t, s.Write(&js, conformance.FormatJSON))
	require.Contains(t, text.String(), "category")
	require.Contains(t, text.String(), "total")
	require.Contains(t, md.String(), "| category")
	require.Contains(t, js.String(), `"total"`)
}

func TestSummaryWrite(t *testing.T) {
	s := conformance.Summary{
		Categories: []conformance.Count{{Category: "a", Cases: 4, Pass: 3, Skip: 1}},
		Total:      conformance.Count{Category: "total", Cases: 4, Pass: 3, Skip: 1},
		Skipped:    []conformance.Entry{{Case: "a/x", Reason: "GEN: nope"}},
	}
	var text, md bytes.Buffer
	require.NoError(t, s.Write(&text, conformance.FormatText))
	require.NoError(t, s.Write(&md, conformance.FormatMarkdown))
	require.Equal(t, `category  cases  pass  fail  skip  pass %
--------  -----  ----  ----  ----  ------
a             4     3     0     1     75%
total         4     3     0     1     75%

Skipped (spry stops on a GEN diagnostic: not lowered yet)

case  reason
----  ---------
a/x   GEN: nope
`, text.String())
	require.Contains(t, md.String(), "| a        |     4 |    3 |    0 |    1 |    75% |")
	require.Contains(t, md.String(), "| --------")
}
