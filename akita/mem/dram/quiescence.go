package dram

import (
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

// PhysicalIdle requires actual completion, not merely empty ingress.
func (c *MemController) PhysicalIdle() bool {
	return len(c.inflightTransactions) == 0 && sim.DirectPortIdle(c.topPort)
}

func (c *MemController) PagePhysicalIdle(k vm.MigrationToken) bool {
	for _, tr := range c.inflightTransactions {
		if k.OverlapsSource(tr.GlobalAddress(), tr.AccessByteSize()) {
			return false
		}
	}
	return sim.DirectPortMatchingIdle(c.topPort, func(msg sim.Msg) bool {
		r, ok := msg.(mem.AccessReq)
		return ok && k.OverlapsSource(r.GetAddress(), r.GetByteSize())
	})
}
