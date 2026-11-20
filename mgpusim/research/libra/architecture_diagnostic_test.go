package libra

import (
	"testing"

	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
)

// These are current-behavior proofs, not implementations of local PTE visibility.
// The real P7 fixture exercises the original live pipeline and full replay parity.
func architectureCount(records []lt.Record, kind, level string) int {
	n := 0
	for _, r := range records {
		if r.Type == kind && (level == "" || r.Level != nil && *r.Level == level) {
			n++
		}
	}
	return n
}

func TestArchitectureLocalAndRemoteVisibilityDiagnostic(t *testing.T) {
	x := p7New(t, 2, false, "native", nil, nil)
	initial := x.snapshot().Page
	lookup := func(gpu int) bool {
		v := x.p.GPUs[gpu-1].L2TLBs[0].(*tlb.TLB)
		_, p, found := v.Sets[int(uint64(x.addr)/pageBytes)%len(v.Sets)].Lookup(x.pid, uint64(x.addr))
		if found && p != initial {
			t.Fatal("cached mapping changed owner/frame/flags", p, initial)
		}
		return found
	}
	if lookup(1) || lookup(2) {
		t.Fatal("fixture did not start with cold L2 TLBs")
	}
	x.read(1, 0, x.addr, 0)
	if !lookup(1) || lookup(2) {
		t.Fatal("GPU-local TLB caches are not independent")
	}
	x.read(2, 1, x.addr, 64)
	if !lookup(1) || !lookup(2) {
		t.Fatal("remote demand did not fill GPU 2 mapping")
	}
	x.read(2, 1, x.addr, 128)
	x.finish(t)
	records := p7Records(t, x)
	for kind, want := range map[string]int{"demand_access": 3, "page_walk": 2, "pte_map": 2, "remote_access": 2, "migration_trigger": 0, "migration_start": 0, "migration_complete": 0, "far_fault": 0} {
		if got := architectureCount(records, kind, ""); got != want {
			t.Fatalf("%s: got %d, want %d", kind, got, want)
		}
	}
	if architectureCount(records, "tlb_miss", "L2") != 2 || architectureCount(records, "tlb_hit", "L1") != 1 {
		t.Fatal("cold misses and cached follow-up were conflated")
	}
	for _, r := range records {
		if r.Type == "demand_access" && (r.PID != uint32(x.pid) || r.GPU == 1 && r.CU != 0 || r.GPU == 2 && r.CU != 1) {
			t.Fatal("authentic source identity lost", r)
		}
	}
	if x.snapshot().Page != initial || len(x.events(0, isMigration)) != 0 || len(x.events(0, isPull)) != 0 || len(x.events(0, isRemote)) != 2 {
		t.Fatal("owner-preserving remote mapping/physical traffic mismatch")
	}
	for _, op := range x.r.Operations {
		if op.Completions != 1 || op.CompleteNS <= op.AdmitNS {
			t.Fatal("completion or time contract violated", op)
		}
	}
	t.Logf("page_bytes=4096 owner=%d pa=%#x requests=3 completions=3 walks=2 remote=2 migrations=0 genuine_faults=0 end_ns=%.0f; private TLBs are NOT GPU-local PTE visibility", initial.DeviceID, initial.PAddr, x.now())
}

func TestArchitectureCoalescedOriginsDiagnostic(t *testing.T) {
	x := p7New(t, 2, false, "native", nil, nil)
	a := p3Issue(x.fixture, 2, 0, x.addr, 0, x.now()+1)
	b := p3Issue(x.fixture, 2, 1, x.addr, 64, x.now()+1)
	x.run()
	x.verifyOp(a)
	x.verifyOp(b)
	x.finish(t)
	records := p7Records(t, x)
	if architectureCount(records, "tlb_miss", "L2") != 1 || architectureCount(records, "tlb_merge", "L2") != 1 || architectureCount(records, "page_walk", "") != 1 || architectureCount(records, "demand_access", "") != 2 {
		t.Fatal("MSHR transaction count differs from originating request count")
	}
	roots := map[string]int{}
	for _, r := range records {
		if r.Type == "demand_access" {
			if r.GPU != 2 || r.PID != uint32(x.pid) || r.VPN != uint64(x.addr)/pageBytes {
				t.Fatal("incorrect origin", r)
			}
			roots[r.RootID] = r.CU
		}
	}
	cuA, foundA := roots[a.req.Meta().ID]
	cuB, foundB := roots[b.req.Meta().ID]
	if len(roots) != 2 || !foundA || !foundB || cuA != 0 || cuB != 1 || a.Completions != 1 || b.Completions != 1 {
		t.Fatal("merged downstream service lost authentic CU/root completions", roots)
	}
	if x.snapshot().Page != x.r.Initial.Page || len(x.events(0, isMigration)) != 0 || len(x.events(0, isRemote)) != 2 {
		t.Fatal("unexpected ownership/traffic change")
	}
	t.Logf("same-time CU0/CU1 origins=2 L2_miss=1 L2_merge=1 walks=1 completions=2 remote=2 end_ns=%.0f; genuine-fault coalescing NOT IMPLEMENTED", x.now())
}
