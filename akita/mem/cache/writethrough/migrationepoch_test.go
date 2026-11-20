package writethrough

import (
	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/cache"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

func TestP7CCorrelatedRestartBackpressure(t *testing.T) {
	c := gomock.NewController(t)
	defer c.Finish()
	control, top, bottom := NewMockPort(c), NewMockPort(c), NewMockPort(c)
	component := &Cache{topPort: top, bottomPort: bottom, isPaused: true}
	stage := &controlStage{cache: component, ctrlPort: control}
	q := cache.RestartReqBuilder{}.Build()
	q.Correlate = true
	control.EXPECT().Send(gomock.Any()).Return(sim.NewSendError())
	if stage.doCacheRestart(1, q) || !component.isPaused {
		t.Fatal("blocked ACK consumed restart")
	}
	control.EXPECT().Send(gomock.Any()).DoAndReturn(func(msg sim.Msg) *sim.SendError {
		r := msg.(*cache.RestartRsp)
		if r.RspTo != q.ID {
			t.Fatal("restart correlation lost")
		}
		return nil
	})
	control.EXPECT().Retrieve(sim.VTimeInSec(2)).Return(q)
	top.EXPECT().Peek().Return(nil)
	bottom.EXPECT().Peek().Return(nil)
	if !stage.doCacheRestart(2, q) || component.isPaused {
		t.Fatal("restart did not resume")
	}
}
