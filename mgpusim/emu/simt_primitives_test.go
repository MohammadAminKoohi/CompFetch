package emu

import (
	"github.com/sarchlab/mgpusim/v3/insts"
	"math/bits"
	"testing"
)

func simtState(format insts.FormatType, opcode insts.Opcode) *mockInstState {
	s := &mockInstState{scratchpad: make([]byte, 4096), inst: insts.NewInst()}
	s.inst.FormatType = format
	s.inst.Opcode = opcode
	return s
}

func TestSIMTMaskedBitCount64Lanes(t *testing.T) {
	for _, mask := range []uint64{0, ^uint64(0), 0x8000000180000001, 0xaaaaaaaa55555555} {
		s := simtState(insts.VOP3a, 652)
		sp := s.Scratchpad().AsVOP3A()
		sp.EXEC = ^uint64(0)
		for lane := 0; lane < 64; lane++ {
			sp.SRC0[lane] = uint64(uint32(mask))
			sp.SRC1[lane] = 7
		}
		NewALU(nil).Run(s)
		s.inst.Opcode = 653
		for lane := 0; lane < 64; lane++ {
			sp.SRC0[lane] = mask >> 32
			sp.SRC1[lane] = sp.DST[lane]
		}
		NewALU(nil).Run(s)
		for lane := 0; lane < 64; lane++ {
			want := uint64(bits.OnesCount64(mask&((uint64(1)<<lane)-1)) + 7)
			if sp.DST[lane] != want {
				t.Fatalf("lane %d mask %x got %d want %d", lane, mask, sp.DST[lane], want)
			}
		}
		sp.EXEC = 0
		sp.DST[63] = 99
		NewALU(nil).Run(s)
		if sp.DST[63] != 99 {
			t.Fatal("inactive destination modified")
		}
	}
}

func TestSIMTScalarBitCountAndFirstSet(t *testing.T) {
	for _, op := range []insts.Opcode{12, 13} {
		for _, mask := range []uint64{0, ^uint64(0), 1 << 63, 0xaaaa0000ffffffff} {
			s := simtState(insts.SOP1, op)
			sp := s.Scratchpad().AsSOP1()
			sp.SRC0 = mask
			sp.SCC = 1
			NewALU(nil).Run(s)
			want := bits.OnesCount64(mask)
			if op == 12 {
				want = bits.OnesCount32(uint32(mask))
			}
			if sp.DST != uint64(want) || (sp.SCC != 0) != (want != 0) {
				t.Fatal("popcount/SCC width error")
			}
		}
	}
	s := simtState(insts.SOP1, 17)
	sp := s.Scratchpad().AsSOP1()
	sp.SRC0 = 1 << 63
	NewALU(nil).Run(s)
	if sp.DST != 63 {
		t.Fatal("first set lost upper half")
	}
	sp.SRC0 = 0
	NewALU(nil).Run(s)
	if sp.DST != 0xffffffff {
		t.Fatal("first set sentinel")
	}
}

func TestSIMTFindFirstBitHigh64Lanes(t *testing.T) {
	for _, op := range []insts.Opcode{45, 47} {
		s := simtState(insts.VOP1, op)
		sp := s.Scratchpad().AsVOP1()
		sp.EXEC = 0x7fffffffffffffff
		values := []uint32{0, 0xffffffff, 1, 0x80000000, 0x7fffffff, 0xffff8000, 0xffffff80, 0x00007fff, 0x0000007f}
		for lane := 0; lane < 64; lane++ {
			sp.SRC0[lane] = uint64(values[lane%len(values)])
			sp.DST[lane] = 1234
		}
		NewALU(nil).Run(s)
		for lane := 0; lane < 63; lane++ {
			x := uint32(sp.SRC0[lane])
			if op == 47 && int32(x) < 0 {
				x = ^x
			}
			want := uint64(0xffffffff)
			if x != 0 {
				want = uint64(bits.LeadingZeros32(x))
			}
			if sp.DST[lane] != want {
				t.Fatalf("FFBH lane %d", lane)
			}
		}
		if sp.DST[63] != 1234 {
			t.Fatal("FFBH wrote inactive lane")
		}
	}
}

func TestSIMTCrossLaneShufflesNoLDS(t *testing.T) {
	alu := NewALU(nil) // no LDS allocation at all
	for _, pattern := range []uint32{31, 31 | (1 << 10), 31 | (16 << 10), 0x8000 | 0x1b} {
		s := simtState(insts.DS, 61)
		s.inst.Offset0 = pattern
		sp := s.Scratchpad().AsDS()
		sp.EXEC = ^uint64(0) &^ (1 << 7)
		for lane := 0; lane < 64; lane++ {
			sp.ADDR[lane] = uint32(lane + 100)
			sp.DST[lane*4] = 999
		}
		alu.Run(s)
		for lane := 0; lane < 64; lane++ {
			if lane == 7 {
				if sp.DST[lane*4] != 999 {
					t.Fatal("swizzle inactive destination")
				}
				continue
			}
			var j uint32
			if pattern&0x8000 != 0 {
				j = uint32(lane)&^3 | ((pattern >> (2 * (lane & 3))) & 3)
			} else {
				j = uint32(lane)&32 | (((uint32(lane) & (pattern & 31)) | ((pattern >> 5) & 31)) ^ ((pattern >> 10) & 31))
			}
			want := j + 100
			if j == 7 {
				want = 0
			}
			if sp.DST[lane*4] != want {
				t.Fatalf("swizzle %x lane %d got %d want %d", pattern, lane, sp.DST[lane*4], want)
			}
		}
	}
	s := simtState(insts.DS, 63)
	s.inst.Offset0 = 4
	sp := s.Scratchpad().AsDS()
	sp.EXEC = ^uint64(0) &^ (1 << 5)
	for lane := 0; lane < 64; lane++ {
		sp.ADDR[lane] = uint32(lane*4 + 257)
		sp.DATA[lane*4] = uint32(lane + 1000)
		sp.DST[lane*4] = 999
	}
	alu.Run(s)
	for lane := 0; lane < 64; lane++ {
		if lane == 5 {
			continue
		}
		j := (lane + 1) & 63
		want := uint32(j + 1000)
		if j == 5 {
			want = 0
		}
		if sp.DST[lane*4] != want {
			t.Fatalf("bpermute lane %d got %d want %d", lane, sp.DST[lane*4], want)
		}
	}
	if alu.LDS() != nil {
		t.Fatal("shuffle allocated LDS")
	}
}

func TestSIMTSleepAndPriorityState(t *testing.T) {
	for _, imm := range []uint64{0, 1, 3, 7, 8, 9, 65535} {
		s := simtState(insts.SOPP, 14)
		sp := s.Scratchpad().AsSOPP()
		sp.IMM = imm
		sp.PC = 100
		NewALU(nil).Run(s)
		if sp.SleepCycles != 64*(imm&7) || sp.PC != 100 {
			t.Fatal("sleep state/memory-free semantics")
		}
	}
	for imm := uint64(0); imm < 8; imm++ {
		s := simtState(insts.SOPP, 15)
		sp := s.Scratchpad().AsSOPP()
		sp.IMM = imm
		NewALU(nil).Run(s)
		if sp.Priority != uint8(imm&3) {
			t.Fatal("priority mask")
		}
	}
}
