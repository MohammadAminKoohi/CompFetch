package writethrough

import "github.com/sarchlab/akita/v3/sim"

// PhysicalIdle includes accepted transactions and queued local-link traffic.
func (c *Cache) PhysicalIdle() bool {
	if len(c.transactions) != 0 || len(c.postCoalesceTransactions) != 0 || c.dirBuf.Size() != 0 || !sim.DirectPortIdle(c.topPort) || !sim.DirectPortIdle(c.bottomPort) {
		return false
	}
	for _, b := range c.bankBufs {
		if b.Size() != 0 {
			return false
		}
	}
	return true
}
