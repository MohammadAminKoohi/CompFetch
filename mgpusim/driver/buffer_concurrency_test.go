package driver

import (
	"github.com/sarchlab/mgpusim/v3/driver/internal"
	"sync"
	"testing"
)

// Real allocation/free API concurrent with exactly the metadata operations used
// by command execution and memory-copy admission. No simulated copies are mocked
// as successful; MCCL independently exercises actual asynchronous copy/kernels.
func TestP8ABufferMetadataConcurrency(t *testing.T) {
	d, _ := processFreeDriver(t, internal.AllocatorTypeDefault, 256)
	c := d.Init()
	m := &defaultMemoryCopyMiddleware{driver: d}
	start := make(chan struct{})
	var wg sync.WaitGroup
	var ptrs []Ptr
	for worker := 0; worker < 3; worker++ {
		wg.Add(1)
		go func(k int) {
			defer wg.Done()
			<-start
			for i := 0; i < 128; i++ {
				switch k {
				case 0:
					p := d.AllocateMemory(c, 4096)
					ptrs = append(ptrs, p)
					_ = d.FreeMemory(c, p)
				case 1:
					c.markAllBuffersDirty()
					c.markAllBuffersClean()
				case 2:
					_ = m.needFlushing(c, 4096, 1<<20)
					c.removeFreedBuffers()
				}
			}
		}(worker)
	}
	close(start)
	wg.Wait()
	c.markAllBuffersClean()
	for _, p := range ptrs {
		_ = d.FreeMemory(c, p)
	}
	c.removeFreedBuffers()
	if len(c.buffers) != 0 {
		t.Fatal("live allocation metadata remained after cleanup")
	}
	// Capacity must be fully reusable after all physical allocations are freed.
	d.AllocateMemory(c, 256*4096)
}

func TestP8ARemoveAdjacentFreedBuffers(t *testing.T) {
	c := &Context{buffers: []*buffer{{freed: true}, {freed: true}, {vAddr: 123, freed: false}, {freed: true}}}
	c.removeFreedBuffers()
	if len(c.buffers) != 1 || c.buffers[0].vAddr != 123 {
		t.Fatal("compaction skipped adjacent frees")
	}
}
