package libra

import (
	"bytes"
	"encoding/json"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/traceadapter"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"reflect"
	"testing"
)

// Task-specific same-stream assertion, not another replay engine. The existing
// P6 pipeline stream processes the captured records; only explicitly controlled
// trigger INPUTS and actual native outcome INPUTS from the original audit are
// supplied at their original causal positions. No Prediction is reconstructed,
// and no physical result is invented. Full P6 ReplayShadow is tested separately.
func assertUnifiedReplay(t *testing.T, x *p8Fixture) {
	t.Helper()
	max := uint64(x.u) / 4096
	mc := mmp.DefaultConfig()
	mc.MaxVPN = max
	p, err := mmp.New(mc)
	if err != nil {
		t.Fatal(err)
	}
	ec := estimator.DefaultConfig()
	ids := []int{}
	for i := range x.p.GPUs {
		ids = append(ids, i+1)
	}
	ec.GPUs = ids
	ec.MaxVPN = max
	ec.Label = mmp.Tier1DemandProxy
	if x.localCounter != nil {
		ec.Label = mmp.Tier1LocalTLB
	}
	pc := ppc.DefaultConfig()
	pc.GPUs = ids
	pc.MaxVPN = max
	pc.Costs = &ppc.Costs{Remote: ppc.Duration{Value: 370, Unit: "ns"}, Migration: ppc.Duration{Value: 4759, Unit: "ns"}, Evidence: "p2r_remote_and_p7c_clean_controlled_diagnostic_not_paper_calibration"}
	var audit bytes.Buffer
	c, err := pipeline.New(p, pipeline.Config{Enabled: true, Monitoring: true, DemandProxy: x.localCounter == nil}, ec, pc, func(a pipeline.Audit) error { return json.NewEncoder(&audit).Encode(a) })
	if err != nil {
		t.Fatal(err)
	}
	var capacities []ppc.Capacity
	type controlInput struct {
		Kind             string
		Cause            mmp.Cause
		Outcome          ppc.Outcome
		Page             ppc.PageKey
		Decision, Native string
		From, To         int
	}
	controls := map[uint64][]controlInput{}
	// Explicit controlled post-record maintenance inputs, preserving their
	// original cause and scope. They are not inferred from future trace rows.
	type maintenanceInput struct {
		Kind  string
		Cause mmp.Cause
		Epoch uint64
	}
	maintenance := map[uint64][]maintenanceInput{}
	decoder := json.NewDecoder(bytes.NewReader(x.policy.Bytes()))
	for decoder.More() {
		var row struct {
			Kind  string          `json:"kind"`
			Cause mmp.Cause       `json:"cause"`
			Data  json.RawMessage `json:"data"`
		}
		if err = decoder.Decode(&row); err != nil {
			t.Fatal(err)
		}
		if row.Kind == "capacity" {
			var cap ppc.Capacity
			if err = json.Unmarshal(row.Data, &cap); err != nil {
				t.Fatal(err)
			}
			capacities = append(capacities, cap)
		}
		if row.Kind == "outcome" {
			var o struct{ Input ppc.Outcome }
			if err = json.Unmarshal(row.Data, &o); err != nil {
				t.Fatal(err)
			}
			controls[o.Input.Cause.Sequence] = append(controls[o.Input.Cause.Sequence], controlInput{Kind: "outcome", Cause: o.Input.Cause, Outcome: o.Input})
		}
		if row.Kind == "native_resume" || row.Kind == "native_physical_admission" {
			v := controlInput{Kind: row.Kind, Cause: row.Cause}
			if err = json.Unmarshal(row.Data, &v); err != nil {
				t.Fatal(err)
			}
			controls[v.Cause.Sequence] = append(controls[v.Cause.Sequence], v)
		}
		if row.Kind == "maintenance" || row.Kind == "ppc_maintenance" {
			var epoch uint64
			if err = json.Unmarshal(row.Data, &epoch); err != nil {
				t.Fatal(err)
			}
			maintenance[row.Cause.Sequence] = append(maintenance[row.Cause.Sequence], maintenanceInput{row.Kind, row.Cause, epoch})
		}
	}
	for _, cap := range capacities {
		if err = c.Capacity(cap); err != nil {
			t.Fatal(err)
		}
	}
	view := map[uint64]struct {
		Page    vm.Page
		Binding vm.MappingIdentity
	}{}
	for k, v := range x.initialNative {
		view[k] = v
	}
	counter, err := pipeline.NewLocalCounter(c, pipeline.LocalCounterConfig{Enabled: x.localCounter != nil, MaxRequests: 10000, Inspect: func(pid vm.PID, va uint64) (vm.Page, vm.MappingIdentity, bool) {
		v, ok := view[va]
		return v.Page, v.Binding, ok && v.Page.PID == pid
	}, UnifiedBinding: func(page vm.Page, b vm.MappingIdentity) bool {
		v := view[page.VAddr]
		return v.Page == page && v.Binding == b && !page.IsMigrating
	}})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := c.NewTraceStream(traceadapter.DefaultConfig(), pipeline.TraceOptions{BeforeRecord: func(r lt.Record) error {
		if s := r.Migration; s != nil {
			view[s.Token.VAddr] = struct {
				Page    vm.Page
				Binding vm.MappingIdentity
			}{s.Committed, *r.Mapping}
		}
		return counter.Process(r)
	}, HoldObservedPage: func(r lt.Record) bool {
		state, ok := c.PPC.Snapshot(ppc.PageKey{PID: uint64(r.PID), VPN: r.VPN})
		return ok && state.PhysicalRequest != ""
	}, AfterRecord: func(r lt.Record) error {
		for _, h := range x.handoffs {
			if h.Prediction.Sequence == r.EventID {
				if _, err := c.Trigger(mmp.FaultTrigger{Event: h.Prediction.Event, Kind: h.Prediction.Kind}, ""); err != nil {
					return err
				}
			}
		}
		return nil
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sources := map[mmp.Source]bool{}
	err = lt.Read(bytes.NewReader(x.trace.Bytes()), func(r lt.Record) error {
		sources[mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}] = true
		if err := stream.Process(r); err != nil {
			return err
		}
		for _, input := range controls[r.EventID] {
			if input.Kind == "native_resume" {
				_, err := c.Resume(input.Page, input.Cause)
				if err != nil {
					return err
				}
				continue
			}
			if input.Kind == "native_physical_admission" {
				if err := c.PhysicalAdmission(input.Page, input.Decision, input.Native, input.From, input.To, input.Cause); err != nil {
					return err
				}
				continue
			}
			o := input.Outcome
			if o.Cause.TimeS < r.Time {
				t.Fatal("backdated native receipt")
			}
			if _, err := c.Outcome(o); err != nil {
				return err
			}
		}
		for _, o := range maintenance[r.EventID] {
			if o.Cause.TimeS < r.Time {
				t.Fatal("backdated maintenance input")
			}
			if o.Kind == "maintenance" {
				err = c.Maintenance(o.Epoch, o.Cause, false, true)
			} else {
				err = c.PPCMaintenance(o.Epoch, o.Cause, true)
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal("same-stream replay", err)
	}
	if !bytes.Equal(audit.Bytes(), x.policy.Bytes()) || !reflect.DeepEqual(c.PPC.SnapshotStats(), x.c.PPC.SnapshotStats()) || !reflect.DeepEqual(c.Estimator.Snapshot(), x.c.Estimator.Snapshot()) || !reflect.DeepEqual(c.NativeBindings(), x.c.NativeBindings()) {
		left, right := bytes.Split(audit.Bytes(), []byte("\n")), bytes.Split(x.policy.Bytes(), []byte("\n"))
		for i := 0; i < len(left) && i < len(right); i++ {
			if !bytes.Equal(left[i], right[i]) {
				t.Logf("first audit difference %d replay=%s live=%s", i, left[i], right[i])
				break
			}
		}
		t.Log("PPC replay/live", c.PPC.SnapshotStats(), x.c.PPC.SnapshotStats(), "estimator", c.Estimator.Snapshot(), x.c.Estimator.Snapshot())
		t.Fatal("complete live/offline audit/state mismatch")
	}
	for s := range sources {
		left, l := c.MMP.Snapshot(s)
		right, r := x.c.MMP.Snapshot(s)
		if l != r || !reflect.DeepEqual(left, right) {
			t.Fatal("MMAT replay mismatch", s)
		}
	}
	if counter != nil && !reflect.DeepEqual(counter.Snapshot(), x.localCounter.Snapshot()) {
		t.Fatal("counter replay mismatch")
	}
	t.Log("exact full original pipeline audit, MMAT, estimator, PPC, native bindings and counter replay PASS")
}
