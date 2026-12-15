package physical

import (
	"testing"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
	codec "github.com/sarchlab/mgpusim/v3/compression"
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


type testMem struct {
	*sim.ComponentBase
	port sim.Port
	data map[uint64]byte
}

func newTestMem(name string) *testMem {
	m := &testMem{data: map[uint64]byte{}}
	m.ComponentBase = sim.NewComponentBase(name)
	m.port = sim.NewLimitNumMsgPort(m, 64, name+".Port")
	m.AddPort("Port", m.port)
	return m
}

func (m *testMem) NotifyPortFree(now sim.VTimeInSec, port sim.Port) {}
func (m *testMem) NotifyRecv(now sim.VTimeInSec, port sim.Port) {
	msg := port.Retrieve(now)
	if msg == nil {
		return
	}
	switch req := msg.(type) {
	case *mem.ReadReq:
		buf := make([]byte, req.AccessByteSize)
		for i := uint64(0); i < req.AccessByteSize; i++ {
			buf[i] = m.data[req.Address+i]
		}
		rsp := mem.DataReadyRspBuilder{}.WithSendTime(now + 1e-9).WithSrc(m.port).WithDst(req.Src).WithRspTo(req.ID).WithData(buf).Build()
		_ = m.port.Send(rsp)
	case *mem.WriteReq:
		for i, b := range req.Data {
			m.data[req.Address+uint64(i)] = b
		}
		rsp := mem.WriteDoneRspBuilder{}.WithSendTime(now + 1e-9).WithSrc(m.port).WithDst(req.Src).WithRspTo(req.ID).Build()
		_ = m.port.Send(rsp)
	}
}
func (m *testMem) Handle(e sim.Event) error { return nil }

func (m *testMem) writeU32(addr uint64, v uint32) {
	var b [4]byte
	le.PutUint32(b[:], v)
	for i := 0; i < 4; i++ {
		m.data[addr+uint64(i)] = b[i]
	}
}

func (m *testMem) readU32(addr uint64) uint32 {
	var b [4]byte
	for i := 0; i < 4; i++ {
		b[i] = m.data[addr+uint64(i)]
	}
	return le.Uint32(b[:])
}

func (m *testMem) writeU64(addr uint64, v uint64) {
	var b [8]byte
	le.PutUint64(b[:], v)
	for i := 0; i < 8; i++ {
		m.data[addr+uint64(i)] = b[i]
	}
}

type capturePort struct {
	sim.Port
	sent []*Packet
}

func (p *capturePort) Send(msg sim.Msg) *sim.SendError {
	p.sent = append(p.sent, msg.(*Packet))
	return nil
}

type stopWatcher struct {
	*sim.TickingComponent
	src, dst *Controller
	srcMem   *testMem
	addr     uint64
	pages    uint32
	stopped  bool
}

func (w *stopWatcher) Tick(now sim.VTimeInSec) bool {
	if w.src.Done && w.dst.Done {
		return false
	}
	if !w.stopped && w.src.CompletedPages() == w.pages && w.dst.CompletedPages() == w.pages {
		w.srcMem.writeU32(w.addr, w.pages|(1<<31))
		w.stopped = true
	}
	return !w.src.Done || !w.dst.Done
}

func runStreamingPair(t *testing.T, streamWindow int, pages uint32) (*testMem, *testMem, *Controller, *Controller) {
	t.Helper()
	e := sim.NewSerialEngine()
	srcMem := newTestMem("SrcMem")
	dstMem := newTestMem("DstMem")
	src := New("Src", e)
	dst := New("Dst", e)

	connSrcMem := sim.NewDirectConnection("CSrcMem", e, sim.GHz)
	connDstMem := sim.NewDirectConnection("CDstMem", e, sim.GHz)
	connLink := sim.NewDirectConnection("CLink", e, sim.GHz)
	connSrcMem.PlugIn(src.Memory, 64)
	connSrcMem.PlugIn(srcMem.port, 64)
	connDstMem.PlugIn(dst.Memory, 64)
	connDstMem.PlugIn(dstMem.port, 64)
	connLink.PlugIn(src.Link, 16)
	connLink.PlugIn(dst.Link, 16)

	src.Finder = &mem.SingleLowModuleFinder{LowModule: srcMem.port}
	dst.Finder = &mem.SingleLowModuleFinder{LowModule: dstMem.port}
	src.Peer = dst.Link
	dst.Peer = src.Link

	jobs := 4
	if streamWindow > 0 {
		jobs = 4 * streamWindow
	}
	root := uint64(0x100000)
	srcCfg := Config{RootPA: root, Workers: 4, Depth: 16, Jobs: jobs, StreamWindow: streamWindow, Source: true, Raw: true, Streaming: true, PollCycles: 4}
	dstCfg := Config{RootPA: root, Workers: 4, Depth: 16, Jobs: jobs, StreamWindow: streamWindow, Source: false, Raw: true, Streaming: true, PollCycles: 4}
	if err := src.Configure(srcCfg); err != nil {
		t.Fatal(err)
	}
	if err := dst.Configure(dstCfg); err != nil {
		t.Fatal(err)
	}

	// Populate source descriptors for `pages` pages (4 sub-chunks per page).
	for p := uint32(0); p < pages; p++ {
		for w := 0; w < 4; w++ {
			wire := int(p)*4 + w
			addr := srcCfg.QueueAddress(false, wire)
			srcMem.writeU32(addr+0, uint32(wire))
			srcMem.writeU32(addr+56, 1) // ready for Raw source
			srcMem.writeU64(addr+64, 0x200000+uint64(wire)*16384)
			srcMem.writeU64(addr+96, 0x300000+uint64(wire)*16384)
			srcMem.writeU64(addr+112, 0x400000+uint64(p)*65536)
		}
	}
	srcMem.writeU32(root+DemandOffset, pages)

	w := &stopWatcher{src: src, dst: dst, srcMem: srcMem, addr: root + DemandOffset, pages: pages}
	w.TickingComponent = sim.NewTickingComponent("Watcher", e, sim.GHz, w)
	w.TickLater(0)

	src.Start(0)
	dst.Start(0)

	if err := e.Run(); err != nil {
		t.Fatal(err)
	}
	if !src.Done || !dst.Done {
		t.Fatalf("streaming did not finish: src.Done=%v (%d) dst.Done=%v (%d)", src.Done, src.CompletedPages(), dst.Done, dst.CompletedPages())
	}
	if src.Err != nil || dst.Err != nil {
		t.Fatalf("unexpected errors: src=%v dst=%v", src.Err, dst.Err)
	}
	return srcMem, dstMem, src, dst
}

func TestStreamWindow1BackwardCompatible(t *testing.T) {
	_, dstMem, src, dst := runStreamingPair(t, 0, 2)
	if src.Config.StreamWindow != 1 || dst.Config.StreamWindow != 1 {
		t.Fatalf("expected default StreamWindow=1, got src=%d dst=%d", src.Config.StreamWindow, dst.Config.StreamWindow)
	}
	if src.CompletedPages() != 2 || dst.CompletedPages() != 2 {
		t.Fatalf("expected 2 completed pages, got src=%d dst=%d", src.CompletedPages(), dst.CompletedPages())
	}
	root := uint64(0x100000)
	if got := dstMem.readU32(root + ReadyOffset); got != 2 {
		t.Fatalf("ReadyOffset=%d, want 2", got)
	}
	if got := dstMem.readU32(root + SlotReadyOffset); got != 2 {
		t.Fatalf("SlotReadyOffset[0]=%d, want 2", got)
	}
}

func TestStreamWindow4PipelinedStreaming(t *testing.T) {
	_, dstMem, src, dst := runStreamingPair(t, 4, 5)
	if src.CompletedPages() != 5 || dst.CompletedPages() != 5 {
		t.Fatalf("expected 5 completed pages, got src=%d dst=%d", src.CompletedPages(), dst.CompletedPages())
	}
	root := uint64(0x100000)
	if got := dstMem.readU32(root + ReadyOffset); got != 5 {
		t.Fatalf("ReadyOffset=%d, want 5", got)
	}
	wantSlots := []uint32{5, 2, 3, 4}
	for s, want := range wantSlots {
		if got := dstMem.readU32(root + SlotReadyOffset + uint64(s*4)); got != want {
			t.Fatalf("SlotReadyOffset[%d]=%d, want %d", s, got, want)
		}
	}
	for s := 0; s < 4; s++ {
		if magic := dstMem.readU32(dst.Config.HeaderAddress(s)); magic != codec.SIMTHeaderMagic {
			t.Fatalf("HeaderAddress(%d) magic=0x%x, want 0x%x", s, magic, codec.SIMTHeaderMagic)
		}
	}
}

func TestDemandFirstHighPrioArbitration(t *testing.T) {
	e := sim.NewSerialEngine()
	c := New("Arb", e)
	cp := &capturePort{Port: c.Link}
	c.Link = cp
	c.Peer = cp

	p0 := message(2, 0, 0, make([]byte, 16))
	p1 := message(2, 1, 0, make([]byte, 16))
	p2 := message(1, 8, 0, make([]byte, 128))
	p2.HighPrio = true
	p3 := message(2, 8, 0, make([]byte, 16))
	p3.HighPrio = true
	pAck := message(3, 0, 0, word(0))
	pStop := message(4, 0, 0, nil)
	if !pAck.HighPrio || !pStop.HighPrio {
		t.Fatal("control/ack packets must default to HighPrio")
	}

	c.packets = []*Packet{p0, p1, p2, p3}
	for i := 0; i < 4; i++ {
		c.sendPacket(sim.VTimeInSec(i))
	}
	if len(cp.sent) != 4 {
		t.Fatalf("sent %d packets, want 4", len(cp.sent))
	}
	if cp.sent[0] != p2 || cp.sent[1] != p3 || cp.sent[2] != p0 || cp.sent[3] != p1 {
		t.Fatalf("unexpected arbitration order: got [%p %p %p %p], want [%p %p %p %p]",
			cp.sent[0], cp.sent[1], cp.sent[2], cp.sent[3], p2, p3, p0, p1)
	}
}

func TestFlagSkipCRCAndFPShuffleAndKeepCompressed(t *testing.T) {
	e := sim.NewSerialEngine()
	c := New("Dst", e)
	c.Finder = &mem.SingleLowModuleFinder{LowModule: c.Memory}
	c.Peer = c.Link
	if err := c.Configure(Config{RootPA: 65536, Workers: 4, Depth: 16, Jobs: 4, PollCycles: 8}); err != nil {
		t.Fatal(err)
	}

	j := &c.jobs[0]
	j.d.Set32(32, CodecFPShuffle)
	j.d.Set32(36, 4096)
	j.d.Set32(40, 0x12345678)
	j.d.Set32(44, 1|8|32) // compressed | FLAG_SKIP_CRC | FLAG_KEEP_COMPRESSED
	j.d.Set32(52, 0xdeadbeef)
	j.d.Set64(112, 0x800000)

	c.finishGPU(10, 0)
	if c.Err != nil {
		t.Fatalf("FLAG_SKIP_CRC should suppress CRC mismatch, got %v", c.Err)
	}
	if c.pageHeaders[0].CodecID != CodecFPShuffle || c.pageHeaders[0].SubChunkSizes[0] != 4096 || c.pageHeaders[0].SubChunkMask != 1 {
		t.Fatalf("unexpected page header: %+v", c.pageHeaders[0])
	}
	b, err := marshalHeader(c.pageHeaders[0])
	if err != nil || len(b) != codec.HeaderSize || b[4] != CodecFPShuffle {
		t.Fatalf("marshalHeader failed for CodecFPShuffle: len=%d err=%v", len(b), err)
	}

	// Without FLAG_SKIP_CRC, CRC mismatch must fail.
	j1 := &c.jobs[1]
	j1.d.Set32(32, CodecFPShuffle)
	j1.d.Set32(36, 4096)
	j1.d.Set32(40, 0x12345678)
	j1.d.Set32(44, 1)
	j1.d.Set32(52, 0xdeadbeef)
	c.finishGPU(11, 1)
	if c.Err == nil {
		t.Fatal("expected CRC mismatch error without FLAG_SKIP_CRC")
	}
}
