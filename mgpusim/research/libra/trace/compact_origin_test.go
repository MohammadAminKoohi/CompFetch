package trace

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
	"unsafe"
)

// The four-times-useful-work pilot reached 11.63GiB RSS before verification.
// Keep all ancestry; share its immutable origin rather than duplicating it.
func TestP10OAncestryPayloadBudget(t *testing.T) {
	t.Logf("retained payload bytes: ancestry=%d origin=%d record=%d", unsafe.Sizeof(node{}), unsafe.Sizeof(origin{}), unsafe.Sizeof(Record{}))
	if n := unsafe.Sizeof(node{}); n > 64 {
		t.Fatalf("ancestry payload %d bytes, budget64; repeated origin exceeds recording feasibility", n)
	}
}

func TestP10OCloseRetainsSealedEvidence(t *testing.T) {
	closeRecording := func(c *Collector) error {
		if x, ok := interface{}(c).(interface{ Close() error }); ok {
			return x.Close()
		}
		return fmt.Errorf("collector lacks terminal recording release")
	}
	var out bytes.Buffer
	c := &Collector{cfg: Config{MaxLinks: 10, MaxRecords: 10}, enc: json.NewEncoder(&out), engine: sim.NewSerialEngine(), links: map[string]node{}, edges: map[string]edge{}, stats: Summary{Observed: map[string]uint64{}, RecordedCounts: map[string]uint64{}}}
	if err := closeRecording(c); err == nil {
		t.Fatal("unverified recording closed")
	}
	n := node{origin: &origin{gpu: 1, cu: 0, name: "GPU[1].SA[0].CU[0]", path: "vector", id: "r", pid: 1, va: 4096}, request: "r", va: 4096}
	c.link("r_req_out", n)
	c.edges["child"] = edge{parent: "r_req_out"}
	c.emit(n, "demand_access", "coalesced_cu_request", nil, nil, nil, nil, nil, "GPU[1].SA[0].CU[0].ToVectorMem")
	s, err := c.Finish()
	if err != nil || !s.Complete || s.Links != 2 {
		t.Fatal(s, err)
	}
	if err = closeRecording(c); err != nil {
		t.Fatal(err)
	}
	if len(c.links)+len(c.edges) != 0 {
		t.Fatal("closed ancestry retained")
	}
	again, err := c.Finish()
	if err != nil || again.Links != s.Links || again.Recorded != s.Recorded || !again.Complete {
		t.Fatal("seal lost accounting", again, err)
	}
	if err = closeRecording(c); err != nil {
		t.Fatal("non-idempotent close", err)
	}
	if err = Read(&out, nil); err != nil {
		t.Fatal("sealed events changed", err)
	}
	bad := &Collector{stats: Summary{Truncated: true}, links: map[string]node{"pending": n}}
	if err = closeRecording(bad); err == nil || len(bad.links) != 1 {
		t.Fatal("incomplete ancestry discarded")
	}
}

func TestP10OValidatorIdentityBudget(t *testing.T) {
	v := NewValidator()
	if n := unsafe.Sizeof(v.roots["root"]); n > 80 {
		t.Fatalf("validator retains %d bytes per root; identity budget80", n)
	}
}

// Sharing the origin must not share a descendant's mutable address/request or
// lose a child announced before its parent. Every native edge remains present.
func TestP10OSharedOriginPreservesDescendantIdentity(t *testing.T) {
	o := &origin{gpu: 1, cu: 7, name: "GPU[1].SA[1].CU[3]", path: "vector", id: "native-root", pid: 4, va: 4096, write: true}
	c := &Collector{cfg: Config{MaxLinks: 1000}, links: map[string]node{}, edges: map[string]edge{}}
	c.link("root", node{origin: o, request: "native-root", va: 4096})
	va := uint64(8192)
	c.edges["late-child"] = edge{parent: "parent", request: "physical-child", va: &va}
	child := c.links["root"]
	child.request = "translation"
	child.va = 12288
	c.link("parent", child)
	got, ok := c.resolve("late-child")
	if !ok || got.origin != o || got.request != "physical-child" || got.va != 8192 || got.origin.va != 4096 || got.origin.id != "native-root" || !got.origin.write {
		t.Fatal("lost original/descendant identity", got)
	}
	if c.links["root"].va != 4096 || c.links["parent"].va != 12288 || len(c.links) != 2 || len(c.edges) != 1 {
		t.Fatal("shared mutable child state or lost edges")
	}
	old := c.links["root"]
	old.replayedAs = "immutable-retry"
	c.links["root"] = old
	if c.links["parent"].replayedAs != "" || c.links["root"].replayedAs != "immutable-retry" {
		t.Fatal("retry ancestry changed")
	}
}
