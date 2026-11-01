package internal

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"testing"
)

func TestP7CReservationConservation(t *testing.T) {
	for _, kind := range []AllocatorType{AllocatorTypeDefault, AllocatorTypeBuddy} {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			a, pt := repairAllocator(kind, 2)
			va := a.AllocateUnified(1, 4096)
			a.AllocateUnified(2, 4096)
			block := a.Allocate(3, 8192, 2)
			m, e := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(2))
			if e != nil {
				t.Fatal(e)
			}
			old, b, _ := vm.LookupPageBinding(pt, 1, va)
			other, _, _ := vm.LookupPageBinding(pt, 2, va)
			k, e := m.Begin(1, va, 2, "OOM-root", 0)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = a.ReserveMigration(k, 1); e == nil {
				t.Fatal("full destination accepted")
			}
			if len(a.MigrationReservations()) != 0 {
				t.Fatal("OOM leaked reservation")
			}
			now, _, _ := vm.LookupPageBinding(pt, 1, va)
			if now.PAddr != old.PAddr || now.DeviceID != 1 {
				t.Fatal("OOM published destination")
			}
			if e = a.AbortMigration(k, "OOM", 2); e != nil {
				t.Fatal(e)
			}
			if _, e = m.Finish(k, 3); e != nil {
				t.Fatal(e)
			}
			if e = a.FreeRangeForPID(3, block, 8192); e != nil {
				t.Fatal(e)
			}
			k, e = m.Begin(1, va, 2, "retry-new-root", 4)
			if e != nil {
				t.Fatal(e)
			}
			pending, e := a.ReserveMigration(k, 5)
			if e != nil {
				t.Fatal(e)
			}
			again, e := a.ReserveMigration(k, 6)
			if e != nil || again != pending || len(a.MigrationReservations()) != 1 {
				t.Fatal("duplicate reservation allocated more capacity")
			}
			now, identity, _ := vm.LookupPageBinding(pt, 1, va)
			if now.PAddr != old.PAddr || identity != b || a.vAddrToPageMapping[pageKey{1, va}].PAddr != old.PAddr {
				t.Fatal("pending published mapping/reverse map")
			}
			bad := k
			bad.PID = 2
			if _, e = a.CommitMigration(bad, 6); e == nil {
				t.Fatal("cross-PID commit")
			}
			if e = a.AbortMigration(bad, "bad", 6); e == nil {
				t.Fatal("cross-PID release")
			}
			if e = a.FreeRangeForPID(1, va, 4096); e == nil {
				t.Fatal("freed active source")
			}
			if repairPanic(func() { a.Remap(1, va, 4096, 2) }) == nil {
				t.Fatal("remapped active source")
			}
			for i, s := range []string{"drained", "invalidated", "copy_started", "copy_complete", "gpu_restarted", "rdma_restarted"} {
				bytes := uint64(0)
				if s == "copy_complete" {
					bytes = 4096
				}
				if e = m.Advance(k, s, float64(i+7), bytes); e != nil {
					t.Fatal(e)
				}
			}
			committed, e := a.CommitMigration(k, 13)
			if e != nil || committed.PAddr != pending.PAddr {
				t.Fatal(e)
			}
			if len(a.MigrationReservations()) != 0 {
				t.Fatal("committed reservation left pending")
			}
			if _, e = a.CommitMigration(k, 14); e == nil {
				t.Fatal("double commit")
			}
			if _, e = m.Finish(k, 14); e != nil {
				t.Fatal(e)
			}
			currentOther, _, _ := vm.LookupPageBinding(pt, 2, va)
			if currentOther != other {
				t.Fatal("same-VA other PID changed")
			}
			if !a.devices[1].MemState.noAvailablePAddrs() {
				t.Fatal("source reclaimed without lifetime proof")
			}
			if e = a.FreeRangeForPID(1, va, 4096); e != nil {
				t.Fatal(e)
			}
			a.Allocate(4, 8192, 2)
			if !a.devices[2].MemState.noAvailablePAddrs() {
				t.Fatal("destination reservation/free capacity wrong")
			}
		})
	}
}
func TestP7CReservationAbortAndInvalidDestination(t *testing.T) {
	for _, kind := range []AllocatorType{AllocatorTypeDefault, AllocatorTypeBuddy} {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			a, pt := repairAllocator(kind, 1)
			va := a.AllocateUnified(1, 4096)
			m, _ := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(2))
			k, e := m.Begin(1, va, 2, "abort", 0)
			if e != nil {
				t.Fatal(e)
			}
			bad := k
			bad.DestinationGPU = 0
			if _, e = a.ReserveMigration(bad, 1); e == nil {
				t.Fatal("invalid destination")
			}
			if _, e = a.ReserveMigration(k, 1); e != nil {
				t.Fatal(e)
			}
			if e = a.AbortMigration(k, "rejected-before-copy", 2); e != nil {
				t.Fatal(e)
			}
			if e = a.AbortMigration(k, "duplicate", 3); e == nil {
				t.Fatal("double release")
			}
			if len(a.MigrationReservations()) != 0 {
				t.Fatal("abort leaked destination")
			}
			if _, e = m.Finish(k, 3); e != nil {
				t.Fatal(e)
			}
			a.Allocate(2, 4096, 2)
			if !a.devices[2].MemState.noAvailablePAddrs() {
				t.Fatal("abort frame not reusable")
			}
		})
	}
}
