package tlb

import "github.com/sarchlab/akita/v3/mem/vm"

func (t *TLB) MigrationIsolationCold(m *vm.MigrationEpochs) bool {
	return m != nil && t.Epochs == m && !t.translationObserved
}

func (t *TLB) MigrationInvalidated() bool {
	return t.isPaused && len(t.mshr.AllEntries()) == 0 && t.respondingMSHREntry == nil
}
