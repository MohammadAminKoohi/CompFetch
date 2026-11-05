package internal

import (
	"github.com/sarchlab/akita/v3/mem/vm"
	"testing"
)

func TestP8UCapacityQuota(t *testing.T) {
	for _, buddy := range []bool{false, true} {
		name := "regular"
		if buddy {
			name = "buddy"
		}
		t.Run(name, func(t *testing.T) {
			state := func() DeviceMemoryState {
				if buddy {
					return newDeviceBuddyMemoryState(12)
				}
				return newDeviceRegularMemoryState(12)
			}
			pt := vm.NewPageTable(12)
			a := NewMemoryAllocator(pt, 12).(*memoryAllocatorImpl)
			for id := 0; id < 3; id++ {
				d := &Device{ID: id, Type: DeviceTypeGPU, MemState: state()}
				if id == 0 {
					d.Type = DeviceTypeCPU
				} else {
					d.AllocatableBytes = 32 * 1024 * 1024
				}
				d.SetTotalMemSize(4 << 30)
				a.RegisterDevice(d)
			}
			for _, id := range []int{1, 2} {
				n, ok := a.AvailablePages(id)
				if !ok || n != 8192 {
					t.Fatal("quota", id, n, ok)
				}
				if a.devices[id].MemState.getStorageSize() != 4<<30 || a.devices[id].MemState.getInitialAddress() != uint64(id)*(4<<30)+4096 {
					t.Fatal("aperture/offset changed")
				}
			}
			if a.devices[0].MemState.getStorageSize() != 4<<30 {
				t.Fatal("CPU capacity changed")
			}
			p := a.Allocate(1, 8191*4096, 1)
			panics := func(fn func()) {
				t.Helper()
				defer func() {
					if recover() == nil {
						t.Fatal("overcommit accepted")
					}
				}()
				fn()
			}
			panics(func() { a.Allocate(1, 2*4096, 1) })
			n, _ := a.AvailablePages(1)
			if n != 1 {
				t.Fatal("partial allocation leaked frame")
			}
			last := a.Allocate(1, 4096, 1)
			if last != p+8191*4096 {
				t.Fatal("failed allocation advanced VA cursor")
			}
			q := a.Allocate(2, 8192*4096, 2)
			if q != p {
				t.Fatal("fixture must collide PID/VA")
			}
			for id, pid := range []vm.PID{1, 2} {
				seen := map[uint64]bool{}
				for v := uint64(4096); v <= 8192*4096; v += 4096 {
					page, ok := pt.Find(pid, v)
					if !ok || seen[page.PAddr] || page.DeviceID != uint64(id+1) || page.PAddr/(4<<30) != uint64(id+1) {
						t.Fatal("invalid route/overlap", page)
					}
					seen[page.PAddr] = true
				}
				if len(seen) != 8192 {
					t.Fatal("not8192 distinct frames")
				}
			}
			before, _ := pt.Find(1, p)
			panics(func() { a.Remap(1, p, 4096, 2) })
			after, _ := pt.Find(1, p)
			if before != after {
				t.Fatal("OOM remap changed mapping")
			}
			if a.FreeRangeForPID(3, p, 4096) == nil {
				t.Fatal("wrong PID free accepted")
			}
			if err := a.FreeRangeForPID(1, p, 8191*4096); err != nil {
				t.Fatal(err)
			}
			if err := a.FreeRangeForPID(1, last, 4096); err != nil {
				t.Fatal(err)
			}
			if a.FreeRangeForPID(1, last, 4096) == nil {
				t.Fatal("duplicate free accepted")
			}
			if err := a.FreeRangeForPID(2, q, 8192*4096); err != nil {
				t.Fatal(err)
			}
			for _, id := range []int{1, 2} {
				n, _ = a.AvailablePages(id)
				if n != 8192 {
					t.Fatal("capacity not conserved", id, n)
				}
			}
			if a.Allocate(1, 8192*4096, 1) == 0 {
				t.Fatal("capacity not reusable after free")
			}
		})
	}
}
