package cp

import (
	"github.com/sarchlab/akita/v3/mem/cache"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/protocol"
	"github.com/sarchlab/mgpusim/v3/timing/rdma"
)

// Page controls use existing correlated child joins, without CU/ROB pause,
// pipeline discard, global directory reset or RDMA receiver suspension.
func (p *CommandProcessor) processPageControl(now sim.VTimeInSec, q *protocol.ShootDownCommand) bool {
	if p.shootDownInProcess || p.currFlushRequest != nil {
		return false
	}
	stage := "page_flush"
	if q.ProducerClosure {
		stage = "page_close"
	}
	if !p.beginEpochCommand(now, stage, q) {
		return true
	}
	p.currShootdownRequest = q
	p.shootDownInProcess = true
	k := *q.Migration
	vaddrs := k.BatchVAddrs()
	if q.ProducerClosure {
		for _, port := range p.TLBs {
			r := tlb.FlushReqBuilder{}.WithSrc(p.ToTLBs).WithDst(port).WithSendTime(now).WithPID(k.PID).WithVAddrs(vaddrs).Build()
			v := k
			r.PageScope = &v
			p.trackEpochControl(r)
			p.toTLBsSender.Send(r)
			p.numTLBAck++
		}
	} else {
		for _, group := range [][]sim.Port{p.L1VCaches, p.L1SCaches, p.L1ICaches, p.L2Caches} {
			for _, port := range group {
				r := cache.FlushReqBuilder{}.WithSrc(p.ToCaches).WithDst(port).WithSendTime(now).Build()
				v := k
				r.PageScope = &v
				p.trackEpochControl(r)
				p.toCachesSender.Send(r)
				p.numCacheACK++
			}
		}
	}
	p.ToDriver.Retrieve(now)
	return true
}

// ProcessLocalPoolFlush executes a single-GPU local CP -> TLB + L1/L2 page
// flush for an on-die local pool frame swap with 0 PCIe/RDMA messages.
func (p *CommandProcessor) ProcessLocalPoolFlush(now sim.VTimeInSec, q *protocol.LocalPoolFlushReq) bool {
	if p.shootDownInProcess || p.currFlushRequest != nil || q == nil || len(q.VAddr) == 0 {
		return false
	}
	// Issue local TLB + L1/L2 invalidations directly (0 RDMA/PCIe messages).
	for _, port := range p.TLBs {
		r := tlb.FlushReqBuilder{}.WithSrc(p.ToTLBs).WithDst(port).WithSendTime(now).WithPID(q.PID).WithVAddrs(q.VAddr).Build()
		r.Correlate = true
		p.toTLBsSender.Send(r)
		p.numTLBAck++
	}
	for _, group := range [][]sim.Port{p.L1VCaches, p.L1SCaches, p.L1ICaches, p.L2Caches} {
		for _, port := range group {
			r := cache.FlushReqBuilder{}.WithSrc(p.ToCaches).WithDst(port).WithSendTime(now).Build()
			r.InvalidateAllCachelines = false
			p.toCachesSender.Send(r)
			p.numCacheACK++
		}
	}
	p.ToDriver.Retrieve(now)
	return true
}

// FinishLocalPoolFlush sends a LocalPoolFlushRsp back to the driver once the
// single-GPU local TLB+L1/L2 flush completes (0 PCIe/RDMA messages).
func (p *CommandProcessor) FinishLocalPoolFlush(now sim.VTimeInSec, req *protocol.LocalPoolFlushReq, failure string) bool {
	if !p.toDriverSender.CanSend(1) {
		return false
	}
	rsp := protocol.NewLocalPoolFlushRsp(now, p.ToDriver, p.Driver, req)
	rsp.Failure = failure
	p.toDriverSender.Send(rsp)
	return true
}
func (p *CommandProcessor) pageControlDone(now sim.VTimeInSec, stage string) {
	r := protocol.NewShootdownCompleteRsp(now, p.ToDriver, p.Driver)
	p.epochReply(stage, r)
	r.ProducerClosure = stage == "page_close"
	p.toDriverSender.Send(r)
	p.shootDownInProcess = false
	p.currShootdownRequest = nil
}
func (p *CommandProcessor) processPageTLBRsp(now sim.VTimeInSec, r *tlb.FlushRsp) bool {
	if ok, blocked := p.acceptEpochACK(now, "page_tlb", r, p.ToTLBs); !ok {
		return !blocked
	}
	p.ToTLBs.Retrieve(now)
	p.numTLBAck--
	if p.numTLBAck == 0 {
		p.pageControlDone(now, "page_close")
	}
	return true
}
func (p *CommandProcessor) processPageCacheRsp(now sim.VTimeInSec, r *cache.FlushRsp) bool {
	if ok, blocked := p.acceptEpochACK(now, "page_cache", r, p.ToCaches); !ok {
		return !blocked
	}
	p.ToCaches.Retrieve(now)
	p.numCacheACK--
	if p.numCacheACK == 0 {
		p.pageControlDone(now, "page_flush")
	}
	return true
}
func (p *CommandProcessor) processPageDrain(now sim.VTimeInSec, q *protocol.RDMADrainCmdFromDriver) bool {
	if !p.beginEpochCommand(now, "page_drain", q) {
		return true
	}
	r := rdma.DrainReqBuilder{}.WithSrc(p.ToRDMA).WithDst(p.RDMA).WithSendTime(now).Build()
	r.PageSelective = true
	r.DrainAccepted = true
	p.trackEpochControl(r)
	p.toRDMASender.Send(r)
	p.ToDriver.Retrieve(now)
	return true
}
func (p *CommandProcessor) processPageDrainRsp(now sim.VTimeInSec, r *rdma.DrainRsp) bool {
	if ok, blocked := p.acceptEpochACK(now, "page_drain", r, p.ToRDMA); !ok {
		return !blocked
	}
	q := protocol.NewRDMADrainRspToDriver(now, p.ToDriver, p.Driver)
	p.epochReply("page_drain", q)
	p.toDriverSender.Send(q)
	p.ToRDMA.Retrieve(now)
	return true
}

// This proves real control child joins for the same epoch, not global idleness.
func (p *CommandProcessor) PageControlsComplete(k vm.MigrationToken) bool {
	if p.epochToken == nil || *p.epochToken != k || p.shootDownInProcess {
		return false
	}
	for _, stage := range []string{"page_close", "page_drain", "page_flush"} {
		if p.epochParents[stage] == nil {
			return false
		}
	}
	for _, v := range p.epochExpected {
		if v.kind == "page_tlb" || v.kind == "page_cache" || v.kind == "page_drain" {
			return false
		}
	}
	return true
}
