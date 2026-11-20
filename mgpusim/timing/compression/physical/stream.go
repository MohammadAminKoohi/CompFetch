package physical

import "github.com/sarchlab/akita/v3/sim"

// Doorbells and completion counters occupy real words in the queue allocation.
const (
	DemandOffset = 0xe000
	ReadyOffset  = 0xe004
)

// This optional hardware block has 64 bytes of control-register backing.
// All payloads and software queue state remain in VRAM.
type streamState struct {
	generation, demand                  uint32
	active, stop, stopSent, pollPending bool
	headerDone, readyIssued, readyDone  bool
	nextPoll                            sim.VTimeInSec
}

func (c *Controller) wireID(id int) int {
	if c.Config.Streaming {
		return int(c.stream.generation)*4 + id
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
	for i := 0; i < c.Config.Jobs; i++ {
		// Reset control bits; descriptor SRAM is overwritten by timed fetches.
		c.jobs[i] = job{d: c.jobs[i].d}
	}
	c.pageMask[0], c.pageLast[0] = 0, -1
	c.acked, c.completed = 0, 0
	c.stream.generation++
	c.stream.active = false
	c.stream.headerDone, c.stream.readyIssued, c.stream.readyDone = false, false, false
}

// streamSource admits a page only after the consumer's real remote doorbell
// write. The owning GPU wavefronts receive tails from that consumer, not Go.
func (c *Controller) streamSource(now sim.VTimeInSec) bool {
	if c.acked == c.Config.Jobs {
		if c.outstanding() != 0 {
			return false
		}
		c.recycle()
	}
	if c.stream.active {
		return true
	}
	if c.stream.pollPending {
		return false
	}
	if c.stream.demand < c.stream.generation {
		panic("demand counter moved backwards")
	}
	if c.stream.demand > c.stream.generation {
		c.stream.active = true
		if c.WorkStarted == 0 {
			c.WorkStarted = now
		}
		return true
	}
	if c.stream.stop {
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
	if now >= c.stream.nextPoll && c.read(now, 0, demandRead, c.Config.RootPA+DemandOffset, 4) {
		c.stream.pollPending = true
	}
	return false
}

func (c *Controller) streamDestination(now sim.VTimeInSec) bool {
	if c.stream.headerDone && !c.stream.readyIssued {
		if c.write(now, 0, pageReady, c.Config.RootPA+ReadyOffset, word(c.stream.generation+1)) {
			c.stream.readyIssued = true
		}
		return false
	}
	if c.completed == c.Config.Jobs && c.allAckSent() {
		if !c.stream.readyDone || c.outstanding() != 0 {
			return false
		}
		c.recycle()
	}
	if c.stream.stop {
		c.shutdown(now)
		return false
	}
	return true
}
