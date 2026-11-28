package cli

import (
	"bytes"
	"errors"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/interp"
)

func TestRunFailure(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status int
		stderr string
	}{
		{"normal end", nil, 0, ""},
		{"exit 0", &interp.Exit{Code: 0}, 0, ""},
		{"exit code", &interp.Exit{Code: 3}, 3, ""},
		{"exit code is mod 256", &interp.Exit{Code: 256 + 5}, 5, ""},
		{"negative exit code", &interp.Exit{Code: -1}, 255, ""},
		{"multiple of 256 is success", &interp.Exit{Code: 256}, 0, ""},
		{"exception", &interp.Exception{Class: "ValueError", Message: "bad"}, 1, "ValueError: bad\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &cobra.Command{}
			var stderr bytes.Buffer
			cmd.SetErr(&stderr)
			err := runFailure(cmd, tt.err)
			status := 0
			var s exitStatus
			if errors.As(err, &s) {
				status = int(s)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, tt.status, status)
			require.Equal(t, tt.stderr, stderr.String())
		})
	}

	t.Run("another error is reported as is", func(t *testing.T) {
		boom := errors.New("fuel exhausted")
		require.Equal(t, boom, runFailure(&cobra.Command{}, boom))
	})
}
