package writeback

import (
	"github.com/sarchlab/akita/v3/mem/cache"
	"github.com/sarchlab/akita/v3/mem/vm"
)

func (c *Cache) MigrationCleanCut() bool {
	return c.state == cacheStatePaused && c.PhysicalIdle() && c.flusher.processingFlush == nil && cache.DirectoryEmpty(c.directory)
}

func (c *Cache) MigrationSourceAbsent(pid vm.PID, base, bytes uint64, virtual bool) bool {
	if virtual || !cache.PageDataAbsent(c.directory, pid, base, bytes) {
		return false
	}
	match := func(t *transaction) bool {
		return t.accessReq() != nil && t.accessReq().GetPID() == pid && cache.AddressInPage(t.accessReq().GetAddress(), base, bytes) ||
			cache.AddressInPage(t.evictingAddr, base, bytes) || cache.AddressInPage(t.fetchAddress, base, bytes)
	}
	for _, group := range [][]*transaction{c.inFlightTransactions, c.writeBuffer.pendingEvictions, c.writeBuffer.inflightEviction, c.writeBuffer.inflightFetch} {
		for _, tr := range group {
			if match(tr) {
				return false
			}
		}
	}
	return true
}
