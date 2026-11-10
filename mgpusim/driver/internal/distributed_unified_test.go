package internal

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"math"
	"testing"
)

type distributedUnifiedAllocator interface {
	AllocateUnifiedDistributed(vm.PID, uint64, []int) uint64
}

func distributedAllocator(t *testing.T, kind AllocatorType) (*memoryAllocatorImpl, distributedUnifiedAllocator, vm.PageTable) {
	t.Helper()
	pt := vm.NewPageTable(12)
	a := NewMemoryAllocator(pt, 12).(*memoryAllocatorImpl)
	for id := 1; id <= 4; id++ {
		var s DeviceMemoryState
		if kind == AllocatorTypeBuddy {
			s = newDeviceBuddyMemoryState(12)
		} else {
			s = newDeviceRegularMemoryState(12)
		}
		d := &Device{ID: id, Type: DeviceTypeGPU, MemState: s}
		d.SetTotalMemSize(8 * 4096)
		a.RegisterDevice(d)
	}
	x, ok := interface{}(a).(distributedUnifiedAllocator)
	if !ok {
		t.Fatal("missing atomic fresh distributed-unified allocation contract")
	}
	return a, x, pt
}
func TestP10CDistributedUnifiedAllocation(t *testing.T) {
	for _, kind := range []AllocatorType{AllocatorTypeDefault, AllocatorTypeBuddy} {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			a, x, pt := distributedAllocator(t, kind)
			va := x.AllocateUnifiedDistributed(7, 8*4096, []int{1, 2, 3, 4})
			frames := map[uint64]bool{}
			births := map[uint64]bool{}
			for i := uint64(0); i < 8; i++ {
				p, b, ok := vm.LookupPageBinding(pt, 7, va+i*4096)
				owner := i/2 + 1
				if !ok || !p.Valid || !p.Unified || p.IsMigrating || p.IsPinned || p.DeviceID != owner || p.PID != 7 || p.VAddr != va+i*4096 || p.PageSize != 4096 || b.Allocation == 0 || b.Version != 1 || !isPAddrOnDevice(p.PAddr, a.devices[int(owner)].MemState) || frames[p.PAddr] || births[b.Allocation] {
					t.Fatal("invalid native identity", p, b)
				}
				frames[p.PAddr] = true
				births[b.Allocation] = true
			}
			other := x.AllocateUnifiedDistributed(8, 4*4096, []int{1, 2, 3, 4})
			if other != va {
				t.Fatal("PID collision fixture")
			}
			for i := uint64(0); i < 4; i++ {
				p, _, ok := vm.LookupPageBinding(pt, 8, other+i*4096)
				if !ok || frames[p.PAddr] {
					t.Fatal("processes alias physical frame")
				}
			}
			if a.FreeRangeForPID(0, va, 8*4096) == nil {
				t.Fatal("wrong process free")
			}
			if err := a.FreeRangeForPID(7, va, 8*4096); err != nil {
				t.Fatal(err)
			}
			for id := 1; id <= 4; id++ {
				n, ok := a.AvailablePages(id)
				if !ok || n != 7 {
					t.Fatal("capacity", id, n, ok)
				}
			}
			if a.FreeRangeForPID(7, va, 8*4096) == nil {
				t.Fatal("double free")
			}
		})
	}
}
func TestP10CDistributedUnifiedFailureIsolation(t *testing.T) {
	for _, kind := range []AllocatorType{AllocatorTypeDefault, AllocatorTypeBuddy} {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			a, x, pt := distributedAllocator(t, kind)
			for _, bad := range [][]int{nil, {0}, {5}, {1, 1}, {-1}, {1, 2, 3, 4, 5}} {
				if repairPanic(func() { x.AllocateUnifiedDistributed(7, 4096, bad) }) == nil {
					t.Fatal("invalid GPU list", bad)
				}
			}
			for _, size := range []uint64{0, math.MaxUint64} {
				if repairPanic(func() { x.AllocateUnifiedDistributed(7, size, []int{1, 2, 3, 4}) }) == nil {
					t.Fatal("invalid size")
				}
			}
			if repairPanic(func() { x.AllocateUnifiedDistributed(0, 4096, []int{1}) }) == nil {
				t.Fatal("invalid PID")
			}
			occupied := a.AllocateUnifiedOnGPU(9, 6*4096, 3)
			before := map[int]uint64{}
			for id := 1; id <= 4; id++ {
				before[id], _ = a.AvailablePages(id)
			}
			// Third destination fails after earlier groups were successfully reserved.
			if repairPanic(func() { x.AllocateUnifiedDistributed(7, 12*4096, []int{1, 2, 3, 4}) }) == nil {
				t.Fatal("OOM not reported")
			}
			if _, ok := a.processMemoryStates[7]; ok {
				t.Fatal("OOM advanced VA cursor")
			}
			if _, _, ok := vm.LookupPageBinding(pt, 7, 4096); ok {
				t.Fatal("partial publication")
			}
			for id := 1; id <= 4; id++ {
				n, _ := a.AvailablePages(id)
				if n != before[id] {
					t.Fatal("OOM leaked frames", id, n, before[id])
				}
			}
			if err := a.FreeRangeForPID(9, occupied, 6*4096); err != nil {
				t.Fatal(err)
			}
			va := x.AllocateUnifiedDistributed(7, 10*4096, []int{1, 2, 3, 4})
			if va != 4096 {
				t.Fatal("failed attempt changed address")
			}
			for i, want := range []uint64{1, 1, 1, 2, 2, 2, 3, 3, 4, 4} {
				p, _, _ := vm.LookupPageBinding(pt, 7, va+uint64(i)*4096)
				if p.DeviceID != want || !p.Unified {
					t.Fatal("uneven block placement", i, p)
				}
			}
			saved := a.processMemoryStates[7].nextVAddr
			a.processMemoryStates[7].nextVAddr = va
			if repairPanic(func() { x.AllocateUnifiedDistributed(7, 4096, []int{1}) }) == nil {
				t.Fatal("overwriting an existing mapping accepted")
			}
			a.processMemoryStates[7].nextVAddr = saved
			cfg := vm.DefaultDemandVisibilityConfig(4)
			cfg.UnifiedEpochs = true
			visibility, err := vm.NewDemandVisibility(pt, cfg)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(4)); err != nil {
				t.Fatal(err)
			}
			for i := uint64(0); i < 10; i++ {
				token, err := visibility.RegisterPage(7, va+i*4096, true)
				if err != nil || token.Mapping != 1 || !token.Unified || token.PID != 7 {
					t.Fatal("ordinary cold visibility registration", token, err)
				}
			}
			if repairPanic(func() { x.AllocateUnifiedDistributed(7, 4096, []int{1}) }) == nil {
				t.Fatal("placement after lifetime authority/registration accepted")
			}
		})
	}
}
