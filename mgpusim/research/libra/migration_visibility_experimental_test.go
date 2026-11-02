//go:build libra_moving_visibility_experimental

package libra

import "testing"

// A deliberately failing capability reproducer. Do not weaken it by changing
// Unified, bypassing the guard, or relabeling a stock migration trigger.
func TestP8RRequireUnifiedVisibility(t *testing.T) {
	x := p8New(t, "both")
	if _, err := x.p.DemandVisibility.RegisterPage(x.pid, uint64(x.u), true); err != nil {
		t.Fatalf("BLOCKED: genuine Tier-1 visibility service cannot admit a migration-eligible native page: %v; no epoch-bound grant/revoke/commit contract", err)
	}
}
