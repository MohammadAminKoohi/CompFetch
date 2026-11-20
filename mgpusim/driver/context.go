package driver

import (
	"sync"

	"github.com/sarchlab/akita/v3/mem/vm"
)

type buffer struct {
	vAddr Ptr
	size  uint64
	freed bool

	// After a kernel is launched, the l2 cache contain dirty data that belongs
	// to this buffer. Therefore, copying from or to this buffer triggers L2
	// flushing.
	l2Dirty bool
}

// Context is an opaque struct that carries the information used by the driver.
type Context struct {
	pid           vm.PID
	currentGPUID  int
	prevPageVAddr uint64
	l2Dirty       bool

	queueMutex sync.Mutex
	queues     []*CommandQueue

	// Guards slice publication and every mutable buffer field. No buffer pointer
	// may escape this lock into an asynchronous metadata operation.
	buffersMutex sync.RWMutex
	buffers      []*buffer
}

// ProcessID exposes the immutable native identity for opt-in experiment setup.
func (c *Context) ProcessID() vm.PID { return c.pid }

func (c *Context) markAllBuffersDirty() {
	c.buffersMutex.Lock()
	defer c.buffersMutex.Unlock()
	c.l2Dirty = true
	for _, b := range c.buffers {
		b.l2Dirty = true
	}
}

func (c *Context) markAllBuffersClean() {
	c.buffersMutex.Lock()
	defer c.buffersMutex.Unlock()
	c.l2Dirty = false
	for _, b := range c.buffers {
		b.l2Dirty = false
	}
}

func (c *Context) removeFreedBuffers() {
	c.buffersMutex.Lock()
	defer c.buffersMutex.Unlock()
	live := c.buffers[:0]
	for _, b := range c.buffers {
		if !b.freed {
			live = append(live, b)
		}
	}
	for i := len(live); i < len(c.buffers); i++ {
		c.buffers[i] = nil
	}
	c.buffers = live
}
