//go:build libra_arch_experimental

package mmu

import "testing"

func TestArchitectureFutureGlobalAbsentResponse(t *testing.T) {
	if got := architectureMissingPagePanic(); got != nil {
		t.Fatalf("NOT IMPLEMENTED: missing global allocation needs a correlated explicit failure/placement service, not panic=%v", got)
	}
}
