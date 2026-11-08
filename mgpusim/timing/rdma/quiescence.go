package rdma

import "github.com/sarchlab/akita/v3/sim"

// PhysicalRequestsIdle includes upstream local transport, not just transaction arrays.
// Requests on the remote network retain a tracked parent until their response.
func (c *Comp) PhysicalRequestsIdle() bool {
	return c.fullyDrained() && sim.DirectPortIdle(c.ToL1) && sim.DirectPortIdle(c.ToL2) && c.ToOutside.Peek() == nil
}
