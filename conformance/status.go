package conformance

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"sort"
	"strings"
	"unicode/utf8"
)

// Summary is the compatibility status of spry against the corpus: per category
// counts, their total, and the skipped cases.
type Summary struct {
	Categories []Count `json:"categories"`
	Total      Count   `json:"total"`
	Skipped    []Entry `json:"skipped,omitempty"`
	Failed     []Entry `json:"failed,omitempty"`
}

// Count tallies the verdicts of one category.
type Count struct {
	Category string `json:"category"`
	Cases    int    `json:"cases"`
	Pass     int    `json:"pass"`
	Fail     int    `json:"fail"`
	Skip     int    `json:"skip"`
}

// Entry names a case with the reason spry skipped or failed it.
type Entry struct {
	Case   string `json:"case"`
	Reason string `json:"reason"`
}

// Output formats of a Summary.
const (
	FormatText     = "text"
	FormatMarkdown = "markdown"
	FormatJSON     = "json"
)

// Summarize loads the corpus in fsys, which is the directory root, and runs
// every case through spry.
func Summarize(ctx context.Context, fsys fs.FS, root string) (Summary, error) {
	cases, err := Load(fsys)
	if err != nil {
		return Summary{}, err
	}
	s := Summary{Total: Count{Category: "total"}}
	byCategory := map[string]*Count{}
	for _, c := range cases {
		v, err := RunSpry(ctx, root, c)
		if err != nil {
			return Summary{}, err
		}
		n := byCategory[c.Category]
		if n == nil {
			n = &Count{Category: c.Category}
			byCategory[c.Category] = n
		}
		for _, count := range []*Count{n, &s.Total} {
			count.add(v.Status)
		}
		switch v.Status {
		case Skip:
			s.Skipped = append(s.Skipped, Entry{c.ID(), v.Reason})
		case Fail:
			s.Failed = append(s.Failed, Entry{c.ID(), v.Reason})
		}
	}
	for _, n := range byCategory {
		s.Categories = append(s.Categories, *n)
	}
	sort.Slice(s.Categories, func(i, j int) bool { return s.Categories[i].Category < s.Categories[j].Category })
	return s, nil
}

// Write renders the summary in format.
func (s Summary) Write(w io.Writer, format string) error {
	if format == FormatJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(s)
	}
	markdown := format == FormatMarkdown
	rows := [][]string{{"category", "cases", "pass", "fail", "skip", "pass %"}}
	for _, c := range append(append([]Count(nil), s.Categories...), s.Total) {
		rows = append(rows, []string{c.Category, fmt.Sprint(c.Cases), fmt.Sprint(c.Pass), fmt.Sprint(c.Fail), fmt.Sprint(c.Skip), c.percent()})
	}
	var b strings.Builder
	b.WriteString(grid(rows, markdown, true))
	for _, section := range []struct {
		title string
		items []Entry
	}{{"Skipped (spry stops on a GEN diagnostic: not lowered yet)", s.Skipped}, {"Failed", s.Failed}} {
		if len(section.items) == 0 {
			continue
		}
		b.WriteString("\n" + section.title + "\n\n")
		table := [][]string{{"case", "reason"}}
		for _, it := range section.items {
			reason := it.Reason
			if markdown {
				reason = "`" + reason + "`"
			}
			table = append(table, []string{it.Case, reason})
		}
		b.WriteString(grid(table, markdown, false))
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func (c *Count) add(s Status) {
	c.Cases++
	switch s {
	case Pass:
		c.Pass++
	case Fail:
		c.Fail++
	case Skip:
		c.Skip++
	}
}

func (c Count) percent() string {
	if c.Cases == 0 {
		return "-"
	}
	return fmt.Sprintf("%.0f%%", 100*float64(c.Pass)/float64(c.Cases))
}

// grid lays out rows as a GFM table or space-aligned text. With numeric, every
// column but the first is right aligned.
func grid(rows [][]string, markdown, numeric bool) string {
	widths := make([]int, len(rows[0]))
	for _, row := range rows {
		for i, cell := range row {
			widths[i] = max(widths[i], utf8.RuneCountInString(cell))
		}
	}
	var b strings.Builder
	line := func(cells []string) {
		if markdown {
			b.WriteString("| " + strings.Join(cells, " | ") + " |\n")
			return
		}
		b.WriteString(strings.TrimRight(strings.Join(cells, "  "), " ") + "\n")
	}
	for n, row := range rows {
		cells := make([]string, len(row))
		for i, cell := range row {
			fill := strings.Repeat(" ", widths[i]-utf8.RuneCountInString(cell))
			if i == 0 || !numeric {
				cells[i] = cell + fill
			} else {
				cells[i] = fill + cell
			}
		}
		line(cells)
		if n == 0 {
			rule := make([]string, len(widths))
			for i, w := range widths {
				rule[i] = strings.Repeat("-", w)
				if markdown && numeric && i > 0 {
					rule[i] = rule[i][:w-1] + ":"
				}
			}
			line(rule)
		}
	}
	return b.String()
}
