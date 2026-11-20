package physical

import (
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

func TestQueueCapacityAndEnableCSR(t *testing.T) {
	e := sim.NewSerialEngine()
	a, b := New("A", e), New("B", e)
	a.Peer = b.Link
	a.Finder = &mem.SingleLowModuleFinder{LowModule: b.Memory}
	base := Config{RootPA: 65536, Workers: 4, Depth: 2, Jobs: 4, Source: true, PollCycles: 64}
	for _, bad := range []Config{{RootPA: 65536, Workers: 4, Depth: 2, Jobs: 12, PollCycles: 64}, {RootPA: 65536, Workers: 4, Depth: 3, Jobs: 4, PollCycles: 64}, {RootPA: ^uint64(0) - 63, Workers: 4, Depth: 2, Jobs: 4, PollCycles: 64}} {
		if a.Configure(bad) == nil {
			t.Fatal("invalid physical queue context admitted")
		}
	}
	if err := a.Configure(base); err != nil {
		t.Fatal(err)
	}
	if a.Tick(1) || len(a.operations) != 0 || a.Stats.QueueReadBytes != 0 {
		t.Fatal("DMA ran before its enable register")
	}
	if a.Configure(base) == nil {
		t.Fatal("queue context reprogrammed while configured")
	}
	if base.SRAMBytes() != 33056 {
		t.Fatalf("SRAM accounting changed: %d", base.SRAMBytes())
	}
}
func TestWireDescriptorIsBytesAndCharged(t *testing.T) {
	d := make([]byte, 128)
	d[2] = 9
	p := message(1, 7, 0, d)
	d[2] = 0
	if len(p.Wire) != MaxPacketBytes || p.TrafficBytes != len(p.Wire) || p.Wire[18] != 9 || le.Uint32(p.Wire[8:]) != 7 {
		t.Fatal("descriptor missing on the wire or aliases simulator state")
	}
	p = message(2, 7, 64, make([]byte, 64))
	if len(p.Wire) != 80 || p.TrafficBytes != 80 {
		t.Fatal("data-beat metadata was free")
	}
}

func TestStreamingSlotGenerationAndStorage(t *testing.T) {
	cfg := Config{RootPA: 65536, Workers: 4, Depth: 16, Jobs: 4, Streaming: true}
	c := &Controller{Config: cfg}
	c.stream.generation = 17
	c.workerTail[0] = 18
	if c.wireID(2) != 70 || cfg.QueueAddress(false, c.wireID(0)) != cfg.QueueAddress(false, 4) {
		t.Fatal("ring generation did not wrap at its physical capacity")
	}
	if cfg.SRAMBytes() != 33056+64 {
		t.Fatal("demand control storage was free")
	}
	c.jobs[0].state = finished
	c.pageMask[0] = 15
	c.acked = 4
	c.completed = 4
	c.recycle()
	if c.stream.generation != 18 || c.jobs[0].state != waiting || c.pageMask[0] != 0 || c.workerTail[0] != 18 {
		t.Fatal("recycling lost the owning wavefront's queue sequence")
	}
}
