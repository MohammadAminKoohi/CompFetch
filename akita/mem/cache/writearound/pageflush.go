package writearound

import (
	"fmt"

	"github.com/sarchlab/akita/v3/mem/cache"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

func (c *Cache) BindPageMigration(m *vm.MigrationEpochs) error {
	if m == nil || m.Active() != nil || c.pageEpochs != nil || c.isPaused || !c.PhysicalIdle() {
		return fmt.Errorf("page cache binding requires cold native cache")
	}
	c.pageEpochs = m
	return nil
}

func (c *Cache) PageFenceBound(m *vm.MigrationEpochs) bool {
	return m != nil && c.pageEpochs == m
}

func (s *controlStage) processPageFlush(now sim.VTimeInSec) bool {
	q := s.currFlushReq
	k := q.PageScope
	valid := s.cache.pageEpochs != nil && k.Validate() == nil && !q.DiscardInflight && !q.PauseAfterFlushing && !q.InvalidateAllCachelines && !s.cache.isPaused
	if valid {
		a := s.cache.pageEpochs.ActiveForToken(*k)
		valid = a != nil && a.Token == *k && a.Stage == "drained"
	}
	r := cache.FlushRspBuilder{}.WithSrc(s.ctrlPort).WithDst(q.Src).WithRspTo(q.ID).WithSendTime(now).Build()
	if !valid {
		r.Failure = "invalid_page_scope"
	} else {
		if !s.cache.PagePhysicalIdle(*k) {
			return false
		}
		for _, set := range s.directory.GetSets() {
			for _, b := range set.Blocks {
				if b.PID == 0 && k.OverlapsSource(b.Tag, 1<<s.cache.log2BlockSize) && b.IsDirty {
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
				if b.PID == 0 && k.OverlapsSource(b.Tag, 1<<s.cache.log2BlockSize) {
					b.IsValid = false
				}
			}
		}
	}
	s.currFlushReq = nil
	return true
}
