package builtins_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/builtins"
)

func TestSignature(t *testing.T) {
	sig := builtins.Signature{Params: []string{"int", "list<str>"}, Result: "none"}

	tests := []struct {
		name  string
		other builtins.Signature
		equal bool
	}{
		{"same", builtins.Signature{Params: []string{"int", "list<str>"}, Result: "none"}, true},
		{"other result", builtins.Signature{Params: []string{"int", "list<str>"}, Result: "int"}, false},
		{"other param", builtins.Signature{Params: []string{"int", "list<int>"}, Result: "none"}, false},
		{"fewer params", builtins.Signature{Params: []string{"int"}, Result: "none"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.equal, sig.Equal(tt.other))
		})
	}
	require.Equal(t, "func(int,list<str>) -> none", sig.String())
}
