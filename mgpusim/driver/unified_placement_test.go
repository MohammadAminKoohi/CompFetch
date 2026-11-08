package driver

import (
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/driver/internal"
	"testing"
)

type unifiedGPUAllocator interface {
	AllocateUnifiedMemoryOnGPU(*Context, uint64, int) Ptr
}

func TestP9FUnifiedInitialGPUPlacement(t *testing.T) {
	for _, kind := range []internal.AllocatorType{internal.AllocatorTypeDefault, internal.AllocatorTypeBuddy} {
		t.Run(map[internal.AllocatorType]string{internal.AllocatorTypeDefault: "regular", internal.AllocatorTypeBuddy: "buddy"}[kind], func(t *testing.T) {
			previous := internal.MemoryAllocatorType
			internal.MemoryAllocatorType = kind
			defer func() { internal.MemoryAllocatorType = previous }()
			e := sim.NewSerialEngine()
			pt := vm.NewPageTable(12)
			d := MakeBuilder().WithEngine(e).WithPageTable(pt).WithLog2PageSize(12).WithGlobalStorage(mem.NewStorage(5 * mem.GB)).Build("FourGPUAllocation")
			peer := &epochPassive{sim.NewComponentBase("FourGPUAllocationPeers")}
			for _, name := range []string{"GPU1", "GPU2", "GPU3", "GPU4"} {
				d.RegisterGPU(sim.NewLimitNumMsgPort(peer, 16, name), DeviceProperties{CUCount: 64, DRAMSize: 16384})
			}
			a, ok := interface{}(d).(unifiedGPUAllocator)
			if !ok {
				t.Fatal("no explicit native GPU-resident unified allocation contract")
			}
			c := d.Init()
			other := d.Init()
			one := d.AllocateUnifiedMemory(c, 4096)
			three := a.AllocateUnifiedMemoryOnGPU(c, 8192, 3)
			collision := a.AllocateUnifiedMemoryOnGPU(other, 4096, 4)
			if one != collision {
				t.Fatal("PID-collision fixture failed")
			}
			for _, x := range []struct {
				pid   vm.PID
				va    Ptr
				owner uint64
			}{{c.pid, one, 1}, {c.pid, three, 3}, {c.pid, three + 4096, 3}, {other.pid, collision, 4}} {
				p, b, ok := d.InspectBinding(x.pid, uint64(x.va))
				if !ok || !p.Unified || p.DeviceID != x.owner || b.Version != 1 || b.Allocation == 0 {
					t.Fatal("wrong initial lifetime/owner", p, b)
				}
			}
			free, _ := d.AvailablePages(3)
			if free != 2 {
				t.Fatal("capacity", free)
			}
			func() {
				defer func() {
					if recover() == nil {
						t.Error("oversized unified allocation accepted")
					}
				}()
				a.AllocateUnifiedMemoryOnGPU(c, 12288, 3)
			}()
			if after, _ := d.AvailablePages(3); after != free {
				t.Fatal("OOM leaked frame")
			}
			if err := d.FreeMemory(other, three); err == nil {
				t.Fatal("wrong PID free accepted")
			}
			if err := d.FreeMemory(c, three); err != nil {
				t.Fatal(err)
			}
			if after, _ := d.AvailablePages(3); after != 4 {
				t.Fatal("free accounting", after)
			}
			if _, _, ok := d.InspectBinding(other.pid, uint64(collision)); !ok {
				t.Fatal("other process mapping removed")
			}
		})
	}
}
