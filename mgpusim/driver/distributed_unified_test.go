package driver

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/driver/internal"
	"testing"
)

type distributedUnifiedDriver interface {
	AllocateUnifiedMemoryDistributed(*Context, uint64, []int) Ptr
}

func TestP10CDriverColdDistributedUnified(t *testing.T) {
	for _, kind := range []internal.AllocatorType{internal.AllocatorTypeDefault, internal.AllocatorTypeBuddy} {
		t.Run(fmt.Sprint(kind), func(t *testing.T) {
			prev := internal.MemoryAllocatorType
			internal.MemoryAllocatorType = kind
			defer func() { internal.MemoryAllocatorType = prev }()
			e := sim.NewSerialEngine()
			pt := vm.NewPageTable(12)
			d := MakeBuilder().WithEngine(e).WithPageTable(pt).WithLog2PageSize(12).WithGlobalStorage(mem.NewStorage(5 * mem.GB)).Build("ColdDistributed")
			peer := &epochPassive{sim.NewComponentBase("Peers")}
			for id := 1; id <= 4; id++ {
				d.RegisterGPU(sim.NewLimitNumMsgPort(peer, 16, fmt.Sprintf("GPU%d", id)), DeviceProperties{CUCount: 64, DRAMSize: 8 * 4096})
			}
			x, ok := interface{}(d).(distributedUnifiedDriver)
			if !ok {
				t.Fatal("driver lacks explicit cold distributed-unified API")
			}
			bad := func(fn func()) {
				t.Helper()
				defer func() {
					if recover() == nil {
						t.Error("invalid/warm/context allocation accepted")
					}
				}()
				fn()
			}
			ctx := d.Init()
			other := d.Init()
			bad(func() { x.AllocateUnifiedMemoryDistributed(nil, 4096, []int{1}) })
			bad(func() { x.AllocateUnifiedMemoryDistributed(&Context{pid: ctx.pid}, 4096, []int{1}) })
			bad(func() { x.AllocateUnifiedMemoryDistributed(ctx, 4096, []int{1, 1}) })
			// Force the third reservation to fail after GPUs1/2 reserved frames.
			d.SelectGPU(other, 3)
			occupied := d.AllocateMemory(other, 6*4096)
			bad(func() { x.AllocateUnifiedMemoryDistributed(ctx, 12*4096, []int{1, 2, 3, 4}) })
			if len(ctx.buffers) != 0 {
				t.Fatal("failed allocation published driver buffer")
			}
			if err := d.FreeMemory(other, occupied); err != nil {
				t.Fatal(err)
			}
			ptr := x.AllocateUnifiedMemoryDistributed(ctx, 8*4096, []int{1, 2, 3, 4})
			if len(ctx.buffers) != 1 || ctx.buffers[0].vAddr != ptr || ctx.buffers[0].size != 8*4096 {
				t.Fatal("not one logical driver allocation")
			}
			// Existing stationary and GPU1-unified entry points retain their semantics.
			d.SelectGPU(ctx, 4)
			stationary := d.AllocateMemory(ctx, 4096)
			legacy := d.AllocateUnifiedMemory(ctx, 4096)
			sp, _, _ := d.InspectBinding(ctx.pid, uint64(stationary))
			up, _, _ := d.InspectBinding(ctx.pid, uint64(legacy))
			if sp.Unified || sp.DeviceID != 4 || !up.Unified || up.DeviceID != 1 {
				t.Fatal("legacy allocation semantics changed", sp, up)
			}
			q := d.CreateCommandQueue(ctx)
			q.Enqueue(&NoopCommand{})
			bad(func() { x.AllocateUnifiedMemoryDistributed(ctx, 4096, []int{1}) })
			q.Dequeue()
			for _, ptr := range []Ptr{stationary, legacy} {
				if err := d.FreeMemory(ctx, ptr); err != nil {
					t.Fatal(err)
				}
			}
			for i := uint64(0); i < 8; i++ {
				p, b, ok := d.InspectBinding(ctx.pid, uint64(ptr)+i*4096)
				if !ok || !p.Unified || b.Version != 1 || p.DeviceID != i/2+1 {
					t.Fatal("wrong native page", p, b)
				}
			}
			if d.FreeMemory(other, ptr) == nil {
				t.Fatal("wrong process freed distributed allocation")
			}
			if err := d.FreeMemory(ctx, ptr); err != nil {
				t.Fatal(err)
			}
			for id := 1; id <= 4; id++ {
				n, ok := d.AvailablePages(id)
				if !ok || n != 8 {
					t.Fatal("cleanup accounting", id, n, ok)
				}
			}
			// A cold allocation has no VA argument: no existing mapping can be retargeted.
			// After real engine time has advanced it cannot be used as a hot shortcut.
			e.Schedule(sim.NewEventBase(1e-9, peer))
			if err := e.Run(); err != nil {
				t.Fatal(err)
			}
			bad(func() { x.AllocateUnifiedMemoryDistributed(ctx, 4096, []int{1, 2, 3, 4}) })
		})
	}
}
