package main

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
)

// Real original Transpose ISA, original bytes/placement and both GPU grids.
// The counter/predictor/coordinator/executor below are the existing connection.
func TestP9DRealTransposeConnection(t *testing.T) {
	dir := t.TempDir()
	if root := os.Getenv("LIBRA_P9D_OUT"); root != "" {
		if err := os.MkdirAll(root, 0755); err != nil {
			t.Fatal(err)
		}
		var err error
		dir, err = os.MkdirTemp(root, "native-transpose-")
		if err != nil {
			t.Fatal(err)
		}
		t.Log("retained fixture", dir)
	}
	bin := filepath.Join(dir, "pilot")
	if out, err := exec.Command("go", "build", "-mod=readonly", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	module, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	var initial, output json.RawMessage
	for _, mode := range []string{"off", "count-shadow", "count-combined"} {
		dest := filepath.Join(dir, mode)
		args := []string{"-transpose-width", "128", "-mode", mode, "-counter-lookups=" + map[bool]string{true: "true", false: "false"}[mode != "off"], "-restart-overlap=" + map[bool]string{true: "true", false: "false"}[mode != "off"], "-out", dest}
		cmd := exec.Command(bin, args...)
		cmd.Dir = module
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(mode, err, string(out))
		}
		data, err := os.ReadFile(filepath.Join(dest, "run.json"))
		if err != nil {
			t.Fatal(err)
		}
		var r struct {
			Correct, Complete bool
			Synthetic         uint64                                                                `json:"synthetic_triggers"`
			Logical           uint64                                                                `json:"cu_completed_logical_requests"`
			Verified          int                                                                   `json:"verified_transpose_values"`
			Output            json.RawMessage                                                       `json:"output_sha256"`
			Metrics           metrics                                                               `json:"metrics"`
			Handoffs          []pipeline.Handoff                                                    `json:"handoffs"`
			Executor          struct{ Issued, Offered, Completed, MapCompleted, Migrations uint64 } `json:"executor"`
		}
		if err = json.Unmarshal(data, &r); err != nil {
			t.Fatal(err)
		}
		if !r.Correct || !r.Complete || r.Synthetic != 0 || r.Logical != 2304 || r.Verified != 128*128 || len(r.Metrics.Kernels) != 2 || r.Metrics.CopyBytes != 0 || r.Metrics.CopyPulls != 0 {
			t.Fatal("real computation/completion/guard failed", mode, r)
		}
		seen := map[int]bool{}
		for _, k := range r.Metrics.Kernels {
			if k.EndNS <= k.BeginNS || seen[k.GPU] {
				t.Fatal("missing/repeated real GPU kernel", k)
			}
			seen[k.GPU] = true
		}
		if !seen[1] || !seen[2] {
			t.Fatal("both GPUs did not execute")
		}
		var cfg struct {
			Initial json.RawMessage `json:"initial_mappings"`
		}
		data, err = os.ReadFile(filepath.Join(dest, "config.json"))
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(data, &cfg); err != nil {
			t.Fatal(err)
		}
		if mode == "off" {
			initial, output = cfg.Initial, r.Output
			continue
		}
		if !reflect.DeepEqual(initial, cfg.Initial) || !reflect.DeepEqual(output, r.Output) {
			t.Fatal("mode changed placement or verified output")
		}
		f, err := os.Open(filepath.Join(dest, "trace.jsonl.gz"))
		if err != nil {
			t.Fatal(err)
		}
		z, err := gzip.NewReader(f)
		if err != nil {
			t.Fatal(err)
		}
		writes, done := map[int]int{}, map[string]bool{}
		faults := map[string]lt.Record{}
		err = lt.Read(z, func(e lt.Record) error {
			if e.Type == "demand_access" && e.Path == "vector" && *e.Write {
				writes[e.GPU]++
			}
			if e.Type == "demand_complete" {
				if done[e.RootID] {
					t.Fatal("duplicate CU completion")
				}
				done[e.RootID] = true
			}
			if e.Type == "visibility_fault" {
				faults[e.RequestID] = e
			}
			return nil
		})
		z.Close()
		f.Close()
		if err != nil || len(done) != 2304 || writes[1] == 0 || writes[2] == 0 || len(faults) == 0 || len(r.Handoffs) == 0 {
			t.Fatal("authentic source, useful writes or complete trace missing", err, writes, len(done), len(faults), len(r.Handoffs))
		}
		for _, h := range r.Handoffs {
			p := h.Prediction
			e, ok := faults[p.RequestID]
			if !ok || p.Kind != mmp.Tier1Visibility || p.Sequence != e.EventID || p.GPU != e.GPU || p.CU != e.CU || p.PID != uint64(e.PID) || !reflect.DeepEqual(p.Visibility, e.Visibility) || h.Batch == nil || h.Batch.Source != p.Source || h.Batch.Sequence != p.Sequence || h.Batch.RequestID != p.RequestID {
				t.Fatal("original fault/prediction/PPC identity lost", h)
			}
			counts := map[uint64]*uint64{}
			if p.Initiating != nil {
				counts[p.Initiating.VPN] = p.Initiating.EstimatedAccesses
			}
			for _, c := range p.Candidates {
				counts[c.VPN] = c.EstimatedAccesses
			}
			for _, d := range h.Batch.Entries {
				n, ok := counts[d.Request.Page.VPN]
				if !ok || d.Request.Event != p.Event || !reflect.DeepEqual(n, d.Request.Reported) {
					t.Fatal("original MMP candidate/count was reconstructed or altered", d, p)
				}
			}
		}
		if mode == "count-combined" && r.Executor.Offered == 0 {
			t.Fatal("original PPC batch did not reach physical executor")
		}
	}
}
