package libra

import (
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/mmu"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

// Real four-GPU CU translation, native 64-chunk PMC migration and MMU mapping
// endpoint. Controlled control requests prove lifetime semantics, not prediction.
func TestP10PPostCommitPTEJoinsRealPendingDemand(t *testing.T) {
	testP10PNativePTEJoin(t, false)
}
func TestP10PCoordinatedPostCopyGrantJoinsRealPendingDemand(t *testing.T) {
	testP10PNativePTEJoin(t, true)
}
func testP10PNativePTEJoin(t *testing.T, coordinated bool) {
	f := newFixtureGPUs(t, true, 4)
	cfg := vm.DefaultDemandVisibilityConfig(4)
	cfg.UnifiedEpochs = true
	if e := f.p.EnableDemandVisibility(cfg); e != nil {
		t.Fatal(e)
	}
	if e := f.p.EnableMigrationEpochs(vm.DefaultMigrationConfig(4)); e != nil {
		t.Fatal(e)
	}
	if e := f.p.EnableMigrationLifecycle(); e != nil {
		t.Fatal(e)
	}
	if e := f.p.EnablePageSelective(); e != nil {
		t.Fatal(e)
	}
	if _, e := f.p.DemandVisibility.RegisterPage(f.pid, uint64(f.addr), true); e != nil {
		t.Fatal(e)
	}
	m := f.p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component().(*mmu.MMU)
	if e := m.EnablePageActions(f.pid, 16); e != nil {
		t.Fatal(e)
	}
	client := sim.NewLimitNumMsgPort(m, 8, "PostCommitPTEClient")
	link := sim.NewDirectConnection("PostCommitPTEControl", f.p.Engine, sim.GHz)
	link.PlugIn(client, 8)
	link.PlugIn(m.GetPortByName("PageActions"), 8)
	p, b, _ := f.p.Driver.InspectBinding(f.pid, uint64(f.addr))
	move := &vm.PageActionReq{MsgMeta: sim.MsgMeta{ID: "real-copy-before-post-commit-join", Src: client, Dst: m.GetPortByName("PageActions")}, DecisionID: "native-copy-identity", PredictionRequestID: "controlled-native-not-prediction", EventID: 1, PID: f.pid, VAddr: uint64(f.addr), Requester: 2, Destination: 2, Owner: p.DeviceID, Expected: b, Kind: "migrate"}
	if coordinated {
		move.Requester = 3
	}
	var post *vm.PageActionReq
	pendingAtCopy := false
	f.p.Driver.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != vm.HookMigrationEpoch {
			return
		}
		s := h.Item.(vm.MigrationSnapshot)
		if s.Token.RequestID == move.ID && s.Stage == "copy_started" {
			pendingAtCopy = f.p.DemandVisibility.Snapshot().Waiters > 0
		}
	}})
	m.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != vm.HookPageAction {
			return
		}
		a := h.Item.(vm.PageActionObservation)
		if a.Stage != "completed" || a.Request.ID != move.ID {
			return
		}
		page, binding, _ := f.p.Driver.InspectBinding(f.pid, uint64(f.addr))
		if binding.Version != 2 || page.DeviceID != 2 || page.IsMigrating {
			t.Fatal("mapping sent before real native commit")
		}
		post = &vm.PageActionReq{MsgMeta: sim.MsgMeta{ID: "new-generation-map-joining-demand", Src: client, Dst: m.GetPortByName("PageActions")}, DecisionID: "post-commit-native-map", PredictionRequestID: "controlled-native-not-prediction", EventID: 2, PID: f.pid, VAddr: uint64(f.addr), Requester: 3, Destination: 2, Owner: 2, Expected: binding, Kind: "map"}
		f.schedule(f.now()+1, func() {
			post.SendTime = f.p.Engine.CurrentTime()
			if e := client.Send(post); e != nil {
				t.Fatal(e)
			}
		})
	}})
	demand := f.issue(3, 0, pattern(1)[:64], false, f.now()+1)
	f.schedule(f.now()+100, func() {
		move.SendTime = f.p.Engine.CurrentTime()
		if e := client.Send(move); e != nil {
			t.Fatal(e)
		}
	})
	f.run()
	f.verifyOp(demand)
	if !pendingAtCopy || post == nil {
		t.Fatal("real old-generation translation did not remain pending through native copy")
	}
	responses := map[string]*vm.PageActionRsp{}
	for client.Peek() != nil {
		r, ok := client.Retrieve(f.p.Engine.CurrentTime()).(*vm.PageActionRsp)
		if !ok || responses[r.RespondTo] != nil {
			t.Fatal("wrong/duplicate native control ACK")
		}
		responses[r.RespondTo] = r
	}
	copyRsp, mapRsp := responses[move.ID], responses[post.ID]
	if copyRsp == nil || copyRsp.Failure != "" || copyRsp.Epoch == nil || copyRsp.Epoch.Bytes != 4096 || !copyRsp.Epoch.SourceRetired || !copyRsp.Epoch.SourceReleased {
		t.Fatal("real native copy/release", copyRsp)
	}
	if mapRsp == nil || mapRsp.Failure != "" || mapRsp.DecisionID != post.DecisionID || mapRsp.Binding != post.Expected || mapRsp.Visibility == nil || mapRsp.Visibility.Mapping != 2 || !f.p.DemandVisibility.Validate(&vm.TranslationReq{PID: f.pid, VAddr: uint64(f.addr), DeviceID: 3}, mapRsp.Visibility) {
		t.Fatal("new lifetime rejected behind real old demand", mapRsp)
	}
	if len(responses) != 2 || f.p.DemandVisibility.ProactiveServices != 0 || f.p.DemandVisibility.Snapshot().Waiters != 0 {
		t.Fatal("join fabricated service or left outstanding request")
	}
	f.readPage(2, pattern(1))
	f.end()
}
