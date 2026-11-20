package sim

import "testing"

func TestP9IQueuedSendIsNotQuiescent(t *testing.T) {
	e := NewSerialEngine()
	a := NewLimitNumMsgPort(nil, 8, "A")
	b := NewLimitNumMsgPort(nil, 8, "B")
	c := NewDirectConnection("Q", e, GHz)
	c.PlugIn(a, 8)
	c.PlugIn(b, 8)
	if !DirectPortIdle(b) {
		t.Fatal("empty link")
	}
	q := &sampleMsg{}
	q.Src = a
	q.Dst = b
	if a.Send(q) != nil || b.Peek() != nil || DirectPortIdle(b) {
		t.Fatal("upstream queued send was ignored")
	}
	// Use the actual connection tick then actual receive; do not clear buffers.
	c.Tick(0)
	if b.Peek() != q || DirectPortIdle(b) {
		t.Fatal("ingress queue ignored")
	}
	if b.Retrieve(0) != q || !DirectPortIdle(b) {
		t.Fatal("delivered message not drained exactly once")
	}
}
