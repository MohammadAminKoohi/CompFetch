package libra

import (
	"bytes"
	"fmt"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"testing"
)

// Controlled original pipeline test: real CU requests and original MMP/PPC,
// explicitly synthetic trigger inputs and explicit maintenance. This is NOT the
// separate genuine-ISA workload or evidence of its online repeated prefetches.
func TestP9JOriginalPipelineRepeatedOwnership(t *testing.T) {
	x := p8NewPlatformGPUs(t, "lifecycle", 4, nil)
	x.addr = x.u
	x.r.Initial = x.snapshot()
	x.train(1, 1, x.u, 4, true)
	x.train(2, 0, x.q, 28, false)
	x.read(2, 0, x.stridePage, 0)
	x.armed = true
	x.armGPU = 2
	x.armCU = 0
	x.armVA = uint64(x.stridePage)
	x.read(2, 0, x.stridePage, 64)
	if x.executor.Stats().Migrations != 1 {
		t.Fatal("first original PPC move missing", x.c.PPC.SnapshotStats())
	}
	for step, cfg := range []struct{ gpu, count int }{{3, 100}, {1, 200}} {
		var last lt.Record
		if e := lt.Read(bytes.NewReader(x.trace.Bytes()), func(r lt.Record) error { last = r; return nil }); e != nil {
			t.Fatal(e)
		}
		if e := x.c.PPCMaintenance(uint64(step+1), mmp.Cause{ID: fmt.Sprintf("controlled-maintenance-%d", step), Sequence: last.EventID, TimeS: float64(x.p.Engine.CurrentTime())}, true); e != nil {
			t.Fatal(e)
		}
		training := x.peerTraining
		if cfg.gpu == 1 {
			training = x.target
		}
		x.train(cfg.gpu, 0, training, cfg.count, false)
		x.read(cfg.gpu, 0, x.u, 0)
		x.armed = true
		x.armGPU = cfg.gpu
		x.armCU = 0
		x.armVA = uint64(x.u)
		x.read(cfg.gpu, 0, x.u, 64)
		if x.executor.Stats().Migrations != uint64(step+2) {
			t.Fatal("original policy did not migrate again", step, x.c.PPC.SnapshotStats(), x.executor.Stats())
		}
	}
	history := x.p.MigrationEpochs.History()
	if len(history) != 3 {
		t.Fatal("unexpected native moves", len(history))
	}
	for i, s := range history {
		if !s.SourceReleased || !s.SourceRetired || s.SourceRetained || s.Committed.IsPinned || s.Token.Mapping != uint64(i+1) {
			t.Fatal("lifecycle evidence", s)
		}
	}
	if x.snapshot().Page.DeviceID != 1 || x.c.PPC.SnapshotStats().Confirmed < x.executor.Stats().Migrations {
		t.Fatal("final native/PPC owner")
	}
	assertUnifiedReplay(t, x)
	x.finish()
}

func TestP9JIncompleteCopyNeverReclaims(t *testing.T) {
	x := p8IncompleteCopySetup(t, nil, "lifecycle")
	a := x.p.MigrationEpochs.Active()
	if a == nil || a.SourceRetired || a.SourceReleased || !a.SourceRetained {
		t.Fatal("incomplete epoch retired or released source")
	}
	t.Log("actual missing 64-byte write ACK fails closed; no retirement/release/unpin/recovery")
}

func TestP9JMissingSourceACKCannotRetire(t *testing.T) {
	x := p8NewPlatformGPUs(t, "lifecycle", 4, nil)
	x.addr = x.u
	x.train(1, 1, x.u, 4, true)
	x.train(2, 0, x.q, 28, false)
	x.read(2, 0, x.stridePage, 0)
	original := ""
	for _, mc := range x.p.GPUs[0].MemControllers {
		for _, port := range mc.(sim.PortOwner).Ports() {
			port.AcceptHook(&hook{func(h sim.HookCtx) {
				if h.Pos != sim.HookPosPortMsgSend || original != "" {
					return
				}
				r, ok := h.Item.(*mem.DataReadyRsp)
				if !ok || r.Dst.Component() != x.p.GPUs[0].PMC {
					return
				}
				a := x.p.MigrationEpochs.Active()
				if a == nil || a.Stage != "copy_started" {
					return
				}
				original = r.RespondTo
				r.RespondTo = "controlled-missing-source-read-ack"
			}})
		}
	}
	x.armed = true
	x.armGPU = 2
	x.armCU = 0
	x.armVA = uint64(x.stridePage)
	op := p3Issue(x.fixture, 2, 0, x.stridePage, 64, x.now()+1)
	if e := x.executor.RunChecked(); e == nil {
		t.Fatal("missing source ACK reported success")
	}
	x.verifyOp(op)
	a := x.p.MigrationEpochs.Active()
	if original == "" || a == nil || a.SourceRetired || a.SourceReleased || !a.SourceRetained || x.snapshot().Page.DeviceID != 1 || x.c.PPC.SnapshotStats().Confirmed != 0 || x.p.GPUs[0].PMC.SourceCopyServed(a.Token) {
		t.Fatal("unreturned source physical request certified", a)
	}
	if e := x.p.Driver.FreeMemory(x.ctx, x.u); e == nil {
		t.Fatal("incomplete source freed")
	}
	t.Log("source memory ACK", original, "cannot be replaced by an unmatched ACK; source retained, retirement false, physical operation incomplete; recovery BLOCKED")
}
