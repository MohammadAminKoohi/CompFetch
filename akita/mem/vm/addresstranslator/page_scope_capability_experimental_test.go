//go:build libra_page_scope_experimental

package addresstranslator

import (
	"github.com/sarchlab/akita/v3/mem/vm"
	"testing"
)

// Explicit unmet capability, not part of the passing global-protocol gate.
// Run with the tag and report FAIL/BLOCKED until an actual AT fence exists.
func TestP9CRequireEpochFenceBeforePhysicalSend(t *testing.T) {
	for _, write := range []bool{false, true} {
		t.Run(map[bool]string{false: "read", true: "write"}[write], func(t *testing.T) {
			if q := p9cDelayedTranslation(t, write, func(a *AddressTranslator, m *vm.MigrationEpochs) {
				if err := a.BindMigrationFence(m); err != nil {
					t.Fatal(err)
				}
			}); q != nil {
				t.Fatal("BLOCKED: correlated old mapping crossed the physical-send boundary during active migration; no page-scoped AT fence")
			}
		})
	}
}
