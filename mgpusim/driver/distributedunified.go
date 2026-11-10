package driver

import (
	"github.com/sarchlab/mgpusim/v3/driver/internal"
)

// AllocateUnifiedMemoryDistributed creates a NEW unified logical allocation,
// initially block-distributed across physical GPUs. No old VA/data is moved.
// It is serial cold setup only: before commands, engine time and registration.
// Invalid setup/OOM panics consistently with existing allocation APIs.
func (d *Driver) AllocateUnifiedMemoryDistributed(ctx *Context, bytes uint64, gpus []int) Ptr {
	if ctx == nil {
		panic("nil cold allocation context")
	}
	if !d.engineMutex.TryLock() {
		panic("cold allocation while engine active")
	}
	defer d.engineMutex.Unlock()
	d.contextMutex.Lock()
	defer d.contextMutex.Unlock()
	found := false
	for _, c := range d.contexts {
		if c == ctx && c.pid != 0 {
			found = true
		}
	}
	if !found {
		panic("unregistered cold allocation context")
	}
	d.engineRunningMutex.Lock()
	running := d.engineRunning
	d.engineRunningMutex.Unlock()
	if running || d.Engine.CurrentTime() != 0 {
		panic("cold allocation after engine admission")
	}
	for _, c := range d.contexts {
		c.queueMutex.Lock()
		busy := false
		for _, q := range c.queues {
			if q.NumCommand() != 0 || q.IsRunning {
				busy = true
			}
		}
		c.queueMutex.Unlock()
		if busy {
			panic("cold allocation after command admission")
		}
	}
	a, ok := d.memAllocator.(internal.DistributedUnifiedAllocator)
	if !ok {
		panic("allocator lacks native distributed-unified allocation")
	}
	ctx.buffersMutex.Lock()
	defer ctx.buffersMutex.Unlock()
	ptr := Ptr(a.AllocateUnifiedDistributed(ctx.pid, bytes, gpus))
	ctx.buffers = append(ctx.buffers, &buffer{vAddr: ptr, size: bytes})
	return ptr
}
