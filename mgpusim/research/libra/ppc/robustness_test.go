package ppc

import (
	"math"
	"testing"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
)

func TestPPCBoundsProvenanceAndInvalidInput(t *testing.T) {
	for name, edit := range map[string]func(*mmp.Prediction){"cpu_requester": func(p *mmp.Prediction) { p.GPU = 0 }, "bad_CU": func(p *mmp.Prediction) { p.CU = -1 }, "bad_PID": func(p *mmp.Prediction) { p.PID = 0 }, "bad_VPN": func(p *mmp.Prediction) { p.Initiating.VPN = 1 << 36 }, "bad_time": func(p *mmp.Prediction) { p.TimeS = math.NaN() }, "genuine_fault": func(p *mmp.Prediction) { p.Kind = mmp.GenuineFarFault }, "missing_initiating": func(p *mmp.Prediction) { p.Initiating = nil }, "too_many": func(p *mmp.Prediction) { p.Candidates = make([]mmp.Candidate, 101) }} {
		t.Run(name, func(t *testing.T) {
			c := configured(t)
			p := prediction(1, 7, 100, ptr(uint64(28)), 2)
			edit(&p)
			if _, err := c.SubmitPrediction(p, "synthetic_ppc_fixture"); err == nil {
				t.Fatal("bad prediction accepted")
			}
			if c.SnapshotStats().InputPages != 0 {
				t.Fatal("rejected request mutated pages")
			}
		})
	}
	t.Run("unknown_is_not_zero", func(t *testing.T) {
		c := configured(t)
		p := prediction(1, 7, 100, nil, 2)
		d := submit(t, c, p)
		if d.Action != Defer || d.Reason != "insufficient_requester_estimate" || state(t, c, PageKey{7, 100}).Demands[1].Value != nil {
			t.Fatal(d)
		}
	})
	t.Run("known_without_provenance", func(t *testing.T) {
		c := configured(t)
		if _, err := c.SubmitPrediction(prediction(1, 7, 100, ptr(uint64(28)), 2), ""); err == nil {
			t.Fatal("fabricated origin accepted")
		}
	})
	t.Run("count_saturation", func(t *testing.T) {
		c := configured(t)
		submit(t, c, prediction(1, 7, 100, ptr(uint64(math.MaxUint64)), 2))
		if *state(t, c, PageKey{7, 100}).Demands[1].Value != 255 {
			t.Fatal("count wrapped")
		}
	})
	t.Run("multi_candidate_deduplication", func(t *testing.T) {
		c := configured(t)
		p := prediction(1, 7, 100, ptr(uint64(28)), 2)
		p.Candidates = []mmp.Candidate{{VPN: 101, EstimatedAccesses: ptr(uint64(28))}, {VPN: 101, EstimatedAccesses: ptr(uint64(28))}, {VPN: 102, EstimatedAccesses: nil}}
		b, err := c.SubmitPrediction(p, "synthetic_ppc_fixture")
		if err != nil || len(b.Entries) != 3 || b.Entries[0].Request.Speculative || !b.Entries[1].Request.Speculative || b.Entries[2].Request.Page.VPN != 102 {
			t.Fatal(b, err)
		}
		if c.SnapshotStats().DuplicatePages != 1 {
			t.Fatal("duplicate not accounted")
		}
	})
	t.Run("batch_capacity_atomic", func(t *testing.T) {
		cfg := DefaultConfig()
		cfg.MaxPages = 1
		c, _ := New(cfg)
		p := prediction(1, 7, 100, nil, 1)
		p.Candidates = []mmp.Candidate{{VPN: 101}}
		if _, err := c.SubmitPrediction(p, ""); err == nil {
			t.Fatal("table overcommitted")
		}
		if _, ok := c.Snapshot(PageKey{7, 100}); ok {
			t.Fatal("partial page inserted")
		}
	})
	t.Run("capacity_snapshot_retry_cannot_reinflate", func(t *testing.T) {
		c := configured(t)
		v := Capacity{GPU: 2, FreePages: ptr(uint64(10)), CanMap: ptr(true), Cause: cause("explicit-cap", 1), Evidence: "synthetic"}
		c.SetCapacity(v)
		own(t, c, PageKey{7, 100}, 1, 1)
		submit(t, c, prediction(1, 7, 100, ptr(uint64(4)), 2))
		d := submit(t, c, prediction(2, 7, 100, ptr(uint64(28)), 3))
		completed(t, c, d, 4, "success")
		if err := c.SetCapacity(v); err != nil {
			t.Fatal(err)
		}
		snap, _, _ := c.CapacitySnapshot(2)
		if *snap.FreePages != 9 {
			t.Fatal("duplicate snapshot re-created capacity")
		}
	})
}
func TestMappingAndOwnerEpochSafety(t *testing.T) {
	t.Run("mapping_receipt_is_not_owner", func(t *testing.T) {
		c := configured(t)
		k := PageKey{7, 100}
		own(t, c, k, 1, 1)
		submit(t, c, prediction(1, 7, 100, ptr(uint64(10)), 2))
		d := submit(t, c, prediction(2, 7, 100, ptr(uint64(11)), 3))
		if d.Action != MapRemotePTEOnly {
			t.Fatal(d)
		}
		completed(t, c, d, 4, "success")
		if *state(t, c, k).Owner != 1 {
			t.Fatal("mapping moved page")
		}
		d = submit(t, c, prediction(2, 7, 100, ptr(uint64(11)), 5))
		if d.Action != NoOp || d.Reason != "remote_mapping_already_confirmed" {
			t.Fatal(d)
		}
	})
	t.Run("mapping_unknown_or_unsupported", func(t *testing.T) {
		for _, support := range []*bool{nil, ptr(false)} {
			c := configured(t)
			c.SetCapacity(Capacity{GPU: 2, CanMap: support, Cause: cause("map", 1), Evidence: "synthetic"})
			k := PageKey{7, 100}
			own(t, c, k, 1, 1)
			submit(t, c, prediction(1, 7, 100, ptr(uint64(28)), 2))
			d := submit(t, c, prediction(2, 7, 100, ptr(uint64(4)), 3))
			if support == nil && (d.Action != Defer || d.Reason != "unknown_mapping_support") {
				t.Fatal(d)
			}
			if support != nil && (d.Action != Reject || d.Reason != "mapping_unsupported") {
				t.Fatal(d)
			}
		}
	})
	t.Run("revision_overflow_no_cancel", func(t *testing.T) {
		c := configured(t)
		k := PageKey{7, 100}
		own(t, c, k, 1, 1)
		submit(t, c, prediction(1, 7, 100, ptr(uint64(4)), 2))
		d := submit(t, c, prediction(2, 7, 100, ptr(uint64(28)), 3))
		c.pages[k].Revision = math.MaxUint64
		if err := c.RecordOwner(Ownership{Page: k, Owner: ptr(2), Cause: cause("overflow", 4), Evidence: "synthetic"}); err == nil {
			t.Fatal("revision wrapped")
		}
		if state(t, c, k).Pending == nil || state(t, c, k).Pending.ID != d.ID {
			t.Fatal("rejected owner update cancelled pending")
		}
		conserved(t, c)
	})
	t.Run("explicit_source_release_only", func(t *testing.T) {
		c := configured(t)
		k := PageKey{7, 100}
		own(t, c, k, 1, 1)
		submit(t, c, prediction(1, 7, 100, ptr(uint64(4)), 2))
		d := submit(t, c, prediction(2, 7, 100, ptr(uint64(28)), 3))
		o := Outcome{DecisionID: d.ID, Page: k, From: 1, To: 2, Cause: cause("confirm", 4), Status: "success", Evidence: "synthetic_offline_release_proof", SourceReleased: true}
		if _, err := c.Resolve(o); err != nil {
			t.Fatal(err)
		}
		s, _, _ := c.CapacitySnapshot(1)
		if *s.FreePages != 11 {
			t.Fatal("explicit release not accounted")
		}
		conserved(t, c)
	})
}
func TestPPCInvalidConfiguration(t *testing.T) {
	for _, edit := range []func(*Config){func(c *Config) { c.GPUs = []int{0} }, func(c *Config) { c.GPUs = []int{1, 1} }, func(c *Config) { c.MaxPages = 0 }, func(c *Config) { c.CountMax = 0 }, func(c *Config) { c.DecayShift = 64 }, func(c *Config) {
		c.Costs = &Costs{Remote: Duration{370, "ns"}, Migration: Duration{4648, "s"}, Evidence: "bad"}
	}} {
		cfg := DefaultConfig()
		edit(&cfg)
		if _, err := New(cfg); err == nil {
			t.Fatal("invalid config accepted")
		}
	}
}
