package ppc

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
)

func cause(id string, n uint64) mmp.Cause { return mmp.Cause{ID: id, Sequence: n} }
func ptr[T any](v T) *T                   { return &v }
func configured(t *testing.T, gpus ...int) *Coordinator {
	t.Helper()
	cfg := DefaultConfig()
	if len(gpus) > 0 {
		cfg.GPUs = gpus
	}
	cfg.Costs = Tier1DiagnosticCosts()
	c, e := New(cfg)
	if e != nil {
		t.Fatal(e)
	}
	for _, g := range cfg.GPUs {
		if e = c.SetCapacity(Capacity{GPU: g, FreePages: ptr(uint64(10)), CanMap: ptr(true), Cause: cause(fmt.Sprintf("cap%d", g), 1), Evidence: "synthetic_capacity"}); e != nil {
			t.Fatal(e)
		}
	}
	return c
}
func prediction(g int, pid, vpn uint64, count *uint64, n uint64) mmp.Prediction {
	return mmp.Prediction{Event: mmp.Event{Source: mmp.Source{GPU: g, CU: 0, PID: pid}, Sequence: n, RequestID: fmt.Sprintf("request-%d-%d", g, n), VPN: vpn}, Kind: mmp.Synthetic, Initiating: &mmp.Candidate{VPN: vpn, EstimatedAccesses: count}, Candidates: []mmp.Candidate{}}
}
func submit(t *testing.T, c *Coordinator, p mmp.Prediction) Decision {
	t.Helper()
	b, e := c.SubmitPrediction(p, "synthetic_ppc_fixture")
	if e != nil || len(b.Entries) != 1 {
		t.Fatal(b, e)
	}
	return b.Entries[0]
}
func state(t *testing.T, c *Coordinator, k PageKey) PageState {
	t.Helper()
	s, ok := c.Snapshot(k)
	if !ok {
		t.Fatal("missing page")
	}
	return s
}
func own(t *testing.T, c *Coordinator, k PageKey, g int, n uint64) {
	t.Helper()
	if e := c.RecordOwner(Ownership{Page: k, Owner: ptr(g), Cause: cause(fmt.Sprintf("owner:%d:%d:%d", k.PID, k.VPN, n), n), Evidence: "synthetic_owner"}); e != nil {
		t.Fatal(e)
	}
}
func completed(t *testing.T, c *Coordinator, d Decision, n uint64, status string) Outcome {
	t.Helper()
	o := Outcome{DecisionID: d.ID, Page: d.Request.Page, Cause: cause(fmt.Sprintf("outcome:%s:%d", d.ID, n), n), Status: status, From: *d.From, To: d.To, Evidence: "synthetic_offline_outcome"}
	r, e := c.Resolve(o)
	if e != nil || r.Status != status {
		t.Fatal(r, e)
	}
	return o
}
func conserved(t *testing.T, c *Coordinator) {
	t.Helper()
	s := c.SnapshotStats()
	if s.Proposals != s.Confirmed+s.Failed+s.TimedOut+s.Cancelled+s.Pending {
		t.Fatal("proposal conservation", s)
	}
	if s.Evaluations != s.Proposals+s.NoOps+s.Defers+s.Rejects {
		t.Fatal("decision conservation", s)
	}
}

