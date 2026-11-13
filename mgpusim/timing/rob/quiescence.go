package rob

import "github.com/sarchlab/akita/v3/sim"

func (b *ReorderBuffer) ReferencesIdle() bool {
	return b.transactions.Len() == 0 && len(b.toBottomReqIDToTransactionTable) == 0 && sim.DirectPortIdle(b.topPort) && sim.DirectPortIdle(b.bottomPort)
}
