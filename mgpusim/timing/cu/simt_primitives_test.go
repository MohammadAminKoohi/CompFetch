package cu

import (
	"github.com/sarchlab/mgpusim/v3/insts"
	"github.com/sarchlab/mgpusim/v3/timing/wavefront"
	"testing"
)

func simtWave(format insts.FormatType, op insts.Opcode) *wavefront.Wavefront {
	wf := wavefront.NewWavefront(nil)
	i := insts.NewInst()
	i.FormatType = format
	i.Opcode = op
	i.ByteSize = 4
	i.SImm16 = insts.NewIntOperand(0, 1)
	wf.SetDynamicInst(wavefront.NewInst(i))
	wf.State = wavefront.WfRunning
	return wf
}

func TestSIMTExecutionWeights(t *testing.T) {
	core := NewComputeUnit("SIMT", nil)
	sp := new(mockScratchpadPreparer)
	alu := new(mockALU)
	simd := NewSIMDUnit(core, "SIMT.SIMD", sp, alu)
	for _, op := range []insts.Opcode{652, 653} {
		wf := simtWave(insts.VOP3a, op)
		simd.AcceptWave(wf, 0)
		if simd.cycleLeft != 1 {
			t.Fatal("MBCNT must use one execution cycle")
		}
		simd.Run(1)
		if wf.State != wavefront.WfReady {
			t.Fatal("MBCNT did not retire after one execution cycle")
		}
	}
	for _, op := range []insts.Opcode{61, 62, 63} {
		unit := NewLDSUnit(core, sp, alu)
		wf := simtWave(insts.DS, op)
		wf.WG = wavefront.NewWorkGroup(nil, nil)
		unit.AcceptWave(wf, 0)
		unit.runReadStage(0)
		for cycle := 1; cycle < 4; cycle++ {
			unit.runExecStage(0)
			if unit.toExec != wf || unit.toWrite != nil {
				t.Fatal("cross-lane shuffle completed early")
			}
		}
		unit.runExecStage(0)
		if unit.toWrite != wf {
			t.Fatal("shuffle did not complete at cycle 4")
		}
		unit.Flush()
		if unit.execCyclesLeft != 0 {
			t.Fatal("flush retained timing state")
		}
	}
	scalar := NewScalarUnit(core, sp, alu)
	wf := simtWave(insts.SOP1, 13)
	scalar.toExec = wf
	scalar.runExecStage(0)
	if scalar.toWrite != wf {
		t.Fatal("scalar population count must execute in one cycle")
	}
}

func TestSIMTSleepPriorityScheduler(t *testing.T) {
	core := NewComputeUnit("SIMT", nil)
	s := NewScheduler(core, nil, nil)
	wf := simtWave(insts.SOPP, 14)
	wf.Inst().SImm16.IntValue = 2
	s.internalExecuting = []*wavefront.Wavefront{wf}
	for i := 0; i < 127; i++ {
		if !s.EvaluateInternalInst(0) || wf.State != wavefront.WfRunning || wf.PC != 0 {
			t.Fatal("sleep retired early or stopped ticking")
		}
	}
	s.EvaluateInternalInst(0)
	if wf.State != wavefront.WfReady || wf.PC != 4 || len(s.internalExecuting) != 0 {
		t.Fatal("sleep must retire after exactly 128 service cycles")
	}
	wf = simtWave(insts.SOPP, 15)
	wf.Inst().SImm16.IntValue = 7
	s.internalExecuting = []*wavefront.Wavefront{wf}
	s.EvaluateInternalInst(0)
	if wf.Priority != 3 || wf.PC != 4 {
		t.Fatal("setprio did not advance PC / update priority")
	}
	pools := []*WavefrontPool{NewWavefrontPool(4), NewWavefrontPool(4)}
	low, high := simtWave(insts.VOP1, 1), simtWave(insts.VOP1, 1)
	low.State, high.State = wavefront.WfReady, wavefront.WfReady
	low.InstToIssue, high.InstToIssue = low.DynamicInst(), high.DynamicInst()
	high.Priority = 3
	pools[0].AddWf(low)
	pools[1].AddWf(high)
	picked := NewIssueArbiter().Arbitrate(pools)
	if len(picked) != 1 || picked[0] != high {
		t.Fatal("ready high-priority wave did not win arbitration")
	}
	high.State = wavefront.WfRunning
	picked = NewIssueArbiter().Arbitrate(pools)
	if len(picked) != 1 || picked[0] != low {
		t.Fatal("sleeping/running wave blocked lower priority work")
	}
	s.Flush()
	if s.nopCyclesLeft != nil {
		t.Fatal("flush retained sleep counters")
	}
}

func TestSIMTSleepImmediateUsesLowThreeBits(t *testing.T) {
	for _, imm := range []int64{0, 8, 9, 65535} {
		core := NewComputeUnit("SIMT", nil)
		s := NewScheduler(core, nil, nil)
		wf := simtWave(insts.SOPP, 14)
		wf.Inst().SImm16.IntValue = imm
		s.internalExecuting = []*wavefront.Wavefront{wf}
		cycles := 64 * (imm & 7)
		if cycles == 0 {
			cycles = 1
		}
		for i := int64(1); i <= cycles; i++ {
			s.EvaluateInternalInst(0)
			if (wf.State == wavefront.WfReady) != (i == cycles) {
				t.Fatalf("sleep immediate %d retired at wrong cycle %d", imm, i)
			}
		}
	}
}

func TestSIMTFourCacheLinesWithFlags(t *testing.T) {
	for _, op := range []insts.Opcode{20, 28} {
		wf := simtWave(insts.FLAT, op)
		wf.Inst().GlobalLevelCoherent, wf.Inst().SystemLevelCoherent = true, true
		wf.Inst().Dst = insts.NewVRegOperand(0, 0, 1)
		sp := wf.Scratchpad().AsFlat()
		sp.EXEC = ^uint64(0)
		for lane := 0; lane < 64; lane++ {
			sp.ADDR[lane] = 0x1000 + uint64(lane*4)
			sp.DATA[lane*4] = uint32(lane)
		}
		transactions := defaultCoalescer{log2CacheLineSize: 6}.generateMemTransactions(wf)
		if len(transactions) != 4 {
			t.Fatalf("256 B made %d transactions", len(transactions))
		}
		for i, tr := range transactions {
			if tr.Read != nil {
				if tr.Read.Address != 0x1000+uint64(i*64) || tr.Read.AccessByteSize != 64 || tr.Read.Info != (FlatAccessFlags{true, true}) {
					t.Fatal("read granularity/flags")
				}
			} else if tr.Write.Address != 0x1000+uint64(i*64) || len(tr.Write.Data) != 64 || tr.Write.Info != (FlatAccessFlags{true, true}) {
				t.Fatal("write granularity/flags")
			}
		}
	}
}
