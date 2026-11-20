package cu

import (
	"fmt"
	"github.com/sarchlab/akita/v3/pipelining"
	"github.com/sarchlab/akita/v3/sim"
)

// DMAProducerIdle is natural completion, not the migration shadow/pause ACK.
// A wavefront doing arithmetic may produce a later memory access and is busy.
func (c *ComputeUnit) DMAProducerIdle() bool { return c.DMAProducerBlocker() == "" }
func (c *ComputeUnit) DMAProducerBlocker() string {
	for _, p := range c.WfPools {
		if len(p.wfs) != 0 {
			return "wavefront"
		}
	}
	if len(c.InFlightInstFetch)+len(c.InFlightScalarMemAccess)+len(c.InFlightVectorMemAccess)+len(c.shadowInFlightInstFetch)+len(c.shadowInFlightScalarMemAccess)+len(c.shadowInFlightVectorMemAccess) != 0 || c.toSendToCP != nil || c.isFlushing || c.isSendingOutShadowBufferReqs {
		return "CU requests"
	}
	for _, u := range []SubComponent{c.BranchUnit, c.VectorMemDecoder, c.VectorMemUnit, c.ScalarDecoder, c.VectorDecoder, c.LDSDecoder, c.ScalarUnit, c.LDSUnit} {
		// DecodeUnit.decoded may remain true after forwarding the wavefront;
		// only toDecode is queued work. Do not confuse a stale status bit with
		// a live producer or change the execution unit's existing behavior.
		if d, ok := u.(*DecodeUnit); ok {
			if d.toDecode != nil {
				return "decode"
			}
			continue
		}
		if v, ok := u.(*VectorMemoryUnit); ok {
			if !pipelining.Empty(v.instructionPipeline) || !pipelining.Empty(v.transactionPipeline) || len(v.transactionsWaiting) != 0 || v.postInstructionPipelineBuffer.Size() != 0 || v.postTransactionPipelineBuffer.Size() != 0 {
				return "vector pipeline"
			}
			continue
		}
		if u != nil && !u.IsIdle() {
			return fmt.Sprintf("unit %T", u)
		}
	}
	for _, u := range c.SIMDUnit {
		if !u.IsIdle() {
			return "SIMD"
		}
	}
	for _, p := range []sim.Port{c.ToInstMem, c.ToScalarMem, c.ToVectorMem, c.ToACE, c.ToCP} {
		if !sim.DirectPortIdle(p) {
			return "port " + p.Name()
		}
	}
	return ""
}
