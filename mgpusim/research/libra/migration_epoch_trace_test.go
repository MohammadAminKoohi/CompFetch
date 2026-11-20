package libra

import (
	"bytes"
	"encoding/json"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"testing"
)

func TestP7CNativeTraceRejectsRewrittenEvidence(t *testing.T) {
	x := p7cNew(t, 2, "native", nil)
	x.read(2, 0, x.addr, 0)
	p7cAssert(t, x)
	x.finish(t)
	good := append([]byte(nil), x.trace.Bytes()...)
	for _, kind := range []string{"wrong_committed_owner", "rewritten_protocol", "changed_reserved_frame", "truncated", "duplicate_completion", "unfinished"} {
		t.Run(kind, func(t *testing.T) {
			var rows []lt.Record
			if e := lt.Read(bytes.NewReader(good), func(r lt.Record) error { rows = append(rows, r); return nil }); e != nil {
				t.Fatal(e)
			}
			var out bytes.Buffer
			for _, r := range rows {
				if r.Type == "migration_complete" && kind == "wrong_committed_owner" {
					wrong := uint64(1)
					r.OwnerAfter = &wrong
				}
				if r.Type == "migration_epoch" && r.Migration.Stage == "copy_complete" {
					if kind == "rewritten_protocol" {
						r.Migration.ProtocolRequestID = "unrelated-protocol-parent"
					}
					if kind == "changed_reserved_frame" {
						r.Migration.Pending.PAddr += 4096
					}
					if kind == "unfinished" {
						break
					}
				}
				_ = json.NewEncoder(&out).Encode(r)
				if r.Type == "migration_complete" && kind == "duplicate_completion" {
					_ = json.NewEncoder(&out).Encode(r)
				}
			}
			bad := out.Bytes()
			if kind == "truncated" {
				bad = bad[:len(bad)-1]
			}
			if e := lt.Read(bytes.NewReader(bad), nil); e == nil {
				t.Fatal("rewritten native evidence accepted", kind)
			}
		})
	}
}
