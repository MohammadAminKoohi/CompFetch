package emu

import (
	"github.com/sarchlab/mgpusim/v3/insts"
	"testing"
)

func TestVCCDefaultWidthAliases(t *testing.T) {
	for _, count := range []int{0, 1} {
		wf := NewWavefront(nil)
		wf.VCC = 0x12345678ffffffff
		if v := insts.BytesToUint32(wf.ReadReg(insts.Regs[insts.VCCLO], count, 0)); v != 0xffffffff {
			t.Fatal("low VCC read", v)
		}
		wf.WriteReg(insts.Regs[insts.VCCLO], count, 0, insts.Uint32ToBytes(2))
		if wf.VCC != 0x1234567800000002 {
			t.Fatalf("low write clobbered opposite half: %x", wf.VCC)
		}
		if v := insts.BytesToUint32(wf.ReadReg(insts.Regs[insts.VCCHI], count, 0)); v != 0x12345678 {
			t.Fatal("high VCC read", v)
		}
		wf.WriteReg(insts.Regs[insts.VCCHI], count, 0, insts.Uint32ToBytes(3))
		if wf.VCC != 0x0000000300000002 {
			t.Fatalf("high write clobbered opposite half: %x", wf.VCC)
		}
	}
}
