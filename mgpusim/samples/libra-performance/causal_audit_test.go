package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"testing"

	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

func TestP9AAuditDisabledAndBounded(t *testing.T) {
	if attachCausalAudit(nil, false, "") != nil {
		t.Fatal("disabled observer attached")
	}
	var disabled *causalAudit
	disabled.emit(causalRecord{})
	if disabled.finish() != nil {
		t.Fatal("disabled observer produced output")
	}
	var b bytes.Buffer
	p := &runner.Platform{Engine: sim.NewSerialEngine()}
	a := &causalAudit{p: p, limit: 1, enc: json.NewEncoder(&b)}
	a.emit(causalRecord{Type: "explicit_unit_unavailable_native_identity"})
	var r causalRecord
	if err := json.Unmarshal(b.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if r.ID != nil || r.RespondTo != nil || r.GPU != nil || r.Epoch != nil || r.PID != nil || r.Record != 1 || r.Version != 1 || r.TimeS != 0 {
		t.Fatal("invented native identity/time", r)
	}
	a.emit(causalRecord{})
	if a.err == nil || a.records != 1 {
		t.Fatal("audit overflow silently dropped or recorded extra rows")
	}
	if p.Engine.CurrentTime() != 0 {
		t.Fatal("observer changed simulation time")
	}
}

type rejectedAuditWriter struct{}

func (rejectedAuditWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
func TestP9AAuditWriterFailureIsFatalEvidence(t *testing.T) {
	a := &causalAudit{p: &runner.Platform{Engine: sim.NewSerialEngine()}, limit: 4, enc: json.NewEncoder(rejectedAuditWriter{})}
	a.emit(causalRecord{})
	if !errors.Is(a.err, io.ErrClosedPipe) {
		t.Fatal("writer failure hidden", a.err)
	}
	a.emit(causalRecord{})
	if a.records != 1 {
		t.Fatal("continued after incomplete evidence")
	}
}
