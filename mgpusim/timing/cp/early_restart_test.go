package cp

import (
	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/protocol"
	"testing"
)

// Component control/correlation proof only. Full native tests establish the
// actual physical cut, source bytes and all four participant joins.
func TestP10GReceiverACKBackpressureAndComputeAdmission(t *testing.T) {
	c := gomock.NewController(t)
	defer c.Finish()
	pt := vm.NewPageTable(12)
	page := vm.Page{PID: 1, VAddr: 4096, PAddr: 8192, PageSize: 4096, DeviceID: 1, Valid: true, Unified: true}
	pt.Insert(page)
	m, err := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(2))
	if err != nil {
		t.Fatal(err)
	}
	if m.EnablePhysicalQuiescence(func() bool { return true }) != nil || m.EnableLifecycle(func(vm.MigrationToken) bool { return true }) != nil || m.EnableEarlyRestart(func(vm.MigrationToken) bool { return true }, func(vm.MigrationToken) bool { return true }) != nil {
		t.Fatal("cold controlled mode selection")
	}
	k, err := m.Begin(1, 4096, 2, "root", 0)
	if err != nil {
		t.Fatal(err)
	}
	pending := page
	pending.DeviceID, pending.PAddr = 2, 12288
	if m.Reserve(k, pending, 1) != nil || m.StartSynchronization(k) != nil || m.Advance(k, "drained", 2, 0) != nil || m.Advance(k, "invalidated", 3, 0) != nil || m.CertifySourceIsolation(k, 4) != nil {
		t.Fatal("controlled cut setup")
	}
	in, driver, atPort, atResponsePort := NewMockPort(c), NewMockPort(c), NewMockPort(c), NewMockPort(c)
	sender := NewMockBufferedSender(c)
	p := &CommandProcessor{MigrationEpochs: m, Driver: driver, ToDriver: in, ToAddressTranslators: atResponsePort, toDriverSender: sender, numAddrTranslationRestartAck: 1}
	parent := protocol.NewGPURestartReq(4, driver, in)
	parent.ID = "receiver-parent"
	parent.Migration = &k
	parent.BeforeCopy = true
	parent.RestartPart = "receivers"
	if !p.beginEpochCommand(4, "early_receivers", parent) {
		t.Fatal("valid receiver control rejected")
	}
	compute := protocol.NewGPURestartReq(4, driver, in)
	compute.ID = "compute-parent"
	compute.Migration = &k
	compute.BeforeCopy = true
	compute.RestartPart = "compute"
	in.EXPECT().Retrieve(sim.VTimeInSec(4)).Return(compute)
	if p.beginEpochCommand(4, "early_gpu_restart", compute) {
		t.Fatal("compute before all remote receivers ready")
	}
	child := mem.ControlMsgBuilder{}.WithDst(atPort).ToRestart().Build()
	p.trackEpochControl(child)
	rsp := mem.ControlMsgBuilder{}.WithSrc(atPort).ToNotifyDone().Build()
	rsp.RespondTo = child.ID
	sender.EXPECT().CanSend(1).Return(false)
	if p.processAddressTranslatorRestartRsp(5, rsp) || p.numAddrTranslationRestartAck != 1 || len(p.epochExpected) != 1 {
		t.Fatal("last receiver child consumed under parent backpressure")
	}
	sender.EXPECT().CanSend(1).Return(true)
	sender.EXPECT().Send(gomock.Any()).Do(func(q sim.Msg) {
		r := q.(*protocol.GPURestartRsp)
		if r.RespondTo != parent.ID || !r.BeforeCopy || r.RestartPart != "receivers" || r.Migration == nil || *r.Migration != k {
			t.Fatal("receiver ACK lost native parent identity")
		}
	})
	atResponsePort.EXPECT().Retrieve(sim.VTimeInSec(6)).Return(rsp)
	if !p.processAddressTranslatorRestartRsp(6, rsp) || p.numCUAck != 0 {
		t.Fatal("receiver completion restarted CUs without global ready join")
	}
	if m.RecordEarlyReceiverJoin(k, 7) != nil {
		t.Fatal("actual global ready fact")
	}
	if !p.beginEpochCommand(7, "early_gpu_restart", compute) {
		t.Fatal("ready compute control rejected")
	}
}

func TestP10GLegacyOverlapCannotOverrideEarlyControlRejection(t *testing.T) {
	c := gomock.NewController(t)
	defer c.Finish()
	pt := vm.NewPageTable(12)
	page := vm.Page{PID: 1, VAddr: 4096, PAddr: 8192, PageSize: 4096, DeviceID: 1, Valid: true, Unified: true}
	pt.Insert(page)
	m, err := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(2))
	if err != nil {
		t.Fatal(err)
	}
	if m.EnableRestartOverlap() != nil || m.EnablePhysicalQuiescence(func() bool { return true }) != nil || m.EnableLifecycle(func(vm.MigrationToken) bool { return true }) != nil || m.EnableEarlyRestart(func(vm.MigrationToken) bool { return true }, func(vm.MigrationToken) bool { return true }) != nil {
		t.Fatal("controlled setup")
	}
	k, err := m.Begin(1, 4096, 2, "root", 0)
	if err != nil {
		t.Fatal(err)
	}
	pending := page
	pending.DeviceID, pending.PAddr = 2, 12288
	if m.Reserve(k, pending, 1) != nil || m.StartSynchronization(k) != nil || m.Advance(k, "drained", 2, 0) != nil || m.Advance(k, "invalidated", 3, 0) != nil || m.CertifySourceIsolation(k, 4) != nil || m.RecordEarlyReceiverJoin(k, 5) != nil || m.Advance(k, "copy_started", 6, 0) != nil || m.Advance(k, "copy_complete", 7, 4096) != nil {
		t.Fatal("controlled complete-copy stage")
	}
	in, driver := NewMockPort(c), NewMockPort(c)
	p := &CommandProcessor{MigrationEpochs: m, Driver: driver, ToDriver: in}
	q := protocol.NewRDMARestartCmdFromDriver(7, driver, in)
	q.Migration = &k
	// An early epoch has its own receiver-ready phase. The global P9B rule
	// must not reopen legacy control admission at copy_complete.
	in.EXPECT().Retrieve(sim.VTimeInSec(7)).Return(q).AnyTimes()
	if p.beginEpochCommand(7, "rdma_restart", q) {
		t.Fatal("legacy overlap rule admitted global control during early epoch")
	}
}
