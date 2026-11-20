package libra

import (
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"testing"
)

// A limitation reproducer, not a passing active-Transpose capability. Preserve
// the benchmark's original AllocateMemory + Distribute placement and the
// visibility service's lifetime guard instead of changing either for a result.
func TestP8TTransposeVisibilityBoundary(t *testing.T) {
	p := runner.MakeR9NanoBuilder().WithNumGPU(2).WithLog2PageSize(12).Build()
	d := p.Driver
	c := d.Init()
	d.SelectGPU(c, 2)
	input := d.AllocateMemory(c, 256*256*4)
	output := d.AllocateMemory(c, 256*256*4)
	d.Distribute(c, input, 256*256*4, []int{1, 2})
	d.Distribute(c, output, 256*256*4, []int{1, 2})
	if err := p.EnableDemandVisibility(vm.DefaultDemandVisibilityConfig(2)); err != nil {
		t.Fatal(err)
	}
	for _, ptr := range []uint64{uint64(input), uint64(output)} {
		page, b, ok := d.InspectBinding(c.ProcessID(), ptr)
		if !ok || page.DeviceID != 1 || b.Version != 2 {
			t.Fatal("original cold Distribute mapping differs", page, b)
		}
		_, err := p.DemandVisibility.RegisterPage(c.ProcessID(), ptr, true)
		if err == nil || err.Error() != "remapped or reused mapping not supported" {
			t.Fatal("unsafe cold remap silently registered", b, err)
		}
		after, id, ok := d.InspectBinding(c.ProcessID(), ptr)
		if !ok || after != page || id != b {
			t.Fatal("rejected registration changed native state")
		}
		t.Log("ACTIVE TRANSPOSE BLOCKED:", err, "mapping", b)
	}
}
