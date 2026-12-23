// Package physical implements a finite descriptor-fetch/DMA controller. Codec,
// CRC and polling instructions execute on CUs; this component has no codec API.
//
// Literature Provenance (Track B Minimal 33,120 B SDMA Ring Frontend):
//   - PADC (Lee et al., MICRO '08): demand-first HighPrio arbitration over prefetches.
//     Ref: docs/references/2008_MICRO_PADC_Lee.pdf
//   - HPAC (Ebrahimi et al., MICRO '09): link congestion telemetry (0xe008).
//     Ref: docs/references/2009_MICRO_CoordinatedPrefetching_Ebrahimi.pdf
package physical

import (
	"encoding/binary"
	"fmt"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
	codec "github.com/sarchlab/mgpusim/v3/compression"
)

const (
	DescriptorBytes       = 128
	MaxJobs               = 64
	MaxMemoryOps          = 64
	MaxPacketBytes        = 144
	JobRegisterBytes      = 192
	TransactionSlotBytes  = 192
	MemoryReturnSlotBytes = 72
	LinkReceiveEntries    = 16
	LinkReceiveSlotBytes  = 160
	ControlRegisterBytes  = 16*64 + 16*8 + 8*4 + 128
	CodecFPShuffle        = 6
)

var le = binary.LittleEndian

type Descriptor [DescriptorBytes]byte

func (d *Descriptor) U32(offset int) uint32      { return le.Uint32(d[offset:]) }
func (d *Descriptor) U64(offset int) uint64      { return le.Uint64(d[offset:]) }
func (d *Descriptor) Set32(offset int, v uint32) { le.PutUint32(d[offset:], v) }
func (d *Descriptor) Set64(offset int, v uint64) { le.PutUint64(d[offset:], v) }

type Config struct {
	RootPA               uint64
	Workers, Depth, Jobs int
	StreamWindow         int
	Source, Raw          bool
	Streaming            bool // GPU demand doorbell; recycle four job slots per page slot after acknowledgement.
	PollCycles           uint64
}

func (c Config) RingStride() uint64 { return uint64(64 + c.Depth*DescriptorBytes) }
func (c Config) RingBytes() uint64  { return c.RingStride() * uint64(c.Workers) }
func (c Config) QueueAddress(inbound bool, job int) uint64 {
	base := c.RootPA
	if inbound {
		base += c.RingBytes()
	}
	return base + uint64(job%c.Workers)*c.RingStride() + 64 + uint64((job/c.Workers)&(c.Depth-1))*DescriptorBytes
}
func (c Config) HeaderAddress(page int) uint64 { return c.RootPA + 2*c.RingBytes() + uint64(page*64) }
func (c Config) SRAMBytes() int {
	n := MaxJobs*JobRegisterBytes + MaxMemoryOps*TransactionSlotBytes + MaxMemoryOps*MemoryReturnSlotBytes + LinkReceiveEntries*LinkReceiveSlotBytes + ControlRegisterBytes
	if c.Streaming {
		n += 64
	} // Optional demand/recycling control registers.
	return n
}

type Stats struct {
	QueueReadBytes, QueueWriteBytes, PayloadReadBytes, PayloadWriteBytes, LinkBytes uint64
	MaxMemoryOps, MaxPackets                                                        int
}
type job struct {
	d                                 Descriptor
	state                             int
	pending                           bool
	nextPoll                          sim.VTimeInSec
	readOffset, written, writePending int
	clearPending                      bool
	ackPending                        bool
}

const (
	waiting    = 0
	second     = 1
	sendHeader = 2
	sending    = 3
	receiving  = 4
	publish    = 5
	gpu        = 6
	finished   = 7
)

type memoryOp struct {
	job, kind, size int
	data            []byte
}

const (
	poll            = 1
	readSecond      = 2
	readPayload     = 3
	writePayload    = 4
	writeDescriptor = 5
	writeTail       = 6
	clear           = 7
	header          = 8
	stop            = 9
	bootRead        = 10
	bootTail        = 11
	demandRead      = 12
	pageReady       = 13
	congestionWrite = 14
	slotReady       = 15
)

