package libra

import (
	"bytes"
	"encoding/json"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"testing"
)

// Actual CU memory requests, original MMP/estimator/PPC and real native copy.
// Only the trigger is explicitly controlled, as in the existing p8 fixture.
func TestP10DMigrationCompletionResumesThirdGPUWithCurrentVersion(t *testing.T) {
	x := p8NewPlatformGPUs(t, "lifecycle", 4, nil)
	x.addr = x.u
	x.train(1, 1, x.u, 4, true)
	x.train(2, 0, x.q, 28, false)
	x.read(2, 0, x.stridePage, 0)
	x.train(3, 0, x.peerTraining, 8, false)
	x.read(3, 0, x.u, 0) // actual remote learning gives the peer way its +1 stride
	base := len(x.handoffs)
	var third *operation
	x.p.Engine.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != sim.HookPosAfterEvent || third != nil || len(x.handoffs) <= base {
			return
		}
		x.armed = true
		x.armGPU = 3
		x.armCU = 0
		x.armVA = uint64(x.peerTraining)
		third = p3Issue(x.fixture, 3, 0, x.peerTraining, 64, x.now()+1)
	}})
	x.armed = true
	x.armGPU = 2
	x.armCU = 0
	x.armVA = uint64(x.stridePage)
	first := p3Issue(x.fixture, 2, 0, x.stridePage, 64, x.now()+1)
	x.run()
	x.verifyOp(first)
	if third == nil {
		t.Fatal("third GPU did not issue its real request")
	}
	x.verifyOp(third)
	if x.executor.Stats().Migrations != 1 || x.c.PPC.SnapshotStats().Waiting != 0 || x.c.PPC.SnapshotStats().Resumed == 0 {
		t.Fatal("native migration left third-GPU requester stranded", x.c.PPC.SnapshotStats(), x.executor.Stats())
	}
	seen := false
	dec := json.NewDecoder(bytes.NewReader(x.audit.Bytes()))
	for dec.More() {
		var a struct {
			Stage   string
			Request *struct {
				Requester, VAddr, Owner, Destination uint64
				Kind                                 string
				Expected                             vm.MappingIdentity
			}
			Response *struct{ Page vm.Page }
			Handoff  *pipeline.Handoff
		}
		if e := dec.Decode(&a); e != nil {
			t.Fatal(e)
		}
		if a.Stage == "confirmed" && a.Request.Requester == 3 && a.Request.VAddr == uint64(x.u) {
			if a.Request.Kind != "map" || a.Request.Owner != 2 || a.Request.Destination != 2 || a.Request.Expected.Version != 2 || a.Response.Page.DeviceID != 2 || a.Handoff.Prediction.GPU != 3 {
				t.Fatal("resumed request reused stale ownership", a)
			}
			t.Logf("resumed actual native map: requester%d owner%d destination%d version%d original-request=%s", a.Request.Requester, a.Request.Owner, a.Request.Destination, a.Request.Expected.Version, a.Handoff.Prediction.RequestID)
			seen = true
		}
	}
	if !seen {
		t.Fatal("third GPU did not receive its actual mapping")
	}
	x.read(3, 0, x.u, 0)
	x.read(2, 0, x.u, 0)
	history := x.p.MigrationEpochs.History()
	if len(history) != 1 || history[0].Bytes != 4096 || !history[0].SourceReleased || !history[0].SourceRetired {
		t.Fatal("native lifetime lost", history)
	}
	x.finish()
}
