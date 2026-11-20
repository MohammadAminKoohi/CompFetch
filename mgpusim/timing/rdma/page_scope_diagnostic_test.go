package rdma

import (
	"testing"

	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

func TestP9CObserveQueuedIngressOutsideDrainCertificate(t *testing.T) {
	c := gomock.NewController(t)
	defer c.Finish()
	l1, ctrl, peer := NewMockPort(c), NewMockPort(c), NewMockPort(c)
	info := &struct{ Label string }{"opaque-user-Info-not-native-proof"}
	q := mem.WriteReqBuilder{}.WithPID(7).WithAddress(0x100001000).WithData(make([]byte, 64)).WithInfo(info).Build()
	l1.EXPECT().Peek().Return(q).AnyTimes()
	token := vm.MigrationToken{PID: 7, VAddr: 4096, Allocation: 1, Mapping: 1, Epoch: 1, SourceGPU: 1, SourcePA: 0x100001000, DestinationGPU: 2, PageBytes: 4096, RequestID: "native-parent"}
	drain := DrainReqBuilder{}.WithSrc(peer).Build()
	drain.Correlate = true
	drain.Migration = &token
	x := &Comp{ToL1: l1, CtrlPort: ctrl, isDraining: true, pauseIncomingReqsFromL1: true, currentDrainReq: drain}
	ctrl.EXPECT().Send(gomock.Any()).DoAndReturn(func(r sim.Msg) *sim.SendError {
		if r.(*DrainRsp).RespondTo != drain.ID {
			t.Fatal("wrong drain ACK")
		}
		return nil
	})
	if !x.fullyDrained() || !x.drainRDMA(1) || x.ToL1.Peek() != q || x.processFromL1(2) {
		t.Fatal("queued ingress diagnostic assumptions changed")
	}
	clone := x.cloneReq(q).(*mem.WriteReq)
	if clone.Address != q.Address || clone.PID != q.PID || clone.Info != q.Info || !x.pauseIncomingReqsFromL1 {
		t.Fatal("re-audit existing PA/clone/pause behavior")
	}
	t.Logf("DIAGNOSTIC ONLY: ACK issued with both tracked arrays empty, but old physical A write remains queued at paused L1 ingress (PA=%#x); clone preserves PA/data but not original PID7 or Info. No migration or early restart executed.", q.Address)
}
