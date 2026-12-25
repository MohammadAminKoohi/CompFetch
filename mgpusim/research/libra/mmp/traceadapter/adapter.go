// Package traceadapter streams strict Phase 3 records into standalone MMP.
// It never changes, sorts or fabricates architectural trace events.
package traceadapter

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
)

// Selection explicitly separates instruction translation from data training.
type Selection string

const (
	Data        Selection = "data"
	Vector      Selection = "vector"
	Scalar      Selection = "scalar"
	Instruction Selection = "instruction"
	All         Selection = "all"
)

// TriggerMode never silently substitutes a missing far fault.
type TriggerMode string

const (
	NoTriggers         TriggerMode = "none"
	StockTriggers      TriggerMode = "stock_migration_trigger_proxy"
	SyntheticFirstMiss TriggerMode = "synthetic_first_miss"
	VisibilityTriggers TriggerMode = "tier1_demand_visibility"
	VisibilityAndStock TriggerMode = "tier1_visibility_and_stock_migration"
)

// Config controls event selection; MaxRecords bounds input work, not the simulator.
type Config struct {
	Selection   Selection
	TriggerMode TriggerMode
	MaxRecords  uint64
}

// DefaultConfig learns data L2 misses without generating any trigger.
func DefaultConfig() Config {
	return Config{Selection: Data, TriggerMode: NoTriggers, MaxRecords: 1000000}
}
func (c Config) Validate() error {
	if c.Selection != Data && c.Selection != Vector && c.Selection != Scalar && c.Selection != Instruction && c.Selection != All {
		return fmt.Errorf("unknown access selection %q", c.Selection)
	}
	if c.TriggerMode != NoTriggers && c.TriggerMode != StockTriggers && c.TriggerMode != SyntheticFirstMiss && c.TriggerMode != VisibilityTriggers && c.TriggerMode != VisibilityAndStock {
		return fmt.Errorf("unsupported trigger mode %q; genuine far faults unavailable", c.TriggerMode)
	}
	if c.MaxRecords == 0 {
		return fmt.Errorf("positive record bound required")
	}
	return nil
}
func (c Config) selected(path string) bool {
	return c.Selection == All || (c.Selection == Data && path != "instruction") || string(c.Selection) == path
}

// Step is emitted synchronously after processing its single original record.
// Learning then synthetic triggering share the original event ID, in that order.
type Step struct {
	Event      mmp.Event       `json:"event"`
	Path       string          `json:"access_path"`
	Learning   *mmp.Learning   `json:"learning"`
	Prediction *mmp.Prediction `json:"prediction"`
}

// Summary preserves different observed populations instead of equating them.
type Summary struct {
	VisibilityTriggerEvents uint64            `json:"visibility_trigger_events,omitempty"`
	Records                 uint64            `json:"records"`
	EventCounts             map[string]uint64 `json:"event_counts"`
	L2Misses                uint64            `json:"l2_misses"`
	L2ByPath                map[string]uint64 `json:"l2_by_path"`
	Learned                 uint64            `json:"learned"`
	UnrepresentableStrides  uint64            `json:"unrepresentable_strides"`
	StockTriggerEvents      uint64            `json:"stock_trigger_events"`
	OfferedTriggers         uint64            `json:"offered_triggers"`
	Requests                uint64            `json:"prediction_requests"`
	Suppressed              uint64            `json:"suppressed"`
	Candidates              uint64            `json:"candidates"`
}

// Hooks are synchronous, optional Phase 5 observation boundaries. Nil hooks
// preserve Phase 4 behavior. Records are never reordered or fabricated.
type Hooks struct {
	BeforeRecord  func(lt.Record) error
	AfterLearning func(lt.Record, mmp.Learning) error
	AfterRecord   func(lt.Record) error
}

