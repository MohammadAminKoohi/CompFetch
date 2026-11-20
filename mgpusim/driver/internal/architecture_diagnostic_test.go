package internal

import "testing"

// Permanent process-identity regression. The original bug demonstration is
// preserved verbatim in p07b0 evidence and the P7A Git checkpoint.
func TestArchitectureAllocatorPIDCollisionDiagnostic(t *testing.T) {
	a, pt := repairAllocator(AllocatorTypeDefault, 2)
	va1 := a.Allocate(1, 4096, 1)
	va2 := a.Allocate(2, 4096, 1)
	p1, ok1 := pt.Find(1, va1)
	p2, ok2 := pt.Find(2, va2)
	if va1 != va2 || !ok1 || !ok2 || p1.PAddr == p2.PAddr {
		t.Fatal("fixture did not establish distinct PID pages sharing the same VA")
	}
	if a.vAddrToPageMapping[pageKey{1, va1}] != p1 || a.vAddrToPageMapping[pageKey{2, va2}] != p2 {
		t.Fatal("reverse mappings lost PID isolation")
	}
	if repairPanic(func() { a.Free(va1) }) == nil {
		t.Fatal("legacy ambiguous Free did not fail closed")
	}
	if err := a.FreeRangeForPID(1, va1, 4096); err != nil {
		t.Fatal(err)
	}
	_, still1 := pt.Find(1, va1)
	remaining, still2 := pt.Find(2, va2)
	if still1 || !still2 || remaining != p2 {
		t.Fatal("PID-aware Free selected wrong mapping", still1, still2)
	}
	t.Logf("P7B0 PASS: equal VA=%#x retains separate PID frames=%#x,%#x; ambiguous legacy Free rejected; explicit PID1 release preserves PID2", va1, p1.PAddr, p2.PAddr)
}
