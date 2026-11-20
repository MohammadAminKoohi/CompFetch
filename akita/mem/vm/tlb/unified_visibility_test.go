package tlb

import (
	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

func TestP8SRejectOldGrantWithCurrentMapping(t *testing.T) {
	c := gomock.NewController(t)
	defer c.Finish()
	pt := vm.NewPageTable(12)
	pt.Insert(vm.Page{PID: 1, VAddr: 4096, PAddr: 1<<32 + 4096, PageSize: 4096, DeviceID: 1, Unified: true, Valid: true})
	cfg := vm.DefaultDemandVisibilityConfig(2)
	cfg.UnifiedEpochs = true
	v, err := vm.NewDemandVisibility(pt, cfg)
	if err != nil {
		t.Fatal(err)
	}
	m, err := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(2))
	if err != nil {
		t.Fatal(err)
	}
	old, err := v.RegisterPage(1, 4096, true)
	if err != nil {
		t.Fatal(err)
	}
	token, err := m.Begin(1, 4096, 2, "move", 1)
	if err != nil {
		t.Fatal(err)
	}
	m.BindProtocol(token, "parent")
	if err = m.Reserve(token, vm.Page{PID: 1, VAddr: 4096, PAddr: 2<<32 + 4096, PageSize: 4096, DeviceID: 2, Unified: true, Valid: true}, 2); err != nil {
		t.Fatal(err)
	}
	m.StartSynchronization(token)
	for i, s := range []string{"drained", "invalidated", "copy_started", "copy_complete", "gpu_restarted", "rdma_restarted"} {
		n := uint64(0)
		if s == "copy_complete" {
			n = 4096
		}
		if err = m.Advance(token, s, float64(i+3), n); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = m.Commit(token, 9); err != nil {
		t.Fatal(err)
	}
	if _, err = m.Finish(token, 10); err != nil {
		t.Fatal(err)
	}
	page, b, _ := vm.LookupPageBinding(pt, 1, 4096)
	current := v.Snapshot().Tokens[0]
	tlb := MakeBuilder().WithEngine(sim.NewSerialEngine()).Build("UnifiedGrantTLB")
	tlb.Epochs = m
	tlb.Visibility = v
	bottom, top := NewMockPort(c), NewMockPort(c)
	tlb.bottomPort = bottom
	tlb.topPort = top
	q := vm.TranslationReqBuilder{}.WithPID(1).WithVAddr(4096).WithDeviceID(2).Build()
	e := tlb.mshr.Add(1, 4096)
	e.reqToBottom = q
	e.Requests = []*vm.TranslationReq{q}
	for i, tok := range []*vm.VisibilityToken{&old, &current} {
		rsp := vm.TranslationRspBuilder{}.WithRspTo(q.ID).WithPage(page).WithVisibility(tok).Build()
		rsp.Mapping = &b
		bottom.EXPECT().Peek().Return(rsp)
		bottom.EXPECT().Retrieve(gomock.Any()).Return(rsp)
		if !tlb.parseBottom(11) {
			t.Fatal("response stalled")
		}
		if i == 0 && (tlb.respondingMSHREntry != nil || tlb.mshr.Query(1, 4096) == nil) {
			t.Fatal("old grant bypassed validation via current PTE")
		}
	}
	top.EXPECT().Send(gomock.Any()).Return(sim.NewSendError())
	if tlb.respondMSHREntry(12) {
		t.Fatal("backpressure ignored")
	}
	top.EXPECT().Send(gomock.Any()).DoAndReturn(func(msg sim.Msg) *sim.SendError {
		rsp := msg.(*vm.TranslationRsp)
		if rsp.Fault != "" || rsp.Visibility == nil || *rsp.Visibility != current {
			t.Fatal("legitimate grant corrupted")
		}
		return nil
	})
	if !tlb.respondMSHREntry(13) || tlb.respondingMSHREntry != nil {
		t.Fatal("legitimate request lost/duplicated")
	}
}