// Replay preserves parser record order. A returned error makes the entire replay
// unsuccessful; the predictor may contain a validated prefix and must be reset
// before reuse. Callbacks never receive or inspect later trace records.
func Replay(reader io.Reader, p *mmp.Predictor, cfg Config, visit func(Step) error) (Summary, error) {
	return ReplayWithHooks(reader, p, cfg, Hooks{}, visit)
}

// Stream uses the very same per-record algorithm for live observation and replay.
// It is serial and fail-stop: discard a failed session rather than reusing a prefix.
type Stream struct {
	p        *mmp.Predictor
	cfg      Config
	hooks    Hooks
	visit    func(Step) error
	summary  Summary
	lastTime float64
	failed   error
}

func NewStream(p *mmp.Predictor, cfg Config, hooks Hooks, visit func(Step) error) (*Stream, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if p == nil {
		return nil, fmt.Errorf("nil predictor")
	}
	return &Stream{p: p, cfg: cfg, hooks: hooks, visit: visit, summary: Summary{EventCounts: map[string]uint64{}, L2ByPath: map[string]uint64{}}}, nil
}

// Summary returns an independent observation snapshot.
func (x *Stream) Summary() Summary {
	b, _ := json.Marshal(x.summary)
	var s Summary
	_ = json.Unmarshal(b, &s)
	return s
}

// Process never reads a future record. File replay additionally uses trace.Read
// for complete originating-request and downstream/migration correlation checks.
func (x *Stream) Process(r lt.Record) (err error) {
	if x.failed != nil {
		return x.failed
	}
	defer func() {
		if err != nil {
			x.failed = err
		}
	}()
	if err = r.Validate(); err != nil {
		return err
	}
	if r.EventID != x.summary.Records+1 || r.Time < x.lastTime {
		return fmt.Errorf("live record identity/time order")
	}
	x.lastTime = r.Time
	p, cfg, hooks, visit, s := x.p, x.cfg, x.hooks, x.visit, &x.summary

	s.Records++
	if s.Records > cfg.MaxRecords {
		return fmt.Errorf("replay record bound exceeded")
	}
	s.EventCounts[r.Type]++
	if hooks.BeforeRecord != nil {
		if err := hooks.BeforeRecord(r); err != nil {
			return err
		}
	}
	// AfterRecord is an observation boundary after this record's learning,
	// prediction and callback, including records excluded from learning.
	// Run it explicitly on both paths so errors propagate without defers.
	if r.Type == "migration_trigger" {
		s.StockTriggerEvents++
	}
	if r.Type == "visibility_fault" {
		s.VisibilityTriggerEvents++
	}
	miss := r.Type == "tlb_miss" && r.Level != nil && *r.Level == "L2" && r.Class != "pool-rewalk"
	if miss {
		s.L2Misses++
		s.L2ByPath[r.Path]++
	}
	if !cfg.selected(r.Path) {
		if hooks.AfterRecord != nil {
			return hooks.AfterRecord(r)
		}
		return nil
	}
	e := mmp.Event{Source: mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}, Sequence: r.EventID, TimeS: r.Time, RequestID: r.RequestID, VPN: r.VPN}
	step := Step{Event: e, Path: r.Path}
	if miss {
		learning, err := p.ObserveTLBMiss(e)
		if err != nil {
			return err
		}
		if learning.Duplicate {
			return fmt.Errorf("duplicate L2 learning request %q", r.RequestID)
		}
		step.Learning = &learning
		s.Learned++
		if learning.Skipped != "" {
			s.UnrepresentableStrides++
		}
		if hooks.AfterLearning != nil {
			if err := hooks.AfterLearning(r, learning); err != nil {
				return err
			}
		}
	}
	var kind mmp.TriggerKind
	if (cfg.TriggerMode == StockTriggers || cfg.TriggerMode == VisibilityAndStock) && r.Type == "migration_trigger" {
		kind = mmp.StockMigration
	}
	if cfg.TriggerMode == SyntheticFirstMiss && miss {
		kind = mmp.Synthetic
	}
	if (cfg.TriggerMode == VisibilityTriggers || cfg.TriggerMode == VisibilityAndStock) && r.Type == "visibility_fault" {
		kind = mmp.Tier1Visibility
	}
	if kind != "" {
		trigger := mmp.FaultTrigger{Event: e, Kind: kind, Migration: r.Migration}
		if kind == mmp.Tier1Visibility {
			trigger.Visibility = r.Visibility
		}
		prediction, err := p.TriggerPrediction(trigger)
		if err != nil {
			return err
		}
		step.Prediction = &prediction
		s.OfferedTriggers++
		if prediction.Suppressed {
			s.Suppressed++
		} else {
			s.Requests++
		}
		s.Candidates += uint64(len(prediction.Candidates))
	}
	if visit != nil && (step.Learning != nil || step.Prediction != nil) {
		if err := visit(step); err != nil {
			return err
		}
	}
	if hooks.AfterRecord != nil {
		return hooks.AfterRecord(r)
	}
	return nil
}

