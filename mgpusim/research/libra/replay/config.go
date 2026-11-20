// Package replay composes existing LIBRA components for bounded offline analysis.
// It imports no simulator builder, driver or timing component.
package replay

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"

	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/traceadapter"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
)

const Version = 1

// Config is normalized into every result; no implicit placement/cost evidence.
type Config struct {
	// Components is derived output metadata, recomputed from actual constructors.
	Components   *ComponentConfig         `json:"components,omitempty"`
	InputOrigin  string                   `json:"input_origin"`
	Version      int                      `json:"version"`
	Enabled      bool                     `json:"enabled"`
	Trace        string                   `json:"trace"`
	Manifest     string                   `json:"manifest"`
	Integrity    *Binding                 `json:"integrity"`
	Format       string                   `json:"format"`
	Mode         string                   `json:"mode"`
	Policy       string                   `json:"policy"`
	Trigger      traceadapter.TriggerMode `json:"trigger"`
	Selection    traceadapter.Selection   `json:"selection"`
	Evidence     string                   `json:"estimator_evidence"`
	Fixture      string                   `json:"fixture"`
	FutureWindow int                      `json:"future_window_events"`
	FutureTime   float64                  `json:"future_window_time_s"`
	Budget       int                      `json:"candidate_budget"`
	MaxRecords   uint64                   `json:"max_records"`
	MaxOutput    uint64                   `json:"max_output_records"`
	Costs        *ppc.Costs               `json:"costs"`
	Model        *ModelConfig             `json:"model"`
}

// Binding pins legacy complete manifests without changing the P3 schema.
type Binding struct {
	TraceSHA256    string `json:"trace_sha256"`
	ManifestSHA256 string `json:"manifest_sha256"`
}

func DefaultConfig() Config {
	return Config{InputOrigin: "authentic_p3_event", Version: Version, Enabled: true, Format: "benchmark", Mode: "observed_shadow", Policy: "libra", Trigger: traceadapter.NoTriggers, Selection: traceadapter.Data, Evidence: "none", FutureWindow: 8, Budget: 4, MaxRecords: 100000, MaxOutput: 500000}
}
func (c Config) Class() string {
	switch c.Mode {
	case "observed_shadow":
		return "observed_trace_shadow"
	case "counterfactual":
		return "analytical_counterfactual"
	case "oracle_bound":
		return "offline_oracle_upper_bound"
	default:
		return "synthetic_unit"
	}
}
func (c Config) validate() error {
	if c.InputOrigin != "authentic_p3_event" && c.InputOrigin != "synthetic_fixture" {
		return fmt.Errorf("invalid input origin")
	}
	if c.Model != nil {
		if c.Costs == nil {
			return fmt.Errorf("model requires costs")
		}
		if err := c.Model.validate(); err != nil {
			return err
		}
	}
	if c.Version != Version || c.FutureWindow < 1 || c.FutureWindow > 4096 || c.Budget < 1 || c.Budget > 4 || c.MaxRecords < 1 || c.MaxRecords > 1000000 || c.MaxOutput < 1 || c.MaxOutput > 1000000 || c.FutureTime < 0 || math.IsNaN(c.FutureTime) || math.IsInf(c.FutureTime, 0) {
		return fmt.Errorf("invalid version/window/resource bounds")
	}
	if c.Mode != "observed_shadow" && c.Mode != "synthetic_fixture" && c.Mode != "counterfactual" && c.Mode != "oracle_bound" {
		return fmt.Errorf("unknown mode")
	}
	switch c.Policy {
	case "libra", "next_page", "single_stride", "no_migrate", "on_touch", "access_counter", "oracle_bound":
	default:
		return fmt.Errorf("unknown policy")
	}
	if (c.Policy == "oracle_bound") != (c.Mode == "oracle_bound") {
		return fmt.Errorf("oracle requires exclusive oracle_bound mode/policy")
	}
	if c.Evidence != "none" && c.Evidence != string(mmp.SyntheticThreshold) && c.Evidence != string(mmp.Tier1DemandProxy) {
		return fmt.Errorf("unknown estimator evidence")
	}
	if c.Mode == "observed_shadow" && (c.Fixture != "" || c.Model != nil || c.Evidence == string(mmp.SyntheticThreshold)) {
		return fmt.Errorf("observed shadow cannot invent fixture evidence/outcomes")
	}
	if c.Mode == "synthetic_fixture" {
		if c.Fixture == "" || c.Trace != "" || c.Manifest != "" {
			return fmt.Errorf("synthetic fixture requires separate input only")
		}
	} else if c.Trace == "" || c.Manifest == "" || c.Integrity == nil {
		return fmt.Errorf("strict trace, manifest and hash binding required")
	}
	if c.Evidence == string(mmp.SyntheticThreshold) && c.Fixture == "" {
		return fmt.Errorf("synthetic counter evidence requires explicit fixture")
	}
	if c.Costs != nil {
		if _, _, e := ppc.Equation2(*c.Costs, 0, 1); e != nil {
			return e
		}
	}
	if c.Mode == "counterfactual" || c.Mode == "oracle_bound" {
		if c.Model == nil || c.Costs == nil {
			return fmt.Errorf("counterfactual requires explicit common model/costs")
		}
		if e := c.Model.validate(); e != nil {
			return e
		}
	}
	if c.Mode == "observed_shadow" && c.Policy != "libra" && c.Policy != "next_page" && c.Policy != "single_stride" {
		return fmt.Errorf("migration baselines require counterfactual mode")
	}
	return (traceadapter.Config{Selection: c.Selection, TriggerMode: c.Trigger, MaxRecords: c.MaxRecords}).Validate()
}

