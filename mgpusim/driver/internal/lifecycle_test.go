package internal

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"testing"
)

// Small allocator fixture, not a DRAM/network performance configuration. Native
// 4KiB copying, stale packet rejection and reuse are also tested on the platform.
func TestP9JCheckedPhysicalReleaseAndRetry(t *testing.T) {
	for _, kind := range []AllocatorType{AllocatorTypeDefault, AllocatorTypeBuddy} {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			a, pt := repairAllocator(kind, 2)
			va := a.AllocateUnified(1, 4096)
			other := a.AllocateUnified(2, 4096)
			old, b, _ := vm.LookupPageBinding(pt, 1, va)
			m, e := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(2))
			if e != nil {
				t.Fatal(e)
			}
			m.EnablePhysicalQuiescence(func() bool { return true })
			m.EnableLifecycle(func(vm.MigrationToken) bool { return true })
			move := func(dst uint64, id string, at float64) vm.MigrationSnapshot {
				k, e := m.Begin(1, va, dst, id, at)
				if e != nil {
					t.Fatal(e)
				}
				if _, e = a.ReserveMigration(k, at+1); e != nil {
					t.Fatal(e)
				}
				if e = m.ReleaseSource(k, at+1, func() { t.Fatal("premature release callback") }); e == nil {
					t.Fatal("premature release")
				}
				for i, s := range []string{"drained", "invalidated", "copy_started", "copy_complete", "gpu_restarted", "rdma_restarted"} {
					n := uint64(0)
					if s == "copy_complete" {
						n = 4096
					}
					if e = m.Advance(k, s, at+float64(i+2), n); e != nil {
						t.Fatal(e)
					}
					if s == "copy_complete" {
						if e = m.RetireSource(k, at+float64(i+2)); e != nil {
							t.Fatal(e)
						}
					}
				}
				if _, e = a.CommitMigration(k, at+8); e != nil {
					t.Fatal(e)
				}
				n, _ := a.AvailablePages(int(k.SourceGPU))
				if _, e = a.CommitMigration(k, at+8); e == nil {
					t.Fatal("double free through duplicate commit")
				}
				again, _ := a.AvailablePages(int(k.SourceGPU))
				if n != again {
					t.Fatal("duplicate release credited")
				}
				s, e := m.Finish(k, at+9)
				if e != nil {
					t.Fatal(e)
				}
				return s
			}
			first := move(2, "first", 0)
			if first.SourceRetained || !first.SourceReleased {
				t.Fatal("no real release")
			}
			fresh := a.Allocate(3, 4096, 1)
			newp, nb, _ := vm.LookupPageBinding(pt, 3, fresh)
			if newp.PAddr != old.PAddr || nb.Allocation == b.Allocation {
				t.Fatal("physical frame was not reused by another birth")
			}
			k, e := m.Begin(1, va, 1, "full-next-destination", 10)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = a.ReserveMigration(k, 11); e == nil {
				t.Fatal("full destination accepted")
			}
			if e = a.AbortMigration(k, "OOM", 12); e != nil {
				t.Fatal(e)
			}
			if _, e = m.Finish(k, 13); e != nil {
				t.Fatal(e)
			}
			p, _, _ := vm.LookupPageBinding(pt, 1, va)
			if p.DeviceID != 2 || p.IsPinned {
				t.Fatal("failed second move corrupted current owner")
			}
			if e = a.FreeRangeForPID(3, fresh, 4096); e != nil {
				t.Fatal(e)
			}
			second := move(1, "retry-new-epoch", 14)
			if second.Token.Epoch <= first.Token.Epoch || second.Token.Allocation != b.Allocation || second.Token.Mapping != b.Version+1 {
				t.Fatal("repeated lifetime identity")
			}
			p2, _, _ := vm.LookupPageBinding(pt, 2, other)
			if p2.PAddr == second.Committed.PAddr {
				t.Fatal("other process physical page overwritten")
			}
			for g := 1; g <= 2; g++ {
				n, _ := a.AvailablePages(g)
				want := uint64(2)
				if g == 1 {
					want = 0
				}
				if n != want {
					t.Fatal("capacity", g, n, want)
				}
			}
		})
	}
}

func TestP9JBuddyUnifiedPageRelease(t *testing.T) {
	a, pt := repairAllocator(AllocatorTypeBuddy, 4)
	va := a.AllocateUnified(1, 8192)
	old, b, _ := vm.LookupPageBinding(pt, 1, va)
	m, e := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(2))
	if e != nil {
		t.Fatal(e)
	}
	m.EnablePhysicalQuiescence(func() bool { return true })
	m.EnableLifecycle(func(vm.MigrationToken) bool { return true })
	k, e := m.Begin(1, va, 2, "partial-buddy", 0)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = a.ReserveMigration(k, 1); e != nil {
		t.Fatal(e)
	}
	for i, s := range []string{"drained", "invalidated", "copy_started", "copy_complete", "gpu_restarted", "rdma_restarted"} {
		n := uint64(0)
		if s == "copy_complete" {
			n = 4096
		}
		if e = m.Advance(k, s, float64(i+2), n); e != nil {
			t.Fatal(e)
		}
		if s == "copy_complete" {
			if e = m.RetireSource(k, float64(i+2)); e != nil {
				t.Fatal(e)
			}
		}
	}
	before, _ := a.AvailablePages(1)
	if _, e = a.CommitMigration(k, 8); e != nil {
		t.Fatal(e)
	}
	out, e := m.Finish(k, 9)
	if e != nil {
		t.Fatal(e)
	}
	after, _ := a.AvailablePages(1)
	if !out.SourceReleased || after != before+1 {
		t.Fatal("native unified frame must expose exactly one free page", before, after)
	}
	if e = a.FreeRangeForPID(1, va+4096, 4096); e != nil {
		t.Fatal(e)
	}
	all, _ := a.AvailablePages(1)
	if all != before+2 {
		t.Fatal("independent unified pages did not conserve capacity")
	}
	fresh := a.Allocate(3, 4096, 1)
	p, nb, _ := vm.LookupPageBinding(pt, 3, fresh)
	if p.PAddr != old.PAddr || nb.Allocation == b.Allocation {
		t.Fatal("buddy source frame not reused")
	}
	t.Log("actual buddy allocatable pages", before, "→", after, "→", all, "; freed physical frame reused with another allocation birth")
}
