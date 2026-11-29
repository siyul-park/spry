package bench

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"
	"unicode/utf8"
)

// Report is the outcome of one bench run.
type Report struct {
	Environment Environment `json:"environment"`
	Reps        int         `json:"reps"`
	Warmup      int         `json:"warmup"`
	Columns     []Column    `json:"columns"`
	Ratios      []Ratio     `json:"ratios,omitempty"`
	Rows        []Row       `json:"rows"`
	Geomean     *Row        `json:"geomean,omitempty"`
	Skipped     []string    `json:"skipped,omitempty"`
}

// Row is one kernel; Cells and Ratios parallel the report's Columns and Ratios,
// with zero meaning no value.
type Row struct {
	Kernel string    `json:"kernel"`
	Cells  []Cell    `json:"cells"`
	Ratios []float64 `json:"ratios,omitempty"`
	Status string    `json:"status,omitempty"`
}

// Cell is one measurement; Micros is zero when the group produced no time.
type Cell struct {
	Micros float64 `json:"us,omitempty"`
}

// Column is one measured group: a runner in one execution tier.
type Column struct {
	Runner string `json:"runner"`
	Mode   string `json:"mode,omitempty"`
}

// Ratio compares two runners: Num's fastest tier against Den's fastest tier.
type Ratio struct {
	Label string `json:"label"`
	Num   string `json:"num"`
	Den   string `json:"den"`
}

// ratioDefs are the comparisons the table reports, when both runners ran.
var ratioDefs = []Ratio{
	{Label: "spry÷CPython", Num: "spry", Den: "cpython"},
	{Label: "spry÷minivm", Num: "spry", Den: "minivm"},
}

// Write renders the report in format.
func (r Report) Write(w io.Writer, format string) error {
	if format == FormatJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(r)
	}
	markdown := format == FormatMarkdown
	var b strings.Builder
	b.WriteString(r.Environment.render(markdown))
	b.WriteString("\n")
	b.WriteString(grid(r.table(), markdown))
	b.WriteString("\n" + r.footer())
	_, err := io.WriteString(w, b.String())
	return err
}

// ratiosOf keeps the comparisons whose two runners both have a column.
func ratiosOf(cols []Column) []Ratio {
	var out []Ratio
	for _, d := range ratioDefs {
		if hasRunner(cols, d.Num) && hasRunner(cols, d.Den) {
			out = append(out, d)
		}
	}
	return out
}

func hasRunner(cols []Column, name string) bool {
	for _, c := range cols {
		if c.Runner == name {
			return true
		}
	}
	return false
}

// rowRatios computes the report's ratios for one row of cells.
func rowRatios(r Report, cells []Cell) []float64 {
	out := make([]float64, len(r.Ratios))
	for i, d := range r.Ratios {
		out[i] = ratio(r.Columns, cells, d)
	}
	return out
}

// ratio is Num's fastest tier over Den's fastest tier; zero when either has no
// time.
func ratio(cols []Column, cells []Cell, d Ratio) float64 {
	num, den := fastest(cols, cells, d.Num), fastest(cols, cells, d.Den)
	if num < 0 || den < 0 {
		return 0
	}
	return cells[num].Micros / cells[den].Micros
}

// fastest is the index of runner's fastest timed column, or -1.
func fastest(cols []Column, cells []Cell, runner string) int {
	best := -1
	for i, c := range cols {
		if c.Runner == runner && cells[i].Micros > 0 && (best < 0 || cells[i].Micros < cells[best].Micros) {
			best = i
		}
	}
	return best
}