// DecodeStrict rejects unknown fields, trailing JSON, oversized files and duplicate
// keys at any depth. It is separate from the unchanged strict P3 parser.
func DecodeStrict(path string, v interface{}) error {
	info, e := os.Stat(path)
	if e != nil {
		return e
	}
	if info.Size() > 32*1024*1024 {
		return fmt.Errorf("JSON input exceeds 32MiB")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	if len(b) > 32*1024*1024 {
		return fmt.Errorf("JSON input exceeds 32MiB")
	}
	return decodeStrictBytes(b, v)
}

// decodeStrictBytes shares the existing duplicate/unknown-field validation.
func decodeStrictBytes(b []byte, v interface{}) error {
	d := json.NewDecoder(bytes.NewReader(b))
	var walk func() error
	walk = func() error {
		t, e := d.Token()
		if e != nil {
			return e
		}
		if x, ok := t.(json.Delim); ok {
			switch x {
			case '{':
				seen := map[string]bool{}
				for d.More() {
					k, e := d.Token()
					if e != nil {
						return e
					}
					s, ok := k.(string)
					if !ok || seen[s] {
						return fmt.Errorf("duplicate JSON field %v", k)
					}
					seen[s] = true
					if e = walk(); e != nil {
						return e
					}
				}
			case '[':
				for d.More() {
					if e = walk(); e != nil {
						return e
					}
				}
			default:
				return fmt.Errorf("unexpected delimiter")
			}
			_, e = d.Token()
			return e
		}
		return nil
	}
	if e := walk(); e != nil {
		return e
	}
	if _, e := d.Token(); e != io.EOF {
		return fmt.Errorf("trailing JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// Hash bounds reads independently of parser record/line bounds.
func Hash(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(f, 128*1024*1024+1))
	if e != nil {
		return "", e
	}
	if n > 128*1024*1024 {
		return "", fmt.Errorf("input byte bound exceeded")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func checkContext(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}

// Operation is separately typed synthetic sidecar evidence, never a P3 record.
type Operation struct {
	Way           int                    `json:"way,omitempty"`
	Write         bool                   `json:"write,omitempty"`
	Origin        string                 `json:"origin"`
	Stage         string                 `json:"stage"`
	Kind          string                 `json:"kind"`
	Cause         mmp.Cause              `json:"cause"`
	Event         *mmp.Event             `json:"event,omitempty"`
	Trigger       *mmp.FaultTrigger      `json:"trigger,omitempty"`
	Observation   *estimator.Observation `json:"observation,omitempty"`
	Owner         *ppc.Ownership         `json:"owner,omitempty"`
	Capacity      *ppc.Capacity          `json:"capacity,omitempty"`
	Outcome       *ppc.Outcome           `json:"outcome,omitempty"`
	Page          *ppc.PageKey           `json:"page,omitempty"`
	PID           uint64                 `json:"pid,omitempty"`
	Epoch         uint64                 `json:"epoch,omitempty"`
	ClearMonitors bool                   `json:"clear_monitors,omitempty"`
	ClearTriggers bool                   `json:"clear_triggers,omitempty"`
}

// Fixture preserves ordered operations and optional pre-start Figure8 checkpoint.
type Fixture struct {
	Version     int           `json:"version"`
	Origin      string        `json:"origin"`
	Seed        *int64        `json:"seed"`
	Checkpoints []mmp.CUState `json:"checkpoints"`
	Operations  []Operation   `json:"operations"`
}

// ComponentConfig records every effective standalone component parameter. It is
// metadata, not an alternative configuration/tuning interface.
type ComponentConfig struct {
	MMP       mmp.Config
	Estimator estimator.Config
	PPC       ppc.Config
	Pipeline  pipeline.Config
}
