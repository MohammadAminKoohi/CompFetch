package tlb

import (
	"testing"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

func TestFragmentBatch16PageFlushSingleACK(t *testing.T) {
	e := sim.NewSerialEngine()
	x := MakeBuilder().WithEngine(e).WithNumSets(4).WithNumWays(16).WithNumMSHREntry(4).Build("BatchFlushTLB")
	control := sim.NewLimitNumMsgPort(nil, 8, "TLBControl")
	link := sim.NewDirectConnection("BatchTLBCtrl", e, sim.GHz)
	link.PlugIn(control, 16)
	link.PlugIn(x.controlPort, 16)

	const fragBase = uint64(0x20000)
	const unrelatedVA = uint64(0x30000)
	vaddrs := make([]uint64, 16)
	pt := vm.NewPageTable(12)
	for i := range vaddrs {
		va := fragBase + uint64(i)*4096
		vaddrs[i] = va
		page := vm.Page{PID: 7, VAddr: va, PAddr: 0x100000 + uint64(i)*4096, DeviceID: 1, PageSize: 4096, Valid: true, Unified: true}
		pt.Insert(page)
		set := x.Sets[x.vAddrToSetID(va)]
		way, ok := set.Evict()
		if !ok {
			t.Fatal("evict failed")
		}
		set.Update(way, page)
	}
	// Insert an unrelated page in the next 64 KiB fragment.
	unrelated := vm.Page{PID: 7, VAddr: unrelatedVA, PAddr: 0x500000, DeviceID: 1, PageSize: 4096, Valid: true, Unified: true}
	pt.Insert(unrelated)
	uSet := x.Sets[x.vAddrToSetID(unrelatedVA)]
	uWay, ok := uSet.Evict()
	if !ok {
		t.Fatal("unrelated evict failed")
	}
	uSet.Update(uWay, unrelated)

	var err error
	x.Epochs, err = vm.NewMigrationEpochs(pt, vm.DefaultConcurrentMigrationConfig(4))
	if err != nil {
		t.Fatal(err)
	}
	tok, err := x.Epochs.BeginBatch(7, vaddrs, 3, "batch-tlb-16", []uint64{1, 3}, float64(e.CurrentTime()))
	if err != nil {
		t.Fatal(err)
	}

	// Reject a flush with mismatched page list.
	badReq := FlushReqBuilder{}.WithPID(7).WithVAddrs(vaddrs[:15]).WithSrc(control).WithDst(x.controlPort).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
	badReq.Correlate = true
	badReq.PageScope = &tok
	if control.Send(badReq) != nil {
		t.Fatal("send badReq")
	}
	if err := e.Run(); err != nil {
		t.Fatal(err)
	}
	badRsp := control.Retrieve(e.CurrentTime()).(*FlushRsp)
	if badRsp.Failure == "" {
		t.Fatal("expected failure for incomplete batch flush")
	}

	// Flush all 16 pages in a single FlushReq/FlushRsp epoch.
	req := FlushReqBuilder{}.WithPID(7).WithVAddrs(vaddrs).WithSrc(control).WithDst(x.controlPort).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
	req.Correlate = true
	req.PageScope = &tok
	if control.Send(req) != nil {
		t.Fatal("send req")
	}
	if err := e.Run(); err != nil {
		t.Fatal(err)
	}
	rsp := control.Retrieve(e.CurrentTime()).(*FlushRsp)
	if rsp.Failure != "" || rsp.RespondTo != req.ID || rsp.PageScope == nil || *rsp.PageScope != tok {
		t.Fatalf("unexpected batch flush rsp: %+v", rsp)
	}
	// All 16 pages invalidated.
	for _, va := range vaddrs {
		set := x.Sets[x.vAddrToSetID(va)]
		if _, p, found := set.Lookup(7, va); found && p.Valid {
			t.Fatalf("page %#x remained valid after 16-page batch flush", va)
		}
	}
	// Unrelated page remains valid and TLB is NOT paused.
	if x.isPaused {
		t.Fatal("TLB paused by selective batch flush")
	}
	if _, p, found := uSet.Lookup(7, unrelatedVA); !found || !p.Valid {
		t.Fatal("unrelated page invalidated by batch flush")
	}
}
