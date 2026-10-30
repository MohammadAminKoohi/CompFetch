package internal

import "testing"

// This proves a pre-existing bookkeeping limitation, not correct multi-process
// freeing. It uses an isolated bounded allocator and never changes production.
func TestArchitectureAllocatorPIDCollisionDiagnostic(t *testing.T) {
	a, pt := repairAllocator(AllocatorTypeDefault, 2)
	va1 := a.Allocate(1, 4096, 1)
	va2 := a.Allocate(2, 4096, 1)
	p1, ok1 := pt.Find(1, va1)
	p2, ok2 := pt.Find(2, va2)
	if va1 != va2 || !ok1 || !ok2 || p1.PAddr == p2.PAddr {
		t.Fatal("fixture did not establish distinct PID pages sharing the same VA")
	}
	if a.vAddrToPageMapping[va1] != p2 {
		t.Fatal("re-audit VA-only reverse mapping: expected second PID to replace reverse entry")
	}
	// Free has only a VA argument. A caller retaining PID1's pointer cannot
	// distinguish it from PID2's identical pointer; the current reverse map picks 2.
	a.Free(va1)
	remaining, still1 := pt.Find(1, va1)
	_, still2 := pt.Find(2, va2)
	if !still1 || remaining != p1 || still2 {
		t.Fatal("re-audit current VA-only Free behavior", still1, still2)
	}
	t.Logf("BLOCKED: process-safe allocation release; pid1_va=%#x pid2_va=%#x pid1_frame=%#x pid2_frame=%#x Free(va) removed PID2 while PID1 remains; no architectural reuse safety claimed", va1, va2, p1.PAddr, p2.PAddr)
}
