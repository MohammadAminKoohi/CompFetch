package vm

import (
	"math"
	"testing"
)

func TestP10CColdAllocationPreflight(t *testing.T) {
	p := NewPageTable(12).(*pageTableImpl)
	if err := CheckColdAllocation(p, 7, 4096, 4); err != nil {
		t.Fatal(err)
	}
	p.birthSerial = math.MaxUint64 - 1
	if CheckColdAllocation(p, 7, 4096, 2) == nil {
		t.Fatal("birth overflow accepted")
	}
	if err := CheckColdAllocation(p, 7, 4096, 1); err != nil {
		t.Fatal(err)
	}
	p.birthSerial = 0
	for _, x := range []struct {
		pid   PID
		va, n uint64
	}{{0, 4096, 1}, {7, 0, 1}, {7, 4097, 1}, {7, 4096, 0}, {7, math.MaxUint64 - 4095, 1}, {7, 4096, math.MaxUint64}} {
		if CheckColdAllocation(p, x.pid, x.va, x.n) == nil {
			t.Fatal("invalid range", x)
		}
	}
	p.Insert(Page{PID: 7, VAddr: 8192, PAddr: 4096, PageSize: 4096, Valid: true})
	if CheckColdAllocation(p, 7, 4096, 2) == nil {
		t.Fatal("existing native mapping overwritten")
	}
	if err := CheckColdAllocation(p, 8, 4096, 2); err != nil {
		t.Fatal("PID collision", err)
	}
	if _, _, ok := LookupPageBinding(p, 7, 8192); !ok {
		t.Fatal("preflight mutated existing page")
	}
}
