// Literature Provenance (Track B Streaming Ring & Congestion CSR):
//   - PADC (Lee et al., MICRO '08): demand-first HighPrio queueing vs speculative prefetches.
//     Ref: docs/references/2008_MICRO_PADC_Lee.pdf
//   - HPAC (Ebrahimi et al., MICRO '09): CongestionOffset (0xe008) backpressure telemetry.
//     Ref: docs/references/2009_MICRO_CoordinatedPrefetching_Ebrahimi.pdf
package physical

import "github.com/sarchlab/akita/v3/sim"

// Doorbells and completion counters occupy real words in the queue allocation.
const (
	DemandOffset     = 0xe000
	ReadyOffset      = 0xe004
	CongestionOffset = 0xe008
	SlotReadyOffset  = 0xe010
	MaxStreamWindow  = 4
)

// This optional hardware block has 64 bytes of control-register backing.
// All payloads and software queue state remain in VRAM.
type streamState struct {
	generation, demand, readyCount       uint32
	pageSeq                              [MaxStreamWindow]uint32
	slotActive                           [MaxStreamWindow]bool
	slotAcked, slotCompleted             [MaxStreamWindow]int
	headerDone                           [MaxStreamWindow]bool
	slotReadyIssued, slotReadyDone       [MaxStreamWindow]bool
	readyIssued, readyDone               [MaxStreamWindow]bool
	active, stop, stopSent, pollPending  bool
	congestionPending, congestionDirty   bool
	lastCongestionVal                    uint32
	nextPoll, nextCongestion             sim.VTimeInSec
}

func (c *Controller) streamWindow() int {
	if c.Config.StreamWindow > 0 {
		return c.Config.StreamWindow
	}
	return 1
}

func (c *Controller) wireID(id int) int {
	if c.Config.Streaming {
		if c.streamWindow() == 1 {
			return int(c.stream.generation)*4 + id
		}
		slot, chunk := id/4, id%4
		return int(c.stream.pageSeq[slot])*4 + chunk
	}
	return id
}

func (c *Controller) CompletedPages() uint32 {
	if c.Config.Streaming {
		return c.stream.generation
	}
	return uint32(c.completed / 4)
}

func (c *Controller) recycle() {
	c.recycleSlot(0)
}

func (c *Controller) recycleSlot(slot int) {
	w := c.streamWindow()
	base := slot * 4
	for i := base; i < base+4; i++ {
		// Reset control bits; descriptor SRAM is overwritten by timed fetches.
		c.jobs[i] = job{d: c.jobs[i].d}
	}
	c.pageMask[slot], c.pageLast[slot] = 0, -1
	if w == 1 {
		c.acked, c.completed = 0, 0
		c.stream.active = false
		c.stream.pageSeq[0] = c.stream.generation + 1
	} else {
		c.acked -= c.stream.slotAcked[slot]
		c.completed -= c.stream.slotCompleted[slot]
		c.stream.pageSeq[slot] += uint32(w)
	}
	c.stream.generation++
	c.stream.slotActive[slot] = false
	c.stream.slotAcked[slot] = 0
	c.stream.slotCompleted[slot] = 0
	c.stream.headerDone[slot] = false
	c.stream.slotReadyIssued[slot], c.stream.slotReadyDone[slot] = false, false
	c.stream.readyIssued[slot], c.stream.readyDone[slot] = false, false
}

func (c *Controller) slotHasOps(slot int) bool {
	for _, op := range c.operations {
		switch op.kind {
		case poll, readSecond, readPayload, writePayload, writeDescriptor, writeTail, clear:
			if op.job/4 == slot {
				return true
			}
		case header, pageReady, slotReady:
			if op.job == slot {
				return true
			}
		}
	}
	return false
}

func (c *Controller) slotHasPackets(slot int) bool {
	w := c.streamWindow()
	for _, p := range c.packets {
		kind := p.Wire[4]
		if kind == 1 || kind == 2 || kind == 3 {
			id := int(le.Uint32(p.Wire[8:]))
			if (id/4)%w == slot {
				return true
			}
		}
	}
	return false
}

func (c *Controller) inflightSourcePages() int {
	w := c.streamWindow()
	n := 0
	for s := 0; s < w; s++ {
		if c.stream.slotActive[s] {
			n++
		}
	}
	return n
}