type Packet struct {
	sim.MsgMeta
	Wire     []byte
	HighPrio bool
}

func (p *Packet) Meta() *sim.MsgMeta { return &p.MsgMeta }
func message(kind byte, id, offset int, payload []byte) *Packet {
	b := make([]byte, 16+len(payload))
	copy(b, "CDM1")
	b[4] = kind
	le.PutUint16(b[6:], uint16(len(payload)))
	le.PutUint32(b[8:], uint32(id))
	le.PutUint32(b[12:], uint32(offset))
	copy(b[16:], payload)
	return &Packet{
		MsgMeta:  sim.MsgMeta{ID: sim.GetIDGenerator().Generate(), TrafficBytes: len(b)},
		Wire:     b,
		HighPrio: kind == 3 || kind == 4,
	}
}

// Controller storage includes finite job, transaction, return and receive arrays
// plus CSRs; SRAMBytes reports their budget. Ports admit one memory operation
// and one packet per 1-GHz cycle. VRAM contains all software queues and payloads.
type Controller struct {
	enabled bool
	*sim.TickingComponent
	Memory, Link                             sim.Port
	Finder                                   mem.LowModuleFinder
	Peer                                     sim.Port
	Config                                   Config
	Stats                                    Stats
	Started, Completed                       sim.VTimeInSec
	WorkStarted                              sim.VTimeInSec
	Done                                     bool
	Completion                               chan struct{} // testbench observation only; never used by GPU control
	Err                                      error
	jobs                                     [MaxJobs]job
	operations                               map[string]memoryOp
	packets                                  []*Packet
	workerTail                               [32]uint32
	pageMask                                 [16]uint8
	pageHeaders                              [16]codec.Header
	pageLast                                 [16]int
	stopsIssued, stopsDone, acked, completed int
	cursor                                   int
	configured                               bool
	issueBudget                              int
	bootWorker                               int
	bootPending, bootReady                   bool
	stream                                   streamState
}

func New(name string, e sim.Engine) *Controller {
	c := &Controller{operations: map[string]memoryOp{}, Completion: make(chan struct{})}
	c.TickingComponent = sim.NewTickingComponent(name, e, sim.GHz, c)
	c.Memory = sim.NewLimitNumMsgPort(c, MaxMemoryOps, name+".Memory")
	c.Link = sim.NewLimitNumMsgPort(c, 16, name+".Link")
	c.AddPort("Memory", c.Memory)
	c.AddPort("Link", c.Link)
	return c
}
func (c *Controller) Configure(cfg Config) error {
	if cfg.Streaming {
		if cfg.StreamWindow == 0 {
			cfg.StreamWindow = 1
		}
		if cfg.StreamWindow < 1 || cfg.StreamWindow > MaxStreamWindow || cfg.Workers != 4 || cfg.Depth != 16 || cfg.Jobs != cfg.Workers*cfg.StreamWindow {
			return fmt.Errorf("streaming requires four owning wavefronts, depth 16, and StreamWindow 1..4")
		}
	}
	if c.configured || cfg.RootPA%64 != 0 || cfg.Workers < 1 || cfg.Workers > 32 || cfg.Depth < 1 || cfg.Depth > 16 || cfg.Depth&(cfg.Depth-1) != 0 || cfg.Jobs < 4 || cfg.Jobs > MaxJobs || cfg.Jobs%4 != 0 || cfg.Jobs > cfg.Workers*cfg.Depth || cfg.Jobs%cfg.Workers != 0 || cfg.RootPA > ^uint64(0)-65536 || cfg.PollCycles == 0 || c.Finder == nil || c.Peer == nil {
		return fmt.Errorf("invalid DMA queue context")
	}
	c.Config = cfg
	c.configured = true
	for i := 0; i < cfg.Jobs; i++ {
		c.jobs[i].state = waiting
	}
	for s := 0; s < len(c.pageLast); s++ {
		c.pageLast[s] = -1
	}
	if cfg.Streaming {
		for s := 0; s < cfg.StreamWindow; s++ {
			c.stream.pageSeq[s] = uint32(s)
		}
	}
	return nil
}

