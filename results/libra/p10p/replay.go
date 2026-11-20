// P8V adapter extending the P8U same-stream checker, using the SAME existing
// strict P3 parser, original MMP/estimator/PPC and P6 pipeline stream.
// Recorded native outcomes are applied only after their original causal record.
// There is no predictor reconstruction or independent replay algorithm.
package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/traceadapter"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
)

func must(e error) {
	if e != nil {
		panic(e)
	}
}

type reader struct {
	*gzip.Reader
	f *os.File
}

func (r *reader) Close() error { e := r.Reader.Close(); r.f.Close(); return e }
func open(p string) (io.ReadCloser, error) {
	f, e := os.Open(p)
	if e != nil {
		return nil, e
	}
	z, e := gzip.NewReader(f)
	if e != nil {
		f.Close()
		return nil, e
	}
	return &reader{z, f}, nil
}

// Native terminal causes name the last P3 record observed before confirmation.
// A later record at the same timestamp must see the released pending state.
func nativeActionPending(r lt.Record, begin, end float64, beginSequence, endSequence uint64) bool {
	return begin <= r.Time && r.Time <= end &&
		(r.Time != begin || beginSequence == 0 || r.EventID > beginSequence) &&
		(r.Time != end || r.EventID <= endSequence)
}

func main() {
	dir := os.Args[1]
	period, err := strconv.ParseUint(os.Args[2], 10, 64)
	must(err)
	scope := os.Args[3]
	if scope != "ppc" && scope != "coupled" {
		panic("invalid scope")
	}
	out := os.Args[4]
	must(os.MkdirAll(out, 0755))
	var cfg struct {
		Length          int                  `json:"length"`
		GPUs            []int                `json:"gpu_ids"`
		GPUPageCounters bool                 `json:"gpu_page_counters"`
		CounterLookups  bool                 `json:"counter_lookups"`
		Registrations   []vm.VisibilityToken `json:"registrations"`
		Mode            string
		Maintenance     uint64 `json:"maintenance_period_ns"`
		Scope           string `json:"maintenance_scope"`
		Remote          uint64 `json:"remote_cost_ns"`
		Migration       uint64 `json:"migration_cost_ns"`
		Initial         []struct {
			Page    vm.Page
			Binding vm.MappingIdentity
		} `json:"initial_mappings"`
	}
	b, e := os.ReadFile(filepath.Join(dir, "config.json"))
	must(e)
	must(json.Unmarshal(b, &cfg))
	if len(cfg.GPUs) == 0 {
		cfg.GPUs = []int{1, 2}
	} // historical captures omitted the domain.
	if !strings.HasPrefix(cfg.Mode, "count-") {
		panic("existing modeled-counter modes only")
	}
	var result struct {
		MMAT      []mmp.CUState              `json:"mmat_state"`
		Pages     []ppc.PageState            `json:"ppc_page_state"`
		History   []vm.MigrationSnapshot     `json:"migration_history"`
		Counter   pipeline.LocalCounterStats `json:"modeled_counter"`
		Estimator estimator.Stats            `json:"estimator"`
		PPC       ppc.Stats                  `json:"ppc"`
		Stream    traceadapter.Summary       `json:"stream"`
	}
	b, e = os.ReadFile(filepath.Join(dir, "run.json"))
	must(e)
	must(json.Unmarshal(b, &result))

	live, e := open(filepath.Join(dir, "pipeline.jsonl.gz"))
	must(e)
	hLive := sha256.New()
	dec := json.NewDecoder(io.TeeReader(live, hLive))
	var caps []ppc.Capacity
	type controlInput struct {
		Kind             string
		Cause            mmp.Cause
		Outcome          ppc.Outcome
		Page             ppc.PageKey
		Decision, Native string
		From, To         int
	}
	controls := map[uint64][]controlInput{}
	terminalCauses := map[string]mmp.Cause{}
	for {
		var row struct {
			Kind  string
			Cause mmp.Cause
			Data  json.RawMessage
		}
		err := dec.Decode(&row)
		if err == io.EOF {
			break
		}
		must(err)
		if row.Kind == "capacity" {
			var cap ppc.Capacity
			must(json.Unmarshal(row.Data, &cap))
			caps = append(caps, cap)
		}
		if row.Kind == "outcome" {
			var data struct{ Input ppc.Outcome }
			must(json.Unmarshal(row.Data, &data))
			o := data.Input
			controls[o.Cause.Sequence] = append(controls[o.Cause.Sequence], controlInput{Kind: "outcome", Cause: o.Cause, Outcome: o})
			terminalCauses[o.DecisionID] = o.Cause
		}
		if row.Kind == "native_resume" || row.Kind == "native_physical_admission" {
			v := controlInput{Kind: row.Kind, Cause: row.Cause}
			must(json.Unmarshal(row.Data, &v))
			controls[v.Cause.Sequence] = append(controls[v.Cause.Sequence], v)
		}
	}
	if len(caps) != len(cfg.GPUs) {
		panic("missing cold native capacities")
	}
	seenCapacity := map[int]bool{}
	for _, cap := range caps {
		found := false
		for _, gpu := range cfg.GPUs {
			if cap.GPU == gpu {
				found = true
			}
		}
		if !found || seenCapacity[cap.GPU] {
			panic("wrong or duplicate cold capacity GPU")
		}
		seenCapacity[cap.GPU] = true
	}
	must(live.Close())
	hReplay := sha256.New()
	enc := json.NewEncoder(hReplay)
	expected, err := open(filepath.Join(dir, "pipeline.jsonl.gz"))
	must(err)
	defer expected.Close()
	original := json.NewDecoder(expected)
	auditRow := 0
	emit := func(a pipeline.Audit) error {
		var raw json.RawMessage
		must(original.Decode(&raw))
		actual, err := json.Marshal(a)
		must(err)
		if !bytes.Equal(raw, actual) {
			panic(fmt.Sprintf("audit difference row%d original=%s replay=%s", auditRow, raw, actual))
		}
		auditRow++
		return enc.Encode(a)
	}
	p, e := mmp.New(mmp.DefaultConfig())
	must(e)
	ec := estimator.DefaultConfig()
	if len(cfg.GPUs) != 0 {
		ec.GPUs = cfg.GPUs
	}
	ec.Label = mmp.Tier1LocalTLB
	if cfg.CounterLookups {
		ec.Label = mmp.Tier1LocalLookups
	}
	if cfg.GPUPageCounters {
		ec.Label = mmp.NativeGPUPageLookups
	}
	pc := ppc.DefaultConfig()
	if cfg.Length == 65536 {
		pc.MaxRequests = 1000000
	}
	if len(cfg.GPUs) != 0 {
		pc.GPUs = cfg.GPUs
	}
	pc.Costs = &ppc.Costs{Remote: ppc.Duration{Value: cfg.Remote, Unit: "ns"}, Migration: ppc.Duration{Value: cfg.Migration, Unit: "ns"}, Evidence: "p08p_separate_calibration; sensitivity_parameters_not_paper"}
	c, e := pipeline.New(p, pipeline.Config{Enabled: true, Monitoring: true}, ec, pc, emit)
	must(e)
	for _, cap := range caps {
		must(c.Capacity(cap))
	}
	pages := map[uint64]vm.Page{}
	bindings := map[uint64]vm.MappingIdentity{}
	for _, x := range cfg.Initial {
		pages[x.Page.VAddr] = x.Page
		bindings[x.Page.VAddr] = x.Binding
		must(c.RecordNativePage(x.Page, x.Binding, mmp.Cause{ID: fmt.Sprintf("cold_page_%d", x.Page.VAddr), Sequence: 1}))
	}
	// Reuse the captured physical executor's issued/terminal observations for
	// its existing HoldObservedPage boundary, including PTE actions (which do
	// not have a migration admission marker). These are external native facts,
	// never future inputs to learning or a reconstructed policy/action.
	type pendingInterval struct {
		Page          ppc.PageKey
		Begin, End    float64
		EndSequence   uint64
		BeginSequence uint64
	}
	var physical []pendingInterval
	if actions, err := open(filepath.Join(dir, "actions.jsonl.gz")); err == nil {
		ad := json.NewDecoder(actions)
		starts := map[string]pendingInterval{}
		for {
			var a struct {
				ObservedThrough uint64
				TimeS           float64
				Stage           string
				Request         *struct {
					ID         string
					DecisionID string
					PID        vm.PID
					VAddr      uint64
				}
			}
			err := ad.Decode(&a)
			if err == io.EOF {
				break
			}
			must(err)
			if a.Request == nil {
				continue
			}
			id := a.Request.ID
			if a.Stage == "issued" {
				starts[id] = pendingInterval{Page: ppc.PageKey{PID: uint64(a.Request.PID), VPN: a.Request.VAddr / 4096}, Begin: a.TimeS, BeginSequence: a.ObservedThrough}
			}
			if a.Stage == "confirmed" || a.Stage == "rejected" {
				if v, ok := starts[id]; ok {
					if a.TimeS < v.Begin {
						panic("native action time reversed")
					}
					v.End = a.TimeS
					cause, ok := terminalCauses[a.Request.DecisionID]
					if !ok || cause.TimeS != a.TimeS || cause.Sequence == 0 {
						panic("native terminal lacks its causal outcome")
					}
					v.EndSequence = cause.Sequence
					if a.ObservedThrough != 0 && a.ObservedThrough != cause.Sequence {
						panic("native audit/terminal source cursor mismatch")
					}
					physical = append(physical, v)
					delete(starts, id)
				}
			}
		}
		must(actions.Close())
		if len(starts) != 0 {
			panic("incomplete physical action capture")
		}
	} else if !os.IsNotExist(err) {
		must(err)
	}
	closed := map[uint64]bool{}
	completed := map[string]vm.MigrationSnapshot{}
	counterLimit := 200000
	if len(cfg.GPUs) == 4 {
		counterLimit = 800000
	}
	if cfg.Length == 65536 {
		counterLimit *= 4
	}
	counter, e := pipeline.NewLocalCounter(c, pipeline.LocalCounterConfig{GPUPage: cfg.GPUPageCounters, IncludeMissesAndMerges: cfg.CounterLookups, Enabled: true, MaxRequests: counterLimit, Inspect: func(pid vm.PID, va uint64) (vm.Page, vm.MappingIdentity, bool) {
		page, ok := pages[va]
		return page, bindings[va], ok && page.PID == pid
	}, UnifiedBinding: func(page vm.Page, b vm.MappingIdentity) bool {
		if closed[page.VAddr] || page.IsMigrating || pages[page.VAddr] != page || bindings[page.VAddr] != b {
			return false
		}
		for _, token := range cfg.Registrations {
			if token.Unified && token.PID == page.PID && token.VAddr == page.VAddr && token.Allocation == b.Allocation {
				if token.Mapping == b.Version && token.PAddr == page.PAddr && token.Owner == page.DeviceID {
					return true
				}
				for _, s := range completed {
					if s.Token.PID == page.PID && s.Token.VAddr == page.VAddr && s.Token.Allocation == b.Allocation && s.Token.Mapping+1 == b.Version && s.Committed == page {
						return true
					}
				}
			}
		}
		return false
	}})
	must(e)
	tc := traceadapter.DefaultConfig()
	tc.Selection = traceadapter.Vector
	tc.TriggerMode = traceadapter.VisibilityAndStock
	tc.MaxRecords = 1000000
	if len(cfg.GPUs) == 4 {
		tc.MaxRecords = 2000000
	}
	if cfg.Length == 65536 {
		tc.MaxRecords *= 4
	}
	var handoffs []pipeline.Handoff
	stream, e := c.NewTraceStream(tc, pipeline.TraceOptions{BeforeRecord: func(r lt.Record) error {
		if s := r.Migration; s != nil {
			pages[s.Token.VAddr] = s.Committed
			bindings[s.Token.VAddr] = *r.Mapping
			closed[s.Token.VAddr] = s.Stage != "complete" && s.Stage != "failed" && s.Stage != "aborted"
			if s.Stage == "complete" {
				completed[s.ActionID] = *s
			}
		}
		if err := c.MaintenanceAtObservation(r, period, scope == "coupled"); err != nil {
			return err
		}
		return counter.Process(r)
	}, HoldObservedPage: func(r lt.Record) bool {
		page := ppc.PageKey{PID: uint64(r.PID), VPN: r.VPN}
		for _, v := range physical {
			if v.Page == page && nativeActionPending(r, v.Begin, v.End, v.BeginSequence, v.EndSequence) {
				return true
			}
		}
		return false
	}}, func(h pipeline.Handoff) error { handoffs = append(handoffs, h); return nil })
	must(e)
	trace, e := open(filepath.Join(dir, "trace.jsonl.gz"))
	must(e)
	must(lt.Read(trace, func(r lt.Record) error {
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
				panic("backdated outcome")
			}
			if o.Status == "success" && o.From != o.To {
				s, ok := completed[o.DecisionID]
				if !ok || s.Token.PID != vm.PID(o.Page.PID) || s.Token.VAddr/4096 != o.Page.VPN || o.Cause.TimeS < float64(s.Times["complete"]) || o.SourceReleased != s.SourceReleased || s.ValidateEvidence(o.Cause.TimeS) != nil || s.Bytes != 4096 {
					panic("success without actual native epoch completion")
				}
			}
			if _, err := c.Outcome(o); err != nil {
				return err
			}
		}
		return nil
	}))
	must(trace.Close())
	checks := map[string]bool{"counter": reflect.DeepEqual(counter.Snapshot(), result.Counter), "estimator": reflect.DeepEqual(c.Estimator.Snapshot(), result.Estimator), "ppc": reflect.DeepEqual(c.PPC.SnapshotStats(), result.PPC), "stream": reflect.DeepEqual(stream.Summary(), result.Stream), "entire_pipeline_audit": reflect.DeepEqual(hLive.Sum(nil), hReplay.Sum(nil))}
	var trailing json.RawMessage
	if original.Decode(&trailing) != io.EOF {
		panic("unconsumed original audit rows")
	}
	if result.MMAT != nil {
		var states []mmp.CUState
		for _, gpu := range ec.GPUs {
			for cu := 0; cu < 64; cu++ {
				if state, ok := c.MMP.Snapshot(mmp.Source{GPU: gpu, CU: cu, PID: 1}); ok {
					states = append(states, state)
				}
			}
		}
		checks["full_mmat_state"] = reflect.DeepEqual(states, result.MMAT)
	}
	if result.Pages != nil {
		var states []ppc.PageState
		for _, r := range result.Pages {
			state, ok := c.PPC.Snapshot(r.Page)
			if !ok {
				panic("PPC page missing")
			}
			states = append(states, state)
		}
		checks["full_ppc_page_state"] = reflect.DeepEqual(states, result.Pages)
	}
	matching := period == cfg.Maintenance && (period == 0 || scope == cfg.Scope)
	for k, v := range checks {
		if matching && !v {
			panic("live/offline mismatch: " + k)
		}
	}
	output := map[string]interface{}{"pass": true, "checks": checks, "matches_live_configuration": matching, "period_ns": period, "scope": scope, "ppc": c.PPC.SnapshotStats(), "counter": counter.Snapshot(), "estimator": c.Estimator.Snapshot(), "stream": stream.Summary(), "handoffs": handoffs, "input_trace": filepath.Join(dir, "trace.jsonl.gz"), "classification": "same-stream diagnostic; only captured native outcomes; no physical operation issued by replay", "audit_sha256": hex.EncodeToString(hReplay.Sum(nil)), "source": "original P3 stream, native epoch observations and original native outcome inputs at their causal positions"}
	b, e = json.MarshalIndent(output, "", "  ")
	must(e)
	must(os.WriteFile(filepath.Join(out, "report.json"), append(b, '\n'), 0644))
	fmt.Println("original pipeline replay verified; live configuration match:", matching, "PPC:", c.PPC.SnapshotStats())
}
