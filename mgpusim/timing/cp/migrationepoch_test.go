package cp

import (
	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

type epochBoundSender struct{ full bool }

func (s *epochBoundSender) CanSend(int) bool         { return !s.full }
func (s *epochBoundSender) Send(sim.Msg)             { panic("unit must only inspect admission") }
func (s *epochBoundSender) Clear()                   {}
func (s *epochBoundSender) Tick(sim.VTimeInSec) bool { return false }

func TestP7CChildCorrelationAndParentBackpressure(t *testing.T) {
	c := gomock.NewController(t)
	defer c.Finish()
	m, e := vm.NewMigrationEpochs(vm.NewPageTable(12), vm.DefaultMigrationConfig(2))
	if e != nil {
		t.Fatal(e)
	}
	port, source, wrong := NewMockPort(c), NewMockPort(c), NewMockPort(c)
	sender := &epochBoundSender{full: true}
	p := &CommandProcessor{MigrationEpochs: m, toDriverSender: sender, numTLBAck: 1}
	q := &tlb.FlushReq{MsgMeta: sim.MsgMeta{ID: "actual-child-request", Dst: source}}
	p.trackEpochControl(q)
	if !q.Correlate {
		t.Fatal("child request lacks correlation")
	}
	bad := &tlb.FlushRsp{MsgMeta: sim.MsgMeta{Src: wrong}, RespondTo: q.ID}
	port.EXPECT().Retrieve(sim.VTimeInSec(1)).Return(bad)
	if ok, blocked := p.acceptEpochACK(1, "tlb_flush", bad, port); ok || blocked || len(p.epochExpected) != 1 {
		t.Fatal("wrong source consumed real ACK")
	}
	r := &tlb.FlushRsp{MsgMeta: sim.MsgMeta{Src: source}, RespondTo: q.ID}
	if ok, blocked := p.acceptEpochACK(2, "tlb_flush", r, port); ok || !blocked || len(p.epochExpected) != 1 {
		t.Fatal("full parent buffer consumed child ACK")
	}
	sender.full = false
	if ok, blocked := p.acceptEpochACK(3, "tlb_flush", r, port); !ok || blocked || len(p.epochExpected) != 0 {
		t.Fatal("valid ACK stranded")
	}
	port.EXPECT().Retrieve(sim.VTimeInSec(4)).Return(r)
	if ok, blocked := p.acceptEpochACK(4, "tlb_flush", r, port); ok || blocked || p.RejectedEpochControls != 2 {
		t.Fatal("duplicate child accepted")
	}
}
