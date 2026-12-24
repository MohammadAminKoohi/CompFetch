package main

import (
	"os"
	"testing"

	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/protocol"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

// The same first original producer kernel from each independent pair. Both
// outputs are copied only after the round's kernels have completed: D2H may
// flush all GPUs and must never race another live kernel.
func TestP10HIndependentPairAdmission(t *testing.T)   { testIndependentPairAdmission(t, false) }
func TestP10IPairedAdmissionDMAOrdering(t *testing.T) { testIndependentPairAdmission(t, true) }
func testIndependentPairAdmission(t *testing.T, ordered bool) {
	cwd, e := os.Getwd()
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Chdir("../.."); e != nil {
		t.Fatal(e)
	}
	defer os.Chdir(cwd)
	p := runner.MakeR9NanoBuilder().WithNumGPU(4).WithLog2PageSize(12).Build()
	if ordered {
		if e := p.EnableDMAOrdering(); e != nil {
			t.Fatal(e)
		}
	}
	d := p.Driver
	c := d.Init()
	input := make([]float32, 32768)
	for i := range input {
		input[i] = float32(i%127 - 63)
	}
	plan := prepareSharedFour(d, c, input, false, 4, false)
	m := watch(p, c.ProcessID())
	flushes := map[string]bool{}
	d.GetPortByName("GPU").AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosPortMsgSend {
			switch q := h.Item.(type) {
			case *protocol.FlushReq:
				flushes[q.ID] = true
			case *protocol.LaunchKernelReq:
				if len(flushes) > 0 {
					t.Errorf("kernel admitted with %d ordinary global flushes outstanding", len(flushes))
				}
			}
		}
		if h.Pos == sim.HookPosPortMsgRetrieve {
			if q, ok := h.Item.(*sim.GeneralRsp); ok {
				delete(flushes, q.GetRspTo())
			}
		}
	}})
	services := attachMemoryProfile(p, true)
	run := func() {
		d.TickLater(p.Engine.CurrentTime())
		if e := p.RunChecked(); e != nil {
			t.Fatal(e)
		}
	}
	run()
	// Existing kernels conservatively dirty all Context buffers. Exercise the
	// real warm argument-upload path before concurrent admission too.
	for _, cmd := range plan.Parked[1] {
		plan.Queues[0].Enqueue(cmd)
	}
	run()
	// Trim only the test's command selection, not kernel arguments/computation.
	half := len(plan.Parked) / 2
	selected := sharedCommands{Queues: plan.Queues, Parked: [][]driver.Command{plan.Parked[0], plan.Parked[half]}, GPU: []int{plan.GPU[0], plan.GPU[half]}, Phase: []string{plan.Phase[0], plan.Phase[half]}, Offset: []int{0, 0}, Regions: plan.Regions}
	for _, round := range pairRounds(selected) {
		runPairRound(selected, round, run)
		for _, i := range round {
			values := make([]float32, 1024)
			d.EnqueueMemCopyD2H(plan.Queues[selected.GPU[i]-1], values, plan.Output[[]int{0, half}[i]])
			run()
			for j, v := range values {
				if v != input[j] {
					t.Fatalf("GPU %d output %d: %v", selected.GPU[i], j, v)
				}
			}
		}
	}
	warm := make([]float32, 1024)
	d.EnqueueMemCopyD2H(plan.Queues[0], warm, plan.Output[1])
	run()
	for i, v := range warm {
		if v != input[1024+i] {
			t.Fatal("warm output", i, v)
		}
	}
	if len(m.Kernels) != 3 {
		t.Fatal("missing genuine kernels", m.Kernels)
	}
	a, b := m.Kernels[1], m.Kernels[2]
	if a.GPU == b.GPU || a.BeginNS >= b.EndNS || b.BeginNS >= a.EndNS {
		t.Fatalf("independent original kernels unnecessarily serialized: %+v %+v", a, b)
	}
	for id, q := range m.Requests {
		if q.Completions != 1 {
			t.Fatal("request completion", id, q)
		}
	}
	for name, s := range services {
		if len(s.Pending) != 0 {
			t.Fatal("unfinished physical profile", name, s.Pending)
		}
	}
}
