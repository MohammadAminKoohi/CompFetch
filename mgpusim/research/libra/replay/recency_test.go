package replay

import (
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	"testing"
)

func TestP8TPPCMaintenancePendingReservations(t *testing.T) {
	f := coordinatedFixture(28)
	o := operation("ppc_maintenance", 10)
	o.Epoch = 1
	o.ClearTriggers = true
	f.Operations = append(f.Operations, o)
	o = operation("trigger", 11)
	o.Trigger = &mmp.FaultTrigger{Event: eventAt(source, 11, 101), Kind: mmp.Synthetic}
	f.Operations = append(f.Operations, o)
	c := fixtureConfig(t, f)
	c.Costs = ppc.Tier1DiagnosticCosts()
	r, _ := runGood(t, c)
	p := page(r, 17, 101)
	if r.PPC.Pending != 1 || len(p.Waiting) != 1 || p.Owner == nil || *p.Owner != 1 || p.Pending == nil || p.Pending.ID != "ppc-1" || *p.Demands[2].Value != 14 {
		t.Fatal("maintenance changed physical proposal/owner or lost waiter", p, r.PPC)
	}
	// The pending physical action survives maintenance; only a matching outcome
	// may change ownership. This fixture is not physical migration evidence.
	o = operation("outcome", 12)
	o.Outcome = &ppc.Outcome{DecisionID: "ppc-1", Page: ppc.PageKey{PID: 17, VPN: 101}, Cause: o.Cause, Status: "success", From: 1, To: 2, Evidence: "synthetic_fixture"}
	f.Operations = append(f.Operations, o)
	c = fixtureConfig(t, f)
	c.Costs = ppc.Tier1DiagnosticCosts()
	r, _ = runGood(t, c)
	if p = page(r, 17, 101); p.Owner == nil || *p.Owner != 2 || r.PPC.Confirmed != 1 {
		t.Fatal(p, r.PPC)
	}
}
