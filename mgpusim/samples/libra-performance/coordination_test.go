package main

import (
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"os"
	"testing"
)

func TestP9GSharedCoordinationPlan(t *testing.T) {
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
	p := runner.MakeR9NanoBuilder().WithNumGPU(4).WithLog2PageSize(12).Build()
	c := p.Driver.Init()
	plan := prepareSharedCoordination(p.Driver, c, make([]float32, 32768))
	if len(plan.Regions) != 1 || len(plan.Queues) != 4 || len(plan.Parked) != 800 {
		t.Fatal("missing actual kernels", len(plan.Parked))
	}
	counts := map[int]int{}
	shared := map[int]int{}
	for i, g := range plan.GPU {
		counts[g]++
		if plan.Phase[i] == "shared_consumer" {
			shared[g]++
		}
	}
	if counts[1] != 32 || shared[1] != 0 {
		t.Fatal(counts, shared)
	}
	for g := 2; g <= 4; g++ {
		if counts[g] != 256 || shared[g] != 128 {
			t.Fatal(counts, shared)
		}
	}
	// Original page owner, allocation birth, version and independent physical frames.
	r := plan.Regions[0]
	seen := map[uint64]bool{}
	for va := uint64(r.Address); va < uint64(r.Address)+r.Bytes; va += 4096 {
		page, b, ok := p.Driver.InspectBinding(c.ProcessID(), va)
		if !ok || page.DeviceID != 1 || !page.Unified || b.Version != 1 || b.Allocation == 0 || seen[page.PAddr] {
			t.Fatal(page, b)
		}
		seen[page.PAddr] = true
	}
	// First fan-out phase is page-major, with the SAME logical page on all consumers.
	for i := 416; i < 800; i++ {
		if plan.GPU[i] != 2+(i-416)%3 || plan.Offset[i] != ((i-416)/3%32)*1024 || plan.Phase[i] != "shared_consumer" {
			t.Fatal("changed fixed order", i)
		}
	}
}

func TestP9JChangingPhasePlan(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(cwd)
	p := runner.MakeR9NanoBuilder().WithNumGPU(4).WithLog2PageSize(12).Build()
	c := p.Driver.Init()
	plan := prepareSharedCoordination(p.Driver, c, make([]float32, 32768), true)
	if len(plan.Parked) != 800 || len(plan.Regions) != 1 || len(plan.Queues) != 4 {
		t.Fatal("useful computation changed")
	}
	for i := 416; i < 800; i++ {
		if plan.GPU[i] != 2+(i-416)/128 || plan.Offset[i] != (i-416)%32*1024 || plan.Phase[i] != "changing_consumer" {
			t.Fatal("wrong fixed requester phase", i)
		}
	}
}
