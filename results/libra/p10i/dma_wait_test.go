package p10i_test

import (
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/benchmarks/heteromark/fir"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/kernels"
	"github.com/sarchlab/mgpusim/v3/protocol"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

// Real native queues and bytes, not performance measurements. An independent
// host DMA is queued behind TWO concurrently admitted GPU producers. It must
// wait on actual completion, join dirty-write ACKs, and then execute normally.
func TestP10IDMAWaitsForBothLiveProducers(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	cwd, e := os.Getwd()
	if e != nil {
		t.Fatal(e)
	}
	if e := os.Chdir(filepath.Join(filepath.Dir(file), "../../../mgpusim")); e != nil {
		t.Fatal(e)
	}
	defer os.Chdir(cwd)

	p := runner.MakeR9NanoBuilder().WithNumGPU(4).WithLog2PageSize(12).Build()
	if e := p.EnableDMAOrdering(); e != nil {
		t.Fatal(e)
	}
	d := p.Driver
	c := d.Init()
	co := kernels.LoadProgram("benchmarks/heteromark/fir/kernels.hsaco", "FIR")
	if co == nil {
		t.Fatal("original ISA")
	}
	var queues []*driver.CommandQueue
	var launches []*driver.LaunchKernelCommand
	var outputs []driver.Ptr
	for _, gpu := range []int{1, 3} {
		d.SelectGPU(c, gpu)
		q := d.CreateCommandQueue(c)
		queues = append(queues, q)
		in := d.AllocateMemory(c, 4096)
		out := d.AllocateMemory(c, 4096)
		filter := d.AllocateMemory(c, 64)
		history := d.AllocateMemory(c, 64)
		outputs = append(outputs, out)
		data := make([]float32, 1024)
		for i := range data {
			data[i] = float32(i + gpu)
		}
		d.EnqueueMemCopyH2D(q, in, data)
		d.EnqueueMemCopyH2D(q, filter, []float32{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
		d.EnqueueMemCopyH2D(q, history, make([]float32, 16))
		args := fir.KernelArgs{Input: in, Output: out, Filter: filter, History: history, NumTaps: 1}
		d.EnqueueLaunchKernel(q, co, [3]uint32{1024, 1, 1}, [3]uint16{256, 1, 1}, &args)
		// Park only the final original kernel; all of its actual preparation DMAs
		// execute first, exactly as P10H's safe paired admission requires.
		var prep []driver.Command
		for q.NumCommand() > 0 {
			cmd := q.Dequeue()
			if k, ok := cmd.(*driver.LaunchKernelCommand); ok {
				launches = append(launches, k)
			} else {
				prep = append(prep, cmd)
			}
		}
		for _, cmd := range prep {
			q.Enqueue(cmd)
		}
	}
	d.SelectGPU(c, 4)
	hostQ := d.CreateCommandQueue(c)
	buf := d.AllocateMemory(c, 65536)
	run := func() {
		d.TickLater(p.Engine.CurrentTime())
		if e := p.RunChecked(); e != nil {
			t.Fatal(e)
		}
	}
	run()
	active := map[string]bool{}
	maxActive := 0
	flush := map[string]sim.Port{}
	ackCount := 0
	queuedDMA := false
	d.GetPortByName("GPU").AcceptHook(&testHook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosPortMsgSend {
			switch q := h.Item.(type) {
			case *protocol.LaunchKernelReq:
				active[q.ID] = true
				if len(active) > maxActive {
					maxActive = len(active)
				}
			case *protocol.FlushReq:
				if len(active) != 0 {
					t.Error("ordinary global flush while a GPU producer remains", len(active))
				}
				flush[q.ID] = q.Dst
			}
		}
		if h.Pos == sim.HookPosPortMsgRetrieve {
			switch q := h.Item.(type) {
			case *protocol.LaunchKernelRsp:
				delete(active, q.RspTo)
			case *sim.GeneralRsp:
				if source, ok := flush[q.GetRspTo()]; ok {
					if source != q.Src {
						t.Error("flush ACK source")
					}
					delete(flush, q.GetRspTo())
					ackCount++
				}
			}
		}
	}})
	// Inspect actual native DMA queues read-only. This test never schedules an
	// artificial delayed ACK or declares a request complete to remove backpressure.
	p.Engine.AcceptHook(&testHook{func(h sim.HookCtx) {
		if h.Pos != sim.HookPosAfterEvent {
			return
		}
		for _, g := range p.GPUs {
			v := reflect.ValueOf(g.CommandProcessor.DMAEngine.Component()).Elem()
			if v.FieldByName("pendingReqs").Len() > 0 || v.FieldByName("toSendToMem").Len() > 0 {
				queuedDMA = true
			}
		}
	}})
	for i, q := range queues {
		q.Enqueue(launches[i])
	}
	data := make([]byte, 65536)
	for i := range data {
		data[i] = byte(i % 251)
	}
	d.EnqueueMemCopyH2D(hostQ, buf, data)
	run()
	got := make([]byte, len(data))
	d.EnqueueMemCopyD2H(hostQ, got, buf)
	run()
	for i, b := range got {
		if b != data[i] {
			t.Fatal("backpressured DMA data", i, b)
		}
	}
	for i, q := range queues {
		result := make([]float32, 1024)
		d.EnqueueMemCopyD2H(q, result, outputs[i])
		run()
		gpu := 1 + 2*i
		for j, b := range result {
			if b != float32(j+gpu) {
				t.Fatal("dirty GPU output lost", gpu, j, b)
			}
		}
	}
	stats := d.DMAOrderingStats()
	if maxActive != 2 || len(active) != 0 || len(flush) != 0 || ackCount != 4 || stats.FlushGroups != 1 || stats.Deferred == 0 || !queuedDMA {
		t.Fatal("missing real two-producer wait/ACK/backpressure proof", maxActive, active, flush, ackCount, queuedDMA, stats)
	}
	t.Logf("two live producers; deferred=%d; real flush ACKs=%d; native DMA queue backlog=%v; host/GPU bytes correct", stats.Deferred, ackCount, queuedDMA)
}

type testHook struct{ f func(sim.HookCtx) }

func (h *testHook) Func(c sim.HookCtx) { h.f(c) }
