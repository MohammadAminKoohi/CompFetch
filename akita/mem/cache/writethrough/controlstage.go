package writethrough

import (
	"log"
	"reflect"

	"github.com/sarchlab/akita/v3/mem/cache"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
)

type controlStage struct {
	ctrlPort     sim.Port
	transactions *[]*transaction
	directory    cache.Directory
	cache        *Cache
	coalescer    *coalescer
	bankStages   []*bankStage

	currFlushReq *cache.FlushReq
}

func (s *controlStage) Tick(now sim.VTimeInSec) bool {
	madeProgress := false

	madeProgress = s.processNewRequest(now) || madeProgress
	madeProgress = s.processCurrentFlush(now) || madeProgress

	return madeProgress
}

func (s *controlStage) processCurrentFlush(now sim.VTimeInSec) bool {
	if s.currFlushReq == nil {
		return false
	}
	if s.currFlushReq.PageScope != nil {
		return s.processPageFlush(now)
	}
	if s.currFlushReq.LocalInvalidatePAddr != 0 {
		base := s.currFlushReq.LocalInvalidatePAddr
		size := s.currFlushReq.LocalInvalidatePageBytes
		if size == 0 {
			size = 4096
		}
		if s.cache.dirBuf.Size() != 0 {
			return false
		}
		for _, bb := range s.cache.bankBufs {
			if bb.Size() != 0 {
				return false
			}
		}
		if s.cache.coalesceStage != nil {
			for _, tr := range s.cache.coalesceStage.toCoalesce {
				if cache.AddressInPage(tr.Address(), base, size) {
					return false
				}
			}
		}
		if s.cache.mshr != nil {
			for _, e := range s.cache.mshr.AllEntries() {
				if cache.AddressInPage(e.Address, base, size) {
					return false
				}
			}
		}
		for _, group := range [][]*transaction{s.cache.transactions, s.cache.postCoalesceTransactions} {
			for _, tr := range group {
				if cache.AddressInPage(tr.Address(), base, size) {
					return false
				}
			}
		}
		for _, set := range s.cache.directory.GetSets() {
			for _, b := range set.Blocks {
				if cache.AddressInPage(b.Tag, base, size) && (b.IsLocked || b.ReadCount != 0) {
					return false
				}
			}
		}
		match := func(msg sim.Msg) bool {
			r, ok := msg.(mem.AccessReq)
			return ok && cache.AddressInPage(r.GetAddress(), base, size)
		}
		if !sim.DirectPortMatchingIdle(s.cache.topPort, match) || !sim.DirectPortMatchingIdle(s.cache.bottomPort, match) {
			return false
		}
		rsp := cache.FlushRspBuilder{}.
			WithSendTime(now).
			WithSrc(s.ctrlPort).
			WithDst(s.currFlushReq.Src).
			WithRspTo(s.currFlushReq.ID).
			Build()
		if s.ctrlPort.Send(rsp) != nil {
			return false
		}
		for _, set := range s.cache.directory.GetSets() {
			for _, b := range set.Blocks {
				if cache.AddressInPage(b.Tag, base, size) {
					b.IsValid = false
				}
			}
		}
		s.currFlushReq = nil
		return true
	}

	if s.shouldWaitForInFlightTransactions() {
		return false
	}

	if s.currFlushReq.DiscardInflight && s.currFlushReq.PauseAfterFlushing {
		// Native shootdown has already closed the upstream CU/ROB producers.
		// Discard their old child requests in the transport too, before restart
		// can create MSHRs whose downstream translations have been discarded.
		s.flushPort(s.cache.topPort, now)
		if !sim.DirectPortIngressIdle(s.cache.topPort) {
			return true // wait on actual queued traffic, not a fixed delay
		}
	}

	rsp := cache.FlushRspBuilder{}.
		WithSendTime(now).
		WithSrc(s.ctrlPort).
		WithDst(s.currFlushReq.Src).
		WithRspTo(s.currFlushReq.ID).
		Build()
	err := s.ctrlPort.Send(rsp)
	if err != nil {
		return false
	}

	s.hardResetCache(now)
	s.currFlushReq = nil

	return true
}

func (s *controlStage) hardResetCache(now sim.VTimeInSec) {
	s.flushPort(s.cache.topPort, now)
	s.flushPort(s.cache.bottomPort, now)
	s.flushBuffer(s.cache.dirBuf)
	for _, bankBuf := range s.cache.bankBufs {
		s.flushBuffer(bankBuf)
	}

	s.directory.Reset()
	s.cache.directoryStage.Reset()
	s.cache.mshr.Reset()
	s.cache.coalesceStage.Reset()
	for _, bankStage := range s.cache.bankStages {
		bankStage.Reset()
	}

	s.cache.transactions = nil
	s.cache.postCoalesceTransactions = nil

	if s.currFlushReq.PauseAfterFlushing {
		s.cache.isPaused = true
	}
}

func (s *controlStage) flushPort(port sim.Port, now sim.VTimeInSec) {
	for port.Peek() != nil {
		port.Retrieve(now)
	}
}

func (s *controlStage) flushBuffer(buffer sim.Buffer) {
	for buffer.Pop() != nil {
	}
}

func (s *controlStage) processNewRequest(now sim.VTimeInSec) bool {
	req := s.ctrlPort.Peek()
	if req == nil {
		return false
	}

	switch req := req.(type) {
	case *cache.FlushReq:
		return s.startCacheFlush(now, req)
	case *cache.RestartReq:
		return s.doCacheRestart(now, req)
	default:
		log.Panicf("cannot handle request of type %s ",
			reflect.TypeOf(req))
	}
	panic("never")
}

func (s *controlStage) startCacheFlush(
	now sim.VTimeInSec,
	req *cache.FlushReq,
) bool {
	if s.currFlushReq != nil {
		return false
	}

	s.currFlushReq = req
	s.ctrlPort.Retrieve(now)

	return true
}

func (s *controlStage) doCacheRestart(now sim.VTimeInSec, req *cache.RestartReq) bool {
	if req.Correlate {
		return s.correlatedCacheRestart(now, req)
	}
	s.cache.isPaused = false

	s.ctrlPort.Retrieve(now)

	for s.cache.topPort.Peek() != nil {
		s.cache.topPort.Retrieve(now)
	}

	for s.cache.bottomPort.Peek() != nil {
		s.cache.bottomPort.Retrieve(now)
	}

	rsp := cache.RestartRspBuilder{}.
		WithSendTime(now).
		WithSrc(s.ctrlPort).
		WithDst(req.Src).
		Build()

	err := s.ctrlPort.Send(rsp)
	if err != nil {
		log.Panic("Unable to send restart rsp")
	}

	return true
}

func (s *controlStage) shouldWaitForInFlightTransactions() bool {
	return !s.currFlushReq.DiscardInflight && len(s.cache.transactions) != 0
}

// Correlated control retains admission under ACK-port backpressure. The normal
// unblocked restart uses the original cache/port reset and no added latency.
func (s *controlStage) correlatedCacheRestart(now sim.VTimeInSec, req *cache.RestartReq) bool {
	rsp := cache.RestartRspBuilder{}.WithSendTime(now).WithSrc(s.ctrlPort).WithDst(req.Src).WithRspTo(req.ID).Build()
	if s.ctrlPort.Send(rsp) != nil {
		return false
	}
	s.cache.isPaused = false
	s.ctrlPort.Retrieve(now)
	for s.cache.topPort.Peek() != nil {
		s.cache.topPort.Retrieve(now)
	}
	for s.cache.bottomPort.Peek() != nil {
		s.cache.bottomPort.Retrieve(now)
	}
	return true
}
