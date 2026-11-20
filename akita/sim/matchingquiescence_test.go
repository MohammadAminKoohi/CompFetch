package sim

import "testing"

func TestP10KMatchingQueueInspectionRetainsBackpressuredParents(t *testing.T) {
	e := NewSerialEngine()
	a := NewLimitNumMsgPort(nil, 4, "Source")
	b := NewLimitNumMsgPort(nil, 1, "Receiver")
	link := NewDirectConnection("Physical", e, GHz)
	link.PlugIn(a, 4)
	link.PlugIn(b, 4)
	first := &pageQueueMessage{MsgMeta{ID: "B", Src: a, Dst: b}}
	target := &pageQueueMessage{MsgMeta{ID: "A", Src: a, Dst: b}}
	if a.Send(first) != nil || a.Send(target) != nil {
		t.Fatal("real sends")
	}
	match := func(m Msg) bool { return m.Meta().ID == target.ID }
	if DirectPortMatchingIdle(b, match) {
		t.Fatal("target sender queue omitted")
	}
	if e.Run() != nil {
		t.Fatal("engine")
	}
	if b.Peek() != first || DirectPortMatchingIdle(b, match) {
		t.Fatal("backpressured target lost or inspector mutated queue")
	}
	if b.Retrieve(GHz.NextTick(e.CurrentTime())) != first || e.Run() != nil {
		t.Fatal("first completion")
	}
	if b.Peek() != target || DirectPortMatchingIdle(b, match) {
		t.Fatal("received target omitted")
	}
	if b.Retrieve(e.CurrentTime()) != target || !DirectPortMatchingIdle(b, match) {
		t.Fatal("accepted target did not retire through actual consumption")
	}
}

type pageQueueMessage struct{ MsgMeta }

func (m *pageQueueMessage) Meta() *MsgMeta { return &m.MsgMeta }
