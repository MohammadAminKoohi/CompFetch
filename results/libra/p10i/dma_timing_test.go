package p10i_test

import (
	"encoding/json"
	"fmt"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/benchmarks/heteromark/fir"
	"github.com/sarchlab/mgpusim/v3/kernels"
	"github.com/sarchlab/mgpusim/v3/protocol"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"github.com/sarchlab/mgpusim/v3/timing/cp"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Read-only timing probe, separate from matched application measurements.
// Establish CP-local gating versus the extra driver/network round trip.
func TestP10IOrdinaryDMANativeTiming(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	out := filepath.Dir(file)
	cwd, e := os.Getwd()
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Chdir(filepath.Join(out, "../../../mgpusim")); e != nil {
		t.Fatal(e)
	}
	defer os.Chdir(cwd)
	results := map[string]interface{}{}
	for _, ordered := range []bool{false, true} {
		p := runner.MakeR9NanoBuilder().WithNumGPU(4).WithLog2PageSize(12).Build()
		if ordered {
			if e := p.EnableDMAOrdering(); e != nil {
				t.Fatal(e)
			}
		}
		d := p.Driver
		c := d.Init()
		d.SelectGPU(c, 1)
		q := d.CreateCommandQueue(c)
		in := d.AllocateMemory(c, 4096)
		dest := d.AllocateMemory(c, 4096)
		filter := d.AllocateMemory(c, 64)
		hist := d.AllocateMemory(c, 64)
		data := make([]float32, 1024)
		for i := range data {
			data[i] = float32(i)
		}
		d.EnqueueMemCopyH2D(q, in, data)
		d.EnqueueMemCopyH2D(q, filter, []float32{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
		d.EnqueueMemCopyH2D(q, hist, make([]float32, 16))
		co := kernels.LoadProgram("benchmarks/heteromark/fir/kernels.hsaco", "FIR")
		if co == nil {
			t.Fatal("ISA")
		}
		args := fir.KernelArgs{Input: in, Output: dest, Filter: filter, History: hist, NumTaps: 1}
		d.EnqueueLaunchKernel(q, co, [3]uint32{1024, 1, 1}, [3]uint16{256, 1, 1}, &args)
		run := func() {
			d.TickLater(p.Engine.CurrentTime())
			if e := p.RunChecked(); e != nil {
				t.Fatal(e)
			}
			if q.NumCommand() != 0 {
				t.Fatal("pending command")
			}
		}
		run()
		begin := float64(p.Engine.CurrentTime()) * 1e9
		records := []map[string]interface{}{}
		reads := map[string]bool{}
		acked := 0
		var sourceFlush, firstRead float64
		attach := func(port sim.Port, scope string) {
			port.AcceptHook(&testHook{func(h sim.HookCtx) {
				if h.Pos != sim.HookPosPortMsgSend && h.Pos != sim.HookPosPortMsgRetrieve {
					return
				}
				msg, ok := h.Item.(sim.Msg)
				if !ok {
					return
				}
				kind := fmt.Sprintf("%T", msg)
				now := float64(p.Engine.CurrentTime()) * 1e9
				direction := "send"
				if h.Pos == sim.HookPosPortMsgRetrieve {
					direction = "retrieve"
				}
				if scope == "source_CP" && direction == "send" {
					if rsp, ok := msg.(*sim.GeneralRsp); ok {
						if _, ok := rsp.OriginalReq.(*protocol.FlushReq); ok {
							sourceFlush = now
						}
					}
				}
				if scope == "source_DMA_mem" {
					switch m := msg.(type) {
					case *mem.ReadReq:
						if direction == "send" {
							if firstRead == 0 {
								firstRead = now
							}
							reads[m.ID] = true
						}
					case *mem.DataReadyRsp:
						if direction == "retrieve" {
							if !reads[m.GetRspTo()] {
								t.Error("uncorrelated DMA physical response")
							}
							delete(reads, m.GetRspTo())
							acked++
						}
					}
				}
				var response string
				if rsp, ok := msg.(sim.Rsp); ok {
					response = rsp.GetRspTo()
				}
				records = append(records, map[string]interface{}{"scope": scope, "direction": direction, "type": kind, "time_after_kernel_ns": now - begin, "ID": msg.Meta().ID, "respond_to": response, "src": msg.Meta().Src.Name(), "dst": msg.Meta().Dst.Name()})
			}})
		}
		attach(d.GetPortByName("GPU"), "driver")
		attach(p.GPUs[0].CommandProcessor.ToDriver, "source_CP")
		attach(p.GPUs[0].CommandProcessor.DMAEngine, "source_DMA_CP")
		dma := p.GPUs[0].CommandProcessor.DMAEngine.Component().(*cp.DMAEngine)
		attach(dma.ToMem, "source_DMA_mem")
		got := make([]float32, 1024)
		d.EnqueueMemCopyD2H(q, got, dest)
		run()
		for i, v := range got {
			if v != data[i] {
				t.Fatal("actual output", ordered, i, v)
			}
		}
		if acked != 64 || len(reads) != 0 || sourceFlush == 0 || firstRead < sourceFlush {
			t.Fatal("native gate/complete data", ordered, acked, reads, sourceFlush, firstRead)
		}
		results[fmt.Sprint(ordered)] = map[string]interface{}{"correct": true, "physical_reads": acked, "physical_bytes": acked * 64, "source_flush_ack_after_kernel_ns": sourceFlush - begin, "first_read_after_kernel_ns": firstRead - begin, "end_after_kernel_ns": float64(p.Engine.CurrentTime())*1e9 - begin, "events": records}
	}
	b, e := json.MarshalIndent(results, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(out, "dma-native-timing.json"), append(b, '\n'), 0644); e != nil {
		t.Fatal(e)
	}
}
