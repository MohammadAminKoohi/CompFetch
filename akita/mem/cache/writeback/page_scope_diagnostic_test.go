package writeback

import (
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

func TestP9CExistingWritebackAcknowledgmentProtection(t *testing.T) {
	x := &Cache{writeBufferBuffer: sim.NewBuffer("P9CWritebackBuffer", 4)}
	a := &transaction{evictingAddr: 0x100001000}
	b := &transaction{evictingAddr: 0x100002000}
	w := &writeBufferStage{cache: x, pendingEvictions: []*transaction{a}, inflightEviction: []*transaction{b}, inflightFetch: []*transaction{{fetchAddress: 0x100001000}}}
	x.writeBuffer = w
	f := &flusher{cache: x}
	w.Reset(1)
	if len(w.pendingEvictions) != 1 || len(w.inflightEviction) != 1 || len(w.inflightFetch) != 1 || f.flushCompleted() {
		t.Fatal("accepted writeback/fetch accounting was discarded or prematurely acknowledged")
	}
	w.inflightFetch = nil
	w.inflightEviction = nil
	if f.flushCompleted() {
		t.Fatal("pending dirty eviction omitted from barrier")
	}
	w.pendingEvictions = nil
	if !f.flushCompleted() {
		t.Fatal("empty isolated barrier failed to release")
	}
	t.Log("EXISTING PROTECTION: Reset clears staging only; pending/issued dirty evictions and fetches remain in the native flush barrier. This does not certify transport ingress or implement a page-range flush.")
}
