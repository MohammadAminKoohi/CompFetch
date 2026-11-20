package internal

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/sarchlab/akita/v3/mem/vm"
)

// This is in driver/internal only because the existing allocator lives here.
// Devices have ONE physical page each; no large allocation is needed.
func TestP2H(t *testing.T) {
	tiny := func() (*memoryAllocatorImpl, vm.PageTable) {
		pt := vm.NewPageTable(12)
		a := NewMemoryAllocator(pt, 12).(*memoryAllocatorImpl)
		for id := 0; id <= 2; id++ {
			typ := DeviceTypeGPU
			if id == 0 {
				typ = DeviceTypeCPU
			}
			d := &Device{ID: id, Type: typ, MemState: NewDeviceMemoryState(12)}
			d.SetTotalMemSize(4096)
			a.RegisterDevice(d)
		}
		return a, pt
	}
	panics := func(fn func()) (p interface{}) { defer func() { p = recover() }(); fn(); return nil }
	report := map[string]interface{}{"page_bytes": 4096, "physical_pages_per_device": 1, "fallback": "NOT IMPLEMENTED", "eviction": "NOT IMPLEMENTED"}
	t.Cleanup(func() {
		report["go_test_failed"] = t.Failed()
		if out := os.Getenv("LIBRA_P2_OUT"); out != "" {
			if err := os.MkdirAll(out, 0755); err != nil {
				t.Error(err)
				return
			}
			b, err := json.MarshalIndent(report, "", "  ")
			if err != nil {
				t.Error(err)
				return
			}
			if err = os.WriteFile(filepath.Join(out, "TestP2H.json"), append(b, '\n'), 0644); err != nil {
				t.Error(err)
			}
		}
	})
	t.Run("full_destination", func(t *testing.T) {
		a, pt := tiny()
		va := a.AllocateUnified(1, 4096)
		other := a.Allocate(1, 4096, 2)
		before, _ := pt.Find(1, va)
		otherBefore, _ := pt.Find(1, other)
		p := panics(func() { a.AllocatePageWithGivenVAddr(1, 2, va, true) })
		after, _ := pt.Find(1, va)
		otherAfter, _ := pt.Find(1, other)
		report["full_destination"] = map[string]interface{}{"panic": fmt.Sprint(p), "source_before": before, "source_after": after, "destination_before": otherBefore, "destination_after": otherAfter, "status": "BLOCKED: explicit panic preserves mappings but no recoverable migration failure/fallback"}
		if fmt.Sprint(p) != "out of memory" {
			t.Errorf("expected explicit capacity failure, got %v", p)
		}
		if before != after || otherBefore != otherAfter {
			t.Error("failed destination allocation corrupted an existing mapping")
		}
	})
	t.Run("source_frame_retention", func(t *testing.T) {
		a, pt := tiny()
		va := a.AllocateUnified(1, 4096)
		old, _ := pt.Find(1, va)
		newPage := a.AllocatePageWithGivenVAddr(1, 2, va, true)
		a.Free(va)
		// Characterize the allocator primitive, not a physical page copy.
		sourceFull := a.devices[1].MemState.noAvailablePAddrs()
		destFull := a.devices[2].MemState.noAvailablePAddrs()
		report["source_frame_retention"] = map[string]interface{}{"old": old, "new": newPage, "source_full_after_free": sourceFull, "destination_full_after_free": destFull, "status": "BLOCKED: original frame not reclaimed by replacement+free; driver has no post-copy source free"}
		if !sourceFull || destFull {
			t.Error("unexpected allocator behavior; re-audit source reclamation")
		}
	})
	t.Run("partial_allocation_rollback", func(t *testing.T) {
		a, pt := tiny()
		existing := a.Allocate(1, 4096, 1)
		before, _ := pt.Find(1, existing)
		next := a.processMemoryStates[1].nextVAddr
		p := panics(func() { a.Allocate(1, 8192, 2) })
		after, _ := pt.Find(1, existing)
		leaked, found := pt.Find(1, next)
		report["partial_allocation"] = map[string]interface{}{"panic": fmt.Sprint(p), "existing_before": before, "existing_after": after, "unreturned_mapping": leaked, "unreturned_mapping_found": found, "next_virtual_address": a.processMemoryStates[1].nextVAddr, "status": "FAIL if a failed allocation leaves a mapping or consumes capacity"}
		if fmt.Sprint(p) != "out of memory" {
			t.Errorf("expected explicit capacity failure, got %v", p)
		}
		if before != after {
			t.Error("existing page corrupted")
		}
		if found {
			t.Errorf("failed 8192-byte allocation left an unreturned mapping at %#x (PAddr %#x); nextVAddr was not advanced", next, leaked.PAddr)
		}
		if a.devices[2].MemState.noAvailablePAddrs() {
			t.Error("failed allocation consumed destination's only frame instead of rolling back")
		}
	})
}
