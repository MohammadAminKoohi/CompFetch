package main

import (
	"encoding/json"
	"github.com/sarchlab/akita/v3/mem/vm"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Real original ISA, driver allocation, H2D, four kernels and CPU reference.
// The benchmark's own request-ancestry and native-completion assertions apply.
func TestP10CDistributedUnifiedApplication(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "application")
	if b, e := exec.Command("go", "build", "-mod=readonly", "-o", bin, ".").CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	module, _ := filepath.Abs("../..")
	for _, mode := range []string{"off", "visibility", "count-combined"} {
		t.Run(mode, func(t *testing.T) {
			out := filepath.Join(dir, mode)
			cmd := exec.Command(bin, "-num-gpus", "4", "-transpose-width", "256", "-unified", "-transpose-distributed-unified", "-epoch-visibility", "-mode", mode, "-counter-lookups="+strconv.FormatBool(strings.HasPrefix(mode, "count-")), "-restart-overlap="+strconv.FormatBool(mode != "off"), "-capture=false", "-out", out)
			cmd.Dir = module
			if b, e := cmd.CombinedOutput(); e != nil {
				t.Fatal(e, string(b))
			}
			var cfg struct {
				Initial []struct {
					Page    vm.Page
					Binding struct{ Allocation, Version uint64 }
				} `json:"initial_mappings"`
			}
			b, e := os.ReadFile(filepath.Join(out, "config.json"))
			if e != nil {
				t.Fatal(e)
			}
			if e = json.Unmarshal(b, &cfg); e != nil {
				t.Fatal(e)
			}
			frames := map[uint64]bool{}
			owners := map[uint64]int{}
			for _, x := range cfg.Initial {
				if !x.Page.Valid || x.Binding.Allocation == 0 || x.Binding.Version != 1 || frames[x.Page.PAddr] {
					t.Fatal("invalid cold native identity", x)
				}
				frames[x.Page.PAddr] = true
				if x.Page.VAddr <= 2*256*256*4 {
					if !x.Page.Unified {
						t.Fatal("data allocation lost unified eligibility", x)
					}
					owners[x.Page.DeviceID]++
				}
			}
			for g := uint64(1); g <= 4; g++ {
				if owners[g] != 32 {
					t.Fatal("incorrect block placement", owners)
				}
			}
			var r struct {
				Correct, Complete bool
				Unfinished        []string `json:"unfinished_cu_requests"`
				Work              map[int]struct {
					Kernels int
					Values  int `json:"verified_output_values"`
				} `json:"per_gpu_work"`
			}
			b, e = os.ReadFile(filepath.Join(out, "run.json"))
			if e != nil {
				t.Fatal(e)
			}
			if e = json.Unmarshal(b, &r); e != nil {
				t.Fatal(e)
			}
			if !r.Correct || !r.Complete || len(r.Unfinished) != 0 {
				t.Fatal("incomplete original application", r)
			}
			for g := 1; g <= 4; g++ {
				if r.Work[g].Kernels != 1 || r.Work[g].Values != 16384 {
					t.Fatal("missing useful work", r.Work)
				}
			}
		})
	}
}
