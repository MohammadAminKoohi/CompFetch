package replay

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/traceadapter"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
)

func TestP6C01PositiveActualAdapterBridge(t *testing.T) {
	root, e := filepath.Abs("../../../..")
	check(t, e)
	dir := filepath.Join(root, "results/libra/p03/validated-metadata/controlled-1")
	c := DefaultConfig()
	c.Mode = "counterfactual"
	c.Format = "controlled"
	c.Trace = filepath.Join(dir, "TestP3Controlled_remote-on.jsonl")
	c.Manifest = filepath.Join(dir, "TestP3Controlled_remote-on.json")
	a, e := Hash(c.Trace)
	check(t, e)
	b, e := Hash(c.Manifest)
	check(t, e)
	c.Integrity = &Binding{a, b}
	c.Trigger = traceadapter.SyntheticFirstMiss
	c.Evidence = string(mmp.SyntheticThreshold)
	c.Costs = ppc.Tier1DiagnosticCosts()
	file, e := os.Open(c.Trace)
	check(t, e)
	var records []lt.Record
	check(t, lt.Read(file, func(r lt.Record) error { records = append(records, r); return nil }))
	check(t, file.Close())
	first := records[0]
	miss := lt.Record{}
	for _, candidate := range records {
		if candidate.Type == "tlb_miss" && candidate.Level != nil && *candidate.Level == "L2" {
			miss = candidate
			break
		}
	}
	if first.GPU != 2 || miss.Type != "tlb_miss" || *miss.Level != "L2" {
		t.Fatal("unexpected preserved fixture", records[:2])
	}
	s1 := event(first).Source
	s1.GPU = 1
	s2 := event(miss).Source
	vpn := first.VPN
	c.Model = &ModelConfig{Origin: "synthetic_fixture", Initial: []Placement{{ppc.PageKey{PID: s1.PID, VPN: vpn}, 1}, {ppc.PageKey{PID: s1.PID, VPN: vpn + 100}, 2}}, Capacity: []Space{{1, 100, true}, {2, 100, true}}, Retention: "retain_source", Completion: "zero_service_after_reference", AccessThreshold: 4}
	f := Fixture{Version: 1, Origin: "synthetic_fixture"}
	ev := event(first)
	ev.Source = s1
	ev.RequestID = "synthetic_owner_gpu_learning"
	cause := mmp.Cause{ID: "source1:learn", Sequence: first.EventID, TimeS: first.Time}
	f.Operations = append(f.Operations, Operation{Origin: f.Origin, Stage: "before", Kind: "learn", Cause: cause, Event: &ev})
	cause.ID = "source1:count"
	o := estimator.Observation{Page: estimator.Page{PID: s1.PID, GPU: 1, VPN: vpn}, Origin: s1, Cause: cause, Delta: 4, Owner: ptr(1), Label: mmp.SyntheticThreshold}
	f.Operations = append(f.Operations, Operation{Origin: f.Origin, Stage: "before", Kind: "observe", Cause: cause, Observation: &o})
	cause.ID = "source1:trigger"
	f.Operations = append(f.Operations, Operation{Origin: f.Origin, Stage: "before", Kind: "trigger", Cause: cause, Trigger: &mmp.FaultTrigger{Event: ev, Kind: mmp.Synthetic}})
	ev2 := event(miss)
	ev2.VPN = vpn + 100
	cause = mmp.Cause{ID: "source2:bind", Sequence: miss.EventID, TimeS: miss.Time}
	f.Operations = append(f.Operations, Operation{Origin: f.Origin, Stage: "after_learning", Kind: "bind", Cause: cause, Event: &ev2, Way: 0})
	cause.ID = "source2:counter"
	o2 := estimator.Observation{Page: estimator.Page{PID: s2.PID, GPU: 2, VPN: vpn + 100}, Origin: s2, Cause: cause, Delta: 28, Owner: ptr(2), Label: mmp.SyntheticThreshold}
	f.Operations = append(f.Operations, Operation{Origin: f.Origin, Stage: "after_learning", Kind: "observe", Cause: cause, Observation: &o2})
	c.Fixture = filepath.Join(t.TempDir(), "sidecar.json")
	writeJSON(t, c.Fixture, f)
	r, audit := runGood(t, c)
	if len(r.Handoffs) != 2 {
		t.Fatal(r.Handoffs)
	}
	h := r.Handoffs[1]
	if h.Prediction.Event != event(miss) || *h.Prediction.Initiating.EstimatedAccesses != 28 || h.Prediction.Initiating.EstimateEvidence.Token.VPN != vpn+100 || h.Batch.Source != s2 || h.Batch.RequestID != miss.RequestID {
		t.Fatal("actual adapter handoff metadata changed", h)
	}
	if h.Batch.Entries[0].Benefit != "8880" || h.Batch.Entries[0].Action != ppc.Migrate || r.PPC.Confirmed != 1 || *page(r, s1.PID, vpn).Owner != 2 {
		t.Fatal(h.Batch, r.PPC)
	}
	foundObservedOwner1 := false
	for _, v := range audit {
		if v.Kind == "observed_record" {
			var rec lt.Record
			check(t, json.Unmarshal(v.Data, &rec))
			if rec.Type == "pte_map" && *rec.OwnerAfter == 1 {
				foundObservedOwner1 = true
			}
		}
	}
	if !foundObservedOwner1 {
		t.Fatal("hypothetical owner overwrote observed trace")
	}
	save(t, struct {
		Sidecar Fixture
		Config  Config
	}{f, c}, "actual P3 miss, count28 -> PPC benefit8880; observed owner1 remains in audit; logical owner2", r)
	if out := os.Getenv("LIBRA_P6_OUT"); out != "" {
		dir := filepath.Join(out, "fixtures", "L-actual-p3-counterfactual")
		check(t, os.MkdirAll(dir, 0755))
		writeJSON(t, filepath.Join(dir, "sidecar.json"), f)
		writeJSON(t, filepath.Join(dir, "model.json"), c.Model)
		writeJSON(t, filepath.Join(dir, "costs.json"), c.Costs)
		writeJSON(t, filepath.Join(dir, "binding.json"), c.Integrity)
	}
}

func TestEmptyTraceOptionsPreserveDisabledAudit(t *testing.T) {
	c := realConfig(t, "fir-1-on")
	p, e := mmp.New(mmp.DefaultConfig())
	check(t, e)
	kinds := []string{}
	conn, e := pipeline.New(p, pipeline.Config{}, estimator.DefaultConfig(), ppc.DefaultConfig(), func(a pipeline.Audit) error { kinds = append(kinds, a.Kind); return nil })
	check(t, e)
	tc := traceadapter.DefaultConfig()
	tc.TriggerMode = traceadapter.SyntheticFirstMiss
	_, e = conn.TraceFile(c.Trace, c.Manifest, c.Format, tc, nil)
	check(t, e)
	if len(kinds) != 11 {
		t.Fatal("default disabled path gained host observation records", kinds)
	}
	for _, k := range kinds {
		if k != "handoff" {
			t.Fatal("disabled path changed default hook behavior", k)
		}
	}
}
