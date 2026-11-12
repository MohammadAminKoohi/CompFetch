package addresstranslator

import (
	"testing"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

// Controlled boundary diagnostic, not a page-scoped implementation. The
// existing AT actually translates and sends the request. Receiver backpressure
// leaves that accepted physical send in the real DirectConnection. Closing
// native mapping admission cannot recall it; the global protocol must drain it.
func TestP10FAcceptedPhysicalSendSurvivesMappingClosure(t *testing.T) {
	for _, write := range []bool{false, true} {
		t.Run(map[bool]string{false: "read", true: "write"}[write], func(t *testing.T) {
			e := sim.NewSerialEngine()
			p := vm.Page{PID: 7, VAddr: 4096, PAddr: 0x100001000, DeviceID: 1, PageSize: 4096, Valid: true, Unified: true}
			pt := vm.NewPageTable(12)
			pt.Insert(p)
			m, err := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(4))
			if err != nil {
				t.Fatal(err)
			}
			_, birth, ok := vm.LookupPageBinding(pt, p.PID, p.VAddr)
			if !ok {
				t.Fatal("missing real allocation binding")
			}
			dst := sim.NewLimitNumMsgPort(nil, 1, "P10FBlockedPhysicalReceiver")
			at := MakeBuilder().WithEngine(e).WithDeviceID(3).
				WithLowModuleFinder(&mem.SingleLowModuleFinder{LowModule: dst}).Build("P10FQueuedAT")
			link := sim.NewDirectConnection("P10FPhysicalLink", e, sim.GHz)
			link.PlugIn(at.bottomPort, 4)
			link.PlugIn(dst, 4)
			// Occupy the real receiver to exercise accepted-but-undelivered sends.
			blocker := mem.ReadReqBuilder{}.WithDst(dst).WithAddress(0x100002000).WithByteSize(64).Build()
			if err := dst.Recv(blocker); err != nil {
				t.Fatal(err)
			}
			root := &struct{ ID string }{"P10F-original-CU-operation"}
			var logical mem.AccessReq = mem.ReadReqBuilder{}.WithPID(7).WithAddress(4160).WithByteSize(64).WithInfo(root).Build()
			if write {
				logical = mem.WriteReqBuilder{}.WithPID(7).WithAddress(4160).WithData([]byte{1, 3, 5, 7}).WithInfo(root).Build()
			}
			q := vm.TranslationReqBuilder{}.WithPID(7).WithVAddr(4096).WithDeviceID(3).WithWrite(write).Build()
			rsp := vm.TranslationRspBuilder{}.WithDst(at.translationPort).WithRspTo(q.ID).WithPage(p).Build()
			rsp.Mapping = &birth
			at.transactions = []*transaction{{incomingReqs: []mem.AccessReq{logical}, translationReq: q}}
			if !m.ValidateMapping(q, p, &birth) {
				t.Fatal("pre-cut mapping invalid")
			}
			if err := at.translationPort.Recv(rsp); err != nil || !at.parseTranslation(0) {
				t.Fatal("actual translation/send failed", err)
			}
			if len(at.inflightReqToBottom) != 1 || len(at.transactions) != 0 {
				t.Fatal("original logical/physical correlation lost")
			}
			physical := at.inflightReqToBottom[0].reqToBottom
			if err = e.Run(); err != nil {
				t.Fatal(err)
			}
			if dst.Peek() != blocker || at.PhysicalIdle() || sim.DirectPortIngressIdle(dst) {
				t.Fatal("accepted sender queue was omitted from actual idle accounting")
			}
			token, err := m.Begin(7, 4096, 2, logical.Meta().ID, float64(e.CurrentTime()))
			if err != nil || m.ValidateMapping(q, p, &birth) {
				t.Fatal("native closure failed", err)
			}
			// Removing only the unrelated backpressure allows the accepted old
			// packet to arrive. No new AT send or invented progress event is used.
			if dst.Retrieve(e.CurrentTime()) != blocker {
				t.Fatal("wrong receiver message")
			}
			if err = e.Run(); err != nil {
				t.Fatal(err)
			}
			if dst.Peek() != physical || physical.GetAddress() != p.PAddr+64 || physical.GetPID() != 0 || len(at.inflightReqToBottom) != 1 || at.inflightReqToBottom[0].reqFromTop != logical {
				t.Fatal("queued physical request or original ancestry lost")
			}
			if at.PhysicalIdle() || m.Active().Token != token || m.Active().SourceRetired || m.Active().SourceReleased {
				t.Fatal("outstanding physical reference incorrectly retired")
			}
			t.Logf("CONTROLLED DIAGNOSTIC: logical=%s translation=%s physical=%s PID=%d birth=%+v source=%#x epoch=%d receiver=%s; accepted before closure, delivered after closure, still outstanding. No copy/release asserted.", logical.Meta().ID, q.ID, physical.Meta().ID, p.PID, birth, physical.GetAddress(), token.Epoch, dst.Name())
		})
	}
}
