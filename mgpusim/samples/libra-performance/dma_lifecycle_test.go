package main

import (
	"os"
	"testing"

	"github.com/sarchlab/akita/v3/sim"

	"github.com/sarchlab/mgpusim/v3/benchmarks/heteromark/fir"
	"github.com/sarchlab/mgpusim/v3/kernels"
	"github.com/sarchlab/mgpusim/v3/protocol"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

// Failing-first native reproducer: the second host read follows a completed
// all-GPU flush and DMA, with no intervening GPU access. It needs no new flush.
// The FIRST read must still flush real dirty producer data and return its bytes.
func TestP10IRepeatedHostReadAfterCompletedFlush(t *testing.T) {
	cwd, e := os.Getwd()
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Chdir("../.."); e != nil {
		t.Fatal(e)
	}
	defer os.Chdir(cwd)
	p := runner.MakeR9NanoBuilder().WithNumGPU(4).WithLog2PageSize(12).Build()
	if e := p.EnableDMAOrdering(); e != nil {
		t.Fatal(e)
	}
	d := p.Driver
	c := d.Init()
	input := make([]float32, 32768)
	for i := range input {
		input[i] = float32(i%127 - 63)
	}
	plan := prepareSharedFour(d, c, input, false, 4, false)
	flushes, acks := 0, 0
	pending := map[string]sim.Port{}
	d.GetPortByName("GPU").AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosPortMsgSend {
			if q, ok := h.Item.(*protocol.FlushReq); ok {
				flushes++
				pending[q.ID] = q.Dst
			}
		}
		if h.Pos == sim.HookPosPortMsgRetrieve {
			if q, ok := h.Item.(*sim.GeneralRsp); ok {
				if src, known := pending[q.GetRspTo()]; known {
					if src != q.Src {
						t.Error("wrong-source native flush ACK")
					}
					delete(pending, q.GetRspTo())
					acks++
				}
			}
		}
	}})
	run := func() {
		d.TickLater(p.Engine.CurrentTime())
		if e := p.RunChecked(); e != nil {
			for _, g := range p.GPUs {
				for _, c := range g.CUs {
					if q, ok := c.(interface{ DMAProducerBlocker() string }); ok && q.DMAProducerBlocker() != "" {
						t.Log(c.Name(), q.DMAProducerBlocker())
					}
				}
			}
			t.Fatalf("%v at %g ns stats=%+v", e, float64(p.Engine.CurrentTime())*1e9, d.DMAOrderingStats())
		}
	}
	run()
	for _, cmd := range plan.Parked[0] {
		plan.Queues[0].Enqueue(cmd)
	}
	run()
	for pass := 0; pass < 2; pass++ {
		before := flushes
		v := make([]float32, 1024)
		d.EnqueueMemCopyD2H(plan.Queues[0], v, plan.Output[0])
		run()
		for i, x := range v {
			if x != input[i] {
				t.Fatalf("host read %d index %d got %v want %v", pass, i, x, input[i])
			}
		}
		if pass == 0 && flushes-before != 4 {
			t.Fatal("first dirty read omitted required four-GPU flush", flushes-before)
		}
		if pass == 1 && flushes != before {
			t.Fatalf("completed flush followed by no GPU producer still generated %d redundant flushes", flushes-before)
		}
		if len(pending) != 0 || flushes != acks {
			t.Fatal("unacknowledged native flush", pending, flushes, acks)
		}
	}
	// Ordinary cache flushes do not invalidate old TLB mappings. The original
	// conservative hot-free guard must survive DMA cache-clean certification.
	if e := d.FreeMemory(c, plan.Shared); e == nil {
		t.Fatal("ordinary DMA certificate incorrectly authorized hot allocation free with resident TLB mappings")
	}

	// Host overwrite must remain visible to a later original ISA kernel, even
	// when previous GPU reads left clean resident cache lines.
	d.SelectGPU(c, 2)
	q := plan.Queues[1]
	filter := d.AllocateMemory(c, 64)
	history := d.AllocateMemory(c, 64)
	output := d.AllocateMemory(c, 4096)
	d.EnqueueMemCopyH2D(q, filter, []float32{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	d.EnqueueMemCopyH2D(q, history, make([]float32, 16))
	run()
	co := kernels.LoadProgram("benchmarks/heteromark/fir/kernels.hsaco", "FIR")
	for pass := 0; pass < 2; pass++ {
		values := make([]float32, 1024)
		for i := range values {
			values[i] = float32(i + pass*100)
		}
		d.EnqueueMemCopyH2D(q, plan.Shared, values)
		run()
		args := fir.KernelArgs{Input: plan.Shared, Output: output, Filter: filter, History: history, NumTaps: 1}
		d.EnqueueLaunchKernel(q, co, [3]uint32{1024, 1, 1}, [3]uint16{256, 1, 1}, &args)
		run()
		got := make([]float32, 1024)
		d.EnqueueMemCopyD2H(q, got, output)
		run()
		for i, v := range got {
			if v != values[i] {
				t.Fatal("stale host overwrite or missing dirty flush", pass, i, v, values[i])
			}
		}
	}
	// A completed global certificate covers CURRENT allocations, never an old
	// birth receipt. FreeMemory also retains its native PID/pending guards.
	d.SelectGPU(c, 1)
	tmp := d.AllocateMemory(c, 4096)
	_, old, ok := d.InspectBinding(c.ProcessID(), uint64(tmp))
	if !ok {
		t.Fatal("birth")
	}
	if e := d.FreeMemory(c, tmp); e != nil {
		t.Fatal(e)
	}
	next := d.AllocateMemory(c, 4096)
	_, birth, ok := d.InspectBinding(c.ProcessID(), uint64(next))
	if !ok || birth.Allocation == old.Allocation {
		t.Fatal("allocation birth reused")
	}
	qnew := d.CreateCommandQueue(c)
	want := []float32{7, 11, 19, 23}
	d.EnqueueMemCopyH2D(qnew, next, want)
	run()
	got := make([]float32, 4)
	d.EnqueueMemCopyD2H(qnew, got, next)
	run()
	for i, v := range got {
		if v != want[i] {
			t.Fatal("new birth bytes", got)
		}
	}
}
