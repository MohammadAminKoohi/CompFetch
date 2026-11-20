package writethrough

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/sarchlab/akita/v3/mem/cache"
	"github.com/sarchlab/akita/v3/mem/idealmemcontroller"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
)

// Discard requires upstream logical-request retention/retry. Neither a timed
// directory child nor its output buffer may survive to create an orphan miss.
func TestP10BDiscardDirectoryPipeline(t *testing.T) {
	for _, latency := range []int{0, 3} {
		t.Run(fmt.Sprint(latency), func(t *testing.T) {
			e := sim.NewSerialEngine()
			dram := idealmemcontroller.MakeBuilder().WithEngine(e).WithNewStorage(4096).Build("Memory")
			c := NewBuilder().WithEngine(e).WithDirectoryLatency(latency).WithBankLatency(1).WithLowModuleFinder(&mem.SingleLowModuleFinder{LowModule: dram.GetPortByName("Top")}).Build("Cache")
			client := sim.NewLimitNumMsgPort(nil, 16, "Client")
			conn := sim.NewDirectConnection("Link", e, sim.GHz)
			for _, p := range []sim.Port{client, c.topPort, c.bottomPort, c.controlPort, dram.GetPortByName("Top")} {
				conn.PlugIn(p, 16)
			}
			old := mem.ReadReqBuilder{}.WithSrc(client).WithDst(c.topPort).WithPID(1).WithAddress(64).WithByteSize(4).Build()
			// Stop an actual coalesced read at the directory pipeline boundary.
			if c.topPort.Recv(old) != nil {
				t.Fatal("enqueue")
			}
			if !c.coalesceStage.Tick(0) {
				t.Fatal("not accepted")
			}
			tr := c.dirBuf.Pop().(*transaction)
			c.directoryStage.pipeline.Accept(0, dirPipelineItem{tr})
			flush := cache.FlushReqBuilder{}.WithSrc(client).WithDst(c.controlPort).DiscardInflight().PauseAfterFlushing().InvalidateAllCacheLines().Build()
			if c.controlPort.Recv(flush) != nil {
				t.Fatal("flush enqueue")
			}
			if !c.controlStage.Tick(0) {
				t.Fatal("flush did not complete")
			}
			if err := e.Run(); err != nil {
				t.Fatal(err)
			}
			if rsp, ok := client.Retrieve(e.CurrentTime()).(*cache.FlushRsp); !ok || rsp.RspTo != flush.ID {
				t.Fatal("missing actual flush ACK")
			}
			if len(c.transactions) != 0 || len(c.postCoalesceTransactions) != 0 {
				t.Fatal("discarded transaction still live")
			}
			for i := 0; i < latency+2; i++ {
				c.directoryStage.pipeline.Tick(e.CurrentTime())
			}
			if c.directoryStage.buf.Peek() != nil {
				t.Fatal("discard left a directory child which can create an orphan MSHR after restart")
			}
			restart := cache.RestartReqBuilder{}.WithSrc(client).WithDst(c.controlPort).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
			restart.RecvTime = restart.SendTime
			if c.controlPort.Recv(restart) != nil {
				t.Fatal("restart enqueue")
			}
			if err := e.Run(); err != nil {
				t.Fatal(err)
			}
			if _, ok := client.Retrieve(e.CurrentTime()).(*cache.RestartRsp); !ok {
				t.Fatal("restart ACK")
			}
			data := []byte{1, 2, 3, 4}
			if err := dram.Storage.Write(64, data); err != nil {
				t.Fatal(err)
			}
			// Retry the retained logical operation with a fresh native child ID.
			retry := mem.ReadReqBuilder{}.WithSrc(client).WithDst(c.topPort).WithPID(1).WithAddress(old.Address).WithByteSize(4).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
			retry.RecvTime = retry.SendTime
			if c.topPort.Recv(retry) != nil {
				t.Fatal("retry enqueue")
			}
			if err := e.Run(); err != nil {
				t.Fatal(err)
			}
			rsp, ok := client.Retrieve(e.CurrentTime()).(*mem.DataReadyRsp)
			if !ok || rsp.GetRspTo() != retry.ID || !bytes.Equal(rsp.Data, data) || client.Peek() != nil {
				t.Fatal("retry did not complete exactly once with correct data")
			}
			if len(c.transactions) != 0 || len(c.postCoalesceTransactions) != 0 || c.mshr.Query(1, 64) != nil {
				t.Fatal("unfinished retry")
			}
		})
	}
}

// Old ROB children can remain in the transport after the local cache input was
// emptied. Discard completion must include that finite, producer-closed ingress.
func TestP10BDiscardQueuedIngress(t *testing.T) {
	e := sim.NewSerialEngine()
	dram := idealmemcontroller.MakeBuilder().WithEngine(e).WithNewStorage(4096).Build("Memory")
	c := NewBuilder().WithEngine(e).WithLowModuleFinder(&mem.SingleLowModuleFinder{LowModule: dram.GetPortByName("Top")}).Build("Cache")
	client := sim.NewLimitNumMsgPort(nil, 64, "Client")
	ctrl := sim.NewLimitNumMsgPort(nil, 4, "Control")
	top := sim.NewDirectConnection("Input", e, sim.GHz)
	top.PlugIn(client, 32)
	top.PlugIn(c.topPort, 32)
	low := sim.NewDirectConnection("MemoryLink", e, sim.GHz)
	low.PlugIn(c.bottomPort, 32)
	low.PlugIn(dram.GetPortByName("Top"), 32)
	control := sim.NewDirectConnection("ControlLink", e, sim.GHz)
	control.PlugIn(ctrl, 4)
	control.PlugIn(c.controlPort, 4)
	c.isPaused = true
	for i := 0; i < 12; i++ {
		req := mem.ReadReqBuilder{}.WithSrc(client).WithDst(c.topPort).WithPID(1).WithAddress(64).WithByteSize(4).Build()
		if client.Send(req) != nil {
			t.Fatal("enqueue actual transport")
		}
	}
	flush := cache.FlushReqBuilder{}.WithSrc(ctrl).WithDst(c.controlPort).DiscardInflight().PauseAfterFlushing().InvalidateAllCacheLines().Build()
	if c.controlPort.Recv(flush) != nil {
		t.Fatal("enqueue flush")
	}
	if err := e.Run(); err != nil {
		t.Fatal(err)
	}
	if rsp, ok := ctrl.Retrieve(e.CurrentTime()).(*cache.FlushRsp); !ok || rsp.RspTo != flush.ID {
		t.Fatal("missing flush ACK")
	}
	if !sim.DirectPortIdle(c.topPort) {
		t.Fatal("flush acknowledged with old ROB children still queued in incoming transport")
	}
	restart := cache.RestartReqBuilder{}.WithSrc(ctrl).WithDst(c.controlPort).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
	restart.RecvTime = restart.SendTime
	if c.controlPort.Recv(restart) != nil {
		t.Fatal("enqueue restart")
	}
	if err := e.Run(); err != nil {
		t.Fatal(err)
	}
	if _, ok := ctrl.Retrieve(e.CurrentTime()).(*cache.RestartRsp); !ok {
		t.Fatal("restart ACK")
	}
	if client.Peek() != nil || c.mshr.Query(1, 64) != nil || len(c.transactions) != 0 {
		t.Fatal("old discarded child resurrected after restart")
	}
}