// Start is the testbench's enable-CSR boundary after normal driver setup. It
// does not publish commands or inject data; those already reside in VRAM.
func (c *Controller) Start(now sim.VTimeInSec) {
	if !c.configured {
		panic("unconfigured DMA")
	}
	c.Started = now
	c.enabled = true
	if c.Config.Raw && !c.Config.Streaming {
		c.WorkStarted = now
	}
	c.TickLater(now)
}
func (c *Controller) outstanding() int { return len(c.operations) + len(c.packets) }
func (c *Controller) read(now sim.VTimeInSec, id, kind int, addr uint64, size int) bool {
	if c.outstanding() >= MaxMemoryOps || c.issueBudget == 0 {
		return false
	}
	r := mem.ReadReqBuilder{}.WithSrc(c.Memory).WithDst(c.Finder.Find(addr)).WithSendTime(now).WithAddress(addr).WithPID(0).WithByteSize(uint64(size)).WithGLC(true).Build()
	if c.Memory.Send(r) != nil {
		return false
	}
	c.operations[r.ID] = memoryOp{job: id, kind: kind, size: size}
	c.issueBudget--
	if kind == readPayload {
		c.Stats.PayloadReadBytes += uint64(size)
	} else {
		c.Stats.QueueReadBytes += uint64(size)
	}
	return true
}
func (c *Controller) write(now sim.VTimeInSec, id, kind int, addr uint64, data []byte) bool {
	if c.outstanding() >= MaxMemoryOps || len(data) > 64 || c.issueBudget == 0 {
		return false
	}
	r := mem.WriteReqBuilder{}.WithSrc(c.Memory).WithDst(c.Finder.Find(addr)).WithSendTime(now).WithAddress(addr).WithPID(0).WithData(data).WithGLC(true).Build()
	if c.Memory.Send(r) != nil {
		return false
	}
	c.operations[r.ID] = memoryOp{job: id, kind: kind, size: len(data)}
	c.issueBudget--
	if kind == writePayload {
		c.Stats.PayloadWriteBytes += uint64(len(data))
	} else {
		c.Stats.QueueWriteBytes += uint64(len(data))
	}
	return true
}
func word(x uint32) []byte { b := make([]byte, 4); le.PutUint32(b, x); return b }
func (c *Controller) fail(err error) {
	if c.Err == nil {
		c.Err = err
	}
}
func (c *Controller) receiveMemory(now sim.VTimeInSec) {
	m := c.Memory.Retrieve(now)
	if m == nil {
		return
	}
	rsp, ok := m.(sim.Rsp)
	if !ok {
		panic("DMA expected a memory response")
	}
	op, ok := c.operations[rsp.GetRspTo()]
	if !ok {
		panic("DMA response has no transaction slot")
	}
	delete(c.operations, rsp.GetRspTo())
	if op.kind == stop {
		c.stopsDone++
		return
	}
	if op.kind == bootRead {
		c.bootPending = false
		c.bootReady = le.Uint32(m.(*mem.DataReadyRsp).Data) == 1
		return
	}
	if op.kind == bootTail {
		c.bootPending = false
		c.bootReady = false
		c.bootWorker++
		return
	}
	if op.kind == demandRead {
		v := le.Uint32(m.(*mem.DataReadyRsp).Data)
		c.stream.demand, c.stream.stop = v&0x7fffffff, v>>31 != 0
		c.stream.pollPending = false
		c.stream.nextPoll = now + sim.VTimeInSec(c.Config.PollCycles)*1e-9
		return
	}
	if op.kind == pageReady {
		c.stream.readyDone[op.job] = true
		return
	}
	if op.kind == slotReady {
		c.stream.slotReadyDone[op.job] = true
		return
	}
	if op.kind == congestionWrite {
		c.stream.congestionPending = false
		return
	}
	j := &c.jobs[op.job]
	switch op.kind {
	case poll:
		data := m.(*mem.DataReadyRsp).Data
		copy(j.d[:64], data)
		j.pending = false
		ready := uint32(3)
		if c.Config.Source && c.Config.Raw {
			ready = 1
		}
		if j.d.U32(56) != ready {
			j.nextPoll = now + sim.VTimeInSec(c.Config.PollCycles)*1e-9
			return
		}
		if c.Config.Source {
			j.state = second
		} else {
			c.finishGPU(now, op.job)
		}
	case readSecond:
		copy(j.d[64:], m.(*mem.DataReadyRsp).Data)
		j.pending = false
		if c.Config.Raw {
			j.d.Set32(48, 16384)
			j.d.Set32(52, 0)
			j.d.Set32(44, 0)
			j.d.Set32(32, 0)
		}
		if j.d.U32(0) != uint32(c.wireID(op.job)) || j.d.U32(32) > CodecFPShuffle || j.d.U32(48) == 0 || j.d.U32(48) > 16384 {
			c.fail(fmt.Errorf("invalid GPU completion descriptor %d", op.job))
			return
		}
		if j.d.U32(60) != 0 {
			c.fail(fmt.Errorf("source GPU codec error %d", j.d.U32(60)))
		}
		j.state = sendHeader
	case readPayload:
		p := message(2, c.wireID(op.job), int(j.d.U32(36)), m.(*mem.DataReadyRsp).Data)
		p.HighPrio = j.d.U32(44)&2 != 0
		// read offset is carried in the transaction slot, never inferred from
		// completion order. Reuse memoryOp.data for its four-byte offset tag.
		if len(op.data) == 4 {
			le.PutUint32(p.Wire[12:], le.Uint32(op.data))
		}
		c.packets = append(c.packets, p)
		j.writePending--
	case writePayload:
		j.written += op.size
		j.writePending--
		if j.written == int(j.d.U32(48)) {
			if c.Config.Raw {
				c.finishGPU(now, op.job)
			} else {
				j.state = publish
			}
		}
	case writeDescriptor:
		j.writePending--
	case writeTail:
		j.pending = false
		j.state = gpu
		c.workerTail[op.job%c.Config.Workers]++
	case clear:
		j.clearPending = false
	case header:
		c.queueAck(c.pageLast[op.job])
		c.pageLast[op.job] = -1
		if c.Config.Streaming {
			c.stream.headerDone[op.job] = true
			c.stream.congestionDirty = true
		}
	}
}
func (c *Controller) queueAck(id int) {
	j := &c.jobs[id]
	j.ackPending = true
}
func (c *Controller) finishGPU(now sim.VTimeInSec, id int) {
	j := &c.jobs[id]
	if j.d.U32(60) != 0 {
		c.fail(fmt.Errorf("destination GPU CRC/decode error %d", j.d.U32(60)))
	}
	flags := j.d.U32(44)
	// The source's command fields survive separately in the second cache line.
	// GPU results occupy the first line; expected length/CRC are in 36/40.
	if !c.Config.Raw && (flags&8) == 0 && j.d.U32(52) != j.d.U32(40) {
		c.fail(fmt.Errorf("GPU CRC result mismatch"))
	}
	j.state = finished
	j.clearPending = !c.Config.Raw
	c.completed++
	page, chunk := id/4, id%4
	if c.Config.Streaming {
		c.stream.slotCompleted[page]++
	}
	h := &c.pageHeaders[page]
	if c.pageMask[page] == 0 {
		*h = codec.Header{Magic: codec.SIMTHeaderMagic, CodecID: codec.CodecID(j.d.U32(32)), OriginalVA: j.d.U64(112), TotalCompressedSize: 64}
	}
	if codec.CodecID(j.d.U32(32)) != h.CodecID {
		c.fail(fmt.Errorf("mixed page codecs"))
	}
	size := j.d.U32(36)
	if c.Config.Raw {
		size = 16384
	}
	h.SubChunkSizes[chunk] = uint16(size)
	h.CRC32Checksums[chunk] = j.d.U32(40)
	h.TotalCompressedSize += size
	if flags&1 != 0 {
		h.SubChunkMask |= 1 << uint(chunk)
	}
	c.pageMask[page] |= 1 << uint(chunk)
	if c.pageMask[page] == 15 {
		c.pageLast[page] = id
	} else {
		c.queueAck(id)
	}
}
func (c *Controller) receivePacket(now sim.VTimeInSec) {
	m := c.Link.Peek()
	if m == nil {
		return
	}
	p, ok := m.(*Packet)
	if !ok || len(p.Wire) < 16 || len(p.Wire) > MaxPacketBytes || string(p.Wire[:4]) != "CDM1" {
		panic("invalid physical DMA packet")
	}
	b := p.Wire
	id, offset, n := int(le.Uint32(b[8:])), int(le.Uint32(b[12:])), int(le.Uint16(b[6:]))
	if c.Config.Streaming && b[4] == 4 {
		if c.Config.Source || n != 0 || len(b) != 16 {
			panic("invalid streaming stop")
		}
		c.stream.stop = true
		c.Link.Retrieve(now)
		return
	}
	if c.Config.Streaming {
		w := c.streamWindow()
		pageSeq := uint32(id / 4)
		chunk := id % 4
		slot := int(pageSeq) % w
		expectedSeq := c.stream.pageSeq[slot]
		if w == 1 {
			expectedSeq = c.stream.generation
		}
		if pageSeq > expectedSeq {
			return
		} // Backpressure until the old generation on this slot drains.
		if pageSeq != expectedSeq {
			panic("stale DMA generation")
		}
		id = slot*4 + chunk
	}
	if id >= c.Config.Jobs || len(b) != 16+n {
		panic("DMA packet range")
	}
	j := &c.jobs[id]
	switch b[4] {
	case 1:
		if c.Config.Source || n != DescriptorBytes || j.state != waiting {
			panic("unexpected DMA descriptor")
		}
		copy(j.d[:], b[16:])
		j.state = receiving
		j.d.Set64(8, j.d.U64(120))
		j.d.Set64(16, j.d.U64(88))
		j.d.Set64(24, j.d.U64(104))
		j.d.Set32(4, 2)
		j.d.Set32(36, j.d.U32(48))
		j.d.Set32(40, j.d.U32(52))
		j.d.Set32(48, 0)
		j.d.Set32(52, 0)
		j.d.Set32(56, 1)
		j.d.Set32(60, 0)
		if j.d.U32(32) > CodecFPShuffle || j.d.U32(36) == 0 || j.d.U32(36) > 16384 {
			panic("invalid wire codec/length")
		}
		// Keep wire length in a fixed register while the GPU overwrites results.
		j.readOffset = int(j.d.U32(36))
		j.d.Set32(48, j.d.U32(36))
	case 2:
		if c.Config.Source || j.state != receiving || n < 1 || n > 64 || offset%64 != 0 || offset+n > j.readOffset {
			panic("DMA data range/order")
		}
		addr := j.d.U64(80)
		if c.Config.Raw {
			addr = j.d.U64(96)
		}
		if !c.write(now, id, writePayload, addr+uint64(offset), b[16:]) {
			return
		}
		j.writePending++
	case 3:
		if !c.Config.Source || n != 4 || j.ackPending {
			panic("unexpected DMA acknowledgement")
		}
		j.ackPending = true
		c.acked++
		if c.Config.Streaming {
			c.stream.slotAcked[id/4]++
		}
		if le.Uint32(b[16:]) != 0 {
			c.fail(fmt.Errorf("peer GPU reported error"))
		}
	default:
		panic("unknown DMA packet type")
	}
	c.Link.Retrieve(now)
}
func (c *Controller) sendPacket(now sim.VTimeInSec) {
	if len(c.packets) == 0 {
		return
	}
	idx := 0
	for i, p := range c.packets {
		if p.HighPrio {
			idx = i
			break
		}
	}
	p := c.packets[idx]
	p.Src, p.Dst, p.SendTime = c.Link, c.Peer, now
	if c.Link.Send(p) != nil {
		return
	}
	c.Stats.LinkBytes += uint64(len(p.Wire))
	c.packets = append(c.packets[:idx], c.packets[idx+1:]...)
}
func (c *Controller) Tick(now sim.VTimeInSec) bool {
	if !c.configured || !c.enabled || c.Done {
		return false
	}
	c.issueBudget = 1
	c.receiveMemory(now)
	c.receivePacket(now)
	c.sendPacket(now)
	if len(c.operations) > c.Stats.MaxMemoryOps {
		c.Stats.MaxMemoryOps = len(c.operations)
	}
	if len(c.packets) > c.Stats.MaxPackets {
		c.Stats.MaxPackets = len(c.packets)
	}
	if c.outstanding() >= MaxMemoryOps {
		return true
	}
	if c.Config.Source {
		c.tickSource(now)
	} else {
		c.tickDestination(now)
	}
	return !c.Done
}
func (c *Controller) tickSource(now sim.VTimeInSec) {
	if !c.Config.Raw && c.bootWorker < c.Config.Workers {
		if c.bootPending {
			return
		}
		if !c.bootReady {
			if c.read(now, 0, bootRead, c.Config.RootPA+uint64(c.bootWorker)*c.Config.RingStride()+12, 4) {
				c.bootPending = true
			}
		} else if c.Config.Streaming {
			c.bootReady = false
			c.bootWorker++
		} else {
			if c.write(now, 0, bootTail, c.Config.RootPA+uint64(c.bootWorker)*c.Config.RingStride()+4, word(uint32(c.Config.Jobs/c.Config.Workers))) {
				c.bootPending = true
				if c.bootWorker == 0 {
					c.WorkStarted = now
				}
			}
		}
		return
	}
	if c.Config.Streaming {
		if !c.streamSource(now) {
			c.maybeWriteCongestion(now, c.inflightSourcePages())
			return
		}
	} else if c.acked == c.Config.Jobs {
		c.shutdown(now)
		return
	}
	for k := 0; k < c.Config.Jobs; k++ {
		id := (c.cursor + k) % c.Config.Jobs
		if c.Config.Streaming && !c.stream.slotActive[id/4] {
			continue
		}
		j := &c.jobs[id]
		addr := c.Config.QueueAddress(false, c.wireID(id))
		if j.pending {
			continue
		}
		switch j.state {
		case waiting:
			if now < j.nextPoll {
				continue
			}
			if c.read(now, id, poll, addr, 64) {
				j.pending = true
				c.cursor = (id + 1) % c.Config.Jobs
				return
			}
		case second:
			if c.read(now, id, readSecond, addr+64, 64) {
				j.pending = true
				return
			}
		case sendHeader:
			p := message(1, c.wireID(id), 0, j.d[:])
			p.HighPrio = j.d.U32(44)&2 != 0
			c.packets = append(c.packets, p)
			j.state = sending
			if !c.Config.Raw {
				j.clearPending = true
			}
			return
		case sending:
			if j.clearPending {
				if c.write(now, id, clear, addr+56, word(0)) {
					j.clearPending = false
					return
				}
				continue
			}
			if j.readOffset >= int(j.d.U32(48)) {
				continue
			}
			n := int(j.d.U32(48)) - j.readOffset
			if n > 64 {
				n = 64
			}
			pa := j.d.U64(72)
			if c.Config.Raw {
				pa = j.d.U64(64)
			}
			if c.read(now, id, readPayload, pa+uint64(j.readOffset), n) {
				// The newly allocated transaction records the byte offset.
				for key, op := range c.operations {
					if op.job == id && op.kind == readPayload && op.data == nil {
						op.data = word(uint32(j.readOffset))
						c.operations[key] = op
						break
					}
				}
				j.readOffset += n
				j.writePending++
				c.cursor = (id + 1) % c.Config.Jobs
				return
			}
		}
	}
	if c.Config.Streaming {
		c.maybeWriteCongestion(now, c.inflightSourcePages())
	}
}
func marshalHeader(h codec.Header) ([]byte, error) {
	if b, err := h.MarshalBinary(); err == nil {
		return b, nil
	} else if h.CodecID != CodecFPShuffle {
		return nil, err
	}
	b := make([]byte, codec.HeaderSize)
	le.PutUint32(b, h.Magic)
	b[4], b[5] = byte(h.CodecID), h.SubChunkMask
	le.PutUint16(b[6:], h.Reserved)
	le.PutUint64(b[8:], h.OriginalVA)
	le.PutUint32(b[16:], h.TotalCompressedSize)
	for i := 0; i < 4; i++ {
		le.PutUint16(b[20+2*i:], h.SubChunkSizes[i])
		le.PutUint32(b[28+4*i:], h.CRC32Checksums[i])
	}
	copy(b[44:], h.ProfileMetrics[:])
	return b, nil
}
func (c *Controller) tickDestination(now sim.VTimeInSec) {
	if c.Config.Streaming {
		if !c.streamDestination(now) {
			c.maybeWriteCongestion(now, c.inflightDestPages())
			return
		}
	} else if c.completed == c.Config.Jobs && c.allAckSent() {
		c.shutdown(now)
		return
	}
	for page := 0; page < c.Config.Jobs/4; page++ {
		if c.pageMask[page] != 15 || c.pageLast[page] < 0 {
			continue
		}
		id := c.pageLast[page]
		j := &c.jobs[id]
		if j.pending {
			continue
		}
		b, err := marshalHeader(c.pageHeaders[page])
		if err != nil {
			panic(err)
		}
		if c.write(now, page, header, c.Config.HeaderAddress(page), b) {
			j.pending = true
			return
		}
	}
	for k := 0; k < c.Config.Jobs; k++ {
		id := (c.cursor + k) % c.Config.Jobs
		j := &c.jobs[id]
		addr := c.Config.QueueAddress(true, c.wireID(id))
		if j.state == finished && j.clearPending {
			if c.write(now, id, clear, addr+56, word(0)) {
				j.clearPending = false
				return
			}
		}
		if j.ackPending {
			c.packets = append(c.packets, message(3, c.wireID(id), 0, word(j.d.U32(60))))
			j.ackPending = false
			j.pending = false
			j.state = finished
			j.writePending = -1
			return
		}
		if j.state == publish {
			worker := id % c.Config.Workers
			sequence := uint32(c.wireID(id) / c.Config.Workers)
			if sequence != c.workerTail[worker] {
				continue
			}
			if j.written < j.readOffset+DescriptorBytes {
				offset := j.written - j.readOffset
				if c.write(now, id, writeDescriptor, addr+uint64(offset), j.d[offset:offset+64]) {
					j.written += 64
					j.writePending++
					return
				}
			} else if j.writePending == 0 && !j.pending {
				if c.write(now, id, writeTail, c.Config.RootPA+c.Config.RingBytes()+uint64(worker)*c.Config.RingStride()+4, word(sequence+1)) {
					j.pending = true
					return
				}
			}
		}
		if j.state == gpu && !j.pending && now >= j.nextPoll {
			if c.read(now, id, poll, addr, 64) {
				j.pending = true
				c.cursor = (id + 1) % c.Config.Jobs
				return
			}
		}
	}
	if c.Config.Streaming {
		c.maybeWriteCongestion(now, c.inflightDestPages())
	}
}
func (c *Controller) allAckSent() bool {
	for i := 0; i < c.Config.Jobs; i++ {
		if c.jobs[i].writePending != -1 {
			return false
		}
	}
	return len(c.packets) == 0
}
func (c *Controller) shutdown(now sim.VTimeInSec) {
	if len(c.packets) > 0 {
		return
	}
	if c.Config.Raw {
		if len(c.operations) == 0 {
			c.Done = true
			c.Completed = now
			close(c.Completion)
		}
		return
	}
	if c.stopsIssued < c.Config.Workers {
		if c.write(now, 0, stop, c.Config.RootPA+uint64(c.stopsIssued)*c.Config.RingStride()+8, word(1)) {
			c.stopsIssued++
		}
		return
	}
	if c.stopsDone == c.Config.Workers && len(c.operations) == 0 {
		c.Done = true
		c.Completed = now
		close(c.Completion)
	}
}
