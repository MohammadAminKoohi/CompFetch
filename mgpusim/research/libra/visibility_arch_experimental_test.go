//go:build libra_arch_experimental

package libra

import "testing"

func TestP7B1FuturePaperFarFault(t *testing.T) {
	x := visibilityFixture(t, 2, false, nil)
	x.read(2, 0, x.addr, 0)
	r := visibilityAssert(t, x, 1, 1, 1)
	if architectureCount(r, "far_fault", "") != 1 {
		t.Fatal("NOT IMPLEMENTED: actual Tier1 visibility_fault is not a paper-equivalent GMMU/UVM far_fault; do not relabel it")
	}
}

func TestP7B1FutureCPUFirstTouch(t *testing.T) {
	f := newFixture(t, true)
	if f.snapshot().Page.DeviceID != 0 {
		t.Fatal("BLOCKED: unified allocator remains GPU1-resident, not CPU first touch; no host backing architecture implemented")
	}
}
