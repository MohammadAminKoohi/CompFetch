package traceadapter

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
)

// A strict legal Phase 3 fixture, with real root/downstream identities rather
// than addresses masquerading as request IDs. It is explicitly synthetic.
func stream(pages []uint64, path string) []byte {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	w := false
	l2 := "L2"
	for i, v := range pages {
		root := fmt.Sprintf("root%d", i)
		bottom := fmt.Sprintf("bottom%d", i)
		r := lt.Record{SchemaVersion: 1, EventID: uint64(2*i + 1), GPU: 1, CU: 0, CUName: "GPU[1].SA[0].CU[0]", PID: 1, RequestID: root, RootID: root, VA: v * 4096, VPN: v, PageBytes: 4096, Type: "demand_access", Write: &w, Class: "coalesced_cu_request", Path: path, Component: "GPU[1].SA[0].CU[0].ToVectorMem"}
		if path == "scalar" {
			r.Component = "GPU[1].SA[0].CU[0].ToScalarMem"
		}
		if path == "instruction" {
			r.Component = "GPU[1].SA[0].CU[0].ToInstMem"
		}
		_ = enc.Encode(r)
		r.EventID++
		r.Type = "tlb_miss"
		r.RequestID = fmt.Sprintf("l2req%d", i)
		r.RelatedID = &bottom
		r.Level = &l2
		r.Component = "GPU[1].L2TLB"
		r.Class = "miss"
		_ = enc.Encode(r)
	}
	return out.Bytes()
}
func newModel(t *testing.T) *mmp.Predictor {
	t.Helper()
	p, e := mmp.New(mmp.DefaultConfig())
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func TestAdapterSelectionAndOrdering(t *testing.T) {
	for _, path := range []string{"vector", "scalar", "instruction"} {
		for _, selection := range []Selection{Data, Vector, Scalar, Instruction, All} {
			t.Run(path+"_"+string(selection), func(t *testing.T) {
				cfg := DefaultConfig()
				cfg.Selection = selection
				cfg.TriggerMode = SyntheticFirstMiss
				var ids []uint64
				s, e := Replay(bytes.NewReader(stream([]uint64{100, 101, 102}, path)), newModel(t), cfg, func(st Step) error {
					ids = append(ids, st.Event.Sequence)
					if st.Prediction == nil || st.Learning == nil || st.Prediction.Kind != mmp.Synthetic {
						return fmt.Errorf("missing explicit learning-before-trigger")
					}
					return nil
				})
				if e != nil {
					t.Fatal(e)
				}
				want := uint64(0)
				if cfg.selected(path) {
					want = 3
				}
				if s.Learned != want || s.OfferedTriggers != want || s.L2Misses != 3 {
					t.Fatal(s)
				}
				if want > 0 && !reflect.DeepEqual(ids, []uint64{2, 4, 6}) {
					t.Fatal("record order changed", ids)
				}
			})
		}
	}
}
func TestAdapterCausalityAndTriggers(t *testing.T) {
	t.Run("no_trigger_substitution", func(t *testing.T) {
		for _, mode := range []TriggerMode{NoTriggers, StockTriggers} {
			c := DefaultConfig()
			c.TriggerMode = mode
			s, e := Replay(bytes.NewReader(stream([]uint64{100, 101, 102}, "vector")), newModel(t), c, nil)
			if e != nil || s.Learned != 3 || s.Requests != 0 || s.StockTriggerEvents != 0 {
				t.Fatal(s, e)
			}
		}
	})
	t.Run("prefix_independent_of_future", func(t *testing.T) {
		var first []mmp.Prediction
		for run, seq := range [][]uint64{{100, 101, 102}, {100, 101, 102, 250, 4, 900}} {
			cfg := DefaultConfig()
			cfg.TriggerMode = SyntheticFirstMiss
			var got []mmp.Prediction
			_, err := Replay(bytes.NewReader(stream(seq, "vector")), newModel(t), cfg, func(s Step) error {
				if len(got) < 3 {
					got = append(got, *s.Prediction)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if run == 0 {
				first = got
			} else if !reflect.DeepEqual(first, got) {
				t.Fatal("future information altered prefix predictions")
			}
		}
	})
	t.Run("duplicate_page_trigger_not_duplicate_training", func(t *testing.T) {
		cfg := DefaultConfig()
		cfg.TriggerMode = SyntheticFirstMiss
		s, e := Replay(bytes.NewReader(stream([]uint64{100, 100}, "vector")), newModel(t), cfg, nil)
		if e != nil || s.Learned != 2 || s.Requests != 1 || s.Suppressed != 1 {
			t.Fatal(s, e)
		}
	})
	t.Run("duplicate_request_rejected", func(t *testing.T) {
		b := stream([]uint64{100}, "vector")
		lines := bytes.Split(bytes.TrimSuffix(b, []byte("\n")), []byte("\n"))
		var r lt.Record
		_ = json.Unmarshal(lines[1], &r)
		r.EventID = 3
		extra, _ := json.Marshal(r)
		b = append(b, append(extra, '\n')...)
		if _, e := Replay(bytes.NewReader(b), newModel(t), DefaultConfig(), nil); e == nil || !strings.Contains(e.Error(), "duplicate L2") {
			t.Fatal(e)
		}
	})
}
func TestAdapterRejectsBadInput(t *testing.T) {
	for name, c := range map[string]Config{"selection": {Selection: "unknown", TriggerMode: NoTriggers, MaxRecords: 10}, "genuine": {Selection: Data, TriggerMode: "genuine_far_fault", MaxRecords: 10}, "bound": {Selection: Data, TriggerMode: NoTriggers}} {
		t.Run(name, func(t *testing.T) {
			if _, e := Replay(bytes.NewReader(nil), newModel(t), c, nil); e == nil {
				t.Fatal("accepted invalid configuration")
			}
		})
	}
	for _, bad := range [][]byte{[]byte("{\n"), []byte("{}\n"), bytes.TrimSuffix(stream([]uint64{100}, "vector"), []byte("\n"))} {
		if _, e := Replay(bytes.NewReader(bad), newModel(t), DefaultConfig(), nil); e == nil {
			t.Fatal("accepted bad trace")
		}
	}
	c := DefaultConfig()
	c.MaxRecords = 1
	if _, e := Replay(bytes.NewReader(stream([]uint64{100}, "vector")), newModel(t), c, nil); e == nil {
		t.Fatal("ignored bound")
	}
	if _, e := Replay(strings.NewReader(""), nil, DefaultConfig(), nil); e == nil {
		t.Fatal("nil predictor")
	}
	if s, e := Replay(strings.NewReader(""), newModel(t), DefaultConfig(), nil); e != nil || s.Learned != 0 {
		t.Fatal(s, e)
	}
}

func TestCompleteManifestContract(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "trace.jsonl")
	manifest := filepath.Join(dir, "run.json")
	if e := os.WriteFile(file, stream([]uint64{100, 101, 102}, "vector"), 0644); e != nil {
		t.Fatal(e)
	}
	base := func() map[string]interface{} {
		return map[string]interface{}{"correct": true, "trace_enabled": true, "schema_version": 1, "page_bytes": 4096, "trace": lt.Summary{Recorded: 6, RecordedCounts: map[string]uint64{"demand_access": 3, "tlb_miss": 3}, Complete: true}}
	}
	write := func(v interface{}) {
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(manifest, b, 0644); e != nil {
			t.Fatal(e)
		}
	}
	write(base())
	s, e := ReplayFile(file, manifest, "benchmark", newModel(t), DefaultConfig(), nil)
	if e != nil || s.Learned != 3 {
		t.Fatal(s, e)
	}
	for name, edit := range map[string]func(map[string]interface{}){
		"correctness":  func(m map[string]interface{}) { m["correct"] = false },
		"disabled":     func(m map[string]interface{}) { m["trace_enabled"] = false },
		"version":      func(m map[string]interface{}) { m["schema_version"] = 2 },
		"page_size":    func(m map[string]interface{}) { m["page_bytes"] = 65536 },
		"truncated":    func(m map[string]interface{}) { s := m["trace"].(lt.Summary); s.Truncated = true; m["trace"] = s },
		"incomplete":   func(m map[string]interface{}) { s := m["trace"].(lt.Summary); s.Complete = false; m["trace"] = s },
		"unattributed": func(m map[string]interface{}) { s := m["trace"].(lt.Summary); s.Unattributed = 1; m["trace"] = s },
		"record_count": func(m map[string]interface{}) { s := m["trace"].(lt.Summary); s.Recorded = 7; m["trace"] = s },
		"event_counts": func(m map[string]interface{}) {
			s := m["trace"].(lt.Summary)
			s.RecordedCounts["tlb_miss"] = 4
			m["trace"] = s
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := base()
			edit(m)
			write(m)
			if _, e := ReplayFile(file, manifest, "benchmark", newModel(t), DefaultConfig(), nil); e == nil {
				t.Fatal("accepted false completeness")
			}
		})
	}
	write(map[string]interface{}{"Summary": base()["trace"]})
	if _, e := ReplayFile(file, manifest, "controlled", newModel(t), DefaultConfig(), nil); e != nil {
		t.Fatal(e)
	}
	if _, e := ReplayFile(file, manifest, "unknown", newModel(t), DefaultConfig(), nil); e == nil {
		t.Fatal("unknown format")
	}
	if e := os.WriteFile(manifest, []byte("{"), 0644); e != nil {
		t.Fatal(e)
	}
	if _, e := ReplayFile(file, manifest, "benchmark", newModel(t), DefaultConfig(), nil); e == nil {
		t.Fatal("bad manifest JSON")
	}
}
