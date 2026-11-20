package tlb

import (
	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

func TestDemandVisibilityTLBStaleToken(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	pt := vm.NewPageTable(12)
	page := vm.Page{PID: 1, VAddr: 4096, PAddr: 8192, PageSize: 4096, DeviceID: 1, Valid: true}
	pt.Insert(page)
	s, e := vm.NewDemandVisibility(pt, vm.DefaultDemandVisibilityConfig(2))
	if e != nil {
		t.Fatal(e)
	}
	token, e := s.RegisterPage(1, 4096, true)
	if e != nil {
		t.Fatal(e)
	}
	v := MakeBuilder().WithEngine(sim.NewSerialEngine()).Build("VisibilityTLB")
	v.Visibility = s
	bottom, top := NewMockPort(ctrl), NewMockPort(ctrl)
	v.bottomPort = bottom
	v.topPort = top
	r := vm.TranslationReqBuilder{}.WithPID(1).WithVAddr(4096).WithDeviceID(1).Build()
	entry := v.mshr.Add(1, 4096)
	entry.reqToBottom = r
	entry.Requests = []*vm.TranslationReq{r}
	wrong := token
	wrong.Generation++
	for _, tok := range []*vm.VisibilityToken{&wrong, &token} {
		rsp := vm.TranslationRspBuilder{}.WithRspTo(r.ID).WithPage(page).WithVisibility(tok).Build()
		bottom.EXPECT().Peek().Return(rsp)
		bottom.EXPECT().Retrieve(gomock.Any()).Return(rsp)
		if !v.parseBottom(1) {
			t.Fatal("bottom reply not consumed")
		}
		if tok == &wrong && (v.mshr.Query(1, 4096) == nil || v.respondingMSHREntry != nil) {
			t.Fatal("matching RespondTo bypassed token validation")
		}
	}
	top.EXPECT().Send(gomock.Any()).Return(sim.NewSendError())
	if v.respondMSHREntry(2) {
		t.Fatal("top response backpressure ignored")
	}
	top.EXPECT().Send(gomock.Any()).DoAndReturn(func(m sim.Msg) *sim.SendError {
		rsp := m.(*vm.TranslationRsp)
		if rsp.RespondTo != r.ID || rsp.Visibility == nil || *rsp.Visibility != token || rsp.Fault != "" {
			t.Fatal("valid response lost", rsp)
		}
		return nil
	})
	if !v.respondMSHREntry(3) || v.respondingMSHREntry != nil {
		t.Fatal("valid newer response did not finish")
	}
	// A duplicate old response cannot revive a terminal MSHR.
	rsp := vm.TranslationRspBuilder{}.WithRspTo(r.ID).WithPage(page).WithVisibility(&wrong).Build()
	bottom.EXPECT().Peek().Return(rsp)
	bottom.EXPECT().Retrieve(gomock.Any()).Return(rsp)
	v.parseBottom(4)
	if v.respondingMSHREntry != nil {
		t.Fatal("duplicate response revived request")
	}
}
