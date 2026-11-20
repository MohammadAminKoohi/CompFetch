package libra

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/mmu"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/protocol"
	"github.com/sarchlab/mgpusim/v3/timing/rdma"
	"os"
	"path/filepath"
	"testing"
)

// Controlled physical-lifetime fixture, not workload/predictor evidence. The
// write is formed against a real pre-epoch binding and inserted into the actual
// paused RDMA receive queue. Native four-GPU copies/control/network/DRAM run
// without mocks. The test explicitly matches/consumes its physical receipts via
// the other existing RDMA local port, never discarding an unknown cache reply.
type p9hLifetime struct {
	WaitingCUOperations                   []*operation
	ControlACKs                           []event
	Quiescence                            bool
	Dirty                                 bool
	WaitingCUCompletionCounts             []int
	WaitingCUReleaseNS                    []float64
	Overlap                               bool
	Binding                               vm.MappingIdentity
	SourcePA                              uint64
	ReferenceSentNS, DrainJoinedNS        float64
	QueuedNS, CopyStartedNS, WriteACKNS   float64
	Copy, SecondCopy                      vm.MigrationSnapshot
	Participants                          map[string]map[string]bool
	FreeBefore, FreeAfterFirst, FreeAfter map[int]uint64
	PhysicalWriteID, PhysicalReadID       string
	WriteACKs, ReadACKs                   int
	OldPhysicalData                       []byte
	PostCompleteWritebacks                []event
	ReusePA, ReuseBirth                   uint64
}

