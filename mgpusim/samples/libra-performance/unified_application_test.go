package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Original real four-GPU ISA path, including native stock demand migration and
// CPU reference checks. No test creates memory stimuli or policy decisions.
func TestP10BFourGPUUnifiedStock(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "application")
	if b, e := exec.Command("go", "build", "-mod=readonly", "-o", bin, ".").CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	module, _ := filepath.Abs("../..")
	out := filepath.Join(dir, "capture")
	cmd := exec.Command(bin, "-num-gpus", "4", "-transpose-width", "256", "-unified", "-epoch-visibility", "-mode", "off", "-capture=false", "-out", out)
	cmd.Dir = module
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	var r struct {
		Correct, Complete bool
		Unfinished        []string `json:"unfinished_cu_requests"`
		Work              map[int]struct {
			Kernels int
			Values  int `json:"verified_output_values"`
		} `json:"per_gpu_work"`
		Metrics struct{ CopyBytes uint64 }
	}
	b, e := os.ReadFile(filepath.Join(out, "run.json"))
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(b, &r); e != nil {
		t.Fatal(e)
	}
	if !r.Correct || !r.Complete || len(r.Unfinished) != 0 || r.Metrics.CopyBytes == 0 {
		t.Fatal("incomplete stock unified application", r)
	}
	for g := 1; g <= 4; g++ {
		if r.Work[g].Kernels != 1 || r.Work[g].Values != 16384 {
			t.Fatal("missing useful four-GPU work", r.Work)
		}
	}
}

// Regression for the actual100k origin-ledger failure on the original larger
// unified application, not a native queue/policy-capacity change.
func TestP10BUnifiedApplicationOriginCapacity(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "application")
	if b, e := exec.Command("go", "build", "-mod=readonly", "-o", bin, ".").CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	module, _ := filepath.Abs("../..")
	out := filepath.Join(dir, "capture")
	cmd := exec.Command(bin, "-num-gpus", "4", "-transpose-width", "512", "-unified", "-epoch-visibility", "-mode", "count-pte", "-counter-lookups", "-restart-overlap", "-capture=false", "-out", out)
	cmd.Dir = module
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	var r struct {
		Correct, Complete bool
		Trace             struct {
			Links     int
			Truncated bool
		}
		Work map[int]struct {
			Values int `json:"verified_output_values"`
		} `json:"per_gpu_work"`
	}
	b, e := os.ReadFile(filepath.Join(out, "run.json"))
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(b, &r); e != nil {
		t.Fatal(e)
	}
	if !r.Correct || !r.Complete || r.Trace.Truncated || r.Trace.Links <= 100000 {
		t.Fatal("incomplete larger capture", r)
	}
	for g := 1; g <= 4; g++ {
		if r.Work[g].Values != 65536 {
			t.Fatal("missing useful four-GPU work", r.Work)
		}
	}
}
