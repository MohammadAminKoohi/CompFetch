package rdma

import (
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

// PhysicalRequestsIdle includes upstream local transport, not just transaction arrays.
// Requests on the remote network retain a tracked parent until their response.
func (c *Comp) PhysicalRequestsIdle() bool {
	return c.fullyDrained() && sim.DirectPortIdle(c.ToL1) && sim.DirectPortIdle(c.ToL2) && c.ToOutside.Peek() == nil
}

func (c *Comp) PagePhysicalIdle(k vm.MigrationToken) bool {
	match := func(msg sim.Msg) bool {
		r, ok := msg.(mem.AccessReq)
		return ok && k.OverlapsSource(r.GetAddress(), r.GetByteSize())
	}
	for _, group := range [][]transaction{c.transactionsFromInside, c.transactionsFromOutside} {
		for _, tr := range group {
			// Each network send retains its original physical parent until the
			// matched response. A receiver-empty snapshot cannot hide it.
			if match(tr.fromInside) || match(tr.fromOutside) || match(tr.toInside) || match(tr.toOutside) {
				return false
			}
		}
	}
	return sim.DirectPortMatchingIdle(c.ToL1, match) && sim.DirectPortMatchingIdle(c.ToL2, match) && sim.PortMessagesIdle(c.ToOutside, match)
}
