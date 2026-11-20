package cu

import (
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/timing/wavefront"
)

// FlatAccessFlags preserves the instruction cache-policy qualifiers at the CU
// memory-message boundary. It does not itself implement a new cache policy.
type FlatAccessFlags struct{ GLC, SLC bool }

var HookPosVectorCoalesced = &sim.HookPos{Name: "VectorCoalesced"}

// VectorCoalesced records admitted transactions, once per dynamic instruction.
// Observers must consume this synchronously; wavefront/scratchpad state changes.
type VectorCoalesced struct {
	Time         sim.VTimeInSec
	Wavefront    *wavefront.Wavefront
	Transactions []VectorMemAccessInfo
}

func (u *VectorMemoryUnit) traceCoalesced(now sim.VTimeInSec, wf *wavefront.Wavefront, transactions []VectorMemAccessInfo) {
	if u.cu.NumHooks() == 0 {
		return
	}
	u.cu.InvokeHook(sim.HookCtx{Domain: u.cu, Pos: HookPosVectorCoalesced, Item: VectorCoalesced{now, wf, transactions}})
}
