// An opt-in observer around the unchanged Phase 0/1 FIR workload and platform.
// It implements no LIBRA policy and does not replace the ordinary FIR sample.
package main

import (
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/akita/v3/tracing"
	"github.com/sarchlab/mgpusim/v3/benchmarks/heteromark/fir"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

type eventRecord struct {
	NS            float64
	Handler, Type string
	Secondary     bool
}
type portRecord struct {
	NS                               float64
	Port, Action, Type, ID, Src, Dst string
}
type observer struct {
	sync.Mutex
	engine    sim.Engine
	tasks     map[string]tracing.Task
	completed []tracing.Task
	events    []eventRecord
	ports     []portRecord
}

func (o *observer) StartTask(t tracing.Task) {
	o.Lock()
	defer o.Unlock()
	t.StartTime = o.engine.CurrentTime()
	o.tasks[t.ID] = t
}
func (o *observer) StepTask(tracing.Task) {}
func (o *observer) EndTask(t tracing.Task) {
	o.Lock()
	defer o.Unlock()
	if old, ok := o.tasks[t.ID]; ok {
		old.EndTime = o.engine.CurrentTime()
		o.completed = append(o.completed, old)
		delete(o.tasks, t.ID)
	}
}
func (o *observer) Func(h sim.HookCtx) {
	o.Lock()
	defer o.Unlock()
	if h.Pos == sim.HookPosBeforeEvent {
		e := h.Item.(sim.Event)
		handler := fmt.Sprintf("%T", e.Handler())
		if n, ok := e.Handler().(sim.Named); ok {
			handler = n.Name()
		}
		o.events = append(o.events, eventRecord{float64(e.Time()) * 1e9, handler, fmt.Sprintf("%T", e), e.IsSecondary()})
		return
	}
	if h.Pos != sim.HookPosPortMsgSend && h.Pos != sim.HookPosPortMsgRetrieve {
		return
	}
	m := h.Item.(sim.Msg)
	action := "send"
	if h.Pos == sim.HookPosPortMsgRetrieve {
		action = "retrieve"
	}
	o.ports = append(o.ports, portRecord{float64(o.engine.CurrentTime()) * 1e9, h.Domain.(sim.Port).Name(), action, fmt.Sprintf("%T", m), m.Meta().ID, m.Meta().Src.Name(), m.Meta().Dst.Name()})
}
func main() {
	n := flag.Int("num-gpus", 2, "Physical GPU count, IDs 1..N")
	l := flag.Int("length", 1024, "FIR input length")
	bits := flag.Uint64("page-bits", 12, "Physical page exponent")
	out := flag.String("observe", "", "Optional observation output directory; empty disables hooks")
	flag.Parse()
	if *n < 1 || *l < 1 || *l%*n != 0 || *bits != 12 {
		log.Fatal("require positive divisible FIR dimensions and Phase 2 page-bits=12")
	}
	p := runner.MakeR9NanoBuilder().WithNumGPU(*n).WithLog2PageSize(*bits).Build()
	o := &observer{engine: p.Engine, tasks: map[string]tracing.Task{}}
	if *out != "" {
		tracing.CollectTrace(p.Driver, o)
		p.Engine.AcceptHook(o)
		p.Driver.GetPortByName("GPU").AcceptHook(o)
		for _, g := range p.GPUs {
			g.CommandProcessor.ToDriver.AcceptHook(o)
		}
	}
	b := fir.NewBenchmark(p.Driver)
	b.Length = *l
	ids := make([]int, *n)
	for i := range ids {
		ids[i] = i + 1
	}
	b.SelectGPU(ids)
	p.Driver.Run()
	b.Run()
	work := p.Engine.CurrentTime()
	b.Verify()
	end := p.Engine.CurrentTime()
	p.Driver.Terminate()
	p.Engine.Finished()
	fmt.Printf("mode=timing engine=serial gpu_ids=%v length=%d page_bytes=%d\n", ids, *l, uint64(1)<<*bits)
	fmt.Printf("workload_end_seconds=%.12f\nverification_copy_interval_seconds=%.12f\nfinal_simulated_seconds=%.12f\n", work, end-work, end)
	if *out == "" {
		return
	}
	// Drain after recording the identical benchmark ROI boundaries, solely to
	// safely serialize observations after the asynchronous driver terminates.
	if err := p.Engine.Run(); err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(*out, 0755); err != nil {
		log.Fatal(err)
	}
	o.Lock()
	defer o.Unlock()
	report := map[string]interface{}{"page_bytes": 4096, "gpu_ids": ids, "length": *l, "workload_end_ns": float64(work) * 1e9, "verification_ns": float64(end-work) * 1e9, "final_ns": float64(end) * 1e9, "post_roi_quiescent_ns": float64(p.Engine.CurrentTime()) * 1e9, "tasks": o.completed, "ports": o.ports, "event_count": len(o.events), "uncompleted_tasks": o.tasks}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(*out, "fir.json"), append(data, '\n'), 0644); err != nil {
		log.Fatal(err)
	}
	f, err := os.Create(filepath.Join(*out, "events.jsonl.gz"))
	if err != nil {
		log.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	enc := json.NewEncoder(gz)
	for _, e := range o.events {
		if err = enc.Encode(e); err != nil {
			log.Fatal(err)
		}
	}
	if err = gz.Close(); err != nil {
		log.Fatal(err)
	}
	if err = f.Close(); err != nil {
		log.Fatal(err)
	}
}
