package ssa_test

import (
	"strings"
	"testing"

	"github.com/siyul-park/spry/ssa"
	"github.com/stretchr/testify/require"
)

func TestTypeOf(t *testing.T) {
	i := ssa.Type{Kind: ssa.KindInt}

	require.Equal(t, i, ssa.TypeOf(&ssa.Param{Typ: i}))
	require.Equal(t, i, ssa.TypeOf(&ssa.Instr{Typ: i}))
	require.Equal(t, i, ssa.TypeOf(&ssa.Const{Typ: i}))
	require.Equal(t, ssa.Type{}, ssa.TypeOf(nil))
}

func TestFunction_Renumber(t *testing.T) {
	t.Run("numbers results and blocks and rebuilds Preds and Succs", func(t *testing.T) {
		p, err := ssa.Parse(strings.NewReader("module m\n\nfunc @f(%a: int) -> int {\nb0:\n  %0 = add %a, 1 : int\n  jump b1(%0)\nb1(%p: int):\n  ret %p\n}\n"))
		require.NoError(t, err)
		f := p.Modules[0].Functions[0]
		f.Blocks[1].Preds = nil
		f.Blocks[0].Instrs[0].ID = 7

		f.Renumber()

		require.Equal(t, 0, f.Blocks[0].Instrs[0].ID)
		require.Equal(t, []*ssa.Block{f.Blocks[0]}, f.Blocks[1].Preds)
		require.NoError(t, ssa.Verify(p))
	})
}

func TestFunction_Dominators(t *testing.T) {
	t.Run("returns the immediate dominator of each block", func(t *testing.T) {
		p, err := ssa.Parse(strings.NewReader("module m\n\nfunc @f(%c: i1) -> none {\nb0:\n  br %c, b1, b2\nb1:\n  jump b3\nb2:\n  jump b3\nb3:\n  ret\n}\n"))
		require.NoError(t, err)

		require.Equal(t, []int{0, 0, 0, 0}, p.Modules[0].Functions[0].Dominators())
	})
}
