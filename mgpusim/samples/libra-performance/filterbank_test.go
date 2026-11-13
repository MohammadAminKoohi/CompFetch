package main

import (
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"os"
	"testing"
)

func TestP10JFilterBankContract(t *testing.T) {
	cwd, e := os.Getwd()
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Chdir("../.."); e != nil {
		t.Fatal(e)
	}
	defer os.Chdir(cwd)
	input := make([]float32, 16384)
	for i := range input {
		input[i] = float32(i)
	}
	for _, branches := range []int{1, 2} {
		p := runner.MakeR9NanoBuilder().WithNumGPU(4).WithLog2PageSize(12).Build()
		c := p.Driver.Init()
		plan := prepareFilterBank(p.Driver, c, input, branches)
		if p.Driver.DMAOrderingEnabled() || len(plan.Parked) != (branches+1)*4 || len(plan.Queues) != 4 || len(plan.Regions) != 4 {
			t.Fatal("invalid explicit profile")
		}
		frames := map[uint64]bool{}
		births := map[uint64]bool{}
		for i, region := range plan.Regions {
			if region.Producer != i+1 || region.Consumer != (i^1)+1 {
				t.Fatal("placement")
			}
			if branches == 2 && (len(region.Consumers) != 2 || region.Consumers[1] != (i^2)+1) {
				t.Fatal("second distinct consumer")
			}
			for va := uint64(region.Address); va < uint64(region.Address)+region.Bytes; va += 4096 {
				page, b, ok := p.Driver.InspectBinding(c.ProcessID(), va)
				if !ok || !page.Valid || !page.Unified || page.IsMigrating || page.DeviceID != uint64(i+1) || page.PAddr/(4<<30) != uint64(i+1) || b.Version != 1 || b.Allocation == 0 || frames[page.PAddr] || births[b.Allocation] {
					t.Fatal("native identity/alias", page, b)
				}
				frames[page.PAddr] = true
				births[b.Allocation] = true
			}
		}
		for i, cmds := range plan.Parked {
			kernels := 0
			for _, cmd := range cmds {
				if k, ok := cmd.(*driver.LaunchKernelCommand); ok {
					kernels++
					if k.Packet.GridSizeX != 16384 || k.Packet.WorkgroupSizeX != 256 {
						t.Fatal("useful work changed")
					}
				} else if branches == 2 {
					t.Fatal("warm DMA in batched profile")
				}
			}
			if kernels != 1 || plan.GPU[i] != i%4+1 {
				t.Fatal("kernel distribution")
			}
		}
	}
	// Different analysis outputs are required numerical work, not duplicate
	// execution whose only purpose is counter population.
	a, b := filterBankReference(input, false), filterBankReference(input, true)
	different := false
	for i := range a {
		if a[i] != b[i] {
			different = true
		}
	}
	if !different || a[15] != 560 || b[15] != 0 || b[16] != -8 {
		t.Fatal("independent FIR response", a[15], b[15])
	}
}
