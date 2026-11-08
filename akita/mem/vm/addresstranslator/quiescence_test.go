package addresstranslator

import (
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

func TestP9IRetainsPhysicalWriteUntilMatchedResponse(t *testing.T) {
	e := sim.NewSerialEngine()
	a := MakeBuilder().WithEngine(e).Build("ClosingAT")
	peer := sim.NewLimitNumMsgPort(nil, 8, "CP")
	l := sim.NewDirectConnection("Control", e, sim.GHz)
	l.PlugIn(peer, 8)
	l.PlugIn(a.ctrlPort, 8)
	physical := sim.NewLimitNumMsgPort(nil, 8, "Cache")
	data := sim.NewDirectConnection("Physical", e, sim.GHz)
	data.PlugIn(physical, 8)
	data.PlugIn(a.bottomPort, 8)
	root := mem.WriteReqBuilder{}.WithPID(7).WithAddress(4096).WithData([]byte{9}).Build()
	q := mem.WriteReqBuilder{}.WithAddress(0x100001000).WithData([]byte{9}).Build()
	a.inflightReqToBottom = []reqToBottom{{root, q}}
	close := mem.ControlMsgBuilder{}.WithSrc(peer).WithDst(a.ctrlPort).ToDiscardTransactions().Build()
	close.DrainPhysical = true
	close.Correlate = true
	if a.ctrlPort.Recv(close) != nil || !a.handleFlushReq(0, close) || len(a.inflightReqToBottom) != 1 || a.PhysicalIdle() {
		t.Fatal("closure discarded old physical request")
	}
	// A wrong response cannot retire the still-correlated old request.
	wrong := mem.WriteDoneRspBuilder{}.WithRspTo("wrong").Build()
	if a.bottomPort.Recv(wrong) != nil || !a.respond(0) || len(a.inflightReqToBottom) != 1 {
		t.Fatal("wrong response retired request")
	}
	ack := mem.WriteDoneRspBuilder{}.WithRspTo(q.ID).Build()
	if a.bottomPort.Recv(ack) != nil || !a.respond(0) || len(a.inflightReqToBottom) != 0 || !a.PhysicalIdle() {
		t.Fatal("actual response did not drain old request")
	}
	if a.bottomPort.Recv(ack) != nil || !a.respond(0) || len(a.inflightReqToBottom) != 0 {
		t.Fatal("duplicate response created work")
	}
	// The logical root remains held by native CU shadow replay; no physical resend
	// or response is sent to a paused ROB. Full native tests verify completion once.
}
