package addresstranslator

import "github.com/sarchlab/akita/v3/sim"

// PhysicalIdle excludes cancelled virtual translations retained for CU retry.
func (t *AddressTranslator) PhysicalIdle() bool {
	return len(t.inflightReqToBottom) == 0 && sim.DirectPortIdle(t.bottomPort) && t.currentGL0InvReq == nil
}
