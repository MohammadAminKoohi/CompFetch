package internal

import (
	"fmt"
	"testing"
)

func TestP8CapacityInspection(t *testing.T) {
	for _, kind := range []AllocatorType{AllocatorTypeDefault, AllocatorTypeBuddy} {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			a, _ := repairAllocator(kind, 4)
			if n, ok := a.AvailablePages(1); !ok || n != 4 {
				t.Fatal("initial capacity", n, ok)
			}
			va := a.Allocate(1, 8192, 1)
			if n, ok := a.AvailablePages(1); !ok || n != 2 {
				t.Fatal("allocation capacity", n, ok)
			}
			if e := a.FreeRangeForPID(1, va, 8192); e != nil {
				t.Fatal(e)
			}
			if n, ok := a.AvailablePages(1); !ok || n != 4 {
				t.Fatal("free capacity", n, ok)
			}
			if _, ok := a.AvailablePages(55); ok {
				t.Fatal("invented unknown device capacity")
			}
		})
	}
}
