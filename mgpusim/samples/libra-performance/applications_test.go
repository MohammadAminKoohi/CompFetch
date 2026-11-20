package main

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
)

// Original ISA applications, four actual writers, verified whole output and
// genuine observations. No test supplies policy inputs or native decisions.
func TestP10AFourGPUApplications(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "applications")
	if b, e := exec.Command("go", "build", "-mod=readonly", "-o", bin, ".").CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	module, _ := filepath.Abs("../..")
	for _, tc := range []struct{ name, flag, size string }{{"fir", "-length", "1024"}, {"transpose", "-transpose-width", "256"}, {"convolution", "-convolution-width", "62"}} {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name)
			cmd := exec.Command(bin, "-num-gpus", "4", tc.flag, tc.size, "-mode", "count-combined", "-counter-lookups", "-restart-overlap", "-out", out)
			if tc.name == "fir" {
				cmd.Args = append(cmd.Args, "-fir-partitioned")
			}
			cmd.Dir = module
			if b, e := cmd.CombinedOutput(); e != nil {
				t.Fatal(e, string(b))
			}
			var r struct {
				Correct, Complete bool
				Synthetic         int `json:"synthetic_triggers"`
				Logical           int `json:"cu_completed_logical_requests"`
				Work              map[int]struct {
					Kernels int
					Values  int `json:"verified_output_values"`
				} `json:"per_gpu_work"`
			}
			b, _ := os.ReadFile(filepath.Join(out, "run.json"))
			if e := json.Unmarshal(b, &r); e != nil {
				t.Fatal(e)
			}
			if !r.Correct || !r.Complete || r.Synthetic != 0 || r.Logical == 0 || len(r.Work) != 4 {
				t.Fatal("incomplete application", r)
			}
			f, e := os.Open(filepath.Join(out, "trace.jsonl.gz"))
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			z, e := gzip.NewReader(f)
			if e != nil {
				t.Fatal(e)
			}
			defer z.Close()
			writes, completions := map[int]int{}, map[string]bool{}
			if e := lt.Read(z, func(e lt.Record) error {
				if e.Type == "demand_access" && e.Path == "vector" && e.Write != nil && *e.Write {
					writes[e.GPU]++
				}
				if e.Type == "demand_complete" {
					if completions[e.RootID] {
						t.Fatal("duplicate logical completion", e.RootID)
					}
					completions[e.RootID] = true
				}
				return nil
			}); e != nil {
				t.Fatal(e)
			}
			if len(completions) != r.Logical {
				t.Fatal("trace/native completion mismatch", len(completions), r.Logical)
			}
			for gpu := 1; gpu <= 4; gpu++ {
				if writes[gpu] == 0 || r.Work[gpu].Kernels == 0 || r.Work[gpu].Values == 0 {
					t.Fatal("idle GPU", gpu, writes, r.Work)
				}
			}
		})
	}
}
