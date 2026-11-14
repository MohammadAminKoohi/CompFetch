package addresstranslator

import (
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

// PhysicalIdle excludes cancelled virtual translations retained for CU retry.
func (t *AddressTranslator) PhysicalIdle() bool {
	return len(t.inflightReqToBottom) == 0 && sim.DirectPortIdle(t.bottomPort) && t.currentGL0InvReq == nil
}

// ReferencesIdle also excludes virtual requests and delayed translations. An
// ordinary cache reset has no CU shadow/replay contract to discard those.
func (t *AddressTranslator) ReferencesIdle() bool {
	return t.PhysicalIdle() && len(t.transactions) == 0 && sim.DirectPortIdle(t.topPort) && sim.DirectPortIdle(t.translationPort)
}

func (t *AddressTranslator) PagePhysicalIdle(k vm.MigrationToken) bool {
	if !t.MigrationSourceAbsent(t.migrationFence, k) {
		return false
	}
	return sim.DirectPortMatchingIdle(t.bottomPort, func(msg sim.Msg) bool {
		q, ok := msg.(mem.AccessReq)
		return ok && k.OverlapsSource(q.GetAddress(), q.GetByteSize())
	})
}
