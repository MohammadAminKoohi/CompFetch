package writeback

import (
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/akita/v3/tracing"
)

// Streaming misses never select a victim. Hits use the bank without LRU promotion.
func (ds *directoryStage) stream(now sim.VTimeInSec, t *transaction) bool {
	c := ds.cache
	if len(c.streaming) >= c.writeBuffer.maxInflightFetch {
		return false
	}
	var lower mem.AccessReq
	if r := t.read; r != nil {
		lower = mem.ReadReqBuilder{}.WithSrc(c.bottomPort).WithDst(c.lowModuleFinder.Find(r.Address)).
			WithSendTime(now).WithPID(r.PID).WithAddress(r.Address).WithByteSize(r.AccessByteSize).
			WithGLC(r.GLC).WithSLC(r.SLC).Build()
	} else {
		w := t.write
		lower = mem.WriteReqBuilder{}.WithSrc(c.bottomPort).WithDst(c.lowModuleFinder.Find(w.Address)).
			WithSendTime(now).WithPID(w.PID).WithAddress(w.Address).WithData(w.Data).WithDirtyMask(w.DirtyMask).
			WithGLC(w.GLC).WithSLC(w.SLC).Build()
	}
	if !c.bottomSender.CanSend(1) {
		return false
	}
	c.bottomSender.Send(lower)
	if c.streaming == nil {
		c.streaming = make(map[string]*transaction)
	}
	c.streaming[lower.Meta().ID] = t
	ds.buf.Pop()
	tracing.TraceReqInitiate(lower, c, tracing.MsgIDAtReceiver(t.accessReq(), c))
	return true
}

func (c *Cache) streamingLineBusy(pid vm.PID, addr uint64) bool {
	for _, t := range c.streaming {
		r := t.accessReq()
		line, _ := getCacheLineID(r.GetAddress(), c.log2BlockSize)
		if r.GetPID() == pid && line == addr {
			return true
		}
	}
	return false
}

func (c *Cache) finishStream(now sim.VTimeInSec, rsp mem.AccessRsp, t *transaction) bool {
	if !c.topSender.CanSend(1) {
		return false
	}
	if c.mshrStage.findTransaction(t) {
		var top sim.Msg
		if r, ok := rsp.(*mem.DataReadyRsp); ok {
			top = mem.DataReadyRspBuilder{}.WithSrc(c.topPort).WithDst(t.read.Src).
				WithSendTime(now).WithRspTo(t.read.ID).WithData(r.Data).Build()
		} else {
			top = mem.WriteDoneRspBuilder{}.WithSrc(c.topPort).WithDst(t.write.Src).
				WithSendTime(now).WithRspTo(t.write.ID).Build()
		}
		c.topSender.Send(top)
		c.mshrStage.removeTransaction(now, t)
		tracing.TraceReqComplete(t.accessReq(), c)
	}
	delete(c.streaming, rsp.GetRspTo())
	c.bottomPort.Retrieve(now)
	return true
}
