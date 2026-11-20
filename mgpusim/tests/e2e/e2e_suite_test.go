package e2e_test

import (
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/timing/rdma"
)

// ReferenceHalfOpenOverlap implements the authoritative mathematical definition
// of half-open interval overlap [s1, e1) and [s2, e2).
// Returns true iff max(s1, s2) < min(e1, e2).
// When intervals are empty (s >= e), returns false.
func ReferenceHalfOpenOverlap(s1, e1, s2, e2 uint64) bool {
	if s1 >= e1 || s2 >= e2 {
		return false
	}
	maxStart := s1
	if s2 > maxStart {
		maxStart = s2
	}
	minEnd := e1
	if e2 < minEnd {
		minEnd = e2
	}
	return maxStart < minEnd
}

// ReferencePCIeTLPOverhead returns the authoritative PCIe Base Spec 3.0/4.0/5.0
// packet framing overhead in bytes for a given transaction type.
// Headers: 3DW (12B for 32-bit addr) or 4DW (16B for 64-bit addr).
// Data Link Layer: LCRC (4B) + Sequence Number (2B) = 6B framing.
// Completion Headers: 3DW (12B) Cpl / CplD.
func ReferencePCIeTLPOverhead(is64Bit bool, isCompletion bool) int {
	headerSize := 12
	if is64Bit && !isCompletion {
		headerSize = 16
	}
	dataLinkOverhead := 6 // 4B LCRC + 2B Seq
	return headerSize + dataLinkOverhead
}

// ReferenceSPSCQueue is an authoritative reference model for Single-Producer
// Single-Consumer lock-free circular ring queues.
type ReferenceSPSCQueue struct {
	capacity uint32
	mask     uint32
	head     uint32
	tail     uint32
	buffer   []any
	mu       sync.Mutex
}

// NewReferenceSPSCQueue initializes an SPSC ring with power-of-two capacity.
func NewReferenceSPSCQueue(capacity uint32) *ReferenceSPSCQueue {
	if capacity == 0 || (capacity&(capacity-1)) != 0 {
		panic("capacity must be a power of two")
	}
	return &ReferenceSPSCQueue{
		capacity: capacity,
		mask:     capacity - 1,
		buffer:   make([]any, capacity),
	}
}

// Enqueue enqueues an item if not full. Returns false if queue is full.
func (q *ReferenceSPSCQueue) Enqueue(item any) bool {
	q.mu.Lock()
	defer q.mu.Unlock()

	head := atomic.LoadUint32(&q.head)
	tail := atomic.LoadUint32(&q.tail)

	if head-tail >= q.capacity {
		return false // Queue is full
	}

	q.buffer[head&q.mask] = item
	atomic.StoreUint32(&q.head, head+1)
	return true
}

// Dequeue dequeues an item if not empty. Returns (item, true) or (nil, false).
func (q *ReferenceSPSCQueue) Dequeue() (any, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()

	head := atomic.LoadUint32(&q.head)
	tail := atomic.LoadUint32(&q.tail)

	if head == tail {
		return nil, false // Queue is empty
	}

	item := q.buffer[tail&q.mask]
	atomic.StoreUint32(&q.tail, tail+1)
	return item, true
}

// Size returns the current number of elements.
func (q *ReferenceSPSCQueue) Size() uint32 {
	head := atomic.LoadUint32(&q.head)
	tail := atomic.LoadUint32(&q.tail)
	return head - tail
}

// ExecuteWithTimeout runs fn in a goroutine and waits up to timeout.
// Returns true if fn finished before timeout; false if it timed out.
func ExecuteWithTimeout(t *testing.T, timeout time.Duration, fn func()) bool {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()

	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}

// ExecuteSafely captures panics in fn and returns whether it panicked and the value.
func ExecuteSafely(fn func()) (panicked bool, panicVal any) {
	defer func() {
		if r := recover(); r != nil {
			panicked = true
			panicVal = r
		}
	}()
	fn()
	return false, nil
}

// TestPort is a mock/recording port implementing sim.Port for test harnesses.
type TestPort struct {
	sim.HookableBase

	name       string
	connection sim.Connection
	buf        []sim.Msg
	bufLock    sync.Mutex
	bufCap     int
	sentMsgs   []sim.Msg
	sentLock   sync.Mutex
}

// NewTestPort creates a TestPort with given name and capacity.
func NewTestPort(name string, capacity int) *TestPort {
	return &TestPort{
		name:   name,
		bufCap: capacity,
	}
}

func (p *TestPort) SetConnection(conn sim.Connection) {
	p.connection = conn
}

func (p *TestPort) GetConnection() sim.Connection {
	return p.connection
}

func (p *TestPort) Component() sim.Component {
	return nil
}

func (p *TestPort) CanSend() bool {
	if p.connection != nil {
		return p.connection.CanSend(p)
	}
	return true
}

