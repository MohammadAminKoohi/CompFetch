package trace

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

func newTestCollector(t *testing.T, buf *bytes.Buffer) *Collector {
	t.Helper()
	return &Collector{
		engine: sim.NewSerialEngine(),
		cfg: Config{
			Enabled:      true,
			PolicyEpochs: true,
			MaxRecords:   1000,
			MaxLinks:     1000,
			Writer:       buf,
		},
		enc:    json.NewEncoder(buf),
		links:  map[string]node{},
		edges:  map[string]edge{},
		levels: map[string]string{},
		stats: Summary{
			Observed:       map[string]uint64{},
			RecordedCounts: map[string]uint64{},
		},
	}
}

func makeEvictHookCtx(reqID, decisionID, predID string, pid vm.PID, va, requester, cu, dest, owner uint64) sim.HookCtx {
	return sim.HookCtx{
		Pos: vm.HookPageAction,
		Item: vm.PageActionObservation{
			Stage: "admitted",
			Request: vm.PageActionReq{
				MsgMeta:             sim.MsgMeta{ID: reqID},
				DecisionID:          decisionID,
				PredictionRequestID: predID,
				PID:                 pid,
				VAddr:               va,
				Requester:           requester,
				CU:                  cu,
				Destination:         dest,
				Owner:               owner,
				Kind:                "migrate",
			},
		},
	}
}