func (c *Controller) inflightDestPages() int {
	w := c.streamWindow()
	n := 0
	for s := 0; s < w; s++ {
		if c.pageMask[s] != 0 || c.stream.headerDone[s] {
			n++
			continue
		}
		for i := s * 4; i < s*4+4; i++ {
			if c.jobs[i].state != waiting {
				n++
				break
			}
		}
	}
	return n
}

func (c *Controller) maybeWriteCongestion(now sim.VTimeInSec, inflight int) {
	if c.stream.congestionPending || c.stream.stop || c.issueBudget == 0 || c.outstanding() >= MaxMemoryOps {
		return
	}
	pkts := uint32(len(c.packets))
	if pkts > 0xff {
		pkts = 0xff
	}
	val := pkts | (uint32(inflight) << 8)
	prevPkts := c.stream.lastCongestionVal & 0xff
	diff := int(pkts) - int(prevPkts)
	if diff < 0 {
		diff = -diff
	}
	if !c.stream.congestionDirty && diff < 4 && (now < c.stream.nextCongestion || val == c.stream.lastCongestionVal) {
		return
	}
	if c.write(now, 0, congestionWrite, c.Config.RootPA+CongestionOffset, word(val)) {
		c.stream.congestionPending = true
		c.stream.congestionDirty = false
		c.stream.lastCongestionVal = val
		c.stream.nextCongestion = now + sim.VTimeInSec(c.Config.PollCycles)*1e-9
	}
}

// streamSource admits a page only after the consumer's real remote doorbell
// write. The owning GPU wavefronts receive tails from that consumer, not Go.
func (c *Controller) streamSource(now sim.VTimeInSec) bool {
	w := c.streamWindow()
	for s := 0; s < w; s++ {
		if c.stream.slotActive[s] && c.stream.slotAcked[s] == 4 && !c.slotHasOps(s) && !c.slotHasPackets(s) {
			c.recycleSlot(s)
		}
	}
	if c.stream.demand < c.stream.generation {
		panic("demand counter moved backwards")
	}
	anyActive := false
	for s := 0; s < w; s++ {
		if !c.stream.slotActive[s] && c.stream.pageSeq[s] < c.stream.demand {
			c.stream.slotActive[s] = true
			if w == 1 {
				c.stream.active = true
			}
			if c.WorkStarted == 0 {
				c.WorkStarted = now
			}
		}
		if c.stream.slotActive[s] {
			anyActive = true
		}
	}
	if !anyActive && c.stream.stop {
		if !c.stream.stopSent {
			if c.outstanding() < MaxMemoryOps {
				c.packets = append(c.packets, message(4, 0, 0, nil))
				c.stream.stopSent = true
			}
			return false
		}
		c.shutdown(now)
		return false
	}
	if !c.stream.pollPending && now >= c.stream.nextPoll && !(w == 1 && c.stream.active) {
		if c.read(now, 0, demandRead, c.Config.RootPA+DemandOffset, 4) {
			c.stream.pollPending = true
		}
	}
	return anyActive
}

func (c *Controller) streamDestination(now sim.VTimeInSec) bool {
	w := c.streamWindow()
	for s := 0; s < w; s++ {
		if c.stream.headerDone[s] && !c.stream.slotReadyIssued[s] {
			seq := c.stream.pageSeq[s]
			if w == 1 {
				seq = c.stream.generation
			}
			if c.write(now, s, slotReady, c.Config.RootPA+SlotReadyOffset+uint64(s*4), word(seq+1)) {
				c.stream.slotReadyIssued[s] = true
			}
			return false
		}
		if c.stream.slotReadyDone[s] && !c.stream.readyIssued[s] {
			if c.write(now, s, pageReady, c.Config.RootPA+ReadyOffset, word(c.stream.readyCount+1)) {
				c.stream.readyIssued[s] = true
				c.stream.readyCount++
			}
			return false
		}
	}
	for s := 0; s < w; s++ {
		if c.stream.readyDone[s] && c.stream.slotCompleted[s] == 4 {
			allAcked := true
			for i := s * 4; i < s*4+4; i++ {
				if c.jobs[i].writePending != -1 || c.jobs[i].clearPending {
					allAcked = false
					break
				}
			}
			if allAcked && !c.slotHasOps(s) && !c.slotHasPackets(s) {
				c.recycleSlot(s)
				c.stream.congestionDirty = true
			}
		}
	}
	if c.stream.stop && c.inflightDestPages() == 0 && len(c.packets) == 0 {
		c.shutdown(now)
		return false
	}
	return true
}
