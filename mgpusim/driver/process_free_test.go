package driver

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/mgpusim/v3/driver/internal"
)

// Bounded real driver API + allocator; no mock Free and no simulated migration.
func processFreeDriver(t *testing.T, kind internal.AllocatorType, pages uint64) (*Driver, vm.PageTable) {
	t.Helper()
	old := internal.MemoryAllocatorType
	internal.MemoryAllocatorType = kind
	t.Cleanup(func() { internal.MemoryAllocatorType = old })
	pt := vm.NewPageTable(12)
	d := &Driver{Log2PageSize: 12, pageTable: pt, memAllocator: internal.NewMemoryAllocator(pt, 12), globalStorage: mem.NewStorage(1 << 20)}
	for id := 0; id < 3; id++ {
		v := &internal.Device{ID: id, Type: internal.DeviceTypeGPU, MemState: internal.NewDeviceMemoryState(12)}
		v.SetTotalMemSize(pages * 4096)
		d.memAllocator.RegisterDevice(v)
		d.devices = append(d.devices, v)
	}
	return d, pt
}

func TestP7B0DriverCrossPID(t *testing.T) {
	for _, kind := range []internal.AllocatorType{internal.AllocatorTypeDefault, internal.AllocatorTypeBuddy} {
		for _, first := range []int{0, 1} {
			t.Run(fmt.Sprintf("allocator%d/free%d", kind, first), func(t *testing.T) {
				d, pt := processFreeDriver(t, kind, 2)
				ctx := []*Context{d.Init(), d.Init()}
				ptr := []Ptr{d.AllocateMemory(ctx[0], 4096), d.AllocateMemory(ctx[1], 4096)}
				if ptr[0] != ptr[1] {
					t.Fatal("fixture must reproduce equal VA across PIDs")
				}
				p := make([]vm.Page, 2)
				for i := range p {
					p[i], _ = pt.Find(ctx[i].pid, uint64(ptr[i]))
					if err := d.globalStorage.Write(p[i].PAddr, bytes.Repeat([]byte{byte(71 + i)}, 4096)); err != nil {
						t.Fatal(err)
					}
				}
				if p[0].PAddr == p[1].PAddr {
					t.Fatal("physical pages alias")
				}
				if err := d.FreeMemory(ctx[first], ptr[first]); err != nil {
					t.Fatal(err)
				}
				if _, found := pt.Find(ctx[first].pid, uint64(ptr[first])); found {
					t.Fatal("driver FreeMemory did not release requesting PID")
				}
				other := 1 - first
				if got, found := pt.Find(ctx[other].pid, uint64(ptr[other])); !found || got != p[other] || ctx[other].buffers[0].freed {
					t.Fatal("driver FreeMemory corrupted other PID mapping/buffer", got, found)
				}
				data, err := d.globalStorage.Read(p[other].PAddr, 4096)
				if err != nil || !bytes.Equal(data, bytes.Repeat([]byte{byte(71 + other)}, 4096)) {
					t.Fatal("other PID bytes changed", err)
				}
				if !ctx[first].buffers[0].freed || d.FreeMemory(ctx[other], ptr[other]) != nil {
					t.Fatal("buffer accounting or second PID free failed")
				}
				// Exactly two source-device frames must be available after both frees.
				d.AllocateMemory(ctx[0], 8192)
				t.Logf("B0-01/02/08 allocator=%d original_pid=%d other_pid=%d va=%#x frames=%#x,%#x other_bytes_intact=true full_capacity_reused=true", kind, ctx[first].pid, ctx[other].pid, ptr[0], p[0].PAddr, p[1].PAddr)
			})
		}
	}
}

func TestP7B0DriverInvalidAndAtomic(t *testing.T) {
	for _, kind := range []internal.AllocatorType{internal.AllocatorTypeDefault, internal.AllocatorTypeBuddy} {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			d, pt := processFreeDriver(t, kind, 4) // Buddy backing is power-of-two.
			c, wrong := d.Init(), d.Init()
			ptr := d.AllocateMemory(c, 8193) // Three pages, one buffer.
			spare := d.Init()
			sparePtr := d.AllocateMemory(spare, 4096)
			before := make([]vm.Page, 3)
			for i := range before {
				before[i], _ = pt.Find(c.pid, uint64(ptr)+uint64(i*4096))
			}
			for _, p := range []Ptr{ptr, ptr + 1, ptr + 4096, 0} {
				if d.FreeMemory(wrong, p) == nil {
					t.Fatal("wrong-process free accepted")
				}
			}
			for _, p := range []Ptr{ptr + 1, ptr + 4096, 0} {
				if d.FreeMemory(c, p) == nil {
					t.Fatal("invalid/non-base pointer accepted")
				}
			}
			if d.FreeMemory(&Context{pid: c.pid}, ptr) == nil {
				t.Fatal("unregistered context accepted")
			}
			c.buffers[0].l2Dirty = true
			if d.FreeMemory(c, ptr) == nil {
				t.Fatal("dirty GPU buffer released without quiescence")
			}
			c.buffers[0].l2Dirty = false
			q := d.CreateCommandQueue(c)
			q.Enqueue(&NoopCommand{})
			if d.FreeMemory(c, ptr) == nil {
				t.Fatal("pending process command ignored")
			}
			q.Dequeue()
			d.engineMutex.Lock()
			err := d.FreeMemory(c, ptr)
			d.engineMutex.Unlock()
			if err == nil {
				t.Fatal("active engine guard ignored")
			}
			moving := before[1]
			moving.IsMigrating = true
			pt.Update(moving)
			if d.FreeMemory(c, ptr) == nil {
				t.Fatal("partially migrating range released")
			}
			pt.Update(before[1])
			if c.buffers[0].freed {
				t.Fatal("failed Free marked buffer freed")
			}
			for i, want := range before {
				if got, found := pt.Find(c.pid, uint64(ptr)+uint64(i*4096)); !found || got != want {
					t.Fatal("failed release partially changed mappings")
				}
			}
			if err := d.FreeMemory(c, ptr); err != nil {
				t.Fatal(err)
			}
			if d.FreeMemory(c, ptr) == nil {
				t.Fatal("duplicate Free accepted")
			}
			for _, page := range before {
				if _, ok := pt.Find(c.pid, page.VAddr); ok {
					t.Fatal("multi-page buffer leaked a mapping")
				}
			}
			retry := d.AllocateMemory(c, 12288)
			if retry != ptr+12288 {
				t.Fatal("release corrupted virtual cursor")
			}
			if err := d.FreeMemory(c, retry); err != nil {
				t.Fatal(err)
			}
			if err := d.FreeMemory(spare, sparePtr); err != nil {
				t.Fatal(err)
			}
		})
	}
}
