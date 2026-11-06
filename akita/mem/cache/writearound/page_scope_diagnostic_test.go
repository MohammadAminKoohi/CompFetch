package writearound

import (
	"testing"

	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/cache"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
)

func TestP9CObserveNonTargetIngressDiscard(t *testing.T) {
	for _, discard := range []bool{false, true} {
		t.Run(map[bool]string{false: "non_discard_flag", true: "native_discard_flag"}[discard], func(t *testing.T) {
			c := gomock.NewController(t)
			defer c.Finish()
			x := NewBuilder().WithEngine(sim.NewSerialEngine()).Build("P9CGlobalCache")
			top, bottom, ctrl := NewMockPort(c), NewMockPort(c), NewMockPort(c)
			x.topPort, x.bottomPort = top, bottom
			s := x.controlStage
			s.ctrlPort = ctrl
			b := mem.ReadReqBuilder{}.WithPID(0).WithAddress(0x100002000).WithByteSize(64).Build()
			q := cache.FlushReqBuilder{}.PauseAfterFlushing().InvalidateAllCacheLines().Build()
			q.DiscardInflight = discard
			s.currFlushReq = q
			ctrl.EXPECT().Send(gomock.Any()).DoAndReturn(func(r sim.Msg) *sim.SendError {
				if r.(*cache.FlushRsp).RspTo != q.ID {
					t.Fatal("wrong flush ACK")
				}
				return nil
			})
			gomock.InOrder(top.EXPECT().Peek().Return(b), top.EXPECT().Retrieve(sim.VTimeInSec(1)).Return(b), top.EXPECT().Peek().Return(nil))
			bottom.EXPECT().Peek().Return(nil)
			if !s.processCurrentFlush(1) || !x.isPaused || s.currFlushReq != nil {
				t.Fatal("native whole-cache flush assumption changed")
			}
			t.Logf("DIAGNOSTIC ONLY: whole-cache command ACK discards queued unrelated B=%#x before acceptance; DiscardInflight=%v does not preserve its port entry. Global CU replay is required; leaving B CUs live would need a lossless new control contract.", b.Address, discard)
		})
	}
}