// geomean is the geometric mean of every column and ratio over the kernels in
// which every column produced a time. It is nil when there is none.
func geomean(r Report) *Row {
	var rows []Row
	for _, row := range r.Rows {
		if complete(row) {
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 {
		return nil
	}
	g := &Row{Kernel: fmt.Sprintf("geomean (%d of %d kernels)", len(rows), len(r.Rows)), Cells: make([]Cell, len(r.Columns)), Ratios: make([]float64, len(r.Ratios))}
	for i := range r.Columns {
		g.Cells[i].Micros = mean(rows, func(row Row) float64 { return row.Cells[i].Micros })
	}
	for i := range r.Ratios {
		g.Ratios[i] = mean(rows, func(row Row) float64 { return row.Ratios[i] })
	}
	return g
}

func complete(row Row) bool {
	for _, c := range row.Cells {
		if c.Micros == 0 {
			return false
		}
	}
	return len(row.Cells) > 0
}

func mean(rows []Row, value func(Row) float64) float64 {
	sum := 0.0
	for _, row := range rows {
		sum += math.Log(value(row))
	}
	return math.Exp(sum / float64(len(rows)))
}

func (r Report) table() [][]string {
	head := []string{"kernel"}
	for _, c := range r.Columns {
		head = append(head, c.label())
	}
	for _, d := range r.Ratios {
		head = append(head, d.Label)
	}
	head = append(head, "status")
	out := [][]string{head}
	rows := r.Rows
	if r.Geomean != nil {
		rows = append(append([]Row(nil), rows...), *r.Geomean)
	}
	for _, row := range rows {
		line := []string{row.Kernel}
		for _, c := range row.Cells {
			line = append(line, micros(c.Micros))
		}
		for _, v := range row.Ratios {
			line = append(line, times(v))
		}
		out = append(out, append(line, row.Status))
	}
	return out
}

func (c Column) label() string {
	name := map[string]string{"cpython": "CPython", "pypy3": "PyPy"}[c.Runner]
	if name == "" {
		name = c.Runner
	}
	if c.Mode == "" {
		return name + " µs"
	}
	return fmt.Sprintf("%s µs (%s)", name, c.Mode)
}

func (r Report) footer() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Times: fastest of %d runs after %d warmups, in process, compile time excluded. ", r.Reps, r.Warmup)
	b.WriteString("Ratios: the first group's fastest tier ÷ the other's fastest tier (below 1 is faster); geomean over the kernels where every column ran.\n")
	for _, s := range r.Skipped {
		b.WriteString("\nSkipped: " + s + "\n")
	}
	return b.String()
}

// micros formats a time with three significant digits; zero is "-".
func micros(v float64) string {
	switch {
	case v == 0:
		return "-"
	case v < 10:
		return fmt.Sprintf("%.2f", v)
	case v < 100:
		return fmt.Sprintf("%.1f", v)
	}
	return fmt.Sprintf("%.0f", v)
}

func times(v float64) string {
	if v == 0 {
		return "-"
	}
	return fmt.Sprintf("%.2f×", v)
}

// grid lays out rows as a GFM table or as space-aligned text. The first and
// last columns are left aligned, the others right aligned.
func grid(rows [][]string, markdown bool) string {
	widths := make([]int, len(rows[0]))
	for _, row := range rows {
		for i, cell := range row {
			widths[i] = max(widths[i], utf8.RuneCountInString(cell))
		}
	}
	last := len(widths) - 1
	var b strings.Builder
	for n, row := range rows {
		cells := make([]string, len(row))
		for i, cell := range row {
			if markdown {
				cell = strings.ReplaceAll(cell, "|", "\\|")
			}
			fill := strings.Repeat(" ", max(0, widths[i]-utf8.RuneCountInString(cell)))
			if i == 0 || i == last {
				cells[i] = cell + fill
			} else {
				cells[i] = fill + cell
			}
		}
		if markdown {
			b.WriteString("| " + strings.Join(cells, " | ") + " |\n")
		} else {
			b.WriteString(strings.TrimRight(strings.Join(cells, "  "), " ") + "\n")
		}
		if n == 0 {
			b.WriteString(rule(widths, markdown))
		}
	}
	return b.String()
}

func rule(widths []int, markdown bool) string {
	cells := make([]string, len(widths))
	for i, w := range widths {
		cells[i] = strings.Repeat("-", w)
		if markdown && i != 0 && i != len(widths)-1 {
			cells[i] = cells[i][:w-1] + ":"
		}
	}
	if markdown {
		return "| " + strings.Join(cells, " | ") + " |\n"
	}
	return strings.Join(cells, "  ") + "\n"
}
