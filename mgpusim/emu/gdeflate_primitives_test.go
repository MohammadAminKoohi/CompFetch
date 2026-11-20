package emu

import (
	"github.com/sarchlab/mgpusim/v3/insts"
	"testing"
)

func TestGDeflateLogicalShift16(t *testing.T) {
	s := simtState(insts.VOP2, 43)
	sp := s.Scratchpad().AsVOP2()
	sp.EXEC = ^uint64(0) &^ (1 << 17)
	for lane := 0; lane < 64; lane++ {
		sp.SRC0[lane] = uint64(lane)
		sp.SRC1[lane] = 0xabcdef128001
		sp.DST[lane] = 99
	}
	NewALU(nil).Run(s)
	for lane := 0; lane < 64; lane++ {
		want := uint64(uint16(0x8001) >> uint(lane&15))
		if lane == 17 {
			want = 99
		}
		if sp.DST[lane] != want {
			t.Fatalf("lane%d got%x want%x", lane, sp.DST[lane], want)
		}
	}
}
func TestGDeflateScalarUnsignedExtract(t *testing.T) {
	for _, value := range []uint64{0, 0xffffffff, 0xabcdef128001, 0x80000000} {
		for _, offset := range []uint64{0, 1, 17, 31} {
			for _, width := range []uint64{0, 1, 8, 31, 32, 127} {
				s := simtState(insts.SOP2, 37)
				sp := s.Scratchpad().AsSOP2()
				sp.SRC0 = value
				sp.SRC1 = offset | (width << 16)
				sp.SCC = 1
				NewALU(nil).Run(s)
				want := uint32(value) >> offset
				if width < 32 {
					want &= (uint32(1) << width) - 1
				}
				if sp.DST != uint64(want) || (sp.SCC != 0) != (want != 0) {
					t.Fatalf("BFE value%x offset%d width%d got%x SCC%d", value, offset, width, sp.DST, sp.SCC)
				}
			}
		}
	}
}

func TestGDeflateBorrowAllLanes(t *testing.T) {
	const mask = uint64(0x8000000180000001)
	for _, op := range []insts.Opcode{285, 286} {
		s := simtState(insts.VOP3b, op)
		sp := s.Scratchpad().AsVOP3B()
		sp.EXEC = ^uint64(0) &^ (1 << 7)
		var wantMask uint64
		for lane := 0; lane < 64; lane++ {
			sp.SRC0[lane] = uint64(lane % 3)
			sp.SRC1[lane] = uint64((lane + 1) % 3)
			sp.SRC2[lane] = mask
			sp.DST[lane] = 99
			a, b := uint64(uint32(sp.SRC0[lane])), uint64(uint32(sp.SRC1[lane]))
			if op == 286 {
				a, b = b, a
			}
			borrow := (mask >> lane) & 1
			if lane != 7 && a < b+borrow {
				wantMask |= 1 << lane
			}
		}
		NewALU(nil).Run(s)
		for lane := 0; lane < 64; lane++ {
			a, b := uint32(sp.SRC0[lane]), uint32(sp.SRC1[lane])
			if op == 286 {
				a, b = b, a
			}
			want := uint64(a - b - uint32((mask>>lane)&1))
			if lane == 7 {
				want = 99
			}
			if sp.DST[lane] != want {
				t.Fatalf("opcode%d lane%d got%x want%x", op, lane, sp.DST[lane], want)
			}
		}
		if sp.SDST != wantMask {
			t.Fatalf("opcode%d carry mask got%x want%x", op, sp.SDST, wantMask)
		}
	}
}

func TestGDeflateScalarAndNot32(t *testing.T) {
	for _, values := range [][2]uint64{{0xffffffff, 0xffffffff}, {0xffffffff000000ff, 0xf0}, {0, 0}} {
		s := simtState(insts.SOP2, 18)
		sp := s.Scratchpad().AsSOP2()
		sp.SRC0, sp.SRC1 = values[0], values[1]
		sp.SCC = 1
		NewALU(nil).Run(s)
		want := uint32(values[0]) &^ uint32(values[1])
		if sp.DST != uint64(want) || (sp.SCC != 0) != (want != 0) {
			t.Fatal("ANDN2 width/SCC")
		}
	}
}
