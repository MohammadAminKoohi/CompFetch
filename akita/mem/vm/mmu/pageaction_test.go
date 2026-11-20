package mmu

import (
	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

// Focused native-service capacity boundary. The original-PPC caller and demand
// merging are independently exercised through full GPU integration tests.
func TestP8BMappingServiceCapacity(t *testing.T) {
	c := gomock.NewController(t)
	defer c.Finish()
	pt := vm.NewPageTable(12)
	for i := uint64(1); i <= 2; i++ {
		pt.Insert(vm.Page{PID: 1, VAddr: i * 4096, PAddr: (i + 10) * 4096, PageSize: 4096, Valid: true, DeviceID: 1})
	}
	m := MakeBuilder().WithEngine(sim.NewSerialEngine()).WithPageTable(pt).Build("ActionCapacity")
	cfg := vm.DefaultDemandVisibilityConfig(2)
	cfg.MaxServices = 1
	if e := m.EnableDemandVisibility(cfg); e != nil {
		t.Fatal(e)
	}
	for i := uint64(1); i <= 2; i++ {
		if _, e := m.Visibility.RegisterPage(1, i*4096, true); e != nil {
			t.Fatal(e)
		}
	}
	if e := m.EnableMigrationEpochs(vm.DefaultMigrationConfig(2)); e != nil {
		t.Fatal(e)
	}
	if e := m.EnablePageActions(1, 8); e != nil {
		t.Fatal(e)
	}
	port := NewMockPort(c)
	m.actionPort = port
	sender := &repairSender{capacity: 8}
	m.actionSender = sender
	for i, id := range []string{"capacity-first", "capacity-second"} {
		va := uint64(i+1) * 4096
		_, b, _ := vm.LookupPageBinding(pt, 1, va)
		q := &vm.PageActionReq{MsgMeta: sim.MsgMeta{ID: id}, DecisionID: id, PredictionRequestID: "explicit-native-boundary-fixture", EventID: 1, PID: 1, VAddr: va, Requester: 2, Destination: 1, Owner: 1, Expected: b, Kind: "map"}
		port.EXPECT().Peek().Return(q)
		port.EXPECT().Retrieve(sim.VTimeInSec(0)).Return(q)
		if !m.parsePageAction(0) {
			t.Fatal("native admission stalled")
		}
	}
	if len(sender.messages) != 1 || sender.messages[0].(*vm.PageActionRsp).Failure != "mapping_service_capacity" || m.Visibility.Snapshot().Pending != 1 || m.Visibility.ProactiveServices != 1 {
		t.Fatal("full native service did not reject atomically", sender.messages, m.Visibility.Snapshot())
	}
	for i := 0; i < cfg.LatencyCycles; i++ {
		m.Visibility.Tick()
	}
	q, proof, first := m.Visibility.Next()
	if q == nil || !first || q.ID != "capacity-first" || !m.replyAction(1, q.ID, vm.Page{PID: 1, VAddr: 4096, PAddr: 11 * 4096, PageSize: 4096, Valid: true, DeviceID: 1}, proof.Token, "") {
		t.Fatal("legitimate pending mapping stranded")
	}
	if m.Visibility.Snapshot().Pending != 0 || len(sender.messages) != 2 || sender.messages[1].(*vm.PageActionRsp).Failure != "" {
		t.Fatal("incorrect first completion")
	}
}
