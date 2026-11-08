package dram

import "github.com/sarchlab/akita/v3/sim"

// PhysicalIdle requires actual completion, not merely empty ingress.
func (c *MemController) PhysicalIdle() bool {
	return len(c.inflightTransactions) == 0 && sim.DirectPortIdle(c.topPort)
}
