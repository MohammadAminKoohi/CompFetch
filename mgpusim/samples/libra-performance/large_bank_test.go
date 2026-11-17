package main

import (
	"fmt"
	"os"
	"testing"

	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

func TestP10OLargeOwnerRecordingHistory(t *testing.T) {
	c, err := ppc.New(bankPPCRecordingConfig(65536))
	if err != nil {
		t.Fatal(err)
	}
	gpu := 1
	for i := uint64(1); i <= 100001; i++ {
		err = c.RecordOwner(ppc.Ownership{Page: ppc.PageKey{PID: 1, VPN: 1}, Owner: &gpu, Cause: mmp.Cause{ID: fmt.Sprintf("controlled-record-%d", i), Sequence: i}, Evidence: "controlled_host_budget_not_native_evidence"})
		if err != nil {
			t.Fatalf("accepted ordered ownership event%d rejected: %v", i, err)
		}
	}
	s := c.SnapshotStats()
	if s.Proposals != 0 || s.Evaluations != 0 || s.Pending != 0 {
		t.Fatal("history budget created policy actions", s)
	}
}

// The single smaller P10O candidate, declared before any policy execution.
func TestP10OLargeBankColdContract(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)
	const n = 65536
	input := make([]float32, n)
	for i := range input {
		input[i] = float32(i)
	}
	p := runner.MakeR9NanoBuilder().WithNumGPU(4).WithLog2PageSize(12).Build()
	c := p.Driver.Init()
	plan := prepareFilterBank(p.Driver, c, input, 2)
	if len(plan.Parked) != 12 || len(plan.Regions) != 4 {
		t.Fatal("changed application")
	}
	seen := map[uint64]bool{}
	for i, region := range plan.Regions {
		if region.Bytes != n*4 || region.Producer != i+1 || len(region.Consumers) != 2 {
			t.Fatal("placement")
		}
		for va := uint64(region.Address); va < uint64(region.Address)+region.Bytes; va += 4096 {
			page, b, ok := p.Driver.InspectBinding(c.ProcessID(), va)
			if !ok || !page.Unified || page.DeviceID != uint64(i+1) || page.PAddr/(4<<30) != uint64(i+1) || b.Allocation == 0 || b.Version != 1 || seen[page.PAddr] {
				t.Fatal("native binding", page, b)
			}
			seen[page.PAddr] = true
		}
	}
	for i, cmds := range plan.Parked {
		if len(cmds) != 1 {
			t.Fatal("warm preparation")
		}
		k, ok := cmds[0].(*driver.LaunchKernelCommand)
		if !ok || k.Packet.GridSizeX != n || k.Packet.WorkgroupSizeX != 256 || plan.GPU[i] != i%4+1 {
			t.Fatal("useful kernel work")
		}
	}
	if len(seen) != 256 {
		t.Fatal("shared page count")
	}
}
