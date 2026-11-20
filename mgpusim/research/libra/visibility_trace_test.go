package libra

import (
	"bytes"
	"encoding/json"
	"testing"

	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
)

func TestP7B1StrictTraceEvidence(t *testing.T) {
	x := visibilityFixture(t, 2, false, nil)
	x.read(2, 0, x.addr, 0)
	visibilityAssert(t, x, 1, 1, 1)
	good := append([]byte(nil), x.trace.Bytes()...)
	for _, kind := range []string{"missing_proof", "generation", "zero_allocation", "zero_mapping", "missing_permission", "wrong_owner", "wrong_request", "paper_relabel", "duplicate_grant", "nested_duplicate", "truncated", "pending_service"} {
		t.Run(kind, func(t *testing.T) {
			var records []lt.Record
			if e := lt.Read(bytes.NewReader(good), func(r lt.Record) error { records = append(records, r); return nil }); e != nil {
				t.Fatal(e)
			}
			var changed bytes.Buffer
			for i := range records {
				r := &records[i]
				if r.Visibility != nil && r.Visibility.Token != nil {
					if kind == "zero_allocation" {
						r.Visibility.Token.Allocation = 0
					}
					if kind == "zero_mapping" {
						r.Visibility.Token.Mapping = 0
					}
				}
				if r.Type == "visibility_fault" {
					switch kind {
					case "missing_proof":
						r.Visibility = nil
					case "generation":
						r.Visibility.Token.Generation = 0
					case "wrong_owner":
						*r.OwnerBefore = 2
					case "wrong_request":
						r.Visibility.RequestID = "wrong"
					case "paper_relabel":
						r.Type = "far_fault"
					}
				}
				if kind == "pending_service" && r.Type == "visibility_grant" {
					break
				}
				_ = json.NewEncoder(&changed).Encode(r)
				if kind == "duplicate_grant" && r.Type == "visibility_grant" {
					_ = json.NewEncoder(&changed).Encode(r)
				}
			}
			bad := changed.Bytes()
			if kind == "nested_duplicate" {
				bad = bytes.Replace(bad, []byte(`"Owner":1`), []byte(`"Owner":1,"Owner":1`), 1)
			}
			if kind == "missing_permission" {
				bad = bytes.ReplaceAll(bad, []byte(`,"Writable":true`), nil)
			}
			if kind == "truncated" {
				bad = bad[:len(bad)-1]
			}
			if e := lt.Read(bytes.NewReader(bad), nil); e == nil {
				t.Fatal("malformed visibility evidence accepted", kind)
			}
		})
	}
}
