package emu

import (
	"encoding/binary"
	"github.com/sarchlab/mgpusim/v3/insts"
	"math"
	"testing"
)

func TestSIMTCompilerScalarNot64(t *testing.T) {
	for _, x := range []uint64{0, ^uint64(0), 0x1234567800000000} {
		s := simtState(insts.SOP1, 5)
		sp := s.Scratchpad().AsSOP1()
		sp.SRC0 = x
		sp.SCC = 1
		NewALU(nil).Run(s)
		if sp.DST != ^x || (sp.SCC != 0) != (^x != 0) {
			t.Fatal("s_not_b64 width/SCC")
		}
	}
}
func TestSIMTCompilerFloatCompareGE(t *testing.T) {
	s := simtState(insts.VOP3a, 70)
	sp := s.Scratchpad().AsVOP3A()
	sp.EXEC = ^uint64(0) &^ (1 << 63)
	sp.DST[0] = ^uint64(0)
	values := []float32{-1, 0, 1, float32(math.NaN())}
	var want uint64
	for lane := 0; lane < 64; lane++ {
		x := values[lane%4]
		sp.SRC0[lane] = uint64(math.Float32bits(x))
		sp.SRC1[lane] = uint64(math.Float32bits(0))
		if lane < 63 && x >= 0 {
			want |= 1 << lane
		}
	}
	NewALU(nil).Run(s)
	if sp.DST[0] != want {
		t.Fatalf("ge mask got%x want%x", sp.DST[0], want)
	}
}

func TestSIMTPermutePushAndCollisions(t *testing.T) {
	for _, collision := range []bool{false, true} {
		s := simtState(insts.DS, 62)
		sp := s.Scratchpad().AsDS()
		sp.EXEC = ^uint64(0) &^ (1 << 7)
		var want [64]uint32
		for lane := 0; lane < 64; lane++ {
			j := lane ^ 31
			if collision {
				j = 3
			}
			sp.ADDR[lane] = uint32(j*4 + 256)
			sp.DATA[lane*4] = uint32(lane + 1)
			sp.DST[lane*4] = 999
			if lane != 7 {
				want[j] = uint32(lane + 1)
			}
		}
		NewALU(nil).Run(s)
		for lane := 0; lane < 64; lane++ {
			w := want[lane]
			if lane == 7 {
				w = 999
			}
			if sp.DST[lane*4] != w {
				t.Fatalf("collision%t lane%d got%d want%d", collision, lane, sp.DST[lane*4], w)
			}
		}
	}
}

func TestSIMTLDSHalfword(t *testing.T) {
	s := simtState(insts.DS, 31)
	sp := s.Scratchpad().AsDS()
	sp.EXEC = ^uint64(0) &^ (1 << 9)
	s.inst.Offset0 = 2
	lds := make([]byte, 260)
	alu := NewALU(nil)
	alu.SetLDS(lds)
	for lane := 0; lane < 64; lane++ {
		sp.ADDR[lane] = uint32(lane * 4)
		sp.DATA[lane*4] = 0xabcd0000 | uint32(1000+lane)
	}
	alu.Run(s)
	s.inst.Opcode = 60
	for lane := 0; lane < 64; lane++ {
		sp.DST[lane*4] = 999
	}
	alu.Run(s)
	for lane := 0; lane < 64; lane++ {
		want := uint32(1000 + lane)
		if lane == 9 {
			want = 999
		}
		if sp.DST[lane*4] != want {
			t.Fatalf("lane%d got%d want%d", lane, sp.DST[lane*4], want)
		}
		if binary.LittleEndian.Uint16(lds[lane*4:]) != 0 {
			t.Fatal("adjacent halfword overwritten")
		}
	}
}

func TestSIMTE64ReverseRightShifts(t *testing.T) {
	for _, opcode := range []insts.Opcode{272, 273} {
		s := simtState(insts.VOP3a, opcode)
		sp := s.Scratchpad().AsVOP3A()
		sp.EXEC = ^uint64(0) &^ (1 << 13)
		for lane := 0; lane < 64; lane++ {
			sp.SRC0[lane] = uint64(lane)
			sp.SRC1[lane] = uint64(0x80000001 + uint32(lane))
			sp.DST[lane] = 999
		}
		NewALU(nil).Run(s)
		for lane := 0; lane < 64; lane++ {
			value, shift := uint32(sp.SRC1[lane]), uint(lane)&31
			want := value >> shift
			if opcode == 273 {
				want = uint32(int32(value) >> shift)
			}
			if lane == 13 {
				want = 999
			}
			if sp.DST[lane] != uint64(want) {
				t.Fatalf("opcode%d lane%d got%x want%x", opcode, lane, sp.DST[lane], want)
			}
		}
	}
}
