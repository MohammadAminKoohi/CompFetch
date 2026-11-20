package emu

import (
	"github.com/sarchlab/mgpusim/v3/insts"
	"testing"
)

func TestMemtime64BitCounter(t *testing.T) {
	for _, value := range []uint64{0, 1, 0xffffffff, 0x123456789abcdef0} {
		s := simtState(insts.SMEM, 36)
		sp := s.Scratchpad().AsSMEM()
		sp.Clock = value
		sp.DST[2] = 0xcafebabe
		NewALU(nil).Run(s)
		if uint64(sp.DST[0])|uint64(sp.DST[1])<<32 != value || sp.DST[2] != 0xcafebabe {
			t.Fatal("clock width or adjacent register corruption")
		}
	}
}
