package writearound

import (
	"github.com/sarchlab/akita/v3/mem/mem"
	"testing"
)

func TestCoalescingPreservesCachePolicyAndPID(t *testing.T) {
	first := mem.ReadReqBuilder{}.WithPID(1).WithAddress(64).WithGLC(true).WithSLC(true).Build()
	c := &coalescer{cache: &Cache{log2BlockSize: 6}, toCoalesce: []*transaction{{read: first}}}
	for _, next := range []*mem.ReadReq{mem.ReadReqBuilder{}.WithPID(1).WithAddress(68).Build(), mem.ReadReqBuilder{}.WithPID(2).WithAddress(68).WithGLC(true).WithSLC(true).Build()} {
		if c.canReqCoalesce(next) {
			t.Fatal("mixed cache policies/PIDs coalesced")
		}
	}
	got := c.coalesceRead().read
	if !got.GLC || !got.SLC || got.PID != 1 {
		t.Fatal("coalesced policy lost")
	}
}
