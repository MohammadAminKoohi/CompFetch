//go:build libra_capacity_boundary_experimental

package runner

import (
	"github.com/sarchlab/akita/v3/mem/mem"
	"testing"
)

// Preserved existing-default limitation: the allocator's initial4KiB bias
// extends a full4GiB frame span one page beyond the GPU's routing aperture.
// Small pilots/quota32MiB never reach that frame. Do not fix by silently changing
// default placement or mislabel this failing full-capacity capability as PASS.
func TestP8URequireDefaultFullApertureRouting(t *testing.T) {
	p := MakeR9NanoBuilder().WithNumGPU(2).Build()
	d := p.Driver
	c := d.Init()
	for gpu := 1; gpu <= 2; gpu++ {
		d.SelectGPU(c, gpu)
		n, ok := d.AvailablePages(gpu)
		if !ok || n != 1048576 {
			t.Fatal("default capacity changed")
		}
		ptr := d.AllocateMemory(c, 4096)
		page, _, ok := d.InspectBinding(c.ProcessID(), uint64(ptr))
		if !ok {
			t.Fatal("missing native page")
		}
		last := page.PAddr + (n-1)*4096
		if last/(4*mem.GB) != uint64(gpu) {
			t.Errorf("default first=%#x last=%#x routes bank%d, expected GPU%d; quota profile must preserve default and avoid this boundary", page.PAddr, last, last/(4*mem.GB), gpu)
		}
	}
}
