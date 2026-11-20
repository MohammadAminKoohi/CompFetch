package internal

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"testing"
)

func repairAllocator(kind AllocatorType, pages uint64) (*memoryAllocatorImpl, vm.PageTable) {
	pt := vm.NewPageTable(12)
	a := NewMemoryAllocator(pt, 12).(*memoryAllocatorImpl)
	for id := 0; id <= 2; id++ {
		var state DeviceMemoryState
		if kind == AllocatorTypeBuddy {
			state = newDeviceBuddyMemoryState(12)
		} else {
			state = newDeviceRegularMemoryState(12)
		}
		d := &Device{ID: id, Type: DeviceTypeGPU, MemState: state}
		d.SetTotalMemSize(pages * 4096)
		a.RegisterDevice(d)
	}
	return a, pt
}
func repairPanic(fn func()) (p interface{}) { defer func() { p = recover() }(); fn(); return nil }

func TestRepairR3(t *testing.T) {
	for _, kind := range []AllocatorType{AllocatorTypeDefault, AllocatorTypeBuddy} {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			t.Run("exact_and_free", func(t *testing.T) {
				a, pt := repairAllocator(kind, 2)
				va := a.Allocate(1, 8192, 1)
				if !a.devices[1].MemState.noAvailablePAddrs() {
					t.Fatal("exact fit did not exhaust device")
				}
				a.Free(va)
				if _, found := pt.Find(1, va); found {
					t.Fatal("free left page table entry")
				}
				if _, found := a.vAddrToPageMapping[pageKey{1, va}]; found {
					t.Fatal("free left allocator entry")
				}
				if repairPanic(func() { a.Free(va) }) == nil {
					t.Fatal("double free accepted")
				}
				next := a.Allocate(1, 4096, 1)
				first, _ := pt.Find(1, next)
				second, _ := pt.Find(1, va+4096)
				if first.PAddr == second.PAddr {
					t.Fatal("double free duplicated frame")
				}
			})
			t.Run("one_short_retry_existing", func(t *testing.T) {
				a, pt := repairAllocator(kind, 2)
				existing := a.Allocate(1, 4096, 1)
				before, _ := pt.Find(1, existing)
				cursor := a.processMemoryStates[1].nextVAddr
				if repairPanic(func() { a.Allocate(1, 8192, 1) }) == nil {
					t.Fatal("oversized allocation succeeded")
				}
				after, _ := pt.Find(1, existing)
				_, partial := pt.Find(1, cursor)
				if before != after || partial || a.processMemoryStates[1].nextVAddr != cursor || a.devices[1].MemState.noAvailablePAddrs() {
					t.Fatal("failed allocation modified state")
				}
				if a.Allocate(1, 4096, 1) != cursor {
					t.Fatal("retry advanced past reserved virtual address")
				}
			})
			t.Run("fresh_process_failure", func(t *testing.T) {
				a, pt := repairAllocator(kind, 1)
				if repairPanic(func() { a.Allocate(1, 8192, 1) }) == nil {
					t.Fatal("expected out of memory")
				}
				if _, ok := a.processMemoryStates[1]; ok {
					t.Fatal("failed allocation created process cursor")
				}
				if _, ok := pt.Find(1, 4096); ok {
					t.Fatal("partial page published")
				}
				if a.Allocate(1, 4096, 1) != 4096 {
					t.Fatal("fresh retry failed")
				}
			})
			t.Run("remap_rollback", func(t *testing.T) {
				a, pt := repairAllocator(kind, 2)
				va := a.Allocate(1, 8192, 1)
				a.Allocate(1, 4096, 2)
				before0, _ := pt.Find(1, va)
				before1, _ := pt.Find(1, va+4096)
				if repairPanic(func() { a.Remap(1, va, 8192, 2) }) == nil {
					t.Fatal("oversized remap succeeded")
				}
				after0, _ := pt.Find(1, va)
				after1, _ := pt.Find(1, va+4096)
				if before0 != after0 || before1 != after1 || a.devices[2].MemState.noAvailablePAddrs() {
					t.Fatal("remap failure modified mappings/capacity")
				}
				a.Remap(1, va, 4096, 2)
				after0, _ = pt.Find(1, va)
				if after0.DeviceID != 2 {
					t.Fatal("valid remap retry failed")
				}
			})
			t.Run("single_replacement_failure", func(t *testing.T) {
				a, pt := repairAllocator(kind, 1)
				va := a.Allocate(1, 4096, 1)
				a.Allocate(1, 4096, 2)
				before, _ := pt.Find(1, va)
				if repairPanic(func() { a.AllocatePageWithGivenVAddr(1, 2, va, true) }) == nil {
					t.Fatal("full replacement succeeded")
				}
				after, _ := pt.Find(1, va)
				if before != after || a.vAddrToPageMapping[pageKey{1, va}] != before {
					t.Fatal("failed replacement modified mapping")
				}
			})
			t.Run("unified_cursor_rollback", func(t *testing.T) {
				a, _ := repairAllocator(kind, 1)
				u := &Device{ID: 3, Type: DeviceTypeUnifiedGPU, MemState: newDeviceRegularMemoryState(12), ActualGPUs: []*Device{a.devices[1], a.devices[2]}}
				// Logical wrappers do not own frames. Register only for allocator lookup.
				a.devices[3] = u
				if repairPanic(func() { a.Allocate(1, 12288, 3) }) == nil {
					t.Fatal("oversized unified allocation succeeded")
				}
				if u.nextActualGPUIndex != 0 || a.devices[1].MemState.noAvailablePAddrs() || a.devices[2].MemState.noAvailablePAddrs() {
					t.Fatal("unified rollback lost capacity or cursor")
				}
				a.Allocate(1, 8192, 3)
			})
		})
	}
}

// Functional lifetime probe: replacement uses the same allocator primitive as
// driver.preparePageForMigration. It does not claim a timed copy or safe free.
func TestRepairR4Retention(t *testing.T) {
	a, pt := repairAllocator(AllocatorTypeDefault, 1)
	va := a.AllocateUnified(1, 4096)
	old, _ := pt.Find(1, va)
	moved := a.AllocatePageWithGivenVAddr(1, 2, va, true)
	a.Free(va)
	if repairPanic(func() { a.Allocate(1, 4096, 1) }) == nil {
		t.Fatal("unexpected source reclamation; re-audit lifetime")
	}
	if _, ok := pt.Find(1, va); ok {
		t.Fatal("freed destination mapping remains")
	}
	retry := a.Allocate(1, 4096, 2)
	again, _ := pt.Find(1, retry)
	if again.PAddr != moved.PAddr {
		t.Fatal("destination frame not reusable")
	}
	t.Logf("page_bytes=4096 old_frame=%#x destination_frame=%#x source_available=false destination_reused=%#x capability=BLOCKED", old.PAddr, moved.PAddr, again.PAddr)
}
