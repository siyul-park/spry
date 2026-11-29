package bench_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/benchmarks/bench"
)

func TestReportWrite(t *testing.T) {
	r := bench.Report{
		Environment: bench.Environment{Date: "d", Commit: "c", System: "s", CPU: "p", Go: "g", Runners: []string{"cpython 3.14"}},
		Reps:        3, Warmup: 1,
		Columns: []bench.Column{{Runner: "cpython"}, {Runner: "spry", Mode: "threaded"}},
		Rows: []bench.Row{
			{Kernel: "fib", Cells: []bench.Cell{{Micros: 12.34}, {Micros: 456}}, Status: "ok"},
			{Kernel: "x", Cells: []bench.Cell{{Micros: 1}, {}}, Status: "spry: a|b"},
		},
		Skipped: []string{"runner unavailable: pypy3"},
	}
	var text, md, js bytes.Buffer
	require.NoError(t, r.Write(&text, bench.FormatText))
	require.NoError(t, r.Write(&md, bench.FormatMarkdown))
	require.NoError(t, r.Write(&js, bench.FormatJSON))

	require.Contains(t, text.String(), "kernel  CPython µs  spry µs (threaded)  status")
	require.Contains(t, text.String(), "fib           12.3                 456  ok")
	require.Contains(t, text.String(), "x             1.00                   -  spry: a|b")
	require.Contains(t, md.String(), "| kernel | CPython µs | spry µs (threaded) | status ")
	require.Contains(t, md.String(), "| ---")
	require.Contains(t, md.String(), "spry: a\\|b")
	require.Contains(t, md.String(), "Skipped: runner unavailable: pypy3")
	require.Contains(t, md.String(), "- Commit: c")

	var back bench.Report
	require.NoError(t, json.Unmarshal(js.Bytes(), &back))
	require.Equal(t, r.Rows[0], back.Rows[0])
}
