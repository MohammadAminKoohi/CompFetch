package libra

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/sarchlab/akita/v3/sim"
	pmc "github.com/sarchlab/mgpusim/v3/timing/pagemigrationcontroller"
)

func p8CleanMove(t *testing.T, quiescence ...bool) (*p8Fixture, *pmc.DataPullReq) {
	t.Helper()
	x := p8New(t, "migrate")
	if len(quiescence) > 1 && quiescence[1] {
		if e := x.p.EnableMigrationLifecycle(); e != nil {
			t.Fatal(e)
		}
	} else if len(quiescence) > 0 && quiescence[0] {
		if e := x.p.EnablePhysicalQuiescence(); e != nil {
			t.Fatal(e)
		}
	}
	x.addr = x.u
	x.r.Initial = x.snapshot()
	x.train(1, 1, x.u, 4, true)
	x.train(2, 0, x.q, 28, false)
	x.read(2, 0, x.stridePage, 0)
	var old *pmc.DataPullReq
	x.p.GPUs[1].PMC.GetPortByName("Remote").AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != sim.HookPosPortMsgSend || old != nil {
			return
		}
		if q, ok := h.Item.(*pmc.DataPullReq); ok {
			v := *q
			old = &v
		}
	}})
	x.armed, x.armGPU, x.armCU, x.armVA = true, 2, 0, uint64(x.stridePage)
	x.read(2, 0, x.stridePage, 64)
	if old == nil || x.executor.Stats().Migrations != 1 || x.snapshot().Page.DeviceID != 2 {
		t.Fatal("diagnostic did not perform an original-PPC native migration")
	}
	return x, old
}

// Deliberately replay a captured old physical request after commit. This is a
// controlled delayed-reference injection, not evidence that ordinary demand
// bypasses TLB invalidation. Retaining the source currently makes it safe.
func p8LateSourceProbe(t *testing.T, quiescence ...bool) (*p8Fixture, int) {
	t.Helper()
	x, old := p8CleanMove(t, quiescence...)
	history := x.p.MigrationEpochs.History()
	if len(history) != 1 || !history[0].SourceRetained || old.ToReadFromPhyAddress < history[0].Source.PAddr || old.ToReadFromPhyAddress >= history[0].Source.PAddr+4096 {
		t.Fatal("probe does not reference retained old physical frame", history, old)
	}
	start := len(x.r.Events)
	protectedRejected := x.p.GPUs[history[0].Token.SourceGPU-1].PMC.RejectedEpochPackets
	x.schedule(x.now()+1, func() {
		old.SendTime = x.p.Engine.CurrentTime()
		if e := old.Src.Send(old); e != nil {
			t.Fatal(e)
		}
	})
	x.run()
	if len(x.events(start, func(e event) bool {
		return e.Action == "send" && e.Type == "*pagemigrationcontroller.DataPullRsp" && e.ID == old.ID
	})) != 0 || x.p.GPUs[history[0].Token.SourceGPU-1].PMC.RejectedEpochPackets != protectedRejected+1 {
		t.Fatal("supported source protection did not reject stale pull")
	}
	start = len(x.r.Events)
	// Preserve the original pre-P9J retained-source counterexample explicitly.
	// Supported lifecycle setup rejects this diagnostic compatibility switch.
	x.p.GPUs[history[0].Token.SourceGPU-1].PMC.LegacyUnvalidatedPulls = true
	rejected := x.p.GPUs[1].PMC.RejectedEpochPackets
	x.schedule(x.now()+1, func() {
		old.SendTime = x.p.Engine.CurrentTime()
		if err := old.Src.Send(old); err != nil {
			t.Fatal("controlled physical probe could not enter real network")
		}
	})
	x.run()
	responses := x.events(start, func(e event) bool {
		return e.Action == "send" && e.Type == "*pagemigrationcontroller.DataPullRsp" && e.ID == old.ID
	})
	if len(responses) != 1 || responses[0].Bytes != 64 || responses[0].DataSHA256 != fmt.Sprintf("%x", sha256.Sum256(pattern(1)[:64])) || x.p.GPUs[1].PMC.RejectedEpochPackets != rejected+1 {
		t.Fatal("probe did not expose old source read and safe destination rejection", responses)
	}
	if x.executor.Stats().Migrations != 1 || x.snapshot().Page.DeviceID != 2 || x.c.PPC.SnapshotStats().Confirmed != 1 {
		t.Fatal("late packet changed placement or acknowledged a second action")
	}
	if root := os.Getenv("LIBRA_P8_OUT"); root != "" {
		dir := filepath.Join(root, t.Name())
		if e := os.MkdirAll(dir, 0755); e != nil {
			t.Fatal(e)
		}
		b, _ := json.MarshalIndent(map[string]interface{}{"capability": "frame retirement BLOCKED", "injection": "replay captured old PMC physical request after commit", "source_retained": true, "old_source_replies": len(responses), "destination_rejections": x.p.GPUs[1].PMC.RejectedEpochPackets - rejected, "old_request": old, "replies": responses}, "", "  ")
		if e := os.WriteFile(filepath.Join(dir, "lifetime-diagnostic.json"), append(b, '\n'), 0644); e != nil {
			t.Fatal(e)
		}
	}
	return x, len(responses)
}

func TestP8FSourceFrameReachabilityDiagnostic(t *testing.T) {
	x, _ := p8LateSourceProbe(t)
	x.finish()
	t.Log("BLOCKED retirement: old source physical address remains serviceable; retained source and destination correlation guard preserve correctness")
}
