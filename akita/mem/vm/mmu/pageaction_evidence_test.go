package mmu

import (
	"encoding/json"
	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

type p10aActionHook struct{ events []vm.PageActionObservation }

func (h *p10aActionHook) Func(c sim.HookCtx) {
	if c.Pos == vm.HookPageAction {
		h.events = append(h.events, c.Item.(vm.PageActionObservation))
	}
}

// The metric must distinguish a new timed service from an already-ready ACK.
// Neither this unit's controlled messages nor its mock sender are benchmark data.
func TestP10ANewMappingServiceEvidence(t *testing.T) {
	c := gomock.NewController(t)
	defer c.Finish()
	pt := vm.NewPageTable(12)
	p := vm.Page{PID: 1, VAddr: 4096, PAddr: 8192, PageSize: 4096, Valid: true, DeviceID: 1}
	pt.Insert(p)
	m := MakeBuilder().WithEngine(sim.NewSerialEngine()).WithPageTable(pt).Build("MappingEvidence")
	if err := m.EnableDemandVisibility(vm.DefaultDemandVisibilityConfig(2)); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Visibility.RegisterPage(1, 4096, true); err != nil {
		t.Fatal(err)
	}
	if err := m.EnableMigrationEpochs(vm.DefaultMigrationConfig(2)); err != nil {
		t.Fatal(err)
	}
	if err := m.EnablePageActions(1, 8); err != nil {
		t.Fatal(err)
	}
	port := NewMockPort(c)
	m.actionPort = port
	m.actionSender = &repairSender{capacity: 8}
	h := &p10aActionHook{}
	m.AcceptHook(h)
	_, b, _ := vm.LookupPageBinding(pt, 1, 4096)
	for i, id := range []string{"new-service", "ready-ack"} {
		q := &vm.PageActionReq{MsgMeta: sim.MsgMeta{ID: id}, DecisionID: id, PredictionRequestID: "controlled-native-unit", EventID: 1, PID: 1, VAddr: 4096, Requester: 2, Destination: 1, Owner: 1, Expected: b, Kind: "map"}
		port.EXPECT().Peek().Return(q)
		port.EXPECT().Retrieve(sim.VTimeInSec(i)).Return(q)
		if !m.parsePageAction(sim.VTimeInSec(i)) {
			t.Fatal("admission stalled")
		}
		var admitted *vm.PageActionObservation
		for j := range h.events {
			if h.events[j].Request.ID == id && h.events[j].Stage == "admitted" {
				admitted = &h.events[j]
			}
		}
		if admitted == nil {
			t.Fatal("missing actual admission")
		}
		raw, _ := json.Marshal(admitted)
		var fields map[string]json.RawMessage
		json.Unmarshal(raw, &fields)
		var newService bool
		json.Unmarshal(fields["NewMappingService"], &newService)
		if newService != (i == 0) {
			t.Fatal("new service versus Ready ACK incorrectly classified", id, string(raw))
		}
		if i == 0 {
			for tick := 0; tick < 32; tick++ {
				m.Visibility.Tick()
			}
			if req, _, _ := m.Visibility.Next(); req == nil {
				t.Fatal("timed service did not complete")
			}
		}
	}
	if m.Visibility.ProactiveServices != 1 {
		t.Fatal("service counter changed")
	}
}
