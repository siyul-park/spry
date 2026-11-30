package cli

import (
	"cmp"
	"io"
	"slices"
	"strings"

	"github.com/siyul-park/spry/token"
	"github.com/siyul-park/spry/types"
)

// diagnostic is one line of a type-check report with the position it sorts by.
type diagnostic struct {
	pos  token.Position
	text string
}

// fallbackDiagnostics renders each fallback of info under the spry.fallback
// policy: "file:line:col: warning TYP200: reason: message" for warn, "error"
// in place of "warning" for error, and nothing for any other policy.
func fallbackDiagnostics(policy string, info *types.Info) []diagnostic {
	if info == nil || (policy != fallbackWarn && policy != fallbackError) {
		return nil
	}
	severity := "warning"
	if policy == fallbackError {
		severity = "error"
	}
	diags := make([]diagnostic, 0, len(info.Fallbacks))
	for _, fb := range info.Fallbacks {
		diags = append(diags, diagnostic{pos: fb.Pos, text: fb.Pos.String() + ": " + severity + " TYP200: " + fb.Reason + ": " + fb.Msg})
	}
	return diags
}

// fallbackFailure prints the diagnostics of a check that succeeded and returns
// the failure of the error policy, or nil when the program may run.
func fallbackFailure(w io.Writer, policy string, diags []diagnostic) error {
	if len(diags) == 0 {
		return nil
	}
	text := renderDiagnostics(diags)
	if policy == fallbackError {
		return &syntaxError{text: text}
	}
	_, _ = io.WriteString(w, text)
	return nil
}

// renderDiagnostics is the diagnostics one per line, ordered by filename, line
// and column as types.ErrorList sorts; the order at one position is kept.
func renderDiagnostics(diags []diagnostic) string {
	slices.SortStableFunc(diags, func(a, b diagnostic) int {
		return cmp.Or(strings.Compare(a.pos.Filename, b.pos.Filename), a.pos.Line-b.pos.Line, a.pos.Column-b.pos.Column)
	})
	var out strings.Builder
	for _, d := range diags {
		out.WriteString(d.text + "\n")
	}
	return out.String()
}
