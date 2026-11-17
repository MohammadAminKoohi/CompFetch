package libra

import (
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

// Multiple independently identified MMU clients. This tests the MMU contract,
// including exact response correlation even when the receiving L2 has no MSHR
// for these supplemental clients. The ordinary CU demand remains real.
func TestP2RCorrelated(t *testing.T) {
	f := newFixture(t, true)
	from := len(f.r.Events)
	ids := map[string]bool{}
	injected := false
	var pending sim.Buffer
	f.after = func(e event) {
		if injected || e.Action != "send" || e.Type != "*protocol.PageMigrationReqToCP" {
			return
		}
		injected = true
		v := f.p.GPUs[1].L2TLBs[0].(*tlb.TLB)
		pending = sim.NewBuffer("IndependentTranslationStimulus", 3)
		sender := sim.NewBufferedSender(v.GetPortByName("Bottom"), pending)
		for i := 0; i < 3; i++ {
			req := vm.TranslationReqBuilder{}.WithSrc(v.GetPortByName("Bottom")).WithDst(v.LowModule).WithPID(f.pid).WithVAddr(uint64(f.addr)).WithDeviceID(2).Build()
			ids[req.ID] = true
			sender.Send(req)
		}
		// Clocked test stimulus, like fixture.issue: retain every original
		// request under real port backpressure. Admission is not guaranteed
		// one nanosecond after a different native message was sent.
		var send func()
		send = func() {
			sender.Tick(f.p.Engine.CurrentTime())
			if pending.Peek() != nil {
				f.schedule(float64(sim.GHz.NextTick(f.p.Engine.CurrentTime()))*1e9, send)
			}
		}
		f.schedule(e.NS+1, send)
	}
	op := f.issue(2, pageBytes-64, pattern(1)[pageBytes-64:], false, f.now()+1)
	f.run()
	f.after = nil
	f.verifyOp(op)
	f.validateMigration(from, pattern(1), op)
	counts := map[string]int{}
	admitted := map[string]int{}
	for _, e := range f.r.Events[from:] {
		if e.Action == "send" && ids[e.ID] {
			admitted[e.ID]++
		}
		if e.Action == "send" && e.Port == "MMU.ToTop" && ids[e.RspTo] {
			counts[e.RspTo]++
			f.check(e.Page.DeviceID == 2 && !e.Page.IsMigrating && e.Page.IsPinned, "independent response has committed destination flags")
		}
	}
	f.check(len(ids) == 3, "three independent translation clients issued")
	f.check(pending != nil && pending.Size() == 0, "all independent translations admitted through retained native sender")
	for id := range ids {
		f.check(admitted[id] == 1, "independent translation admitted exactly once")
		f.check(counts[id] == 1, "independent translation receives exactly one correlated response")
	}
	f.readPage(2, pattern(1))
	f.end()
}
