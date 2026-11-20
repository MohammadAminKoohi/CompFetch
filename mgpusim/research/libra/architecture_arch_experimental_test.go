//go:build libra_arch_experimental

package libra

import "testing"

// Intentionally failing future-capability assertions. Run explicitly and retain
// failures as NOT IMPLEMENTED/BLOCKED, never as passing architecture validation.
func TestArchitectureFutureGenuineFault(t *testing.T) {
	x := p7New(t, 2, false, "native", nil, nil)
	x.read(2, 0, x.addr, 0)
	x.finish(t)
	got := architectureCount(p7Records(t, x), "far_fault", "")
	if got != 1 {
		t.Fatalf("NOT IMPLEMENTED: global allocation exists and remote demand succeeds, but no GPU-local visibility/fault service: genuine_faults=%d want=1", got)
	}
}

func TestArchitectureFutureRepeatedMigration(t *testing.T) {
	x := p7New(t, 2, true, "native", nil, nil)
	for i, gpu := range []int{1, 2, 1, 2} {
		x.read(gpu, 0, x.addr, uint64(i*64))
	}
	x.finish(t)
	got := len(x.events(0, isMigration))
	if got != 3 {
		t.Fatalf("BLOCKED: repeated movement requires lifetime/rearming design; actual_migrations=%d want=3 final_owner=%d pinned=%v end_ns=%.0f", got, x.snapshot().Page.DeviceID, x.snapshot().Page.IsPinned, x.now())
	}
}
