package mmu

import (
	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

// Controlled native boundary fixture. Real clean/dirty copies, prior third-GPU
// holders and the original-PPC handoff are tested by the full platform tests.
func TestP9GCoordinatedOwnerRequesterRouting(t *testing.T) {
	c := gomock.NewController(t)
	defer c.Finish()
	pt := vm.NewPageTable(12)
	page := vm.Page{PID: 1, VAddr: 4096, PAddr: 8192, PageSize: 4096, Valid: true, Unified: true, DeviceID: 1}
	pt.Insert(page)
	m := MakeBuilder().WithEngine(sim.NewSerialEngine()).WithPageTable(pt).Build("CoordinatedMMU")
	vc := vm.DefaultDemandVisibilityConfig(4)
	vc.UnifiedEpochs = true
	if err := m.EnableDemandVisibility(vc); err != nil {
		t.Fatal(err)
	}
	if err := m.EnableMigrationEpochs(vm.DefaultMigrationConfig(4)); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Visibility.RegisterPage(1, 4096, true); err != nil {
		t.Fatal(err)
	}
	if err := m.EnablePageActions(1, 8); err != nil {
		t.Fatal(err)
	}
	_, binding, _ := vm.LookupPageBinding(pt, 1, 4096)
	q := &vm.PageActionReq{MsgMeta: sim.MsgMeta{ID: "origin-owner"}, DecisionID: "original-argmax", PredictionRequestID: "controlled", EventID: 1, PID: 1, VAddr: 4096, Requester: 1, Destination: 3, Owner: 1, Expected: binding, Kind: "migrate"}
	port := NewMockPort(c)
	m.actionPort = port
	sender := &repairSender{capacity: 1}
	m.actionSender = sender
	port.EXPECT().Peek().Return(q)
	port.EXPECT().Retrieve(sim.VTimeInSec(0)).Return(q)
	if !m.parsePageAction(0) || len(sender.messages) != 0 || len(m.migrationQueue) != 1 {
		t.Fatal("owner requester rejected", sender.messages)
	}
	migrationPort := NewMockPort(c)
	m.migrationPort = migrationPort
	migrationPort.EXPECT().Send(gomock.Any()).DoAndReturn(func(msg sim.Msg) *sim.SendError {
		r := msg.(*vm.PageMigrationReqToDriver)
		if r.Epoch.DestinationGPU != 3 || r.CurrPageHostGPU != 1 || len(r.MigrationInfo.GPUReqToVAddrMap[3]) != 1 || len(r.CurrAccessingGPUs) != 4 {
			t.Fatal("requester substituted for target", r)
		}
		return nil
	})
	if !m.sendEpochMigration(1) || m.currentOnDemandMigration.req.DeviceID != 1 {
		t.Fatal("local owner request bypassed migration")
	}
	// Full response backpressure must preserve the exact waiter before any grant.
	sender.capacity = 0
	if m.finishActionTranslation(2, m.currentOnDemandMigration) {
		t.Fatal("overran response buffer")
	}
	if m.EpochError != nil || m.Visibility.Snapshot().Pending != 0 {
		t.Fatal("backpressure changed state")
	}
	sender.capacity = 1
	if m.finishActionTranslation(3, m.currentOnDemandMigration) || m.EpochError == nil || len(sender.messages) != 0 {
		t.Fatal("incomplete destination published")
	}
}
