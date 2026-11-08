package addresstranslator

import (
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

// A: actual AT control methods and real port queues. This tests the existing
// GLOBAL discard/restart protection, not the missing asynchronous page fence
// or a claimed reclaimed frame. Full CU shadow/retry runs in native integration.
func TestP9HGlobalDiscardRejectsDelayedTranslation(t *testing.T) {
	for _, write := range []bool{false, true} {
		t.Run(map[bool]string{false: "read", true: "write"}[write], func(t *testing.T) {
			engine := sim.NewSerialEngine()
			at := MakeBuilder().WithEngine(engine).WithDeviceID(3).Build("RetirementAT")
			client := sim.NewLimitNumMsgPort(nil, 8, "ControlClient")
			link := sim.NewDirectConnection("ATControl", engine, sim.GHz)
			link.PlugIn(client, 8)
			link.PlugIn(at.ctrlPort, 8)
			var logical mem.AccessReq = mem.ReadReqBuilder{}.WithPID(7).WithAddress(4160).WithByteSize(64).Build()
			if write {
				logical = mem.WriteReqBuilder{}.WithPID(7).WithAddress(4160).WithData([]byte{1, 2, 3}).Build()
			}
			old := vm.TranslationReqBuilder{}.WithPID(7).WithVAddr(4096).WithDeviceID(3).WithWrite(write).Build()
			at.transactions = []*transaction{{incomingReqs: []mem.AccessReq{logical}, translationReq: old}}
			stale := vm.TranslationRspBuilder{}.WithRspTo(old.ID).WithPage(vm.Page{PID: 7, VAddr: 4096, PAddr: 0x100001000, DeviceID: 1, PageSize: 4096, Valid: true}).Build()
			if err := at.translationPort.Recv(stale); err != nil {
				t.Fatal(err)
			}
			flush := mem.ControlMsgBuilder{}.WithSrc(client).WithDst(at.ctrlPort).Build()
			flush.DiscardTransations = true
			flush.Correlate = true
			if err := at.ctrlPort.Recv(flush); err != nil {
				t.Fatal(err)
			}
			if !at.handleFlushReq(0, flush) || !at.isFlushing || len(at.transactions) != 0 || len(at.inflightReqToBottom) != 0 {
				t.Fatal("global discard did not close original transaction")
			}
			// Enqueueing and running the real connection delivers the correlated ACK.
			if err := engine.Run(); err != nil {
				t.Fatal(err)
			}
			ack := client.Retrieve(engine.CurrentTime()).(*mem.ControlMsg)
			if ack.RespondTo != flush.ID {
				t.Fatal("wrong flush ACK")
			}
			restart := mem.ControlMsgBuilder{}.WithSrc(client).WithDst(at.ctrlPort).Build()
			restart.Restart = true
			restart.Correlate = true
			// A new native control arrival gets its next clock tick. Reusing
			// an already-run TickNow timestamp in a manual fixture loses work.
			restart.RecvTime = sim.GHz.NextTick(engine.CurrentTime())
			if err := at.ctrlPort.Recv(restart); err != nil {
				t.Fatal(err)
			}
			if err := engine.Run(); err != nil {
				t.Fatal(err)
			}
			if at.isFlushing {
				t.Fatal("global restart failed")
			}
			if client.Retrieve(engine.CurrentTime()).(*mem.ControlMsg).RespondTo != restart.ID {
				t.Fatal("wrong restart ACK")
			}
			// The same original logical operation is retained for retry, with a NEW
			// translation identity. A delayed duplicate must not consume that retry.
			current := vm.TranslationReqBuilder{}.WithPID(7).WithVAddr(4096).WithDeviceID(3).WithWrite(write).Build()
			at.transactions = []*transaction{{incomingReqs: []mem.AccessReq{logical}, translationReq: current}}
			stale.RecvTime = sim.GHz.NextTick(engine.CurrentTime())
			if err := at.translationPort.Recv(stale); err != nil {
				t.Fatal(err)
			}
			if !at.parseTranslation(engine.CurrentTime()) || at.translationPort.Peek() != nil || len(at.inflightReqToBottom) != 0 || len(at.transactions) != 1 || at.transactions[0].incomingReqs[0] != logical || at.transactions[0].translationReq.ID != current.ID {
				t.Fatal("stale translation consumed retry or issued old PA")
			}
			t.Log("existing global protection: old response consumed once; original logical retry preserved; no old physical send. Reclaimed-frame integration remains BLOCKED.")
		})
	}
}
