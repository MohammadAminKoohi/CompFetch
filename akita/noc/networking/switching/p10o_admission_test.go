package switching

import (
	"bytes"
	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/noc/messaging"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/akita/v3/tracing"
	"testing"
)

// Real endpoint admission and BufferedSender retention. An occupied physical
// flit queue is not the admission predicate exposed by CanSend.
func TestP10OEndpointAdmissionWake(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	dataPort, controlPort := NewMockPort(ctrl), NewMockPort(ctrl)
	dataPort.EXPECT().SetConnection(gomock.Any())
	controlPort.EXPECT().SetConnection(gomock.Any())
	engine := sim.NewSerialEngine()
	ep := MakeEndPointBuilder().WithEngine(engine).WithFreq(sim.GHz).WithDevicePorts([]sim.Port{dataPort, controlPort}).Build("SharedNativeEndpoint")
	ep.DefaultSwitchDst = sim.NewLimitNumMsgPort(nil, 16, "NativeSwitch")
	data := &sampleMsg{sim.MsgMeta{ID: "accepted-RDMA-parent", Src: dataPort, TrafficBytes: 512}}
	ack := &sampleMsg{sim.MsgMeta{ID: "queued-control-ACK", Src: controlPort, TrafficBytes: 16}}
	sends := 0
	controlPort.EXPECT().Send(ack).DoAndReturn(func(m sim.Msg) *sim.SendError { sends++; return ep.Send(m) }).AnyTimes()
	// Check the callback, rather than ticking the sender unconditionally.
	notified := false
	dataPort.EXPECT().NotifyAvailable(gomock.Any()).AnyTimes()
	controlPort.EXPECT().NotifyAvailable(gomock.Any()).Do(func(now sim.VTimeInSec) { notified = true }).AnyTimes()
	if err := ep.Send(data); err != nil {
		t.Fatal(err)
	}
	buf := sim.NewBuffer("ActualControlBuffer", 4)
	sender := sim.NewBufferedSender(controlPort, buf)
	sender.Send(ack)
	if sender.Tick(0) || buf.Peek() != ack {
		t.Fatal("backpressure lost the accepted control parent")
	}
	if !ep.prepareFlits(0) || !ep.CanSend(controlPort) || len(ep.flitsToSend) == 0 {
		t.Fatal("fixture has no free admission with outstanding real flits")
	}
	if !notified {
		t.Fatalf("admission free but blocked producer receives no wakeup until unrelated flits drain: pending=%d", len(ep.flitsToSend))
	}
	if !sender.Tick(1e-9) || buf.Peek() != nil || len(ep.msgOutBuf) != 1 || ep.msgOutBuf[0] != ack {
		t.Fatal("original ACK not admitted exactly once")
	}
	if sender.Tick(2e-9) || sends != 2 {
		t.Fatal("duplicate or missing ACK send", sends)
	}
	for _, f := range ep.flitsToSend {
		if f.Msg != data {
			t.Fatal("accepted physical parent changed")
		}
	}
}

type p10oEndpointProducer struct {
	*sim.TickingComponent
	port       sim.Port
	sender     sim.BufferedSender
	buffer     sim.Buffer
	accepted   int
	acceptedAt sim.VTimeInSec
}

func (p *p10oEndpointProducer) Tick(now sim.VTimeInSec) bool {
	if !p.sender.Tick(now) {
		return false
	}
	p.accepted++
	p.acceptedAt = now
	return true
}

type p10oEndpointHook struct{ f func(sim.HookCtx) }

func (h p10oEndpointHook) Func(c sim.HookCtx) { h.f(c) }