func TestEquation2AndUnits(t *testing.T) {
	for _, v := range []struct {
		name         string
		from, to     uint64
		remote, cost uint64
		benefit      string
		yes          bool
	}{{"positive", 4, 28, 370, 4648, "8880", true}, {"negative", 28, 4, 370, 4648, "-8880", false}, {"equality", 4, 14, 370, 3700, "3700", false}, {"above", 4, 15, 370, 3700, "4070", true}, {"raw_not_incremental", 0, 13, 370, 4648, "4810", true}, {"incremental_diagnostic_differs", 0, 13, 302, 4648, "3926", false}, {"wide_overflow", 0, math.MaxUint64, math.MaxUint64, math.MaxUint64, "340282366920938463426481119284349108225", true}} {
		t.Run(v.name, func(t *testing.T) {
			b, yes, e := Equation2(Costs{Remote: Duration{v.remote, "ns"}, Migration: Duration{v.cost, "ns"}, Evidence: "synthetic_units"}, v.from, v.to)
			if e != nil || b != v.benefit || yes != v.yes {
				t.Fatal(b, yes, e)
			}
		})
	}
	if _, _, e := Equation2(Costs{Remote: Duration{370, "ns"}, Migration: Duration{4648, "ps"}, Evidence: "bad"}, 1, 20); e == nil {
		t.Fatal("mixed units accepted")
	}
}
func TestDecisionCases(t *testing.T) {
	for _, tc := range []struct {
		name              string
		owner             int
		source, requester *uint64
		cost              uint64
		action            Action
		reason            string
	}{{"profitable", 1, ptr(uint64(4)), ptr(uint64(28)), 4648, Migrate, "benefit_exceeds_cost"}, {"unprofitable", 1, ptr(uint64(4)), ptr(uint64(10)), 4648, MapRemotePTEOnly, "not_profitable"}, {"equality", 1, ptr(uint64(4)), ptr(uint64(14)), 3700, MapRemotePTEOnly, "not_profitable"}, {"owner_highest", 1, ptr(uint64(28)), ptr(uint64(4)), 4648, MapRemotePTEOnly, "owner_has_highest_demand"}, {"source_unknown_init0", 1, nil, ptr(uint64(28)), 4648, Migrate, "benefit_exceeds_cost"}, {"requester_unknown_init0", 1, ptr(uint64(4)), nil, 4648, MapRemotePTEOnly, "owner_has_highest_demand"}, {"both_unknown_init0", 1, nil, nil, 4648, MapRemotePTEOnly, "owner_has_highest_demand"}, {"known_zero", 1, ptr(uint64(0)), ptr(uint64(28)), 4648, Migrate, "benefit_exceeds_cost"}} {
		t.Run(tc.name, func(t *testing.T) {
			c := configured(t)
			c.cfg.Costs.Migration.Value = tc.cost
			k := PageKey{7, 100}
			own(t, c, k, tc.owner, 1)
			submit(t, c, prediction(1, 7, 100, tc.source, 2))
			d := submit(t, c, prediction(2, 7, 100, tc.requester, 3))
			s := state(t, c, k)
			if d.Action != tc.action || d.Reason != tc.reason || *s.Owner != 1 || !reflect.DeepEqual(s.Demands[2].Value, tc.requester) {
				t.Fatal(d, s)
			}
			conserved(t, c)
		})
	}
	t.Run("cpu_first_touch_proposal", func(t *testing.T) {
		c := configured(t)
		k := PageKey{7, 100}
		own(t, c, k, 0, 1)
		d := submit(t, c, prediction(2, 7, 100, ptr(uint64(28)), 2))
		if d.Action != Migrate || d.Reason != "cpu_first_touch_logical" || d.To != 2 || *state(t, c, k).Owner != 0 {
			t.Fatal(d)
		}
		completed(t, c, d, 3, "success")
		if *state(t, c, k).Owner != 2 {
			t.Fatal("confirmation not applied")
		}
		conserved(t, c)
	})
	t.Run("cpu_first_touch_nil_estimate", func(t *testing.T) {
		c := configured(t)
		k := PageKey{7, 101}
		own(t, c, k, 0, 1)
		d := submit(t, c, prediction(2, 7, 101, nil, 2))
		if d.Action != Migrate || d.Reason != "cpu_first_touch_logical" || d.To != 2 || *state(t, c, k).Owner != 0 {
			t.Fatal("CPU first-touch must migrate even with nil requester estimate", d)
		}
		if state(t, c, k).Demands[2].Value != nil {
			t.Fatal("nil requester estimate provenance must remain nil")
		}
		conserved(t, c)
	})
	t.Run("unknown_owner_and_cost", func(t *testing.T) {
		c := configured(t)
		d := submit(t, c, prediction(2, 7, 100, ptr(uint64(28)), 2))
		if d.Action != Defer || d.Reason != "unknown_owner" {
			t.Fatal(d)
		}
		own(t, c, PageKey{7, 100}, 1, 3)
		c.cfg.Costs = nil
		submit(t, c, prediction(1, 7, 100, ptr(uint64(4)), 4))
		d = submit(t, c, prediction(2, 7, 100, ptr(uint64(28)), 5))
		if d.Action != Defer || d.Reason != "unknown_cost" {
			t.Fatal(d)
		}
	})
}
func TestArgmaxAndIdentityIsolation(t *testing.T) {
	for _, ids := range [][]int{{1, 2}, {4, 2, 1, 3}, {8, 7, 6, 5, 4, 3, 2, 1}} {
		t.Run(fmt.Sprint(len(ids)), func(t *testing.T) {
			c := configured(t, ids...)
			k := PageKey{7, 100}
			own(t, c, k, 1, 1)
			submit(t, c, prediction(1, 7, 100, ptr(uint64(4)), 2))
			for i, g := range c.cfg.GPUs {
				if g == 1 {
					continue
				}
				d := submit(t, c, prediction(g, 7, 100, ptr(uint64(28)), uint64(i+3)))
				if d.Action == Migrate {
					completed(t, c, d, uint64(i+3), "failure")
				}
			}
			d := submit(t, c, prediction(1, 7, 100, ptr(uint64(4)), 20))
			if d.Action != Migrate || d.To != 2 {
				t.Fatal("argmax/tie not deterministic", d)
			}
			s := state(t, c, k)
			if *s.Owner != 1 || *s.Demands[1].Value != 4 || *s.Demands[2].Value != 28 {
				t.Fatal(s)
			}
			conserved(t, c)
		})
	}
	t.Run("same_VPN_different_PID", func(t *testing.T) {
		c := configured(t)
		own(t, c, PageKey{7, 100}, 1, 1)
		own(t, c, PageKey{8, 100}, 2, 1)
		submit(t, c, prediction(1, 7, 100, ptr(uint64(4)), 2))
		submit(t, c, prediction(2, 8, 100, ptr(uint64(28)), 3))
		if *state(t, c, PageKey{7, 100}).Owner != 1 || *state(t, c, PageKey{8, 100}).Owner != 2 || state(t, c, PageKey{7, 100}).Demands[2].Value != nil {
			t.Fatal("PID isolation failed")
		}
	})
}
func TestPendingOutcomesRetriesAndRecentMigration(t *testing.T) {
	for _, status := range []string{"success", "failure", "timeout", "cancel"} {
		t.Run(status, func(t *testing.T) {
			c := configured(t)
			k := PageKey{7, 100}
			own(t, c, k, 1, 1)
			submit(t, c, prediction(1, 7, 100, ptr(uint64(4)), 2))
			p := prediction(2, 7, 100, ptr(uint64(28)), 3)
			d := submit(t, c, p)
			dup, e := c.SubmitPrediction(p, "synthetic_ppc_fixture")
			if e != nil || !dup.Duplicate || dup.Entries[0].Action != NoOp {
				t.Fatal(dup, e)
			}
			wait := submit(t, c, prediction(2, 7, 100, ptr(uint64(30)), 4))
			if wait.Action != Defer || wait.Reason != "pending_action" || len(state(t, c, k).Waiting) != 1 {
				t.Fatal(wait)
			}
			if e = c.Maintenance(1, cause("maint", 5)); e != nil {
				t.Fatal(e)
			}
			if state(t, c, k).Pending == nil {
				t.Fatal("pending lost across maintenance")
			}
			o := completed(t, c, d, 6, status)
			oldOwner := 1
			if status == "success" {
				oldOwner = 2
			}
			if *state(t, c, k).Owner != oldOwner {
				t.Fatal("unconfirmed owner update")
			}
			if r, e := c.Resolve(o); e != nil || r.Status != "ignored_duplicate" {
				t.Fatal(r, e)
			}
			resumed, e := c.Resume(k, cause("resume", 7))
			if e != nil || len(resumed) != 1 || len(state(t, c, k).Waiting) != 0 {
				t.Fatal(resumed, e)
			}
			if status == "success" && resumed[0].Action != NoOp {
				t.Fatal(resumed)
			}
			if status != "success" && resumed[0].Action != Migrate {
				t.Fatal(resumed)
			}
			conserved(t, c)
		})
	}
	t.Run("ping_pong_guard", func(t *testing.T) {
		c := configured(t)
		k := PageKey{7, 100}
		own(t, c, k, 1, 1)
		submit(t, c, prediction(1, 7, 100, ptr(uint64(4)), 2))
		d := submit(t, c, prediction(2, 7, 100, ptr(uint64(28)), 3))
		completed(t, c, d, 4, "success")
		d = submit(t, c, prediction(1, 7, 100, ptr(uint64(255)), 5))
		if d.Action != MapRemotePTEOnly || d.Reason != "recent_migration" {
			t.Fatal(d)
		}
		completed(t, c, d, 6, "success")
		if e := c.Maintenance(1, cause("maint", 7)); e != nil {
			t.Fatal(e)
		}
		d = submit(t, c, prediction(1, 7, 100, ptr(uint64(255)), 8))
		if d.Action != Migrate || d.To != 1 {
			t.Fatal(d)
		}
		conserved(t, c)
	})
	t.Run("owner_mismatch_reassignment_late_result", func(t *testing.T) {
		c := configured(t)
		k := PageKey{7, 100}
		own(t, c, k, 1, 1)
		submit(t, c, prediction(1, 7, 100, ptr(uint64(4)), 2))
		d := submit(t, c, prediction(2, 7, 100, ptr(uint64(28)), 3))
		bad := Outcome{DecisionID: d.ID, Page: k, From: 2, To: 2, Cause: cause("bad", 4), Status: "success", Evidence: "synthetic"}
		if _, e := c.Resolve(bad); e == nil {
			t.Fatal("wrong owner accepted")
		}
		submit(t, c, prediction(2, 7, 100, ptr(uint64(28)), 4))
		if e := c.RecordOwner(Ownership{Page: k, Owner: ptr(2), Cause: cause("reassign", 5), Evidence: "synthetic_reassignment", Reassigned: true}); e != nil {
			t.Fatal(e)
		}
		bad.From = 1
		bad.Cause = cause("late", 6)
		if r, e := c.Resolve(bad); e != nil || r.Status != "ignored_stale" {
			t.Fatal(r, e)
		}
		ready, e := c.Resume(k, cause("ready", 7))
		if e != nil || len(ready) != 1 || ready[0].Action != Reject || ready[0].Reason != "page_reassigned" {
			t.Fatal(ready, e)
		}
		conserved(t, c)
	})
}
func TestCapacityMaintenanceAndReset(t *testing.T) {
	t.Run("out_of_capacity", func(t *testing.T) {
		c := configured(t)
		c.SetCapacity(Capacity{GPU: 2, FreePages: ptr(uint64(0)), CanMap: ptr(true), Cause: cause("full", 1), Evidence: "synthetic"})
		k := PageKey{7, 100}
		own(t, c, k, 1, 1)
		submit(t, c, prediction(1, 7, 100, ptr(uint64(4)), 2))
		d := submit(t, c, prediction(2, 7, 100, ptr(uint64(28)), 3))
		if d.Action != Reject || d.Reason != "out_of_capacity" || *state(t, c, k).Owner != 1 {
			t.Fatal(d)
		}
	})
	t.Run("source_not_reclaimed_and_capacity_retry", func(t *testing.T) {
		c := configured(t)
		k := PageKey{7, 100}
		own(t, c, k, 1, 1)
		submit(t, c, prediction(1, 7, 100, ptr(uint64(4)), 2))
		d := submit(t, c, prediction(2, 7, 100, ptr(uint64(28)), 3))
		oldCap, _, _ := c.CapacitySnapshot(1)
		if e := c.SetCapacity(Capacity{GPU: 2, FreePages: ptr(uint64(99)), Cause: cause("bad-cap", 4), Evidence: "synthetic"}); e == nil {
			t.Fatal("reserved capacity overwritten")
		}
		completed(t, c, d, 4, "success")
		cap, _, _ := c.CapacitySnapshot(1)
		if *cap.FreePages != *oldCap.FreePages {
			t.Fatal("invented source reclamation")
		}
		cap, _, _ = c.CapacitySnapshot(2)
		if *cap.FreePages != 9 {
			t.Fatal(cap)
		}
	})
	t.Run("age_unknown_stale_eviction", func(t *testing.T) {
		c := configured(t)
		k := PageKey{7, 100}
		own(t, c, k, 1, 1)
		submit(t, c, prediction(1, 7, 100, ptr(uint64(8)), 2))
		d := submit(t, c, prediction(2, 7, 100, nil, 3))
		if d.Action != MapRemotePTEOnly {
			t.Fatal(d)
		}
		completed(t, c, d, 3, "success")
		c.Maintenance(1, cause("m1", 4))
		s := state(t, c, k)
		if *s.Demands[1].Value != 4 || s.Demands[2].Value != nil || s.RecentUse {
			t.Fatal(s)
		}
		c.Maintenance(2, cause("m2", 5))
		if _, ok := c.Snapshot(k); ok {
			t.Fatal("unused record not evicted")
		}
		d = submit(t, c, prediction(2, 7, 100, ptr(uint64(28)), 6))
		if d.Action != Defer || d.Reason != "unknown_owner" {
			t.Fatal(d)
		}
	})
	t.Run("reset_cancels_and_preserves_other_PID", func(t *testing.T) {
		c := configured(t)
		a, b := PageKey{7, 100}, PageKey{8, 100}
		own(t, c, a, 1, 1)
		own(t, c, b, 2, 1)
		submit(t, c, prediction(1, 7, 100, ptr(uint64(4)), 2))
		d := submit(t, c, prediction(2, 7, 100, ptr(uint64(28)), 3))
		if e := c.ResetProcess(7, cause("reset", 4)); e != nil {
			t.Fatal(e)
		}
		if _, ok := c.Snapshot(a); ok {
			t.Fatal("PID survived")
		}
		if _, ok := c.Snapshot(b); !ok {
			t.Fatal("unrelated PID lost")
		}
		o := Outcome{DecisionID: d.ID, Page: a, From: 1, To: 2, Cause: cause("late", 5), Status: "success", Evidence: "synthetic"}
		if r, e := c.Resolve(o); e != nil || r.Status != "ignored_stale" {
			t.Fatal(r, e)
		}
		conserved(t, c)
		c.Reset()
		if _, ok := c.Snapshot(b); ok {
			t.Fatal("workload survived")
		}
	})
}
