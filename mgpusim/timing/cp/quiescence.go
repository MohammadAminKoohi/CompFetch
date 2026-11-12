package cp

import (
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

func (p *CommandProcessor) MigrationProducerClosed(k vm.MigrationToken) bool {
	return p.producerClosed && p.epochToken != nil && *p.epochToken == k && len(p.epochExpected) == 0 && p.epochParents["closure"] != nil && p.epochParents["shootdown"] != nil
}

// PhysicalIdle includes host DMA requests already admitted before global closure.
func (d *DMAEngine) PhysicalIdle() bool {
	return d.processingReq == nil && len(d.pendingReqs) == 0 && len(d.toSendToMem) == 0 && sim.DirectPortIdle(d.ToMem) && sim.DirectPortIdle(d.ToCP)
}

// HostMemoryIdle covers commands queued in CP before reaching the DMA engine.
// Native migration does not admit new host commands until the epoch finishes.
func (p *CommandProcessor) HostMemoryIdle() bool {
	return len(p.bottomMemCopyH2DReqIDToTopReqMap) == 0 && len(p.bottomMemCopyD2HReqIDToTopReqMap) == 0 && sim.BufferedSenderIdle(p.toDMASender)
}
