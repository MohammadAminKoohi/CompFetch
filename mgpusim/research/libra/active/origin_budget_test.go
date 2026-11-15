package active

import (
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"testing"
)

// Host recording capacity only. The action/port/native capacities are unchanged.
func TestP10MOriginRecordingCapacity(t *testing.T) {
	f := deferredFixture(t, true, 2000000)
	if f.x.cfg.MaxObservations != 2000000 || f.x.cfg.MaxActions != 64 || len(f.x.queue) != 0 || f.x.current != nil {
		t.Fatal("recording budget changed native admission")
	}
	// Exercise the same finite overflow guard without allocating millions of
	// host records. Updating an existing identity consumes no second slot.
	f.x.cfg.MaxObservations = len(f.x.seen) + 1
	write := false
	r := lt.Record{SchemaVersion: lt.Version, EventID: f.x.last.EventID + 1, RequestID: "budget-existing", RootID: "budget-existing", Class: "controlled-budget-only", Component: "GPU[1].SA[0].CU[0].ToVectorMem", CUName: "GPU[1].SA[0].CU[0]", GPU: 1, CU: 0, PID: uint32(f.ctx.ProcessID()), VA: uint64(f.pages[0]), VPN: uint64(f.pages[0]) / 4096, PageBytes: 4096, Path: "vector", Type: "demand_access", Write: &write}
	if e := f.x.Observe(r); e != nil {
		t.Fatal(e)
	}
	r.EventID++
	if e := f.x.Observe(r); e != nil {
		t.Fatal("existing identity exhausted ledger", e)
	}
	n := len(f.x.seen)
	r.EventID++
	r.RequestID = "budget-overflow"
	if e := f.x.Observe(r); e == nil || len(f.x.seen) != n || len(f.x.queue) != 0 || f.x.current != nil {
		t.Fatal("overflow changed recording or native work", e)
	}
}
