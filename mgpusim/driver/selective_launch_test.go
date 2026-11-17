package driver

import (
	"fmt"
	"github.com/sarchlab/mgpusim/v3/kernels"
	"github.com/sarchlab/mgpusim/v3/protocol"
	"testing"
)

// Real driver/allocator/epoch admission; passive peers isolate command admission
// only. The original-ISA fixture separately checks execution and physical data.
func TestP10OPreparedLaunchDuringSelectiveEpoch(t *testing.T) {
	d, _ := restartBarrierFixtureGPUsInspect(t, 4, nil, false, true, false, true)
	c := d.contexts[0]
	q := d.CreateCommandQueue(c)
	cmd := &LaunchKernelCommand{ID: "prepared-B", Packet: &kernels.HsaKernelDispatchPacket{GridSizeX: 256, WorkgroupSizeX: 256}}
	q.Enqueue(cmd)
	before := len(d.requestsToSend)
	if !d.processNewCommand(1) || !q.IsRunning || len(cmd.Reqs) != 1 || len(d.requestsToSend) != before+1 {
		t.Fatal("prepared unrelated launch stranded behind selective epoch")
	}
	r, ok := cmd.Reqs[0].(*protocol.LaunchKernelReq)
	if !ok || r.PID != c.pid || r.Packet != cmd.Packet || r.PacketAddress != uint64(cmd.DPacket) || r.Dst != d.GPUs[q.GPUID-1] {
		t.Fatal("launch identity changed", r)
	}
	if d.processNewCommand(2) || len(cmd.Reqs) != 1 {
		t.Fatal("duplicate launch admission")
	}
}

func TestP10OSelectiveLaunchPreservesGlobalAndDMAOrdering(t *testing.T) {
	for _, selective := range []bool{false, true} {
		d, _ := restartBarrierFixtureGPUsInspect(t, 4, nil, false, true, false, selective)
		c := d.contexts[0]
		q := d.CreateCommandQueue(c)
		cmd := &LaunchKernelCommand{ID: "prepared-B", Packet: &kernels.HsaKernelDispatchPacket{GridSizeX: 256, WorkgroupSizeX: 256}}
		q.Enqueue(cmd)
		if selective {
			other := d.CreateCommandQueue(c)
			other.Enqueue(&MemCopyH2DCommand{ID: "backpressured-DMA"})
			other.IsRunning = true
		}
		if d.processNewCommand(1) || q.IsRunning || len(cmd.Reqs) != 0 {
			t.Fatal("global control or incomplete DMA bypassed")
		}
	}
}

func TestP10OSelectiveLaunchFailsClosed(t *testing.T) {
	for _, reason := range []string{"native_failure", "wrong_epoch", "new_H2D", "new_D2H", "accepted_D2H"} {
		t.Run(reason, func(t *testing.T) {
			d, _ := restartBarrierFixtureGPUsInspect(t, 4, nil, false, true, false, true)
			c := d.contexts[0]
			q := d.CreateCommandQueue(c)
			cmd := &LaunchKernelCommand{ID: "prepared-B", Packet: &kernels.HsaKernelDispatchPacket{GridSizeX: 256, WorkgroupSizeX: 256}}
			switch reason {
			case "native_failure":
				d.MigrationError = fmt.Errorf("controlled unrecovered failure")
			case "wrong_epoch":
				d.epochState.token.Allocation++
			case "new_H2D":
				q.Enqueue(&MemCopyH2DCommand{ID: "not-prepared"})
			case "new_D2H":
				q.Enqueue(&MemCopyD2HCommand{ID: "not-prepared"})
			case "accepted_D2H":
				other := d.CreateCommandQueue(d.Init())
				other.Enqueue(&MemCopyD2HCommand{ID: "waiting-for-real-response"})
				other.IsRunning = true
			}
			q.Enqueue(cmd)
			n := len(d.requestsToSend)
			if d.processNewCommand(1) || q.IsRunning || len(cmd.Reqs) != 0 || len(d.requestsToSend) != n {
				t.Fatal("invalid native/DMA state admitted work", reason)
			}
		})
	}
}
