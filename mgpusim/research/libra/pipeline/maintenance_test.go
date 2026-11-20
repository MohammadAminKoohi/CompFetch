package pipeline

import (
	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	"reflect"
	"testing"
)

func TestMonitorRetainedAcrossLongSequentialStream(t *testing.T) {
	c, _ := fresh(t, DefaultConfig())
	for i := uint64(0); i < 700; i++ {
		learn(t, c, source, i+2, 100+i)
	}
	before, _ := c.MMP.Snapshot(source)
	if before.Ways[0].LastVPN != 799 || before.Ways[0].MonitoringVPN == nil || *before.Ways[0].MonitoringVPN != 100 {
		t.Fatal("monitor was reselected or way learning changed", before)
	}
	observe(t, c, source, 702, 100, 28)
	h := trigger(t, c, source, 703, 800)
	if h.Prediction.Initiating.EstimatedAccesses == nil || *h.Prediction.Initiating.EstimatedAccesses != 28 || len(h.Prediction.Candidates) != 4 {
		t.Fatal("retained monitor did not feed real prediction", h)
	}
	for _, d := range h.Batch.Entries {
		if d.UsedRequesterEstimate == nil || *d.UsedRequesterEstimate != 28 {
			t.Fatal("retained monitor estimate lost at handoff", d)
		}
	}
	conserved(t, c)
}

func TestRejectedProcessResetPreservesAllComponents(t *testing.T) {
	c, _, _ := live(t, 28)
	owner(t, c, 17, 300, 1, 10)
	before, _ := c.MMP.Snapshot(source)
	estimatorBefore := c.Estimator.Snapshot()
	pageBefore := page(t, c, 17, 101)
	if err := c.ResetProcess(17, stamp("stale-reset", 6)); err == nil {
		t.Fatal("stale process reset accepted")
	}
	after, exists := c.MMP.Snapshot(source)
	if !exists || !reflect.DeepEqual(before, after) || !reflect.DeepEqual(estimatorBefore, c.Estimator.Snapshot()) || !reflect.DeepEqual(pageBefore, page(t, c, 17, 101)) {
		t.Fatal("rejected process reset partially cleared MMAT/estimator/PPC")
	}
	if err := c.ResetProcess(0, stamp("invalid-reset", 11)); err == nil {
		t.Fatal("invalid process accepted")
	}
	check(t, c.ResetProcess(17, stamp("valid-reset", 12)))
	if _, exists := c.MMP.Snapshot(source); exists {
		t.Fatal("valid process reset retained MMAT")
	}
	if _, exists := c.PPC.Snapshot(ppc.PageKey{PID: 17, VPN: 101}); exists {
		t.Fatal("valid process reset retained PPC")
	}
	conserved(t, c)
}

func TestMaintenanceRejectedOrderDoesNotAge(t *testing.T) {
	c, _, _ := live(t, 28)
	owner(t, c, 17, 300, 1, 10)
	before, _ := c.MMP.Snapshot(source)
	if err := c.Maintenance(1, stamp("stale-maintenance", 6), false, true); err == nil {
		t.Fatal("invalid global order accepted")
	}
	after, _ := c.MMP.Snapshot(source)
	if before.Ways[0].AccessCount != after.Ways[0].AccessCount {
		t.Fatal("rejected maintenance partially aged MMAT")
	}
}

func TestMaintenanceBoundedBatchAndReset(t *testing.T) {
	mc := mmp.DefaultConfig()
	mc.MaxObservedMisses = 3
	p, e := mmp.New(mc)
	check(t, e)
	c, e := New(p, DefaultConfig(), estimator.DefaultConfig(), ppc.DefaultConfig(), nil)
	check(t, e)
	other := source
	other.CU = 1
	learn(t, c, source, 1, 100)
	learn(t, c, other, 2, 200)
	observe(t, c, source, 3, 100, 4)
	observe(t, c, other, 4, 200, 4)
	if e := c.Maintenance(1, stamp("budget", 5), false, true); e == nil {
		t.Fatal("maintenance exceeded update ledger")
	}
	for _, s := range []mmp.Source{source, other} {
		state, _ := p.Snapshot(s)
		if state.Ways[0].AccessCount != 4 {
			t.Fatal("batch partially aged", state)
		}
	}
	observe(t, c, source, 6, 100, 4)
	check(t, c.Reset(stamp("reset-full-ledger", 7)))
	if _, ok := p.Snapshot(source); ok {
		t.Fatal("reset blocked by full ledger")
	}
}
