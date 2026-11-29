package conformance_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/conformance"
)

// TestSpry runs the corpus through spry in process. A case that stops on a
// GEN diagnostic is skipped with the diagnostic as the reason; every other
// difference from CPython fails.
func TestSpry(t *testing.T) {
	cases, err := conformance.Load(os.DirFS(corpusDir))
	require.NoError(t, err)
	for _, c := range cases {
		t.Run(c.ID(), func(t *testing.T) {
			v, err := conformance.RunSpry(context.Background(), corpusDir, c)
			require.NoError(t, err)
			if v.Status == conformance.Skip {
				t.Skip(v.Reason)
			}
			require.Equal(t, conformance.Pass, v.Status, v.Reason)
		})
	}
}
