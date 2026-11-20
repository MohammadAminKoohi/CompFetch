package writeback

import "github.com/sarchlab/akita/v3/sim"

// PhysicalIdle permits resident dirty lines: the subsequent native final flush
// must write those and wait for their actual DRAM acknowledgments before copy.
func (c *Cache) PhysicalIdle() bool {
	if len(c.inFlightTransactions) != 0 || len(c.evictingList) != 0 || !sim.DirectPortIdle(c.topPort) || !sim.DirectPortIdle(c.bottomPort) || !sim.BufferedSenderIdle(c.topSender) || !sim.BufferedSenderIdle(c.bottomSender) {
		return false
	}
	for _, b := range []sim.Buffer{c.dirStageBuffer, c.mshrStageBuffer, c.writeBufferBuffer} {
		if b.Size() != 0 {
			return false
		}
	}
	for _, bs := range [][]sim.Buffer{c.dirToBankBuffers, c.writeBufferToBankBuffers} {
		for _, b := range bs {
			if b.Size() != 0 {
				return false
			}
		}
	}
	for _, b := range c.bankStages {
		if b.inflightTransCount != 0 || b.postPipelineBuf.Size() != 0 {
			return false
		}
	}
	w := c.writeBuffer
	return len(w.pendingEvictions) == 0 && len(w.inflightEviction) == 0 && len(w.inflightFetch) == 0
}
