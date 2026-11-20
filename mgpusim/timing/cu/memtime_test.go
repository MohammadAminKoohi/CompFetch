package cu

import (
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/emu"
	"github.com/sarchlab/mgpusim/v3/insts"
	"testing"
)

func TestMemtimeScalarPipeline(t *testing.T) {
	core := NewComputeUnit("Clock", nil)
	core.Freq = sim.GHz
	core.SRegFile = NewSimpleRegisterFile(3200*4, 0)
	preparer := NewScratchpadPreparerImpl(core)
	u := NewScalarUnit(core, preparer, emu.NewALU(nil))
	wf := simtWave(insts.SMEM, 36)
	wf.Inst().Data = insts.NewSRegOperand(2, 2, 2)
	wf.Inst().ByteSize = 8
	wf.EXEC = 0
	u.toRead = wf
	if !u.runReadStage(0) || !u.runExecStage(4.294967301) || u.toWrite != wf {
		t.Fatal("clock did not traverse scalar pipeline")
	}
	sp := wf.Scratchpad().AsSMEM()
	if sp.DST[0] != 5 || sp.DST[1] != 1 {
		t.Fatalf("clock lost high half: %x", sp.DST[:2])
	}
	if len(u.readBuf) != 0 || len(core.InFlightScalarMemAccess) != 0 || wf.OutstandingScalarMemAccess != 0 {
		t.Fatal("clock generated memory traffic")
	}
	preparer.Commit(wf, wf)
	a := RegisterAccess{Reg: insts.SReg(2), RegCount: 2, Data: make([]byte, 8)}
	core.SRegFile.Read(a)
	if insts.BytesToUint32(a.Data[:4]) != 5 || insts.BytesToUint32(a.Data[4:]) != 1 {
		t.Fatal("clock pair was not committed with EXEC=0")
	}
}
