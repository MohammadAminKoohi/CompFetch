package driver

import (
	"testing"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/driver/internal"
	"github.com/sarchlab/mgpusim/v3/protocol"
)

type testLocalPoolHook struct {
	demoteFlushed int
	promoteReady  int
	extent        uint64
}

func (h *testLocalPoolHook) OnLocalPoolDemoteFlushed(gpu uint64, pid vm.PID, va uint64, srcPA uint64, done func(extent uint64, err error)) {
	h.demoteFlushed++
	done(h.extent, nil)
}

func (h *testLocalPoolHook) OnLocalPoolPromoteReady(gpu uint64, pid vm.PID, va uint64, extent uint64, dstPA uint64, done func(err error)) {
	h.promoteReady++
	done(nil)
}

func TestDriverDisjointConcurrentEpochsAndScopedParticipants(t *testing.T) {
	e := sim.NewSerialEngine()
	pt := vm.NewPageTable(12)
	d := MakeBuilder().WithEngine(e).WithPageTable(pt).WithLog2PageSize(12).Build("ConcurrentDriver")
	peer := &epochPassive{sim.NewComponentBase("Peer")}
	mmuSrc := sim.NewLimitNumMsgPort(peer, 16, "MMUSrc")
	for i := 0; i < 4; i++ {
		d.RegisterGPU(sim.NewLimitNumMsgPort(peer, 16, "GPU"), DeviceProperties{CUCount: 64, DRAMSize: 32 * 4096})
		d.RemotePMCPorts = append(d.RemotePMCPorts, sim.NewLimitNumMsgPort(peer, 16, "PMC"))
	}
	c := d.Init()
	// Allocate two unified pages explicitly on GPU1 and GPU2.
	va1 := d.memAllocator.AllocateUnifiedOnGPU(c.pid, 4096, 1)
	va2 := d.memAllocator.AllocateUnifiedOnGPU(c.pid, 4096, 2)
	m, err := vm.NewMigrationEpochs(pt, vm.DefaultConcurrentMigrationConfig(4))
	if err != nil {
		t.Fatal(err)
	}
	if err := m.EnablePhysicalQuiescence(func() bool { return true }); err != nil {
		t.Fatal(err)
	}
	if err := m.EnableLifecycle(func(vm.MigrationToken) bool { return true }); err != nil {
		t.Fatal(err)
	}
	if err := m.EnablePageSelective(
		func(vm.MigrationToken) bool { return true },
		func(vm.MigrationToken) bool { return true },
		func(vm.MigrationToken) bool { return true },
	); err != nil {
		t.Fatal(err)
	}
	if err := d.EnableMigrationEpochs(m); err != nil {
		t.Fatal(err)
	}

	// Admit epoch 1: GPU1 -> GPU3, scoped participants [1, 3].
	tok1, err := m.BeginBatch(c.pid, []uint64{va1}, 3, "req-1", []uint64{1, 3}, 1.0)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.BindProtocol(tok1, "mmu-1"); err != nil {
		t.Fatal(err)
	}
	r1 := vm.NewPageMigrationReqToDriver(1.0, mmuSrc, d.mmuPort)
	r1.ID = "mmu-1"
	r1.Epoch = &tok1
	r1.PID = c.pid
	r1.PageSize = tok1.PageBytes
	r1.CurrPageHostGPU = 1
	r1.Participants = []uint64{1, 3}
	d.acceptEpochMigration(1.0, r1)

	// Admit epoch 2 concurrently: GPU2 -> GPU4, scoped participants [2, 4].
	tok2, err := m.BeginBatch(c.pid, []uint64{va2}, 4, "req-2", []uint64{2, 4}, 1.0)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.BindProtocol(tok2, "mmu-2"); err != nil {
		t.Fatal(err)
	}
	r2 := vm.NewPageMigrationReqToDriver(1.0, mmuSrc, d.mmuPort)
	r2.ID = "mmu-2"
	r2.Epoch = &tok2
	r2.PID = c.pid
	r2.PageSize = tok2.PageBytes
	r2.CurrPageHostGPU = 2
	r2.Participants = []uint64{2, 4}
	d.acceptEpochMigration(1.0, r2)

	if len(d.epochOrder) != 2 {
		t.Fatalf("expected 2 concurrent driver epochs, got %d", len(d.epochOrder))
	}
	// Each epoch must scope participants to exactly 2 GPUs (NOT 4).
	if len(d.epochStates[tok1.Epoch].expected["page_close"]) != 2 {
		t.Fatalf("expected 2 scoped participants for epoch 1, got %d", len(d.epochStates[tok1.Epoch].expected["page_close"]))
	}
	if len(d.epochStates[tok2.Epoch].expected["page_close"]) != 2 {
		t.Fatalf("expected 2 scoped participants for epoch 2, got %d", len(d.epochStates[tok2.Epoch].expected["page_close"]))
	}
}

