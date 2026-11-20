package internal

import (
	"fmt"
	"math"
	"testing"
)

func TestP7B0AllocatorIdentity(t *testing.T) {
	for _, kind := range []AllocatorType{AllocatorTypeDefault, AllocatorTypeBuddy} {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			a, pt := repairAllocator(kind, 4)
			v1, v2 := a.Allocate(1, 4096, 1), a.Allocate(2, 4096, 1)
			one, _ := pt.Find(1, v1)
			two, _ := pt.Find(2, v2)
			if v1 != v2 || one.PAddr == two.PAddr {
				t.Fatal("equal-VA fixture invalid")
			}
			for _, va := range []uint64{v1, v1 + 1, 0, math.MaxUint64} {
				if a.FreeRangeForPID(3, va, 4096) == nil {
					t.Fatal("wrong PID released another process")
				}
			}
			for _, release := range []func(){func() { a.Free(v1) }, func() { a.RemovePage(v1) }} {
				if repairPanic(release) == nil {
					t.Fatal("ambiguous legacy release did not fail closed")
				}
			}
			if repairPanic(func() { a.Remap(3, v1, 4096, 2) }) == nil {
				t.Fatal("invalid PID remap accepted")
			}
			a.Remap(1, v1, 4096, 2)
			movedOne, _ := pt.Find(1, v1)
			stillTwo, _ := pt.Find(2, v2)
			if movedOne.DeviceID != 2 || stillTwo != two {
				t.Fatal("remap corrupted other PID")
			}
			movedTwo := a.AllocatePageWithGivenVAddr(2, 2, v2, true)
			stillOne, _ := pt.Find(1, v1)
			if stillOne != movedOne || movedTwo.PAddr == movedOne.PAddr {
				t.Fatal("replacement crossed PID identity")
			}
			if err := a.FreeRangeForPID(1, v1, 4096); err != nil {
				t.Fatal(err)
			}
			if err := a.FreeRangeForPID(2, v2, 4096); err != nil {
				t.Fatal(err)
			}
			// Remapping deliberately retains the two original frames; this repair
			// must not reclaim either by Free(VA) after VA points to destination.
			a.Allocate(3, 8192, 1)
			if repairPanic(func() { a.Allocate(3, 4096, 1) }) == nil {
				t.Fatal("unexpected source reclamation; lifetime not approved")
			}
			a.Allocate(3, 16384, 2)
			t.Logf("B0-06/09 allocator=%d isolated_remap=true retained_source_frames=2 released_destination_frames=2", kind)
		})
		t.Run(fmt.Sprintf("conservation%d", kind), func(t *testing.T) {
			a, _ := repairAllocator(kind, 4)
			for i := 0; i < 20; i++ {
				p, q := a.Allocate(1, 8192, 1), a.AllocateUnified(2, 8192)
				if !a.devices[1].MemState.noAvailablePAddrs() {
					t.Fatal("exact fit did not consume all frames")
				}
				if err := a.FreeRangeForPID(1, p, 8192); err != nil {
					t.Fatal(err)
				}
				if err := a.FreeRangeForPID(2, q, 8192); err != nil {
					t.Fatal(err)
				}
				if len(a.vAddrToPageMapping) != 0 {
					t.Fatal("stale reverse mappings")
				}
			}
			a.Allocate(1, 16384, 1)
			if repairPanic(func() { a.Allocate(1, 4096, 1) }) == nil {
				t.Fatal("frame overcommit/double free")
			}
		})
	}
}

func TestP7B0BuddyLiveSibling(t *testing.T) {
	a, pt := repairAllocator(AllocatorTypeBuddy, 4)
	left, right := a.Allocate(1, 8192, 1), a.Allocate(2, 8192, 1)
	r0, _ := pt.Find(2, right)
	r1, _ := pt.Find(2, right+4096)
	if err := a.FreeRangeForPID(1, left, 8192); err != nil {
		t.Fatal(err)
	}
	a.Allocate(3, 8192, 1)
	if repairPanic(func() { a.Allocate(4, 4096, 1) }) == nil {
		t.Fatal("buddy merged a parent while live sibling frames remained; physical capacity overcommitted")
	}
	got0, _ := pt.Find(2, right)
	got1, _ := pt.Find(2, right+4096)
	if got0 != r0 || got1 != r1 {
		t.Fatal("live sibling mappings changed")
	}
}
