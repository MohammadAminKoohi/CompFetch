package trace

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

func valid() Record {
	w := false
	return Record{SchemaVersion: 1, EventID: 1, Time: 0, GPU: 1, CU: 0, CUName: "GPU[1].SA[0].CU[0]", PID: 1, RequestID: "r1", RootID: "r1", VA: 4096, VPN: 1, PageBytes: 4096, Type: "demand_access", Write: &w, Class: "coalesced_cu_request", Path: "vector", Component: "GPU[1].SA[0].CU[0].ToVectorMem"}
}
func encoded(r Record) []byte { b, _ := json.Marshal(r); return append(b, '\n') }
func TestParser(t *testing.T) {
	if err := Read(bytes.NewReader(nil), nil); err != nil {
		t.Fatal(err)
	}
	if err := Read(bytes.NewReader(encoded(valid())), nil); err != nil {
		t.Fatal(err)
	}
	tests := map[string]func(map[string]interface{}){
		"missing": func(m map[string]interface{}) { delete(m, "gpu_id") }, "null_mandatory": func(m map[string]interface{}) { m["sim_time_s"] = nil }, "version": func(m map[string]interface{}) { m["schema_version"] = 2 }, "gpu": func(m map[string]interface{}) { m["gpu_id"] = 0 }, "cu": func(m map[string]interface{}) { m["sm_id"] = -1 }, "timestamp": func(m map[string]interface{}) { m["sim_time_s"] = -1 }, "nan": func(m map[string]interface{}) { m["sim_time_s"] = "NaN" }, "vpn": func(m map[string]interface{}) { m["vpn"] = 3 }, "type": func(m map[string]interface{}) { m["event_type"] = "far_fault" }, "unknown": func(m map[string]interface{}) { m["extra"] = 1 }, "align": func(m map[string]interface{}) { m["event_type"] = "page_walk"; m["virtual_address"] = 4097 }, "page": func(m map[string]interface{}) { m["page_bytes"] = 65536 }, "missing_cu": func(m map[string]interface{}) { delete(m, "sm_id") },
	}
	for name, change := range tests {
		t.Run(name, func(t *testing.T) {
			m := map[string]interface{}{}
			_ = json.Unmarshal(encoded(valid()), &m)
			change(m)
			b, _ := json.Marshal(m)
			if err := Read(bytes.NewReader(append(b, '\n')), nil); err == nil || !strings.Contains(err.Error(), "record 1") {
				t.Fatalf("accepted bad record: %v", err)
			}
		})
	}
	for name, b := range map[string][]byte{"malformed": []byte("{\n"), "truncated": []byte(`{"schema_version":1`), "no_newline": bytes.TrimSuffix(encoded(valid()), []byte("\n")), "blank": []byte("\n"), "trailing": []byte("{} {}\n"), "duplicate": append(encoded(valid()), encoded(valid())...)} {
		t.Run(name, func(t *testing.T) {
			if Read(bytes.NewReader(b), nil) == nil {
				t.Fatal("accepted malformed/truncated/order input")
			}
		})
	}
	r := valid()
	r.EventID = 2
	r.RequestID = "r2"
	r.RootID = "r2"
	r.Time = 1
	raw := append(encoded(valid()), encoded(r)...)
	var ids []uint64
	if err := Read(bytes.NewReader(raw), func(r Record) error { ids = append(ids, r.EventID); return nil }); err != nil || len(ids) != 2 {
		t.Fatal(err, ids)
	}
	r.Time = -1
	if Read(bytes.NewReader(append(encoded(valid()), encoded(r)...)), nil) == nil {
		t.Fatal("accepted decreasing time")
	}
	m := valid()
	m.Type = "migration_complete"
	id := "migration"
	m.RelatedID = &id
	if Read(bytes.NewReader(encoded(m)), nil) == nil {
		t.Fatal("accepted completion without start")
	}
}
func TestCollectorBounds(t *testing.T) {
	for _, limit := range []uint64{1, 2} {
		var out bytes.Buffer
		c := &Collector{cfg: Config{MaxRecords: limit, MaxLinks: 2}, enc: json.NewEncoder(&out), links: map[string]node{}, stats: Summary{Observed: map[string]uint64{}, RecordedCounts: map[string]uint64{}}, engine: sim.NewSerialEngine()}
		n := node{origin: &origin{gpu: 1, cu: 0, name: "GPU[1].SA[0].CU[0]", path: "vector", id: "r", pid: 1, va: 4096}, request: "r", va: 4096}
		for i := 0; i < 3; i++ {
			n.request = fmt.Sprintf("r%d", i)
			n.origin.id = n.request
			c.emit(n, "demand_access", "coalesced_cu_request", nil, nil, nil, nil, nil, "GPU[1].SA[0].CU[0].ToVectorMem")
		}
		s, e := c.Finish()
		if e != nil || s.Recorded != limit || s.Observed["demand_access"] != 3 || !s.Truncated || s.Complete {
			t.Fatal(s, e)
		}
		if Read(&out, nil) != nil {
			t.Fatal("bounded output invalid")
		}
		c.link("a", n)
		c.link("b", n)
		c.link("c", n)
		if len(c.links) != 2 || !c.stopped {
			t.Fatal("ancestry bound ignored")
		}
	}
}

