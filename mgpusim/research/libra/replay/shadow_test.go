package replay

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/traceadapter"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
)

// Explicitly synthetic schema fixture for adapter rejection tests, not GPU data.
func shadowFixture(t *testing.T) (ShadowConfig, []lt.Record, []byte, []byte, ShadowState) {
	t.Helper()
	c := DefaultShadowConfig([]int{1, 2})
	c.Mode = "controlled_diagnostic"
	c.Trace.TriggerMode = traceadapter.SyntheticFirstMiss
	s, e := NewShadowSession(context.Background(), c, nil)
	if e != nil {
		t.Fatal(e)
	}
	w, level, bottom := false, "L2", "bottom"
	r := lt.Record{SchemaVersion: 1, EventID: 1, GPU: 1, CU: 0, CUName: "GPU[1].SA[0].CU[0]", PID: 1, RequestID: "root", RootID: "root", VA: 4096, VPN: 1, PageBytes: 4096, Type: "demand_access", Write: &w, Class: "coalesced_cu_request", Path: "vector", Component: "GPU[1].SA[0].CU[0].ToVectorMem"}
	miss := r
	miss.EventID = 2
	miss.Type = "tlb_miss"
	miss.Level = &level
	miss.RequestID = "l2"
	miss.RelatedID = &bottom
	miss.Component = "GPU[1].L2TLB"
	miss.Class = "miss"
	var tr, fr bytes.Buffer
	records := []lt.Record{r, miss}
	for _, r := range records {
		f, e := s.Push(r, nil)
		if e != nil {
			t.Fatal(e)
		}
		_ = json.NewEncoder(&tr).Encode(r)
		_ = json.NewEncoder(&fr).Encode(f)
	}
	return c, records, tr.Bytes(), fr.Bytes(), s.State()
}

func TestP7ShadowReplayStrictParity(t *testing.T) {
	c, _, tr, fr, expected := shadowFixture(t)
	for i := 0; i < 5; i++ {
		s, e := ReplayShadow(context.Background(), c, bytes.NewReader(tr), bytes.NewReader(fr), nil)
		if e != nil || !reflect.DeepEqual(s, expected) {
			t.Fatal(s, e)
		}
	}
	for _, kind := range []string{"truncated", "unknown", "duplicate_key", "extra", "missing_frame", "mismatch", "unused_after_learning", "version", "trace_correlation", "cancel"} {
		t.Run(kind, func(t *testing.T) {
			a, b := append([]byte(nil), tr...), append([]byte(nil), fr...)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			switch kind {
			case "truncated":
				b = b[:len(b)-1]
			case "unknown":
				b = bytes.Replace(b, []byte(`"version":1`), []byte(`"unknown":0,"version":1`), 1)
			case "duplicate_key":
				b = bytes.Replace(b, []byte(`"version":1`), []byte(`"version":1,"version":1`), 1)
			case "extra":
				b = append(b, b...)
			case "missing_frame":
				b = nil
			case "mismatch":
				b = bytes.Replace(b, []byte(`"request_id":"l2"`), []byte(`"request_id":"different"`), 1)
			case "unused_after_learning":
				b = bytes.Replace(b, []byte(`"after_learning":null`), []byte(`"after_learning":[{}]`), 1)
			case "version":
				b = bytes.Replace(b, []byte(`"version":1`), []byte(`"version":2`), 1)
			case "trace_correlation":
				a = bytes.Replace(a, []byte(`"root_request_id":"root"`), []byte(`"root_request_id":"orphan"`), 1)
			case "cancel":
				cancel()
			}
			if _, e := ReplayShadow(ctx, c, bytes.NewReader(a), bytes.NewReader(b), nil); e == nil {
				t.Fatal("invalid capture accepted")
			}
		})
	}
}

func TestP8TPPCMaintenanceShadowParity(t *testing.T) {
	cfg, records, _, _, _ := shadowFixture(t)
	for _, invalid := range []bool{false, true} {
		s, err := NewShadowSession(context.Background(), cfg, nil)
		check(t, err)
		var tr, fr bytes.Buffer
		for i, r := range records {
			f, err := s.Push(r, func(stage string, r lt.Record) ([]Operation, error) {
				if i != 1 || stage != "before" {
					return nil, nil
				}
				return []Operation{{Kind: "ppc_maintenance", Origin: "shadow_lifecycle", Stage: stage, Epoch: 1, ClearTriggers: true, ClearMonitors: invalid, Cause: mmp.Cause{ID: "observed-maintenance", Sequence: r.EventID, TimeS: r.Time}}}, nil
			})
			if invalid && i == 1 {
				if err == nil {
					t.Fatal("paper scope retired monitor")
				}
				break
			}
			check(t, err)
			check(t, json.NewEncoder(&tr).Encode(r))
			check(t, json.NewEncoder(&fr).Encode(f))
		}
		if !invalid {
			got, err := ReplayShadow(context.Background(), cfg, bytes.NewReader(tr.Bytes()), bytes.NewReader(fr.Bytes()), nil)
			check(t, err)
			if !reflect.DeepEqual(got, s.State()) {
				t.Fatal("maintenance lost in complete live/offline replay")
			}
		}
	}
}

