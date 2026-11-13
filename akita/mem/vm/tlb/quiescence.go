package tlb

import "github.com/sarchlab/akita/v3/sim"

// ReferencesIdle permits resident translations but no pending request/fill.
func (t *TLB) ReferencesIdle() bool {
	// L2 bottom is the native NoC, not a DirectConnection. Every accepted
	// translation has an MSHR parent until its matched response; responding
	// entries cover the later fanout. Unmatched stale replies cannot create a
	// physical access without a surviving AT parent (checked separately).
	return len(t.mshr.AllEntries()) == 0 && t.respondingMSHREntry == nil && sim.DirectPortIdle(t.topPort) && t.bottomPort.Peek() == nil
}