func TestCollectorDisabled(t *testing.T) {
	c, e := Attach(nil, Config{})
	if c != nil || e != nil {
		t.Fatal("disabled collector touched platform")
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, fmt.Errorf("test disk failure") }
func TestCollectorWriterFailure(t *testing.T) {
	c := &Collector{cfg: Config{MaxRecords: 4, MaxLinks: 4}, enc: json.NewEncoder(brokenWriter{}), engine: sim.NewSerialEngine(), stats: Summary{Observed: map[string]uint64{}, RecordedCounts: map[string]uint64{}}}
	n := node{origin: &origin{gpu: 1, cu: 0, name: "GPU[1].SA[0].CU[0]", path: "vector", id: "r", pid: 1}, request: "r"}
	c.emit(n, "demand_access", "coalesced_cu_request", nil, nil, nil, nil, nil, "GPU[1].SA[0].CU[0].ToVectorMem")
	summary, e := c.Finish()
	if e == nil || !strings.Contains(e.Error(), "test disk failure") || summary.Complete || !summary.Truncated {
		t.Fatal(summary, e)
	}
}
func TestParserProtocol(t *testing.T) {
	r := valid()
	r.Type = "migration_start"
	r.EventID = 2
	id := "actual-translation"
	r.RelatedID = &id
	complete := r
	complete.Type = "migration_complete"
	complete.EventID = 3
	if e := Read(bytes.NewReader(append(append(encoded(valid()), encoded(r)...), encoded(complete)...)), nil); e != nil {
		t.Fatal(e)
	}
	if Read(bytes.NewReader(encoded(r)), nil) == nil {
		t.Fatal("accepted incomplete migration")
	}
	// Include the valid root so rejection exercises pending-migration EOF,
	// independently of the missing-root rejection above.
	pending := append(encoded(valid()), encoded(r)...)
	if e := Read(bytes.NewReader(pending), nil); e == nil || !strings.Contains(e.Error(), "pending migration") {
		t.Fatalf("accepted capped trace during active migration: %v", e)
	}
	r = valid()
	r.Time = 2
	complete = valid()
	complete.Time = 1
	complete.EventID = 2
	if Read(bytes.NewReader(append(encoded(r), encoded(complete)...)), nil) == nil {
		t.Fatal("accepted positive decreasing times")
	}
	raw := strings.Replace(string(encoded(valid())), "{", `{"event_id":1,`, 1)
	if Read(strings.NewReader(raw), nil) == nil {
		t.Fatal("accepted duplicate JSON keys")
	}
	r = valid()
	r.CUName = "GPU[2].SA[0].CU[0]"
	if Read(bytes.NewReader(encoded(r)), nil) == nil {
		t.Fatal("accepted mismatched CU identity")
	}
	r = valid()
	r.Component = r.CUName + ".ToScalarMem"
	if e := Read(bytes.NewReader(encoded(r)), nil); e == nil || !strings.Contains(e.Error(), "port/access path") {
		t.Fatalf("accepted mismatched source port: %v", e)
	}
}

func TestP8VStrictFailedCUCompletion(t *testing.T) {
	root := valid()
	done := root
	done.SchemaVersion = 3
	done.EventID = 2
	done.Type = "demand_complete"
	done.Class = "cu_memory_fault_retrieved"
	reason := "write_permission"
	done.Fault = &reason
	if err := Read(bytes.NewReader(append(encoded(root), encoded(done)...)), nil); err != nil {
		t.Fatal(err)
	}
	for _, which := range []string{"no_reason", "empty_reason", "legacy", "successful_class", "wrong_root", "duplicate"} {
		t.Run(which, func(t *testing.T) {
			r := done
			switch which {
			case "no_reason":
				r.Fault = nil
			case "empty_reason":
				v := ""
				r.Fault = &v
			case "legacy":
				r.SchemaVersion = 1
			case "successful_class":
				r.Class = "cu_memory_response_retrieved"
			case "wrong_root":
				r.RootID = "other"
			}
			raw := append(encoded(root), encoded(r)...)
			if which == "duplicate" {
				r.EventID = 3
				raw = append(raw, encoded(r)...)
			}
			if Read(bytes.NewReader(raw), nil) == nil {
				t.Fatal("invalid failed terminal accepted", which)
			}
		})
	}
}

func TestP10NNativeRetryParentRoundTrip(t *testing.T) {
	r := valid()
	r.SchemaVersion = 3
	r.Mapping = &vm.MappingIdentity{Allocation: 1, Version: 1}
	parent := "old-root"
	r.RetryOf = &parent
	var decoded Record
	if err := Read(bytes.NewReader(encoded(r)), func(q Record) error { decoded = q; return nil }); err != nil {
		t.Fatal(err)
	}
	if decoded.RetryOf == nil || *decoded.RetryOf != parent {
		t.Fatal("native parent lost")
	}
	r.RetryOf = &r.RootID
	if r.Validate() == nil {
		t.Fatal("self retry accepted")
	}
	r.RetryOf = &parent
	r.Type = "demand_complete"
	r.Class = "cu_memory_response_retrieved"
	if r.Validate() == nil {
		t.Fatal("response invented retry parent")
	}
}
