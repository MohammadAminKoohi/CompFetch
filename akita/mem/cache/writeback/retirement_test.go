package writeback

import (
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

// C: real queued WriteDoneRsp matching, not clearing pending lists to make a
// predicate pass. The full-platform diagnostic separately exposes a NEW dirty
// line created after this earlier flush completed.
func TestP9HDirtyEvictionWaitsForActualACK(t *testing.T) {
	e := sim.NewSerialEngine()
	x := MakeBuilder().WithEngine(e).Build("RetirementWriteback")
	q := mem.WriteReqBuilder{}.WithPID(0).WithAddress(0x100001000).WithData(make([]byte, 64)).Build()
	trans := &transaction{evictingAddr: q.Address, evictionWriteReq: q}
	w := x.writeBuffer
	w.inflightEviction = []*transaction{trans}
	flush := &flusher{cache: x}
	if flush.flushCompleted() {
		t.Fatal("unacknowledged dirty write retired")
	}
	w.Reset(0)
	if len(w.inflightEviction) != 1 || flush.flushCompleted() {
		t.Fatal("reset destroyed dirty write lifetime")
	}
	rsp := mem.WriteDoneRspBuilder{}.WithRspTo(q.ID).Build()
	if err := x.bottomPort.Recv(rsp); err != nil {
		t.Fatal(err)
	}
	if flush.flushCompleted() {
		t.Fatal("queued ACK alone satisfied flush before matching")
	}
	if !w.processReturnRsp(0) || len(w.inflightEviction) != 0 || x.bottomPort.Peek() != nil || !flush.flushCompleted() {
		t.Fatal("actual matched write ACK did not release barrier")
	}
	t.Log("existing dirty writeback protection PASS; this is not a certificate against later RDMA ingress or old-frame reuse")
}
