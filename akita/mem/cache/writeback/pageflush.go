package writeback

import (
	"fmt"

	"github.com/sarchlab/akita/v3/mem/cache"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/akita/v3/tracing"
)

// BindPageMigration binds only this cache's selective-control identity checks.
// It does not enable a page-selective native migration protocol.
func (c *Cache) BindPageMigration(m *vm.MigrationEpochs) error {
	if m == nil || c.pageEpochs != nil || m.Active() != nil || c.state != cacheStateRunning || !c.PhysicalIdle() {
		return fmt.Errorf("selective cache binding requires cold native cache")
	}
	c.pageEpochs = m
	return nil
}

func (c *Cache) PageFenceBound(m *vm.MigrationEpochs) bool {
	return m != nil && c.pageEpochs == m
}

func (c *Cache) validPageScope(k *vm.MigrationToken) bool {
	if k == nil || k.Validate() != nil || c.pageEpochs == nil {
		return false
	}
	a := c.pageEpochs.ActiveForToken(*k)
	return a != nil && a.Token == *k && a.Stage == "drained"
}

func pageOverlap(address, size uint64, k vm.MigrationToken) bool {
	return k.OverlapsSource(address, size)
}

func (c *Cache) PagePhysicalIdle(k vm.MigrationToken) bool {
	if !c.PageTransactionsIdle(k) {
		return false
	}
	for _, set := range c.directory.GetSets() {
		for _, b := range set.Blocks {
			if b.PID == 0 && k.OverlapsSource(b.Tag, 1<<c.log2BlockSize) && (b.IsLocked || b.ReadCount != 0) {
				return false
			}
		}
	}
	return true
}

// PageTransactionsIdle includes B's A-victim/fetch descendants, not just the
// original demand's address. Dirty residents are handled by the final flush.
func (c *Cache) PageTransactionsIdle(k vm.MigrationToken) bool {
	for _, group := range [][]*transaction{c.inFlightTransactions, c.writeBuffer.pendingEvictions, c.writeBuffer.inflightEviction, c.writeBuffer.inflightFetch, c.flusher.pageEvictions} {
		for _, tr := range group {
			if req := tr.accessReq(); req != nil && pageOverlap(req.GetAddress(), req.GetByteSize(), k) {
				return false
			}
			if tr.victim != nil && pageOverlap(tr.evictingAddr, 1<<c.log2BlockSize, k) || tr.mshrEntry != nil && pageOverlap(tr.fetchAddress, 1<<c.log2BlockSize, k) {
				return false
			}
		}
	}
	for address := range c.evictingList {
		if pageOverlap(address, 1<<c.log2BlockSize, k) {
			return false
		}
	}
	match := func(msg sim.Msg) bool {
		req, ok := msg.(mem.AccessReq)
		return ok && pageOverlap(req.GetAddress(), req.GetByteSize(), k)
	}
	// An addressless incoming response still has a tracked fetch/eviction
	// parent above until parsing. Outgoing replies cannot initiate another
	// physical operation here; their receiver retains its original parent.
	return sim.DirectPortMatchingIdle(c.topPort, match) && sim.DirectPortMatchingIdle(c.bottomPort, match)
}

func (f *flusher) startPageFlush(now sim.VTimeInSec, req *cache.FlushReq) bool {
	if !f.cache.validPageScope(req.PageScope) || req.DiscardInflight || req.PauseAfterFlushing || req.InvalidateAllCachelines {
		if !f.cache.controlPortSender.CanSend(1) {
			return false
		}
		r := cache.FlushRspBuilder{}.WithSendTime(now).WithSrc(f.cache.controlPort).WithDst(req.Src).WithRspTo(req.ID).Build()
		r.Failure = "invalid_page_scope"
		f.cache.controlPortSender.Send(r)
		f.cache.controlPort.Retrieve(now)
		return true
	}
	f.processingFlush = req
	f.pagePrepared = false
	f.cache.controlPort.Retrieve(now)
	tracing.TraceReqReceive(req, f.cache)
	return true
}

func (f *flusher) processPageFlush(now sim.VTimeInSec) bool {
	q := f.processingFlush
	isLocal := q.PageScope == nil && q.LocalInvalidatePAddr != 0
	var scope vm.MigrationToken
	if isLocal {
		size := q.LocalInvalidatePageBytes
		if size == 0 {
			size = 4096
		}
		scope = vm.MigrationToken{SourcePA: q.LocalInvalidatePAddr, PageBytes: size}
	} else {
		if !f.cache.validPageScope(q.PageScope) {
			// A failed/changed epoch cannot earn an isolation ACK. Accepted writes
			// keep running in the normal pipeline; no descendant is removed.
			return false
		}
		scope = *q.PageScope
	}
	if !f.pagePrepared {
		if !f.cache.PageTransactionsIdle(scope) {
			return false
		}
		for _, set := range f.cache.directory.GetSets() {
			for _, block := range set.Blocks {
				if block.PID == 0 && pageOverlap(block.Tag, 1<<f.cache.log2BlockSize, scope) && (block.IsLocked || block.ReadCount != 0) {
					return false
				}
			}
		}
		for _, set := range f.cache.directory.GetSets() {
			for _, block := range set.Blocks {
				if block.PID != 0 || !pageOverlap(block.Tag, 1<<f.cache.log2BlockSize, scope) {
					continue
				}
				if block.IsValid && block.IsDirty {
					block.IsLocked = true
					f.blockToEvict = append(f.blockToEvict, block)
				} else {
					block.IsValid = false
				}
			}
		}
		f.pagePrepared = true
		return true
	}
	if len(f.blockToEvict) > 0 {
		return f.processFlush(now)
	}
	if len(f.pageEvictions) != 0 || !f.cache.PageTransactionsIdle(scope) || (!isLocal && !cache.PageDataAbsent(f.cache.directory, 0, scope.SourcePA, scope.PageBytes)) || !f.cache.controlPortSender.CanSend(1) {
		return false
	}
	r := cache.FlushRspBuilder{}.WithSendTime(now).WithSrc(f.cache.controlPort).WithDst(q.Src).WithRspTo(q.ID).Build()
	if !isLocal {
		k := *q.PageScope
		r.PageScope = &k
	}
	f.cache.controlPortSender.Send(r)
	tracing.TraceReqComplete(q, f.cache)
	f.processingFlush = nil
	f.pagePrepared = false
	return true
}

func (f *flusher) finishPageEviction(tr *transaction) {
	if tr.flush != nil && tr.flush.LocalInvalidatePAddr != 0 && tr.block != nil {
		tr.block.IsValid, tr.block.IsDirty, tr.block.IsLocked = false, false, false
		tr.block.DirtyMask = nil
	}
	for i, pending := range f.pageEvictions {
		if pending == tr {
			f.pageEvictions = append(f.pageEvictions[:i], f.pageEvictions[i+1:]...)
			return
		}
	}
	panic("selective eviction ACK has no live parent")
}
