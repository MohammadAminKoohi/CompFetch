package tlb

import (
	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

func TestRepairR2Correlation(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	v := MakeBuilder().WithEngine(sim.NewSerialEngine()).Build("Repair")
	bottom, top := NewMockPort(ctrl), NewMockPort(ctrl)
	v.bottomPort = bottom
	v.topPort = top
	page := vm.Page{PID: 1, VAddr: 4096, PAddr: 16384, PageSize: 4096, Valid: true}
	add := func(va uint64, n int) *vm.TranslationReq {
		r := vm.TranslationReqBuilder{}.WithPID(1).WithVAddr(va).Build()
		entry := v.mshr.Add(1, va)
		entry.reqToBottom = r
		for i := 0; i < n; i++ {
			entry.Requests = append(entry.Requests, vm.TranslationReqBuilder{}.WithPID(1).WithVAddr(va).Build())
		}
		return r
	}
	req := add(4096, 3)
	other := add(8192, 1)
	receive := func(id string, p vm.Page) {
		rsp := vm.TranslationRspBuilder{}.WithRspTo(id).WithPage(p).Build()
		bottom.EXPECT().Peek().Return(rsp)
		bottom.EXPECT().Retrieve(gomock.Any()).Return(rsp)
		if !v.parseBottom(1) {
			t.Fatal("bottom made no progress")
		}
	}
	receive("incorrect", page)
	if v.mshr.Query(1, 4096) == nil || v.respondingMSHREntry != nil {
		t.Fatal("invalid ID corrupted live miss")
	}
	_, cached, found := v.Sets[v.vAddrToSetID(4096)].Lookup(1, 4096)
	if found && cached.Valid {
		t.Fatal("invalid response populated cache")
	}
	// Another page must be able to complete while the legitimate first reply is pending.
	op := page
	op.VAddr = 8192
	receive(other.ID, op)
	top.EXPECT().Send(gomock.Any()).Return(nil)
	if !v.respondMSHREntry(2) {
		t.Fatal("unrelated response stalled")
	}
	receive(req.ID, page)
	counts := map[string]int{}
	top.EXPECT().Send(gomock.Any()).Return(sim.NewSendError())
	if v.respondMSHREntry(3) {
		t.Fatal("top backpressure not respected")
	}
	for i := 0; i < 3; i++ {
		top.EXPECT().Send(gomock.Any()).DoAndReturn(func(m sim.Msg) *sim.SendError { r := m.(*vm.TranslationRsp); counts[r.RespondTo]++; return nil })
		if !v.respondMSHREntry(4) {
			t.Fatal("merged waiter stranded")
		}
	}
	if len(counts) != 3 {
		t.Fatal("merged request lost")
	}
	for _, n := range counts {
		if n != 1 {
			t.Fatal("duplicate response")
		}
	}
	receive(req.ID, page) // Duplicate/stale response with no remaining MSHR.
	if v.respondingMSHREntry != nil {
		t.Fatal("duplicate revived completed miss")
	}
}

func TestRepairR2Invalidation(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	v := MakeBuilder().WithEngine(sim.NewSerialEngine()).Build("Repair")
	cp, bottom, top := NewMockPort(ctrl), NewMockPort(ctrl), NewMockPort(ctrl)
	v.controlPort = cp
	v.bottomPort = bottom
	v.topPort = top
	old := vm.TranslationReqBuilder{}.WithPID(1).WithVAddr(4096).Build()
	entry := v.mshr.Add(1, 4096)
	entry.reqToBottom = old
	entry.Requests = []*vm.TranslationReq{old}
	v.respondingMSHREntry = entry
	flush := FlushReqBuilder{}.WithPID(1).WithVAddrs([]uint64{4096}).Build()
	cp.EXPECT().Peek().Return(flush).Times(2)
	cp.EXPECT().Send(gomock.Any()).Return(sim.NewSendError())
	if v.performCtrlReq(1) || v.respondingMSHREntry == nil {
		t.Fatal("blocked flush was consumed or modified state")
	}
	cp.EXPECT().Send(gomock.Any()).Return(nil)
	cp.EXPECT().Retrieve(gomock.Any()).Return(flush)
	if !v.performCtrlReq(2) || v.respondingMSHREntry != nil || v.mshr.Query(1, 4096) != nil {
		t.Fatal("flush retained stale response state")
	}
	restart := RestartReqBuilder{}.Build()
	cp.EXPECT().Peek().Return(restart).Times(2)
	cp.EXPECT().Send(gomock.Any()).Return(sim.NewSendError())
	if v.performCtrlReq(3) || !v.isPaused {
		t.Fatal("blocked restart changed state")
	}
	cp.EXPECT().Send(gomock.Any()).Return(nil)
	cp.EXPECT().Retrieve(gomock.Any()).Return(restart)
	top.EXPECT().Retrieve(gomock.Any()).Return(nil)
	bottom.EXPECT().Retrieve(gomock.Any()).Return(nil)
	if !v.performCtrlReq(4) || v.isPaused {
		t.Fatal("restart not retried")
	}
	fresh := vm.TranslationReqBuilder{}.WithPID(1).WithVAddr(4096).Build()
	e := v.mshr.Add(1, 4096)
	e.reqToBottom = fresh
	e.Requests = []*vm.TranslationReq{fresh}
	page := vm.Page{PID: 1, VAddr: 4096, PAddr: 32768, Valid: true}
	for _, id := range []string{old.ID, fresh.ID} {
		rsp := vm.TranslationRspBuilder{}.WithRspTo(id).WithPage(page).Build()
		bottom.EXPECT().Peek().Return(rsp)
		bottom.EXPECT().Retrieve(gomock.Any()).Return(rsp)
		if !v.parseBottom(5) {
			t.Fatal("reply stuck")
		}
		if id == old.ID && (v.respondingMSHREntry != nil || v.mshr.Query(1, 4096) == nil) {
			t.Fatal("stale pre-flush reply completed new miss")
		}
	}
	top.EXPECT().Send(gomock.Any()).DoAndReturn(func(m sim.Msg) *sim.SendError {
		if m.(*vm.TranslationRsp).RespondTo != fresh.ID {
			t.Fatal("incorrect fresh correlation")
		}
		return nil
	})
	if !v.respondMSHREntry(6) {
		t.Fatal("legitimate request stranded after stale rejection")
	}
}