func TestCrossGPUEvictAncestryResolvesAllSelectiveStages(t *testing.T) {
	var buf bytes.Buffer
	c := newTestCollector(t, &buf)
	orig := &origin{
		gpu:   2,
		cu:    4,
		name:  "GPU[2].SA[1].CU[0]",
		path:  "vector",
		id:    "pred-req-gpu2",
		pid:   7,
		va:    0x2000,
		write: false,
	}
	root := node{origin: orig, request: orig.id, va: orig.va}
	c.link(orig.id+"_req_out", root)
	c.emit(root, "demand_access", "coalesced_cu_request", nil, nil, nil, nil, nil, orig.name+".ToVectorMem")

	// Cross-GPU victim eviction triggered by GPU 2 demand, moving victim on GPU 3 back to HomeOwner GPU 1.
	const (
		evReqID    = "evict-req-1"
		victimVA   = uint64(0x5000)
		homeGPU    = uint64(1)
		ownerGPU   = uint64(3)
		decisionID = "d1:evict"
	)
	c.observePageAction(makeEvictHookCtx(evReqID, decisionID, orig.id, vm.PID(orig.pid), victimVA, homeGPU, uint64(orig.cu), homeGPU, ownerGPU))

	pt := vm.NewPageTable(12)
	pt.Insert(vm.Page{PID: vm.PID(orig.pid), VAddr: victimVA, PAddr: 0x30000, PageSize: 4096, Valid: true, Unified: true, DeviceID: ownerGPU})
	epochs, err := vm.NewMigrationEpochs(pt, vm.DefaultConcurrentMigrationConfig(4))
	if err != nil {
		t.Fatal(err)
	}
	allow := func(vm.MigrationToken) bool { return true }
	if err := epochs.EnablePhysicalQuiescence(func() bool { return true }); err != nil {
		t.Fatal(err)
	}
	if err := epochs.EnableLifecycle(allow); err != nil {
		t.Fatal(err)
	}
	if err := epochs.EnablePageSelective(allow, allow, allow); err != nil {
		t.Fatal(err)
	}
	c.platform = &runner.Platform{MigrationEpochs: epochs}
	tok, err := epochs.Begin(vm.PID(orig.pid), victimVA, homeGPU, evReqID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := epochs.BindAction(tok, decisionID); err != nil {
		t.Fatal(err)
	}
	if err := epochs.BindProtocol(tok, "proto-evict-1"); err != nil {
		t.Fatal(err)
	}

	emitActive := func() {
		t.Helper()
		snap := epochs.ActiveForToken(tok)
		if snap == nil {
			t.Fatal("missing active snapshot")
		}
		c.observeEpoch(sim.HookCtx{Pos: vm.HookMigrationEpoch, Item: *snap}, "MMU")
	}
	// 1: admitted
	emitActive()
	dst := vm.Page{PID: vm.PID(orig.pid), VAddr: victimVA, PAddr: 0x10000, PageSize: 4096, Valid: true, Unified: true, DeviceID: homeGPU}
	// 2: reserved
	if err := epochs.Reserve(tok, dst, 0); err != nil {
		t.Fatal(err)
	}
	emitActive()
	if err := epochs.StartSynchronization(tok); err != nil {
		t.Fatal(err)
	}
	// 3: drained
	if err := epochs.Advance(tok, "drained", 0, 0); err != nil {
		t.Fatal(err)
	}
	emitActive()
	// 4: invalidated
	if err := epochs.Advance(tok, "invalidated", 0, 0); err != nil {
		t.Fatal(err)
	}
	emitActive()
	// 5: isolated
	if err := epochs.CertifySourceIsolationForToken(tok, 0); err != nil {
		t.Fatal(err)
	}
	emitActive()
	// 6: copy_started
	if err := epochs.Advance(tok, "copy_started", 0, 0); err != nil {
		t.Fatal(err)
	}
	emitActive()
	// 7: copy_complete
	if err := epochs.Advance(tok, "copy_complete", 0, 4096); err != nil {
		t.Fatal(err)
	}
	emitActive()
	// 8: committed
	if err := epochs.RetireSourceForToken(tok, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := epochs.Commit(tok, 0); err != nil {
		t.Fatal(err)
	}
	emitActive()
	// 9: complete
	if err := epochs.ReleaseSources(tok, 0, func([]uint64) {}); err != nil {
		t.Fatal(err)
	}
	finalSnap, err := epochs.Finish(tok, 0)
	if err != nil {
		t.Fatal(err)
	}
	c.observeEpoch(sim.HookCtx{Pos: vm.HookMigrationEpoch, Item: finalSnap}, "MMU")

	summary, err := c.Finish()
	if err != nil {
		t.Fatal(err)
	}
	if !summary.Complete || summary.Truncated || summary.Unattributed != 0 {
		t.Fatalf("expected complete trace with 0 unattributed, got %+v", summary)
	}
	if summary.RecordedCounts["migration_epoch"] != 9 {
		t.Fatalf("expected 9 migration_epoch records, got %+v", summary.RecordedCounts)
	}
	if err := Read(&buf, nil); err != nil {
		t.Fatalf("strict offline trace validator rejected eviction stream: %v", err)
	}
}

func TestObservePageActionStillRejectsMismatchedAncestry(t *testing.T) {
	cases := []struct {
		name      string
		decision  string
		requester uint64
		dest      uint64
		cu        uint64
		pid       vm.PID
	}{
		{name: "non_evict_wrong_gpu", decision: "d1", requester: 1, dest: 1, cu: 4, pid: 7},
		{name: "evict_requester_ne_dest", decision: "d1:evict", requester: 1, dest: 4, cu: 4, pid: 7},
		{name: "evict_wrong_cu", decision: "d1:evict", requester: 1, dest: 1, cu: 5, pid: 7},
		{name: "evict_wrong_pid", decision: "d1:evict", requester: 1, dest: 1, cu: 4, pid: 8},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			c := newTestCollector(t, &buf)
			orig := &origin{gpu: 2, cu: 4, name: "GPU[2].SA[1].CU[0]", path: "vector", id: "pred-req-gpu2", pid: 7, va: 0x2000}
			c.link(orig.id+"_req_out", node{origin: orig, request: orig.id, va: orig.va})
			c.observePageAction(makeEvictHookCtx("bad-req", tc.decision, orig.id, tc.pid, 0x5000, tc.requester, tc.cu, tc.dest, 3))
			summary, err := c.Finish()
			if err != nil {
				t.Fatal(err)
			}
			if summary.Complete || summary.Unattributed != 1 || summary.Reason != "missing request ancestry" {
				t.Fatalf("expected missing request ancestry rejection, got %+v", summary)
			}
		})
	}
}