// ReplayWithHooks connects count observations/live updates before prediction.
func ReplayWithHooks(reader io.Reader, p *mmp.Predictor, cfg Config, hooks Hooks, visit func(Step) error) (Summary, error) {
	x, err := NewStream(p, cfg, hooks, visit)
	if err != nil {
		return Summary{EventCounts: map[string]uint64{}, L2ByPath: map[string]uint64{}}, err
	}
	err = lt.Read(reader, x.Process)
	return x.Summary(), err
}

// ReplayFile additionally requires the matching complete Phase 3 manifest.
// Format "benchmark" means run.json; "controlled" means a P3 controlled test's
// outcome JSON. Neither supplies future addresses or predictor training state.
func ReplayFile(traceFile, manifestFile, format string, p *mmp.Predictor, cfg Config, visit func(Step) error) (Summary, error) {
	return ReplayFileWithHooks(traceFile, manifestFile, format, p, cfg, Hooks{}, visit)
}

// ReplayFileWithHooks retains the original strict completeness/count contract.
func ReplayFileWithHooks(traceFile, manifestFile, format string, p *mmp.Predictor, cfg Config, hooks Hooks, visit func(Step) error) (Summary, error) {
	var manifest struct {
		Correct   bool       `json:"correct"`
		Enabled   bool       `json:"trace_enabled"`
		Version   int        `json:"schema_version"`
		PageBytes uint64     `json:"page_bytes"`
		Trace     lt.Summary `json:"trace"`
		Summary   lt.Summary
	}
	b, err := os.ReadFile(manifestFile)
	if err != nil {
		return Summary{}, err
	}
	if err = json.Unmarshal(b, &manifest); err != nil {
		return Summary{}, fmt.Errorf("manifest: %w", err)
	}
	var expected lt.Summary
	switch format {
	case "benchmark":
		if !manifest.Correct || !manifest.Enabled || manifest.Version != lt.Version || manifest.PageBytes != 4096 {
			return Summary{}, fmt.Errorf("invalid benchmark completeness manifest")
		}
		expected = manifest.Trace
	case "controlled":
		expected = manifest.Summary
	default:
		return Summary{}, fmt.Errorf("unknown manifest format")
	}
	if !expected.Complete || expected.Truncated || expected.Unattributed != 0 {
		return Summary{}, fmt.Errorf("incomplete or unattributed trace")
	}
	f, err := os.Open(traceFile)
	if err != nil {
		return Summary{}, err
	}
	defer f.Close()
	s, err := ReplayWithHooks(f, p, cfg, hooks, visit)
	if err != nil {
		return s, err
	}
	if s.Records != expected.Recorded || !reflect.DeepEqual(s.EventCounts, expected.RecordedCounts) {
		return s, fmt.Errorf("trace/manifest count mismatch")
	}
	return s, nil
}
