package internal

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"testing"
)

func TestP7B1AllocatorVisibilityGuard(t *testing.T) {
	for _, kind := range []AllocatorType{AllocatorTypeDefault, AllocatorTypeBuddy} {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			a, pt := repairAllocator(kind, 2)
			va := a.Allocate(1, 4096, 1)
			before, _ := pt.Find(1, va)
			v, e := vm.NewDemandVisibility(pt, vm.DefaultDemandVisibilityConfig(2))
			if e != nil {
				t.Fatal(e)
			}
			if _, e := v.RegisterPage(1, va, true); e != nil {
				t.Fatal(e)
			}
			if e := a.FreeRangeForPID(1, va, 4096); e == nil {
				t.Fatal("stationary page freed")
			}
			for _, fn := range []func(){func() { a.Free(va) }, func() { a.Remap(1, va, 4096, 2) }, func() { a.AllocatePageWithGivenVAddr(1, 2, va, false) }} {
				if repairPanic(fn) == nil {
					t.Fatal("guarded lifecycle operation accepted")
				}
			}
			if after, _ := pt.Find(1, va); after != before {
				t.Fatal("rejected operation mutated mapping")
			}
			// Both destination frames must still be available after rejected remaps.
			other := a.Allocate(2, 8192, 2)
			last := a.Allocate(3, 4096, 1)
			if !a.devices[1].MemState.noAvailablePAddrs() || !a.devices[2].MemState.noAvailablePAddrs() {
				t.Fatal("capacity accounting after rejected lifecycle")
			}
			if e := a.FreeRangeForPID(2, other, 8192); e != nil {
				t.Fatal(e)
			}
			if e := a.FreeRangeForPID(3, last, 4096); e != nil {
				t.Fatal(e)
			}
			if e := v.ResetProcess(1); e != nil {
				t.Fatal(e)
			} // No request has ever used this page.
			if e := a.FreeRangeForPID(1, va, 4096); e != nil {
				t.Fatal(e)
			}
			a.Allocate(1, 8192, 1)
			a.Allocate(2, 8192, 2)
		})
	}
}
