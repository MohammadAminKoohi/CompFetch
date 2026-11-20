package dram

import (
	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/dram/internal/signal"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
	"math"
	"testing"
)

func TestHBMUtilizationWindowAndIdleDecay(t *testing.T) {
	c := &MemController{queueCapacity: 2}
	c.inflightTransactions = make([]*signal.Transaction, 2)
	c.recordOccupancy(0)
	if got := c.utilizationAt(2.5e-6); math.Abs(got-.5) > 1e-12 {
		t.Fatalf("startup mean %g", got)
	}
	c.inflightTransactions = nil
	c.recordOccupancy(2.5e-6)
	if got := c.utilizationAt(5e-6); math.Abs(got-.5) > 1e-12 {
		t.Fatalf("window mean %g", got)
	}
	if got := c.utilizationAt(7.5e-6); math.Abs(got) > 1e-12 {
		t.Fatalf("idle utilization %g", got)
	}
	c.inflightTransactions = make([]*signal.Transaction, 8)
	c.recordOccupancy(10e-6)
	if got := c.utilizationAt(15e-6); math.Abs(got-1) > 1e-12 {
		t.Fatalf("unbounded occupancy %g", got)
	}
}
func TestStreamingPartialWriteHonorsDirtyMask(t *testing.T) {
	ctrl := gomock.NewController(t)
	port := NewMockPort(ctrl)
	port.EXPECT().Send(gomock.Any()).DoAndReturn(func(msg sim.Msg) *sim.SendError { return nil })
	c := &MemController{storage: mem.NewStorage(1024), topPort: port}
	c.storage.Write(64, []byte{1, 2, 3, 4})
	trans := &signal.Transaction{InternalAddress: 64, Write: mem.WriteReqBuilder{}.WithData([]byte{9, 9, 9, 9}).WithDirtyMask([]bool{true, false, true, false}).WithGLC(true).WithSLC(true).Build()}
	c.inflightTransactions = []*signal.Transaction{trans}
	if !c.finalizeWriteTrans(0, trans, 0) {
		t.Fatal("write did not complete")
	}
	got, _ := c.storage.Read(64, 4)
	if got[0] != 9 || got[1] != 2 || got[2] != 9 || got[3] != 4 {
		t.Fatalf("masked bytes overwritten: %v", got)
	}
}