func TestDriverLocalPoolDemotePromoteHook(t *testing.T) {
	e := sim.NewSerialEngine()
	pt := vm.NewPageTable(12)
	d := MakeBuilder().WithEngine(e).WithPageTable(pt).WithLog2PageSize(12).Build("LocalPoolDriver")
	peer := &epochPassive{sim.NewComponentBase("Peer")}
	d.RegisterGPU(sim.NewLimitNumMsgPort(peer, 16, "GPU1"), DeviceProperties{CUCount: 64, DRAMSize: 8 * 4096})
	d.RegisterGPU(sim.NewLimitNumMsgPort(peer, 16, "GPU2"), DeviceProperties{CUCount: 64, DRAMSize: 8 * 4096})
	c := d.Init()
	va := uint64(d.AllocateUnifiedMemory(c, 4096))

	vcfg := vm.DefaultDemandVisibilityConfig(2)
	vcfg.UnifiedEpochs = true
	v, err := vm.NewDemandVisibility(pt, vcfg)
	if err != nil {
		t.Fatal(err)
	}
	m, err := vm.NewMigrationEpochs(pt, vm.DefaultConcurrentMigrationConfig(2))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.RegisterPage(c.pid, va, true); err != nil {
		t.Fatal(err)
	}
	if err := d.EnableMigrationEpochs(m); err != nil {
		t.Fatal(err)
	}
	hook := &testLocalPoolHook{extent: 7}
	d.SetLocalPoolHook(hook)

	if err := d.StartLocalPoolDemote(1.0, 1, c.pid, va, 7); err != nil {
		t.Fatal(err)
	}
	if len(d.requestsToSend) != 1 {
		t.Fatalf("expected 1 local flush request, got %d", len(d.requestsToSend))
	}
	demoteReq, ok := d.requestsToSend[0].(*protocol.LocalPoolFlushReq)
	if !ok || demoteReq.Op != "demote" || demoteReq.GPU != 1 {
		t.Fatalf("unexpected local pool demote request: %+v", d.requestsToSend[0])
	}
	demoteRsp := protocol.NewLocalPoolFlushRsp(2.0, d.GPUs[0], d.gpuPort, demoteReq)
	d.HandleLocalPoolFlushRsp(2.0, demoteRsp)
	if d.MigrationError != nil || hook.demoteFlushed != 1 || !v.IsPoolHeld(c.pid, va) {
		t.Fatalf("demote failed: err=%v flushed=%d held=%v", d.MigrationError, hook.demoteFlushed, v.IsPoolHeld(c.pid, va))
	}

	// Promote back into a frame allocated from the fixed pool.
	alloc := d.memAllocator.(internal.LocalPoolAllocator)
	dstPA, err := alloc.AllocateLocalPoolFrame(1)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.StartLocalPoolPromote(3.0, 1, c.pid, va, 7, dstPA); err != nil {
		t.Fatal(err)
	}
	promoteReq := d.requestsToSend[1].(*protocol.LocalPoolFlushReq)
	promoteRsp := protocol.NewLocalPoolFlushRsp(4.0, d.GPUs[0], d.gpuPort, promoteReq)
	d.HandleLocalPoolFlushRsp(4.0, promoteRsp)
	if d.MigrationError != nil || hook.promoteReady != 1 || v.IsPoolHeld(c.pid, va) {
		t.Fatalf("promote failed: err=%v ready=%d held=%v", d.MigrationError, hook.promoteReady, v.IsPoolHeld(c.pid, va))
	}
}
