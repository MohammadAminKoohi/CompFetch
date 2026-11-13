package driver

import (
	"fmt"
	"math"

	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/protocol"
)

// DMAOrderingStats describes real native synchronization, not modeled CPU cost.
type DMAOrderingStats struct {
	Activity, FlushGroups, FlushACKs, ElidedCopies, Deferred, RejectedACKs uint64
}
type dmaFlush struct {
	cmd        Command
	queue      *CommandQueue
	generation uint64
	expected   map[string]*protocol.FlushReq
}
type dmaOrdering struct {
	ready   func() bool
	stats   DMAOrderingStats
	clean   uint64
	kernels int
	copies  int
	waiting bool
	group   *dmaFlush
	err     error
}

// EnableDMAOrdering is cold opt-in. ready must prove naturally closed native
// producers AND transport-inclusive reference retirement, not a drain ACK.
// No per-buffer receipt or second ownership/coherence registry is created.
func (d *Driver) EnableDMAOrdering(ready func() bool) error {
	if d.dmaOrdering != nil || ready == nil || d.Engine.CurrentTime() != 0 || !ready() {
		return fmt.Errorf("DMA ordering requires a cold idle native platform")
	}
	d.dmaOrdering = &dmaOrdering{ready: ready}
	return nil
}
func (d *Driver) DMAOrderingEnabled() bool { return d.dmaOrdering != nil }
func (d *Driver) DMAOrderingStats() DMAOrderingStats {
	if d.dmaOrdering == nil {
		return DMAOrderingStats{}
	}
	return d.dmaOrdering.stats
}

// NoteCacheActivity invalidates the GLOBAL empty-cache certificate on reads as
// well as writes. A clean resident line is still stale after host overwrite.
func (d *Driver) NoteCacheActivity() {
	if x := d.dmaOrdering; x != nil {
		if x.stats.Activity == math.MaxUint64 {
			x.err = fmt.Errorf("DMA activity generation exhausted")
			return
		}
		x.stats.Activity++
	}
}
func (d *Driver) dmaCachesClean() bool {
	x := d.dmaOrdering
	return x == nil || x.stats.Activity == x.clean
}
func (d *Driver) dmaControlBusy() bool { return d.dmaOrdering != nil && d.dmaOrdering.group != nil }

// Called after REAL native events only. An idle proof may become available
// after the last kernel response or an old transport/writeback response.
func (d *Driver) WakeDMAIfReady() {
	x := d.dmaOrdering
	if x != nil && x.waiting && x.kernels == 0 && len(d.requestsToSend) == 0 && x.ready() {
		x.waiting = false
		d.TickLater(d.Engine.CurrentTime())
	}
}

func (m *defaultMemoryCopyMiddleware) processOrderedCopy(now sim.VTimeInSec, cmd Command, q *CommandQueue) bool {
	x := m.driver.dmaOrdering
	if x.err != nil || x.group != nil {
		return false
	}
	if x.stats.Activity == x.clean {
		x.stats.ElidedCopies++
		return m.issueCopyData(now, cmd, q)
	}
	if x.kernels != 0 || len(m.driver.requestsToSend) != 0 || !x.ready() {
		x.waiting = true
		x.stats.Deferred++
		return false
	}
	x.waiting = false
	x.group = &dmaFlush{cmd: cmd, queue: q, generation: x.stats.Activity, expected: map[string]*protocol.FlushReq{}}
	m.sendFlushRequest(now, cmd)
	for _, r := range cmd.GetReqs() {
		f, ok := r.(*protocol.FlushReq)
		if !ok {
			panic("DMA flush contains a non-flush parent")
		}
		x.group.expected[f.ID] = f
	}
	x.stats.FlushGroups++
	q.IsRunning = true
	return true
}
func (m *defaultMemoryCopyMiddleware) issueCopyData(now sim.VTimeInSec, cmd Command, q *CommandQueue) bool {
	m.driver.dmaOrdering.copies++
	switch c := cmd.(type) {
	case *MemCopyH2DCommand:
		return m.issueMemCopyH2D(now, c, q)
	case *MemCopyD2HCommand:
		return m.issueMemCopyD2H(now, c, q)
	default:
		panic("unsupported ordered DMA command")
	}
}
func (m *defaultMemoryCopyMiddleware) processOrderedFlushACK(now sim.VTimeInSec, rsp *sim.GeneralRsp) bool {
	d := m.driver
	x := d.dmaOrdering
	g := x.group
	r, ok := rsp.OriginalReq.(*protocol.FlushReq)
	valid := ok && g != nil && g.expected[r.ID] == r && rsp.GetRspTo() == r.ID && rsp.Src == r.Dst && rsp.Dst == d.gpuPort
	d.gpuPort.Retrieve(now)
	if !valid {
		x.stats.RejectedACKs++
		return true
	}
	delete(g.expected, r.ID)
	g.cmd.RemoveReq(r)
	d.logTaskToGPUClear(now, r)
	x.stats.FlushACKs++
	if len(g.expected) == 0 {
		x.waiting = true
		m.finishOrderedFlush(now)
	}
	return true
}
func (m *defaultMemoryCopyMiddleware) finishOrderedFlush(now sim.VTimeInSec) bool {
	d := m.driver
	x := d.dmaOrdering
	g := x.group
	if g == nil || len(g.expected) != 0 || x.err != nil {
		return false
	}
	if x.stats.Activity != g.generation || x.kernels != 0 {
		x.err = fmt.Errorf("ordinary flush producer generation changed; DMA withheld")
		return false
	}
	if !x.ready() {
		x.waiting = true
		return false
	}
	// This all-cache-empty receipt authorizes DMA only. An ordinary flush
	// does NOT invalidate TLB mappings. Keep the original per-buffer hot-free
	// guard: calling markAllBuffersClean here would silently authorize unsafe
	// allocation retirement. P9J source release has its own generation proof.
	x.clean = g.generation
	x.waiting = false
	x.group = nil
	return m.issueCopyData(now, g.cmd, g.queue)
}