func TestP7ShadowAuxSafety(t *testing.T) {
	c, records, _, _, _ := shadowFixture(t)
	for _, kind := range []string{"success", "future", "duplicate", "ambiguous", "native_synthetic", "learn", "overflow", "bytes", "audit_bytes", "maintenance_flags", "unrelated_snapshot"} {
		t.Run(kind, func(t *testing.T) {
			cfg := c
			if kind == "native_synthetic" {
				cfg.Mode = "native_observed"
				cfg.Trace.TriggerMode = traceadapter.StockTriggers
			}
			if kind == "audit_bytes" {
				cfg.MaxAuditBytes = 1
			}
			s, e := NewShadowSession(context.Background(), cfg, nil)
			if e != nil {
				t.Fatal(e)
			}
			_, e = s.Push(records[0], func(stage string, r lt.Record) ([]Operation, error) {
				if stage != "before" {
					return nil, nil
				}
				cause := mmp.Cause{ID: "aux", Sequence: r.EventID, TimeS: r.Time}
				owner := 1
				o := Operation{Origin: "live_serial_snapshot", Stage: stage, Kind: "owner", Cause: cause, Owner: &ppc.Ownership{Page: ppc.PageKey{PID: 1, VPN: 1}, Owner: &owner, Cause: cause, Evidence: "synthetic_schema_test"}}
				switch kind {
				case "maintenance_flags":
					o.ClearTriggers = true
				case "unrelated_snapshot":
					o.Owner.Page.VPN++
				case "success":
					o.Owner = nil
					o.Origin = "shadow_lifecycle"
					o.Kind = "outcome"
					o.Outcome = &ppc.Outcome{Status: "success", Cause: cause, Evidence: "shadow_nonexecuted"}
				case "future":
					o.Cause.Sequence++
				case "duplicate":
					return []Operation{o, o}, nil
				case "ambiguous":
					o.PID = 1
				case "native_synthetic":
					o.Origin = "synthetic_fixture"
				case "learn":
					o.Kind = "learn"
				case "overflow":
					return make([]Operation, cfg.MaxAuxPerRecord+1), nil
				case "bytes":
					o.Owner.Evidence = strings.Repeat("x", 128*1024)
				}
				return []Operation{o}, nil
			})
			if e == nil {
				t.Fatal("unsafe auxiliary input accepted")
			}
			if _, again := s.Push(records[1], nil); again == nil {
				t.Fatal("failed session resumed")
			}
		})
	}
}

func TestP7ShadowManifestAndConfiguration(t *testing.T) {
	c, _, tr, fr, state := shadowFixture(t)
	dir := t.TempDir()
	tf, ff, mf := filepath.Join(dir, "trace.jsonl"), filepath.Join(dir, "frames.jsonl"), filepath.Join(dir, "capture.json")
	_ = os.WriteFile(tf, tr, 0644)
	_ = os.WriteFile(ff, fr, 0644)
	th, _ := Hash(tf)
	fh, _ := Hash(ff)
	m := ShadowManifest{Version: 1, Complete: true, Config: c, TraceSHA256: th, FrameSHA256: fh, State: state}
	write := func() { b, _ := json.Marshal(m); _ = os.WriteFile(mf, b, 0644) }
	write()
	if _, e := VerifyShadowFiles(context.Background(), mf, tf, ff, nil); e != nil {
		t.Fatal(e)
	}
	m.Complete = false
	write()
	if _, e := VerifyShadowFiles(context.Background(), mf, tf, ff, nil); e == nil {
		t.Fatal("INCOMPLETE accepted")
	}
	m.Complete = true
	m.State.PPC.Confirmed = 99
	write()
	if _, e := VerifyShadowFiles(context.Background(), mf, tf, ff, nil); e == nil {
		t.Fatal("tampered parity accepted")
	}
	m.State = state
	write()
	_ = os.WriteFile(ff, append(fr, '\n'), 0644)
	if _, e := VerifyShadowFiles(context.Background(), mf, tf, ff, nil); e == nil {
		t.Fatal("hash mismatch accepted")
	}
	for _, kind := range []string{"mode", "trigger", "scope", "bounds", "nil_context", "costs"} {
		t.Run(kind, func(t *testing.T) {
			cfg := c
			ctx := context.Background()
			switch kind {
			case "mode":
				cfg.Mode = "active"
			case "trigger":
				cfg.Trace.TriggerMode = "far_fault"
			case "scope":
				cfg.MMP.CUsPerGPU = 108
			case "bounds":
				cfg.MaxAudit = 0
			case "nil_context":
				ctx = nil
			case "costs":
				cfg.PPC.Costs = &ppc.Costs{Evidence: "invalid"}
			}
			if _, e := NewShadowSession(ctx, cfg, nil); e == nil {
				t.Fatal(kind)
			}
		})
	}
	// A failing writer is an explicit error, never a dropped successful audit.
	s, e := NewShadowSession(context.Background(), c, func(pipeline.Audit) error { return fmt.Errorf("disk full") })
	if e != nil {
		t.Fatal(e)
	}
	var r lt.Record
	_ = json.Unmarshal(tr[:bytes.IndexByte(tr, '\n')], &r)
	if _, e = s.Push(r, nil); e == nil {
		t.Fatal("sink failure hidden")
	}
}

func TestP7UnknownCapacityHasNoFabricatedSnapshot(t *testing.T) {
	_, _, _, _, s := shadowFixture(t)
	b, e := json.Marshal(s)
	if e != nil {
		t.Fatal(e)
	}
	var raw struct {
		Capacities []struct {
			GPU   int
			Known bool
			Value json.RawMessage
		}
	}
	if e = json.Unmarshal(b, &raw); e != nil {
		t.Fatal(e)
	}
	for _, v := range raw.Capacities {
		if v.Known || string(v.Value) != "null" || v.GPU < 1 {
			t.Fatalf("unknown capacity contains a fabricated snapshot: %s", b)
		}
	}
}
