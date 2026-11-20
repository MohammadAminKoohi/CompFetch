package runner

import (
	"bytes"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/mgpusim/v3/driver"
	"testing"
)

func TestP8UCapacityNativeBoundaries(t *testing.T) {
	p := MakeR9NanoBuilder().WithNumGPU(2).WithGPUAllocatableBytes(32 * 1024 * 1024).Build()
	d := p.Driver
	c := d.Init()
	var ptrs []driver.Ptr
	for gpu := 1; gpu <= 2; gpu++ {
		n, ok := d.AvailablePages(gpu)
		if !ok || n != 8192 {
			t.Fatal("driver quota", gpu, n)
		}
		d.SelectGPU(c, gpu)
		ptr := d.AllocateMemory(c, 32*1024*1024)
		ptrs = append(ptrs, ptr)
		if len(p.GPUs[gpu-1].L2TLBs[0].(*tlb.TLB).Sets) != 16384 {
			t.Fatal("quota changed TLB reach")
		}
		route := p.GPUs[gpu-1].RDMAEngine.RemoteRDMAAddressTable.(*mem.BankedLowModuleFinder)
		if route.BankSize != 4*mem.GB {
			t.Fatal("quota changed aperture routing")
		}
		for _, off := range []uint64{0, 32*1024*1024 - 64} {
			page, _, ok := d.InspectBinding(c.ProcessID(), uint64(ptr)+off/4096*4096)
			if !ok || page.PAddr/(4*mem.GB) != uint64(gpu) {
				t.Fatal("bad boundary frame", page)
			}
			pattern := bytes.Repeat([]byte{byte(31 + gpu)}, 64)
			q := d.CreateCommandQueue(c)
			d.EnqueueMemCopyH2D(q, ptr+driver.Ptr(off), pattern)
			d.TickLater(p.Engine.CurrentTime())
			if err := p.RunChecked(); err != nil {
				t.Fatal(err)
			}
			got := make([]byte, 64)
			d.EnqueueMemCopyD2H(q, got, ptr+driver.Ptr(off))
			d.TickLater(p.Engine.CurrentTime())
			if err := p.RunChecked(); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(pattern, got) || q.NumCommand() != 0 {
				t.Fatal("native boundary data or completion mismatch")
			}
		}
	}
	for i, ptr := range ptrs {
		if err := d.FreeMemory(c, ptr); err != nil {
			t.Fatal(err)
		}
		n, _ := d.AvailablePages(i + 1)
		if n != 8192 {
			t.Fatal("native Free did not restore quota", n)
		}
	}
}
