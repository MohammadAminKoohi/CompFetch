package pipeline

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/traceadapter"
)

func TestDisabledTraceMatchesRecordedPhase4(t *testing.T) {
	root, e := filepath.Abs("../../../..")
	check(t, e)
	dir := filepath.Join(root, "results/libra/p03/validated-metadata/fir-1-on")
	c, a := fresh(t, Config{})
	cfg := traceadapter.DefaultConfig()
	cfg.TriggerMode = traceadapter.SyntheticFirstMiss
	var got [][]byte
	_, e = c.TraceFile(filepath.Join(dir, "trace.jsonl"), filepath.Join(dir, "run.json"), "benchmark", cfg, func(h Handoff) error {
		if h.Batch != nil {
			t.Fatal("disabled path connected PPC")
		}
		b, err := json.Marshal(h.Prediction)
		got = append(got, b)
		return err
	})
	check(t, e)
	f, e := os.Open(filepath.Join(root, "results/libra/p04/validated-final/trace-fir-1-on-synthetic_first_miss/decisions.jsonl"))
	check(t, e)
	defer f.Close()
	scanner := bufio.NewScanner(f)
	var want [][]byte
	for scanner.Scan() {
		var row struct {
			MMP json.RawMessage `json:"mmp"`
		}
		check(t, json.Unmarshal(scanner.Bytes(), &row))
		want = append(want, append([]byte(nil), row.MMP...))
	}
	check(t, scanner.Err())
	if len(got) != len(want) {
		t.Fatal("disabled population differs from P4")
	}
	for i := range got {
		if !bytes.Equal(got[i], want[i]) {
			t.Fatalf("disabled MMP record %d differs from archived P4 output", i)
		}
	}
	save(t, c, a, struct {
		Records       int
		ByteIdentical bool
	}{len(got), true})
}
func TestRealTraceProxyAdmission(t *testing.T) {
	root, e := filepath.Abs("../../../..")
	check(t, e)
	for _, name := range []string{"fir-1-on", "transpose-on", "bfs-on"} {
		t.Run(name, func(t *testing.T) {
			c, a := fresh(t, Config{Enabled: true, Monitoring: true, DemandProxy: true})
			dir := filepath.Join(root, "results/libra/p03/validated-metadata", name)
			cfg := traceadapter.DefaultConfig()
			cfg.TriggerMode = traceadapter.NoTriggers
			summary, e := c.TraceFile(filepath.Join(dir, "trace.jsonl"), filepath.Join(dir, "run.json"), "benchmark", cfg, nil)
			check(t, e)
			stats := c.Estimator.Snapshot()
			if stats.Observations == 0 || stats.Admitted == 0 || stats.UnknownOwner == 0 {
				t.Fatal("proxy admission not exercised", stats)
			}
			if name != "bfs-on" && stats.Remote == 0 {
				t.Fatal("remote demand falsely admitted as local")
			}
			if c.PPC.SnapshotStats().Proposals != 0 {
				t.Fatal("no-trigger proxy emitted intentions")
			}
			// An explicitly synthetic post-trace interface probe uses only past
			// observed sends. It is not an authentic fault or new P3 record.
			var manifest struct {
				QuiescentNS float64 `json:"quiescent_ns"`
			}
			b, e := os.ReadFile(filepath.Join(dir, "run.json"))
			check(t, e)
			check(t, json.Unmarshal(b, &manifest))
			var selected mmp.Source
			var vpn, count uint64
			found := false
			for _, record := range *a {
				if record.Kind != "monitor" {
					continue
				}
				token := record.Data.(mmp.MonitorToken)
				state, ok := c.MMP.Snapshot(token.Source)
				if !ok {
					continue
				}
				for _, way := range state.Ways {
					if way.Valid && way.AccessKnown && way.AccessCount > 0 {
						selected = token.Source
						vpn = way.LastVPN
						count = way.AccessCount
						found = true
						break
					}
				}
				if found {
					break
				}
			}
			if !found {
				t.Fatal("proxy did not reach live MMAT")
			}
			probe, e := c.Trigger(mmp.FaultTrigger{Event: mmp.Event{Source: selected, Sequence: summary.Records + 1, TimeS: manifest.QuiescentNS / 1e9, RequestID: "synthetic_post_trace_proxy_handoff_probe:" + name, VPN: vpn}, Kind: mmp.Synthetic}, "")
			check(t, e)
			for _, entry := range append([]mmp.Candidate{*probe.Prediction.Initiating}, probe.Prediction.Candidates...) {
				if entry.EstimatedAccesses == nil || *entry.EstimatedAccesses != count || entry.EstimateEvidence == nil || entry.EstimateEvidence.Label != mmp.Tier1DemandProxy {
					t.Fatal("real proxy evidence lost in prediction", entry)
				}
			}
			for _, d := range probe.Batch.Entries {
				state := page(t, c, selected.PID, d.Request.Page.VPN)
				if state.Demands[selected.GPU].Value == nil || *state.Demands[selected.GPU].Value != count || state.Demands[selected.GPU].Evidence != string(mmp.Tier1DemandProxy) {
					t.Fatal("real proxy evidence lost at PPC", state)
				}
			}
			conserved(t, c)
			save(t, c, a, struct {
				Summary traceadapter.Summary
				Probe   Handoff
			}{summary, probe})
		})
	}
}
