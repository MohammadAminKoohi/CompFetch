package writethrough

import (
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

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

// Physical caches retain every accepted target parent through its response;
// bank locks also cover a fetched fill after its MSHR leaves the table.
func (c *Cache) PagePhysicalIdle(k vm.MigrationToken) bool {
	for _, group := range [][]*transaction{c.transactions, c.postCoalesceTransactions} {
		for _, tr := range group {
			if tr.PID() == 0 && k.OverlapsSource(tr.Address(), 1<<c.log2BlockSize) {
				return false
			}
		}
	}
	for _, set := range c.directory.GetSets() {
		for _, b := range set.Blocks {
			if b.PID == 0 && k.OverlapsSource(b.Tag, 1<<c.log2BlockSize) && (b.IsLocked || b.ReadCount != 0) {
				return false
			}
		}
	}
	match := func(msg sim.Msg) bool {
		r, ok := msg.(mem.AccessReq)
		return ok && k.OverlapsSource(r.GetAddress(), r.GetByteSize())
	}
	return sim.DirectPortMatchingIdle(c.topPort, match) && sim.DirectPortMatchingIdle(c.bottomPort, match)
}