func (p *TestPort) Send(msg sim.Msg) *sim.SendError {
	p.sentLock.Lock()
	p.sentMsgs = append(p.sentMsgs, msg)
	p.sentLock.Unlock()

	if p.connection != nil {
		return p.connection.Send(msg)
	}
	return p.Deliver(msg)
}

// Recv delivers a message to this port (connection -> port).
func (p *TestPort) Recv(msg sim.Msg) *sim.SendError {
	return p.Deliver(msg)
}

func (p *TestPort) Deliver(msg sim.Msg) *sim.SendError {
	p.bufLock.Lock()
	defer p.bufLock.Unlock()

	if p.bufCap > 0 && len(p.buf) >= p.bufCap {
		return sim.NewSendError()
	}
	p.buf = append(p.buf, msg)
	return nil
}

func (p *TestPort) Retrieve(_ sim.VTimeInSec) sim.Msg {
	p.bufLock.Lock()
	defer p.bufLock.Unlock()

	if len(p.buf) == 0 {
		return nil
	}
	msg := p.buf[0]
	p.buf = p.buf[1:]
	return msg
}

func (p *TestPort) Peek() sim.Msg {
	p.bufLock.Lock()
	defer p.bufLock.Unlock()

	if len(p.buf) == 0 {
		return nil
	}
	return p.buf[0]
}

func (p *TestPort) NotifyAvailable(_ sim.VTimeInSec) {}

func (p *TestPort) Name() string {
	return p.name
}

func (p *TestPort) SentMsgs() []sim.Msg {
	p.sentLock.Lock()
	defer p.sentLock.Unlock()
	res := make([]sim.Msg, len(p.sentMsgs))
	copy(res, p.sentMsgs)
	return res
}

func (p *TestPort) QueuedMsgs() []sim.Msg {
	p.bufLock.Lock()
	defer p.bufLock.Unlock()
	res := make([]sim.Msg, len(p.buf))
	copy(res, p.buf)
	return res
}

// SimpleMsg is a minimal test message.
type SimpleMsg struct {
	sim.MsgMeta
	Payload []byte
}

// Meta returns the MsgMeta.
func (m *SimpleMsg) Meta() *sim.MsgMeta {
	return &m.MsgMeta
}

// NewSimpleMsg creates a SimpleMsg with generated ID.
func NewSimpleMsg(sendTime sim.VTimeInSec, src, dst sim.Port, byteSize int) *SimpleMsg {
	return &SimpleMsg{
		MsgMeta: sim.MsgMeta{
			ID:           fmt.Sprintf("msg-%d-%f", byteSize, sendTime),
			SendTime:     sendTime,
			Src:          src,
			Dst:          dst,
			TrafficBytes: byteSize,
		},
		Payload: make([]byte, byteSize),
	}
}

// CreateTLBHarness creates a TLB instance connected to an external control port.
func CreateTLBHarness(engine sim.Engine, name string) (*tlb.TLB, sim.Port, sim.Port, sim.Port, sim.Port) {
	tlbComp := tlb.MakeBuilder().WithEngine(engine).Build(name)
	topPort := tlbComp.GetPortByName("Top")
	bottomPort := tlbComp.GetPortByName("Bottom")
	ctrlPort := tlbComp.GetPortByName("Control")

	conn := sim.NewDirectConnection(name+"Conn", engine, 1*sim.GHz)
	extCtrl := sim.NewLimitNumMsgPort(nil, 10, name+"ExtCtrl")
	conn.PlugIn(ctrlPort, 10)
	conn.PlugIn(extCtrl, 10)

	return tlbComp, topPort, bottomPort, ctrlPort, extCtrl
}

// CreateRDMAHarness creates an RDMA engine connected to an external control port.
func CreateRDMAHarness(engine sim.Engine, name string) (*rdma.Comp, sim.Port) {
	rdmaComp := rdma.MakeBuilder().WithEngine(engine).Build(name)
	conn := sim.NewDirectConnection(name+"Conn", engine, 1*sim.GHz)
	extCtrl := sim.NewLimitNumMsgPort(nil, 10, name+"ExtCtrl")
	conn.PlugIn(rdmaComp.CtrlPort, 10)
	conn.PlugIn(extCtrl, 10)

	return rdmaComp, extCtrl
}

// TestHandler implements sim.Handler for tests.
type TestHandler struct {
	Callback func(sim.Event)
}

func (h *TestHandler) Handle(e sim.Event) error {
	if h.Callback != nil {
		h.Callback(e)
	}
	return nil
}

// NewTestEvent creates a new test event.
func NewTestEvent(t sim.VTimeInSec, handler sim.Handler) sim.Event {
	return sim.NewEventBase(t, handler)
}

func init() {
	// Assert math helper is consistent
	_ = math.Max
}
