package writethrough

import (
	"github.com/sarchlab/akita/v3/mem/cache"
	"github.com/sarchlab/akita/v3/mem/vm"
)

func (c *Cache) MigrationCleanCut() bool {
	return c.isPaused && c.PhysicalIdle() && c.controlStage.currFlushReq == nil && cache.DirectoryEmpty(c.directory)
}

func (c *Cache) MigrationSourceAbsent(pid vm.PID, base, bytes uint64, virtual bool) bool {
	if !cache.PageDataAbsent(c.directory, pid, base, bytes) {
		return false
	}
	if !virtual {
		for _, group := range [][]*transaction{c.transactions, c.postCoalesceTransactions} {
			for _, tr := range group {
				if tr.PID() == pid && cache.AddressInPage(tr.Address(), base, bytes) {
					return false
				}
			}
		}
	}
	return true
}
