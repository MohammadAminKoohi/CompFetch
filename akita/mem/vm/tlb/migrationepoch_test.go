package tlb

import (
	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

func TestP7CEpochTLBRejectsOldAllocation(t *testing.T) {
	c := gomock.NewController(t)
	defer c.Finish()
	pt := vm.NewPageTable(12)
	page := vm.Page{PID: 1, VAddr: 4096, PAddr: 8192, PageSize: 4096, DeviceID: 1, Valid: true, Unified: true}
	pt.Insert(page)
	epoch, e := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(2))
	if e != nil {
		t.Fatal(e)
	}
	_, old, _ := vm.LookupPageBinding(pt, 1, 4096)
	pt.Remove(1, 4096)
	pt.Insert(page)
	_, current, _ := vm.LookupPageBinding(pt, 1, 4096)
	if old.Allocation == current.Allocation {
		t.Fatal("ABA generation reused")
	}
	v := MakeBuilder().WithEngine(sim.NewSerialEngine()).Build("EpochTLB")
	v.Epochs = epoch
	bottom, top := NewMockPort(c), NewMockPort(c)
	v.bottomPort = bottom
	v.topPort = top
	r := vm.TranslationReqBuilder{}.WithPID(1).WithVAddr(4096).WithDeviceID(2).Build()
	entry := v.mshr.Add(1, 4096)
	entry.reqToBottom = r
	entry.Requests = []*vm.TranslationReq{r}
	for i, b := range []*vm.MappingIdentity{&old, &current} {
		rsp := vm.TranslationRspBuilder{}.WithRspTo(r.ID).WithPage(page).Build()
		rsp.Mapping = b
		bottom.EXPECT().Peek().Return(rsp)
		bottom.EXPECT().Retrieve(gomock.Any()).Return(rsp)
		if !v.parseBottom(1) {
			t.Fatal("reply not processed")
		}
		if i == 0 && (v.respondingMSHREntry != nil || v.mshr.Query(1, 4096) == nil) {
			t.Fatal("stale lifetime consumed legitimate miss")
		}
	}
	top.EXPECT().Send(gomock.Any()).Return(sim.NewSendError())
	if v.respondMSHREntry(2) {
		t.Fatal("response backpressure ignored")
	}
	top.EXPECT().Send(gomock.Any()).DoAndReturn(func(msg sim.Msg) *sim.SendError {
		rsp := msg.(*vm.TranslationRsp)
		if rsp.RespondTo != r.ID || rsp.Mapping == nil || *rsp.Mapping != current || rsp.Fault != "" {
			t.Fatal("correct native mapping lost", rsp)
		}
		return nil
	})
	if !v.respondMSHREntry(3) || v.respondingMSHREntry != nil {
		t.Fatal("legitimate response stranded")
	}
}

func TestP7CEpochTLBMetadataIsBounded(t *testing.T) {
	c := gomock.NewController(t)
	defer c.Finish()
	pt := vm.NewPageTable(12)
	epoch, e := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(2))
	if e != nil {
		t.Fatal(e)
	}
	v := MakeBuilder().WithEngine(sim.NewSerialEngine()).WithNumSets(1).WithNumWays(2).Build("BoundedEpochTLB")
	v.Epochs = epoch
	bottom := NewMockPort(c)
	v.bottomPort = bottom
	for i := uint64(1); i <= 8; i++ {
		p := vm.Page{PID: 1, VAddr: i * 4096, PAddr: (i + 100) * 4096, PageSize: 4096, DeviceID: 1, Valid: true, Unified: true}
		pt.Insert(p)
		_, b, _ := vm.LookupPageBinding(pt, 1, p.VAddr)
		r := vm.TranslationReqBuilder{}.WithPID(1).WithVAddr(p.VAddr).WithDeviceID(2).Build()
		entry := v.mshr.Add(1, p.VAddr)
		entry.reqToBottom = r
		entry.Requests = []*vm.TranslationReq{r}
		rsp := vm.TranslationRspBuilder{}.WithRspTo(r.ID).WithPage(p).Build()
		rsp.Mapping = &b
		bottom.EXPECT().Peek().Return(rsp)
		bottom.EXPECT().Retrieve(gomock.Any()).Return(rsp)
		if !v.parseBottom(1) {
			t.Fatal("fill stalled")
		}
		v.respondingMSHREntry = nil
		if len(v.epochMappings) > 2 {
			t.Fatal("native metadata retained evicted TLB entries", len(v.epochMappings))
		}
	}
	v.reset()
	if len(v.epochMappings) != 0 {
		t.Fatal("reset retained native metadata")
	}
}
