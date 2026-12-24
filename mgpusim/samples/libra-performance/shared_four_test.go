package main

import (
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"os"
	"testing"
)

// Cold command/native-placement structure; real CPU-verified execution is also
// run through this exact main caller in the fixed four-GPU experiments.
func TestP9FFourPairPlan(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chdir(cwd); err != nil {
			t.Fatal(err)
		}
	}()
	for _, size := range []int{32768, 65536} {
		p := runner.MakeR9NanoBuilder().WithNumGPU(4).WithLog2PageSize(12).Build()
		c := p.Driver.Init()
		plan := prepareSharedFour(p.Driver, c, make([]float32, size), false, 4, false)
		if len(plan.Queues) != 4 || len(plan.Regions) != 2 || len(plan.Parked) != 18*size/1024 {
			t.Fatal("missing real commands", size, len(plan.Parked))
		}
		counts := map[int]int{}
		for _, g := range plan.GPU {
			counts[g]++
		}
		for gpu := 1; gpu <= 4; gpu++ {
			want := size / 1024
			if gpu%2 == 0 {
				want *= 8
			}
			if counts[gpu] != want {
				t.Fatal("useful work partition", gpu, counts)
			}
		}
		seenVA, seenPA := map[uint64]bool{}, map[uint64]bool{}
		for i, r := range plan.Regions {
			if r.Producer != 2*i+1 || r.Consumer != 2*i+2 || r.Bytes != uint64(size*4) {
				t.Fatal("wrong pair metadata", r)
			}
			for va := uint64(r.Address); va < uint64(r.Address)+r.Bytes; va += 4096 {
				page, b, ok := p.Driver.InspectBinding(c.ProcessID(), va)
				if !ok || seenVA[va] || seenPA[page.PAddr] || page.DeviceID != uint64(r.Producer) || page.PAddr/(4<<30) != uint64(r.Producer) || !page.Unified || b.Version != 1 || b.Allocation == 0 {
					t.Fatal("alias/route/identity", page, b)
				}
				seenVA[va], seenPA[page.PAddr] = true, true
			}
		}
	}
}