func p9hLifetimeProbe(t *testing.T, overlap bool, dirtyOption ...bool) p9hLifetime {
	t.Helper()
	f := newFixtureGPUs(t, true, 4)
	dirty := len(dirtyOption) > 0 && dirtyOption[0]
	quiescence := len(dirtyOption) > 1 && dirtyOption[1]
	beforeClosure := len(dirtyOption) > 2 && dirtyOption[2]
	expected := pattern(1)
	if dirty {
		expected = pattern(2)
	}
	second := f.p.Driver.AllocateUnifiedMemoryOnGPU(f.ctx, 4096, 1)
	init := f.p.Driver.CreateCommandQueue(f.ctx)
	f.p.Driver.EnqueueMemCopyH2D(init, second, pattern(1))
	f.p.Driver.TickLater(f.p.Engine.CurrentTime())
	f.run()
	vc := vm.DefaultDemandVisibilityConfig(4)
	vc.UnifiedEpochs = true
	if err := f.p.EnableDemandVisibility(vc); err != nil {
		t.Fatal(err)
	}
	if err := f.p.EnableMigrationEpochs(vm.DefaultMigrationConfig(4)); err != nil {
		t.Fatal(err)
	}
	if quiescence {
		if err := f.p.EnablePhysicalQuiescence(); err != nil {
			t.Fatal(err)
		}
	}
	if overlap {
		if err := f.p.MigrationEpochs.EnableRestartOverlap(); err != nil {
			t.Fatal(err)
		}
	}
	old, err := f.p.DemandVisibility.RegisterPage(f.pid, uint64(f.addr), true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.p.DemandVisibility.RegisterPage(f.pid, uint64(second), true); err != nil {
		t.Fatal(err)
	}
	before, birth, ok := f.p.Driver.InspectBinding(f.pid, uint64(f.addr))
	if !ok {
		t.Fatal("source binding")
	}
	r := p9hLifetime{Quiescence: quiescence, Dirty: dirty, Overlap: overlap, Binding: birth, SourcePA: before.PAddr, Participants: map[string]map[string]bool{}, FreeBefore: map[int]uint64{}, FreeAfterFirst: map[int]uint64{}, FreeAfter: map[int]uint64{}}
	for gpu := 1; gpu <= 4; gpu++ {
		r.FreeBefore[gpu], _ = f.p.Driver.AvailablePages(gpu)
	}
	m := f.p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component().(*mmu.MMU)
	if err = m.EnablePageActions(f.pid, 8); err != nil {
		t.Fatal(err)
	}
	client := sim.NewLimitNumMsgPort(m, 8, "P9HNativeDiagnosticClient")
	link := sim.NewDirectConnection("P9HNativeDiagnosticLink", f.p.Engine, sim.GHz)
	link.PlugIn(client, 8)
	link.PlugIn(m.GetPortByName("PageActions"), 8)
	if dirty {
		for off := 0; off < 4096; off += 64 {
			f.access(1, uint64(off), expected[off:off+64], true)
		}
	}
	for gpu := 1; gpu <= 4; gpu++ {
		f.access(gpu, uint64(gpu*64), expected[gpu*64:gpu*64+64], false)
	}

	physical := f.p.GPUs[2].RDMAEngine
	late := append([]byte(nil), pattern(3)[64:128]...)
	q := mem.WriteReqBuilder{}.WithSrc(physical.ToL2).WithDst(physical.ToL1).WithPID(0).WithAddress(before.PAddr + 64).WithData(late).Build()
	r.PhysicalWriteID = q.ID
	queued := false
	sendOld := func() {
		q.SendTime = f.p.Engine.CurrentTime()
		if err := q.Src.Send(q); err != nil {
			t.Fatal("old physical send backpressure", err)
		}
		r.ReferenceSentNS = f.now()
		queued = true
	}
	if beforeClosure {
		f.p.GPUs[2].CommandProcessor.ToDriver.AcceptHook(&hook{func(h sim.HookCtx) {
			if h.Pos != sim.HookPosPortMsgRetrieve || queued {
				return
			}
			if c, ok := h.Item.(*protocol.ShootDownCommand); ok && c.ProducerClosure {
				// Old production precedes this participant's native CU/AT closure.
				sendOld()
			}
		}})
	}
	physical.CtrlPort.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != sim.HookPosPortMsgRetrieve || queued || beforeClosure {
			return
		}
		drain, ok := h.Item.(*rdma.DrainReq)
		if !ok || drain.Migration == nil || drain.Migration.VAddr != uint64(f.addr) {
			return
		}
		// This is BEFORE the all-GPU drain join and CU/AT freeze. A previously
		// translated message is sent through the real connection as this RDMA
		// enters its paused-ingress state. No artificial link delay is used.
		sendOld()
	}})
	physical.ToL1.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosPortMsgRecvd && h.Item.(sim.Msg).Meta().ID == q.ID {
			r.QueuedNS = f.now()
		}
	}})
	var waiting []*operation
	f.p.Driver.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != vm.HookMigrationEpoch {
			return
		}
		s := h.Item.(vm.MigrationSnapshot)
		if s.Token.VAddr != uint64(f.addr) {
			return
		}
		if quiescence {
			page, binding, found := f.p.Driver.InspectBinding(f.pid, uint64(f.addr))
			if !found || binding.Allocation != birth.Allocation {
				t.Fatal("allocation identity changed during native migration")
			}
			if s.Stage == "committed" || s.Stage == "complete" {
				if page.DeviceID != s.Token.DestinationGPU || page.PAddr != s.Committed.PAddr || binding.Version != birth.Version+1 {
					t.Fatal("committed destination identity", page, binding, s)
				}
			} else if page.DeviceID != before.DeviceID || page.PAddr != before.PAddr || binding != birth {
				t.Fatal("pending destination published before commit", page, binding, s)
			}
		}
		if s.Stage == "reserved" && len(waiting) == 0 {
			for gpu := 1; gpu <= 4; gpu++ {
				off := uint64(512 + gpu*64)
				op := f.issue(gpu, off, expected[off:off+64], false, f.now()+1)
				waiting = append(waiting, op)
			}
		}
		if s.Stage == "drained" {
			r.DrainJoinedNS = f.now()
			if !quiescence && (!queued || physical.ToL1.Peek() != q) {
				t.Fatal("old physical message not actually queued at all-GPU drain join")
			}
		}
		if s.Stage == "copy_started" {
			r.CopyStartedNS = f.now()
			if !quiescence && physical.ToL1.Peek() != q {
				t.Fatal("old request not retained at paused ingress before copy")
			}
		}
	}})
	f.p.Driver.GetPortByName("GPU").AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != sim.HookPosPortMsgRetrieve {
			return
		}
		kind := ""
		var port sim.Port
		var token *vm.MigrationToken
		id := ""
		switch x := h.Item.(type) {
		case *protocol.RDMADrainRspToDriver:
			kind = "drain"
			port = x.Src
			token = x.Migration
			id = x.RespondTo
		case *protocol.ShootDownCompleteRsp:
			kind = "shootdown"
			if x.ProducerClosure {
				kind = "closure"
			}
			port = x.Src
			token = x.Migration
			id = x.RespondTo
		case *protocol.GPURestartRsp:
			kind = "gpu_restart"
			port = x.Src
			token = x.Migration
			id = x.RespondTo
		case *protocol.RDMARestartRspToDriver:
			kind = "rdma_restart"
			port = x.Src
			token = x.Migration
			id = x.RespondTo
		}
		if kind != "" && token != nil && token.VAddr == uint64(f.addr) {
			if r.Participants[kind] == nil {
				r.Participants[kind] = map[string]bool{}
			}
			if id == "" || r.Participants[kind][port.Name()] {
				t.Fatal("duplicate/anonymous ACK")
			}
			r.Participants[kind][port.Name()] = true
			msg := h.Item.(sim.Msg)
			r.ControlACKs = append(r.ControlACKs, event{NS: f.now(), Action: kind, ID: msg.Meta().ID, RspTo: id, Src: port.Name(), Dst: msg.Meta().Dst.Name()})
		}
	}})
	f.p.Engine.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != sim.HookPosAfterEvent {
			return
		}
		switch rsp := physical.ToL2.Peek().(type) {
		case *mem.WriteDoneRsp:
			if rsp.RespondTo == q.ID {
				physical.ToL2.Retrieve(f.p.Engine.CurrentTime())
				r.WriteACKs++
				r.WriteACKNS = f.now()
			}
		case *mem.DataReadyRsp:
			if rsp.RespondTo == r.PhysicalReadID && r.PhysicalReadID != "" {
				physical.ToL2.Retrieve(f.p.Engine.CurrentTime())
				r.ReadACKs++
				r.OldPhysicalData = append([]byte(nil), rsp.Data...)
			}
		}
	}})
	trigger := func(va, dest uint64, id string) vm.MigrationSnapshot {
		page, b, ok := f.p.Driver.InspectBinding(f.pid, va)
		if !ok {
			t.Fatal("missing binding")
		}
		req := &vm.PageActionReq{MsgMeta: sim.MsgMeta{ID: id, Src: client, Dst: m.GetPortByName("PageActions")}, DecisionID: id, PredictionRequestID: "controlled-native-lifetime-test-not-workload", EventID: 1, PID: f.pid, VAddr: va, Requester: dest, Destination: dest, Owner: page.DeviceID, Expected: b, Kind: "migrate"}
		f.schedule(f.now()+1, func() {
			req.SendTime = f.p.Engine.CurrentTime()
			if err := client.Send(req); err != nil {
				t.Fatal(err)
			}
		})
		f.run()
		rsp, ok := client.Retrieve(f.p.Engine.CurrentTime()).(*vm.PageActionRsp)
		if !ok || rsp.Failure != "" || rsp.RespondTo != id || rsp.Epoch == nil || rsp.Epoch.Stage != "complete" || rsp.Epoch.Bytes != 4096 || !rsp.Epoch.SourceRetained || !rsp.Page.IsPinned {
			t.Fatal("native completion", rsp)
		}
		return rsp.Epoch.Clone()
	}
	r.Copy = trigger(uint64(f.addr), 2, "p9h-first-native")
	for gpu := 1; gpu <= 4; gpu++ {
		r.FreeAfterFirst[gpu], _ = f.p.Driver.AvailablePages(gpu)
	}
	if len(waiting) != 4 {
		t.Fatal("four waiting CU requests missing")
	}
	for _, op := range waiting {
		f.verifyOp(op)
		if op.CompleteNS < r.Copy.Times["complete"]*1e9 {
			t.Fatal("waiter released early", op)
		}
		r.WaitingCUOperations = append(r.WaitingCUOperations, op)
		r.WaitingCUCompletionCounts = append(r.WaitingCUCompletionCounts, op.Completions)
		r.WaitingCUReleaseNS = append(r.WaitingCUReleaseNS, op.CompleteNS)
	}
	if !queued || r.ReferenceSentNS > r.QueuedNS || r.QueuedNS > r.DrainJoinedNS || r.CopyStartedNS == 0 || r.WriteACKs != 1 || (!quiescence && r.WriteACKNS <= r.Copy.Times["copy_complete"]*1e9) || (quiescence && r.WriteACKNS >= r.DrainJoinedNS) {
		t.Fatal("missing actual post-copy write", r)
	}
	kinds := []string{"drain", "shootdown", "gpu_restart", "rdma_restart"}
	if quiescence {
		kinds = append(kinds, "closure")
	}
	for _, kind := range kinds {
		if len(r.Participants[kind]) != 4 {
			t.Fatal("holder omitted", kind, r.Participants)
		}
	}
	if f.p.DemandVisibility.Validate(&vm.TranslationReq{PID: f.pid, VAddr: uint64(f.addr), DeviceID: 3}, &old) {
		t.Fatal("stale grant")
	}
	// Read through the actual remote cache/memory path; a current PTE snapshot is
	// not proof of the old physical store's effects.
	read := mem.ReadReqBuilder{}.WithSrc(physical.ToL2).WithDst(physical.ToL1).WithPID(0).WithAddress(before.PAddr + 64).WithByteSize(64).Build()
	r.PhysicalReadID = read.ID
	f.schedule(f.now()+1, func() {
		read.SendTime = f.p.Engine.CurrentTime()
		if err := read.Src.Send(read); err != nil {
			t.Fatal(err)
		}
	})
	f.run()
	if r.ReadACKs != 1 || !bytes.Equal(r.OldPhysicalData, late) {
		t.Fatal("old source not modified", r)
	}
	// A second DISTINCT page's migration flushes the first frame's dirty line.
	// Never unpin/move the first page twice or manufacture a physical free/reuse.
	for _, mc := range f.p.GPUs[0].MemControllers {
		mc.(sim.PortOwner).GetPortByName("Top").AcceptHook(&hook{func(h sim.HookCtx) {
			if h.Pos != sim.HookPosPortMsgRetrieve {
				return
			}
			if w, ok := h.Item.(*mem.WriteReq); ok && w.Address == before.PAddr+64 && bytes.Equal(w.Data, late) {
				r.PostCompleteWritebacks = append(r.PostCompleteWritebacks, event{NS: f.now(), ID: w.ID, Address: w.Address, Bytes: uint64(len(w.Data)), Action: "actual_source_DRAM_write"})
			}
		}})
	}
	r.SecondCopy = trigger(uint64(second), 4, "p9h-second-distinct-page")
	if (!quiescence && (len(r.PostCompleteWritebacks) != 1 || r.PostCompleteWritebacks[0].NS <= r.Copy.Times["complete"]*1e9)) || (quiescence && len(r.PostCompleteWritebacks) != 0) {
		t.Fatal("post-Finish writeback not demonstrated", r)
	}
	if quiescence {
		copy(expected[64:128], late)
	}
	f.readPage(2, expected)
	for gpu := 1; gpu <= 4; gpu++ {
		n, known := f.p.Driver.AvailablePages(gpu)
		want := r.FreeBefore[gpu]
		if gpu == 2 || gpu == 4 {
			want--
		}
		if !known || n != want {
			t.Fatal("capacity", gpu, n, want)
		}
		r.FreeAfter[gpu] = n
	}
	f.p.Driver.SelectGPU(f.ctx, 1)
	fresh := f.p.Driver.AllocateMemory(f.ctx, 4096)
	page, b, ok := f.p.Driver.InspectBinding(f.pid, uint64(fresh))
	if !ok || b.Allocation == birth.Allocation {
		t.Fatal("new allocation identity")
	}
	r.ReusePA = page.PAddr
	r.ReuseBirth = b.Allocation
	f.end()
	if out := os.Getenv("LIBRA_P9H_OUT"); out != "" {
		name := filepath.Join(out, t.Name())
		if err := os.MkdirAll(name, 0755); err != nil {
			t.Fatal(err)
		}
		data, err := json.MarshalIndent(r, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(name, "lifetime.json"), append(data, '\n'), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func TestP9HGlobalEpochReferenceDiagnostic(t *testing.T) {
	for _, overlap := range []bool{false, true} {
		for _, dirty := range []bool{false, true} {
			t.Run(fmt.Sprintf("restartOverlap=%v/dirty=%v", overlap, dirty), func(t *testing.T) {
				r := p9hLifetimeProbe(t, overlap, dirty)
				t.Logf("DIAGNOSTIC ONLY: dirty=%v old write=%s queued%.0fns; copy start%.0fns/ACK%.0fns; old-write ACK%.0fns; Finish%.0fns; later old-frame DRAM writeback%.0fns; four CU waiters complete once=%v; all4 ACK sets complete, retained=%v; fresh PA=%#x old=%#x. No retirement/reclamation implemented.", r.Dirty, r.PhysicalWriteID, r.QueuedNS, r.CopyStartedNS, r.Copy.Times["copy_complete"]*1e9, r.WriteACKNS, r.Copy.Times["complete"]*1e9, r.PostCompleteWritebacks[0].NS, r.WaitingCUCompletionCounts, r.Copy.SourceRetained, r.ReusePA, r.SourcePA)
			})
		}
	}
}
