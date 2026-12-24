package writethrough

import (
	"github.com/sarchlab/akita/v3/mem/cache"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

func (c *Cache) PageFenceBound(m *vm.MigrationEpochs) bool {
	return m != nil && c.pageEpochs == m
}

// A virtual MSHR can retain a purely logical miss parked at its downstream AT.
// That is distinct from an accepted physical reference or an old response/fill.
// The own-AT check and exact response-parent IDs close the handoff between them.
func (c *Cache) PageVirtualIdle(k vm.MigrationToken) bool {
	at, ok := c.lowModuleFinder.Find(k.VAddr).Component().(interface{ PagePhysicalIdle(vm.MigrationToken) bool })
	if !ok || !at.PagePhysicalIdle(k) {
		return false
	}
	ids := map[string]bool{}
	for _, tr := range c.postCoalesceTransactions {
		if tr.PID() != k.PID || tr.Address() < k.VAddr || tr.Address()-k.VAddr >= k.PageBytes {
			continue
		}
		if tr.readToBottom != nil {
			ids[tr.readToBottom.ID] = true
		}
		if tr.writeToBottom != nil {
			ids[tr.writeToBottom.ID] = true
		}
	}
	for _, set := range c.directory.GetSets() {
		for _, b := range set.Blocks {
			if b.PID != k.PID || b.Tag < k.VAddr || b.Tag-k.VAddr >= k.PageBytes {
				continue
			}
			if b.ReadCount != 0 || b.IsLocked && c.mshr.Query(k.PID, b.Tag) == nil {
				return false // old hit or acknowledged fetch still in the bank
			}
		}
	}
	return sim.DirectPortMatchingIdle(c.bottomPort, func(msg sim.Msg) bool {
		r, ok := msg.(mem.AccessRsp)
		return ok && ids[r.GetRspTo()]
	})
}

func (s *controlStage) processPageFlush(now sim.VTimeInSec) bool {
	q := s.currFlushReq
	k := q.PageScope
	c := s.cache
	valid := c.pageEpochs != nil && k.Validate() == nil && !q.DiscardInflight && !q.PauseAfterFlushing && !q.InvalidateAllCachelines && !c.isPaused
	if valid {
		a := c.pageEpochs.ActiveForToken(*k)
		valid = a != nil && a.Token == *k && a.Stage == "drained"
	}
	r := cache.FlushRspBuilder{}.WithSrc(s.ctrlPort).WithDst(q.Src).WithRspTo(q.ID).WithSendTime(now).Build()
	pid, base := vm.PID(0), k.SourcePA
	if c.pageVirtual {
		pid, base = k.PID, k.VAddr
	}
	if !valid {
		r.Failure = "invalid_page_scope"
	} else {
		if c.pageVirtual && !c.PageVirtualIdle(*k) || !c.pageVirtual && !c.PagePhysicalIdle(*k) {
			return false
		}
		for _, set := range s.directory.GetSets() {
			for _, b := range set.Blocks {
				if b.PID == pid && cache.AddressInPage(b.Tag, base, k.PageBytes) && b.IsDirty {
					r.Failure = "dirty_non_writeback_cache"
				}
			}
		}
		copy := *k
		r.PageScope = &copy
	}
	if s.ctrlPort.Send(r) != nil {
		return false
	}
	if r.Failure == "" {
		for _, set := range s.directory.GetSets() {
			for _, b := range set.Blocks {
				if b.PID == pid && cache.AddressInPage(b.Tag, base, k.PageBytes) {
					b.IsValid = false
				}
			}
		}
	}
	s.currFlushReq = nil
	return true
}
