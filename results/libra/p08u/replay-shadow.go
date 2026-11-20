// P8U adapter derived from P8Q same-stream checker, using the SAME existing
// strict P3 parser, original MMP/estimator/PPC and P6 pipeline stream.
// Periodic observations are the only added input; never another replay engine.
package main

import (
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
		Registrations []vm.VisibilityToken `json:"registrations"`
		Mode          string
		Maintenance   uint64 `json:"maintenance_period_ns"`
		Scope         string `json:"maintenance_scope"`
		Remote        uint64 `json:"remote_cost_ns"`
		Migration     uint64 `json:"migration_cost_ns"`
		Initial       []struct {
			Page    vm.Page
			Binding vm.MappingIdentity
		} `json:"initial_mappings"`
	}
	b, e := os.ReadFile(filepath.Join(dir, "config.json"))
	must(e)
	must(json.Unmarshal(b, &cfg))
	if cfg.Mode != "count-shadow" {
		panic("shadow only; no physical outcome synthesis")
	}
	var result struct {
		History   []vm.MigrationSnapshot     `json:"migration_history"`
		Counter   pipeline.LocalCounterStats `json:"modeled_counter"`
		Estimator estimator.Stats            `json:"estimator"`
		PPC       ppc.Stats                  `json:"ppc"`
		Stream    traceadapter.Summary       `json:"stream"`
	}
	b, e = os.ReadFile(filepath.Join(dir, "run.json"))
	must(e)
	must(json.Unmarshal(b, &result))
	if len(result.History) != 0 {
		panic("static shadow binding adapter does not synthesize moving-page state")
	}
	live, e := open(filepath.Join(dir, "pipeline.jsonl.gz"))
	must(e)
	hLive := sha256.New()
	dec := json.NewDecoder(io.TeeReader(live, hLive))
	var caps []ppc.Capacity
	for i := 0; i < 2; i++ {
		var row struct {
			Kind string
			Data ppc.Capacity
		}
		must(dec.Decode(&row))
		if row.Kind != "capacity" {
			panic("cold capacity evidence absent")
		}
		caps = append(caps, row.Data)
	}
	_, e = io.Copy(io.Discard, io.TeeReader(live, hLive))
	must(e)
	must(live.Close())
	hReplay := sha256.New()
	enc := json.NewEncoder(hReplay)
	p, e := mmp.New(mmp.DefaultConfig())
	must(e)
	ec := estimator.DefaultConfig()
	ec.Label = mmp.Tier1LocalTLB
	pc := ppc.DefaultConfig()
	pc.Costs = &ppc.Costs{Remote: ppc.Duration{Value: cfg.Remote, Unit: "ns"}, Migration: ppc.Duration{Value: cfg.Migration, Unit: "ns"}, Evidence: "p08p_separate_calibration; sensitivity_parameters_not_paper"}
	c, e := pipeline.New(p, pipeline.Config{Enabled: true, Monitoring: true}, ec, pc, func(a pipeline.Audit) error { return enc.Encode(a) })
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
	counter, e := pipeline.NewLocalCounter(c, pipeline.LocalCounterConfig{Enabled: true, MaxRequests: 200000, Inspect: func(pid vm.PID, va uint64) (vm.Page, vm.MappingIdentity, bool) {
		page, ok := pages[va]
		return page, bindings[va], ok && page.PID == pid
	}, UnifiedBinding: func(page vm.Page, b vm.MappingIdentity) bool {
		if page.IsMigrating || pages[page.VAddr] != page || bindings[page.VAddr] != b {
			return false
		}
		for _, token := range cfg.Registrations {
			if token.Unified && token.PID == page.PID && token.VAddr == page.VAddr && token.Allocation == b.Allocation && token.Mapping == b.Version && token.PAddr == page.PAddr && token.Owner == page.DeviceID {
				return true
			}
		}
		return false
	}})
	must(e)
	tc := traceadapter.DefaultConfig()
	tc.Selection = traceadapter.Vector
	tc.TriggerMode = traceadapter.VisibilityAndStock
	tc.MaxRecords = 1000000
	var handoffs []pipeline.Handoff
	stream, e := c.NewTraceStream(tc, pipeline.TraceOptions{BeforeRecord: func(r lt.Record) error {
		if err := c.MaintenanceAtObservation(r, period, scope == "coupled"); err != nil {
			return err
		}
		return counter.Process(r)
	}}, func(h pipeline.Handoff) error { handoffs = append(handoffs, h); return nil })
	must(e)
	trace, e := open(filepath.Join(dir, "trace.jsonl.gz"))
	must(e)
	must(lt.Read(trace, stream.Process))
	must(trace.Close())
	checks := map[string]bool{"counter": reflect.DeepEqual(counter.Snapshot(), result.Counter), "estimator": reflect.DeepEqual(c.Estimator.Snapshot(), result.Estimator), "ppc": reflect.DeepEqual(c.PPC.SnapshotStats(), result.PPC), "stream": reflect.DeepEqual(stream.Summary(), result.Stream), "entire_pipeline_audit": reflect.DeepEqual(hLive.Sum(nil), hReplay.Sum(nil))}
	matching := period == cfg.Maintenance && (period == 0 || scope == cfg.Scope)
	for k, v := range checks {
		if matching && !v {
			panic("live/offline mismatch: " + k)
		}
	}
	output := map[string]interface{}{"pass": true, "checks": checks, "matches_live_configuration": matching, "period_ns": period, "scope": scope, "ppc": c.PPC.SnapshotStats(), "counter": counter.Snapshot(), "estimator": c.Estimator.Snapshot(), "stream": stream.Summary(), "handoffs": handoffs, "input_trace": filepath.Join(dir, "trace.jsonl.gz"), "classification": "same-stream diagnostic; no physical actions or speedup", "audit_sha256": hex.EncodeToString(hReplay.Sum(nil)), "source": "same observed complete shadow stream; only native stationary cold setup"}
	b, e = json.MarshalIndent(output, "", "  ")
	must(e)
	must(os.WriteFile(filepath.Join(out, "report.json"), append(b, '\n'), 0644))
	fmt.Println("original pipeline replay verified; live configuration match:", matching, "PPC:", c.PPC.SnapshotStats())
}