// Actual endpoint/flit/direct-link delivery with a real memory payload and a
// buffered control producer. No manual retry or progress timer is scheduled.
func TestP10OEndpointNativeControlWithQueuedData(t *testing.T) {
	e := sim.NewSerialEngine()
	makeProducer := func(name string) *p10oEndpointProducer {
		p := &p10oEndpointProducer{}
		p.TickingComponent = sim.NewTickingComponent(name, e, sim.GHz, p)
		p.port = sim.NewLimitNumMsgPort(p, 1, name+".Out")
		p.buffer = sim.NewBuffer(name+".Buffer", 4)
		p.sender = sim.NewBufferedSender(p.port, p.buffer)
		return p
	}
	dataProducer, controlProducer := makeProducer("RealDataProducer"), makeProducer("RealControlProducer")
	a := MakeEndPointBuilder().WithEngine(e).WithDevicePorts([]sim.Port{controlProducer.port, dataProducer.port}).Build("SourceEndpoint")
	dataDst := sim.NewLimitNumMsgPort(nil, 1, "DestinationData")
	controlDst := sim.NewLimitNumMsgPort(nil, 1, "DestinationControl")
	b := MakeEndPointBuilder().WithEngine(e).WithDevicePorts([]sim.Port{dataDst, controlDst}).Build("DestinationEndpoint")
	a.DefaultSwitchDst = b.NetworkPort
	b.DefaultSwitchDst = a.NetworkPort
	started := map[string]bool{}
	a.AcceptHook(p10oEndpointHook{func(c sim.HookCtx) {
		if c.Pos != tracing.HookPosTaskStart {
			return
		}
		x := c.Item.(tracing.Task)
		if x.Kind != "flit_e2e" {
			return
		}
		if started[x.ID] {
			t.Fatal("accepted flit ancestry started twice", x.ID)
		}
		started[x.ID] = true
	}})
	link := sim.NewDirectConnection("ActualPhysicalLink", e, sim.GHz)
	link.PlugIn(a.NetworkPort, 1)
	link.PlugIn(b.NetworkPort, 1)
	image := make([]byte, 512)
	for i := range image {
		image[i] = byte(i)
	}
	data := mem.WriteReqBuilder{}.WithSrc(dataProducer.port).WithDst(dataDst).WithPID(1).WithAddress(4096).WithData(image).Build()
	parent := &sampleMsg{sim.MsgMeta{ID: "original-native-control-parent"}}
	ack := sim.GeneralRspBuilder{}.WithSrc(controlProducer.port).WithDst(controlDst).WithTrafficBytes(16).WithOriginalReq(parent).Build()
	flits := 0
	var lastDataFlit sim.VTimeInSec
	a.NetworkPort.AcceptHook(p10oEndpointHook{func(c sim.HookCtx) {
		if c.Pos != sim.HookPosPortMsgSend {
			return
		}
		f := c.Item.(*messaging.Flit)
		if f.Msg == data {
			flits++
			lastDataFlit = f.SendTime
		}
	}})
	dataProducer.sender.Send(data)
	controlProducer.sender.Send(ack)
	if !dataProducer.Tick(0) || controlProducer.Tick(0) || controlProducer.buffer.Peek() != ack {
		t.Fatal("real initial backpressure not exercised")
	}
	if err := e.Run(); err != nil {
		t.Fatal(err)
	}
	if dataProducer.accepted != 1 || controlProducer.accepted != 1 || controlProducer.buffer.Peek() != nil {
		t.Fatal("accepted/lost/duplicate native source", dataProducer.accepted, controlProducer.accepted)
	}
	if flits < 16 || controlProducer.acceptedAt >= lastDataFlit {
		t.Fatalf("control slept until unrelated physical queue drained: control=%g last_data_flit=%g chunks=%d", controlProducer.acceptedAt, lastDataFlit, flits)
	}
	if len(started) != flits+1 {
		t.Fatal("missing or duplicated physical flit ancestry", len(started), flits)
	}
	if dataDst.Retrieve(e.CurrentTime()) != data || controlDst.Retrieve(e.CurrentTime()) != ack || dataDst.Peek() != nil || controlDst.Peek() != nil || !bytes.Equal(data.Data, image) || ack.GetRspTo() != parent.ID {
		t.Fatal("native payload or response correlation changed")
	}
	t.Logf("control parent=%s ACK=%s accepted=%g last_data_flit=%g actual_flits=%d bytes=%d", parent.ID, ack.ID, controlProducer.acceptedAt, lastDataFlit, flits, len(data.Data))
}
