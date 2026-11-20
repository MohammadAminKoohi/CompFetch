package main

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Actual ISA kernels, not constructed translation or counter events. Shadow mode
// isolates evidence completeness from any unsupported active-kernel capability.
func TestP8VRealKernelLookupEvidence(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "pilot")
	build := exec.Command("go", "build", "-mod=readonly", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "capture")
	cmd := exec.Command(bin, "-shared-handoff", "-length", "32768", "-unified", "-epoch-visibility", "-mode", "count-shadow", "-counter-lookups", "-out", dest)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	var run struct {
		Correct, Complete bool
		Synthetic         uint64                     `json:"synthetic_triggers"`
		Completions       uint64                     `json:"cu_completed_logical_requests"`
		Counter           pipeline.LocalCounterStats `json:"modeled_counter"`
		PPC               ppc.Stats                  `json:"ppc"`
		Handoffs          []pipeline.Handoff         `json:"handoffs"`
	}
	data, err := os.ReadFile(filepath.Join(dest, "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &run); err != nil {
		t.Fatal(err)
	}
	if !run.Correct || !run.Complete || run.Synthetic != 0 || run.Completions != 96768 || run.Counter.Lookup == nil {
		t.Fatal("real kernel failed", run)
	}
	f, err := os.Open(filepath.Join(dest, "trace.jsonl.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	classes := map[string]int{}
	lookups := map[string]bool{}
	done := map[string]bool{}
	err = lt.Read(z, func(r lt.Record) error {
		if r.GPU != 1 || r.Path != "vector" || !*r.Write || r.VPN < 33 || r.VPN > 64 {
			return nil
		}
		if r.Level != nil && *r.Level == "L1" && (r.Type == "tlb_hit" || r.Type == "tlb_miss" || r.Type == "tlb_merge") {
			if lookups[r.RootID] {
				return fmt.Errorf("duplicate source lookup")
			}
			lookups[r.RootID] = true
			classes[r.Type]++
		}
		if r.Type == "demand_complete" {
			if r.Fault != nil || done[r.RootID] || !lookups[r.RootID] {
				return fmt.Errorf("invalid source completion")
			}
			done[r.RootID] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(done) != 2048 || classes["tlb_miss"] != 128 || classes["tlb_merge"] != 1920 || classes["tlb_hit"] != 0 {
		t.Fatal("source population", len(done), classes)
	}
	// Reconcile independent original traces with the existing counter's join audit.
	audit, err := os.Open(filepath.Join(dest, "pipeline.jsonl.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer audit.Close()
	az, err := gzip.NewReader(audit)
	if err != nil {
		t.Fatal(err)
	}
	defer az.Close()
	dec := json.NewDecoder(az)
	eligible := map[string]bool{}
	sourceReports := 0
	for {
		var a struct {
			Kind string          `json:"kind"`
			Data json.RawMessage `json:"data"`
		}
		err = dec.Decode(&a)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if a.Kind == "local_counter_lookup_completion" {
			var v struct {
				Lookup lt.Record
				Status string
			}
			if err = json.Unmarshal(a.Data, &v); err != nil {
				t.Fatal(err)
			}
			if done[v.Lookup.RootID] {
				if eligible[v.Lookup.RootID] {
					t.Fatal("duplicate counter correlation")
				}
				eligible[v.Lookup.RootID] = true
			}
		}
		if a.Kind == "local_owner_estimate" {
			var v struct {
				Source struct {
					GPU int `json:"gpu_id"`
				}
				Page ppc.PageKey
			}
			if err = json.Unmarshal(a.Data, &v); err != nil {
				t.Fatal(err)
			}
			if v.Source.GPU == 1 && v.Page.VPN >= 33 && v.Page.VPN <= 64 {
				sourceReports++
			}
		}
	}
	if len(eligible) != 2048 || sourceReports == 0 {
		t.Fatal("eligible roots/owner estimates missing", len(eligible), sourceReports)
	}
	if run.Counter.Lookup.EligibleHits+run.Counter.Lookup.EligibleMisses+run.Counter.Lookup.EligibleMerges != 28672 {
		t.Fatal("native local population not reconciled", run.Counter)
	}
	t.Logf("real kernels: producer roots2048=128miss+1920merge; owner reports=%d; original PPC migration proposals=%d; no synthetic trigger", sourceReports, run.PPC.MigrationProposals)
}

func TestP8VRealKernelActiveDataPrefetch(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "pilot")
	if out, err := exec.Command("go", "build", "-mod=readonly", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "active")
	cmd := exec.Command(bin, "-legacy-migration=true", "-shared-handoff", "-length", "32768", "-unified", "-epoch-visibility", "-mode", "count-combined", "-counter-lookups", "-out", dest)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	var run struct {
		Correct, Complete bool
		Synthetic         uint64                 `json:"synthetic_triggers"`
		Logical           uint64                 `json:"cu_completed_logical_requests"`
		Metrics           metrics                `json:"metrics"`
		History           []vm.MigrationSnapshot `json:"migration_history"`
		PPC               ppc.Stats              `json:"ppc"`
		Uses              []struct {
			Kind      string  `json:"kind"`
			VPN       uint64  `json:"vpn"`
			Spec      bool    `json:"speculative"`
			Complete  float64 `json:"native_complete_ns"`
			Confirmed float64 `json:"confirmed_ns"`
			First     float64 `json:"first_data_demand_ns"`
			Later     int     `json:"later_data_demands"`
			ID        string  `json:"native_request_id"`
		} `json:"operation_uses"`
	}
	raw, err := os.ReadFile(filepath.Join(dest, "run.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &run); err != nil {
		t.Fatal(err)
	}
	if !run.Correct || !run.Complete || run.Synthetic != 0 || run.Logical != 96768 || len(run.History) == 0 {
		t.Fatal("real active kernel did not complete", run.Correct, run.Logical, len(run.History))
	}
	commits := map[uint64]float64{}
	specs := map[uint64]float64{}
	receipts := map[string]bool{}
	for _, h := range run.History {
		if h.Stage != "complete" || h.Bytes != 4096 || !h.SourceRetained || h.Token.SourceGPU != 1 || h.Committed.DeviceID != 2 || !h.Committed.IsPinned || h.Committed.PAddr == h.Source.PAddr || h.Times["copy_complete"] > h.Times["committed"] || h.Times["rdma_restarted"] > h.Times["committed"] {
			t.Fatal("invalid native migration barrier", h)
		}
		commits[h.Token.VAddr/4096] = float64(h.Times["committed"]) * 1e9
		receipts[h.Token.RequestID] = true
	}
	if len(commits) != len(run.History) || len(receipts) != len(run.History) {
		t.Fatal("duplicate page migration or receipt")
	}
	for _, u := range run.Uses {
		if u.Kind == "migrate" {
			if !receipts[u.ID] || u.Confirmed < u.Complete || u.Complete < commits[u.VPN] {
				t.Fatal("PPC confirmation before native commit", u)
			}
			if u.Spec {
				if u.First <= u.Complete || u.Later < 1 {
					t.Fatal("speculation not used/timely", u)
				}
				specs[u.VPN] = u.Complete
			}
		}
	}
	if len(specs) < 1 || run.PPC.Confirmed != uint64(len(run.History)) || run.Metrics.CopyBytes != uint64(len(run.History))*4096 || run.Metrics.CopyPulls != uint64(len(run.History))*64 || run.Metrics.RemoteRequests >= 8192 {
		t.Fatal("native copy/traffic population inconsistent", len(specs), run.PPC, run.Metrics)
	}
	f, err := os.Open(filepath.Join(dest, "requests.jsonl.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	dec := json.NewDecoder(z)
	localUse := map[uint64]bool{}
	for {
		var q request
		err = dec.Decode(&q)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		vpn := q.VA / 4096
		if end, ok := specs[vpn]; ok && q.GPU == 2 && q.Path != "instruction" && q.StartNS > end && q.Completions == 1 {
			if q.OwnerAtCompletion != 2 {
				t.Fatal("completed prefetch served from remote owner", q)
			}
			localUse[vpn] = true
		}
	}
	if len(localUse) != len(specs) {
		t.Fatal("not every speculative page has actual later local use", localUse, specs)
	}
	t.Logf("real original policy: native pages=%d speculative/timely/local=%d copy_bytes=%d RDMA=%d", len(run.History), len(specs), run.Metrics.CopyBytes, run.Metrics.RemoteRequests)
}
