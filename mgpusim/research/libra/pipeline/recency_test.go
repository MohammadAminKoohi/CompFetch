package pipeline

import (
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"math"
	"reflect"
	"testing"
)

type paperMaintenance interface {
	PPCMaintenance(uint64, mmp.Cause, bool) error
}

func TestP8TMaintenanceObservationBoundary(t *testing.T) {
	c, audit, _ := live(t, 28)
	w := false
	r := lt.Record{SchemaVersion: 1, EventID: 8, GPU: 1, CU: 0, CUName: "GPU[1].SA[0].CU[0]", PID: 17, RequestID: "boundary", RootID: "boundary", VA: 4096, VPN: 1, PageBytes: 4096, Type: "demand_access", Write: &w, Class: "coalesced_cu_request", Path: "vector", Component: "GPU[1].SA[0].CU[0].ToVectorMem"}
	r.Time = 99.6e-9
	check(t, c.MaintenanceAtObservation(r, 100, false))
	if c.epoch != 0 {
		t.Fatal("maintenance fired before actual deadline", c.epoch)
	}
	r.Time = 100e-9
	check(t, c.MaintenanceAtObservation(r, 100, false))
	if c.epoch != 1 || (*audit)[len(*audit)-1].Kind != "ppc_maintenance" {
		t.Fatal("missing observed deadline/audit")
	}
	n := len(*audit)
	check(t, c.MaintenanceAtObservation(r, 100, false))
	if len(*audit) != n {
		t.Fatal("duplicate deadline applied twice")
	}
	r.EventID++
	r.Time = 300e-9
	check(t, c.MaintenanceAtObservation(r, 100, false))
	if c.epoch != 3 {
		t.Fatal("missed deadlines not delivered in order")
	}
	for _, bad := range []float64{200e-9, 102800e-9, math.NaN(), math.Inf(1), 1e30} {
		r.Time = bad
		n = len(*audit)
		if c.MaintenanceAtObservation(r, 100, false) == nil || c.epoch != 3 || len(*audit) != n {
			t.Fatal("invalid clock changed state", bad)
		}
	}
	check(t, c.MaintenanceAtObservation(lt.Record{}, 0, false))
}

func TestP8TPPCMaintenanceScope(t *testing.T) {
	c, _, _ := live(t, 28)
	f, ok := interface{}(c).(paperMaintenance)
	if !ok {
		t.Fatal("paper-scoped PPC maintenance unavailable; existing coupled maintenance also ages MMAT")
	}
	before, _ := c.MMP.Snapshot(source)
	_, proof := c.MMP.ReadAccessEstimate(source, 0)
	k := ppc.PageKey{PID: 17, VPN: 101}
	p0 := page(t, c, 17, 101)
	check(t, f.PPCMaintenance(1, stamp("paper-maintenance", 6), true))
	after, _ := c.MMP.Snapshot(source)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("PPC maintenance altered MMAT/monitor generation or count")
	}
	p1 := page(t, c, 17, 101)
	if *p1.Demands[1].Value != 14 || p1.RecentUse || p1.RecentMigration || *p1.Owner != *p0.Owner {
		t.Fatal("wrong paper decay/flags", p1)
	}
	check(t, f.PPCMaintenance(1, stamp("duplicate-epoch", 7), true))
	if *page(t, c, 17, 101).Demands[1].Value != 14 {
		t.Fatal("epoch decayed twice")
	}
	check(t, f.PPCMaintenance(2, stamp("next-epoch", 8), true))
	if _, ok := c.PPC.Snapshot(k); ok {
		t.Fatal("previously unused record retained without pending action")
	}
	if proof == nil || !c.MMP.MonitorValid(proof.Token) {
		t.Fatal("PPC eviction retired unrelated MMAT lease")
	}
	conserved(t, c)
}
