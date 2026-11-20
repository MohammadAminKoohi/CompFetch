package libra

import (
	"bytes"
	"github.com/sarchlab/akita/v3/mem/vm"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"testing"
)

func TestP8VRealFaultIsNotSuccessfulCounterCompletion(t *testing.T) {
	f := newFixture(t, false)
	if err := f.p.EnableDemandVisibility(vm.DefaultDemandVisibilityConfig(2)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.p.DemandVisibility.RegisterPage(f.pid, uint64(f.addr), false); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	var records []lt.Record
	collector, err := lt.Attach(f.p, lt.Config{Enabled: true, DemandCompletions: true, MaxRecords: 10000, MaxLinks: 100000, Writer: &buf, OnRecord: func(r lt.Record) error { records = append(records, r); return nil }})
	if err != nil {
		t.Fatal(err)
	}
	f.issue(1, 0, pattern(2)[:64], true, f.now()+1)
	if err = f.p.RunChecked(); err == nil {
		t.Fatal("real read-only write unexpectedly succeeded")
	}
	summary, err := collector.Finish()
	if err != nil || !summary.Complete {
		t.Fatal(summary, err)
	}
	terminals := 0
	for _, r := range records {
		if r.Type == "demand_complete" {
			terminals++
			if r.Fault == nil || *r.Fault == "" || r.Class != "cu_memory_fault_retrieved" {
				t.Fatal("AccessFaultRsp falsely presented as success", r)
			}
		}
	}
	if terminals != 1 {
		t.Fatal("negative root did not terminate exactly once", terminals)
	}
	if err = lt.Read(bytes.NewReader(buf.Bytes()), nil); err != nil {
		t.Fatal(err)
	}
}
