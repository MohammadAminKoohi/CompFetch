// Small real workloads with optional, default-off Phase 3 observation.
package main

import (
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/benchmarks/amdappsdk/matrixtranspose"
	"github.com/sarchlab/mgpusim/v3/benchmarks/heteromark/fir"
	"github.com/sarchlab/mgpusim/v3/benchmarks/shoc/bfs"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

type benchmark interface {
	Run()
	Verify()
	SelectGPU([]int)
}
type events struct {
	engine sim.Engine
	enc    *json.Encoder
	count  uint64
	err    error
}

func (e *events) Func(h sim.HookCtx) {
	if h.Pos != sim.HookPosBeforeEvent {
		return
	}
	evt := h.Item.(sim.Event)
	name := fmt.Sprintf("%T", evt.Handler())
	if n, ok := evt.Handler().(sim.Named); ok {
		name = n.Name()
	}
	e.count++
	if e.err == nil && e.enc != nil {
		e.err = e.enc.Encode(map[string]interface{}{"sim_time_s": float64(evt.Time()), "handler": name, "event_type": fmt.Sprintf("%T", evt), "secondary": evt.IsSecondary()})
	}
}
func main() {
	bench := flag.String("benchmark", "fir", "fir, transpose, bfs")
	size := flag.Int("size", 1024, "FIR length, transpose width, or BFS nodes")
	gpus := flag.Int("num-gpus", 2, "Actual GPU IDs 1..N; BFS requires 1")
	graph := flag.String("graph", "", "BFS graph file, required for reproducibility")
	enable := flag.Bool("trace", false, "Enable bounded Phase 3 trace")
	max := flag.Uint64("max-records", 200000, "Maximum recorded events")
	links := flag.Uint64("max-links", 1000000, "Maximum ancestry entries")
	engineEvents := flag.Bool("engine-events", false, "Record engine event order for repeatability")
	out := flag.String("out", "", "New output directory, required")
	flag.Parse()
	if *out == "" || *size < 1 || *gpus < 1 {
		log.Fatal("require output directory and positive dimensions")
	}
	if _, err := os.Stat(*out); !os.IsNotExist(err) {
		log.Fatal("output already exists or cannot be inspected")
	}
	if err := os.MkdirAll(*out, 0755); err != nil {
		log.Fatal(err)
	}
	p := runner.MakeR9NanoBuilder().WithNumGPU(*gpus).WithLog2PageSize(12).Build()
	var traceFile *os.File
	var err error
	if *enable {
		traceFile, err = os.Create(filepath.Join(*out, "trace.jsonl"))
		if err != nil {
			log.Fatal(err)
		}
	}
	c, err := lt.Attach(p, lt.Config{Enabled: *enable, MaxRecords: *max, MaxLinks: *links, Writer: traceFile})
	if err != nil {
		log.Fatal(err)
	}
	var eventFile *os.File
	var gz *gzip.Writer
	var observer *events
	if *engineEvents {
		eventFile, err = os.Create(filepath.Join(*out, "engine-events.jsonl.gz"))
		if err != nil {
			log.Fatal(err)
		}
		gz = gzip.NewWriter(eventFile)
		observer = &events{engine: p.Engine, enc: json.NewEncoder(gz)}
		p.Engine.AcceptHook(observer)
	}
	var b benchmark
	switch *bench {
	case "fir":
		if *size%*gpus != 0 {
			log.Fatal("FIR length must divide across GPUs")
		}
		x := fir.NewBenchmark(p.Driver)
		x.Length = *size
		b = x
	case "transpose":
		if *size%(64**gpus) != 0 {
			log.Fatal("transpose width must be divisible by 64*GPUs")
		}
		x := matrixtranspose.NewBenchmark(p.Driver)
		x.Width = *size
		b = x
	case "bfs":
		if *gpus != 1 || *graph == "" {
			log.Fatal("BFS requires one GPU and explicit graph")
		}
		x := bfs.NewBenchmark(p.Driver)
		x.Path = *graph
		x.NumNode = *size
		x.MaxDepth = *size
		b = x
	default:
		log.Fatal("unknown benchmark")
	}
	ids := make([]int, *gpus)
	for i := range ids {
		ids[i] = i + 1
	}
	b.SelectGPU(ids)
	started := time.Now()
	p.Driver.Run()
	b.Run()
	work := p.Engine.CurrentTime()
	b.Verify()
	end := p.Engine.CurrentTime()
	p.Driver.Terminate()
	p.Engine.Finished()
	if err = p.Engine.Run(); err != nil {
		log.Fatal(err)
	}
	wall := time.Since(started).Seconds()
	summary, collectErr := c.Finish()
	var parseErr error
	if traceFile != nil {
		if err = traceFile.Close(); err != nil {
			log.Fatal(err)
		}
		file, e := os.Open(filepath.Join(*out, "trace.jsonl"))
		if e != nil {
			log.Fatal(e)
		}
		parseErr = lt.Read(file, nil)
		file.Close()
		if parseErr != nil {
			summary.Complete = false
			summary.Truncated = true
			if summary.Reason == "" {
				summary.Reason = "trace validation failed"
			}
		}
	}
	if observer != nil {
		if observer.err != nil {
			log.Fatal(observer.err)
		}
		if err = gz.Close(); err != nil {
			log.Fatal(err)
		}
		eventFile.Close()
	}
	report := map[string]interface{}{"benchmark": *bench, "size": *size, "gpu_ids": ids, "graph": *graph, "page_bytes": 4096, "schema_version": lt.Version, "trace_enabled": *enable, "trace": summary, "correct": true, "workload_end_ns": float64(work) * 1e9, "verification_ns": float64(end-work) * 1e9, "final_ns": float64(end) * 1e9, "quiescent_ns": float64(p.Engine.CurrentTime()) * 1e9, "wall_seconds": wall, "max_records": *max, "max_links": *links, "evidence_class": "timed_mgpusim", "architecture": "stock Tier-1 64-CU R9Nano, L1/L2 TLB, shared MMU, GPU-resident initialization"}
	report["trace_validation_error"] = nil
	if parseErr != nil {
		report["trace_validation_error"] = parseErr.Error()
	}
	report["trace_collection_error"] = nil
	if collectErr != nil {
		report["trace_collection_error"] = collectErr.Error()
	}
	if observer != nil {
		report["engine_events"] = observer.count
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(*out, "run.json"), append(data, '\n'), 0644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("benchmark=%s correct=true trace=%t recorded=%d complete=%t workload_end_ns=%.0f wall_seconds=%.6f\n", *bench, *enable, summary.Recorded, summary.Complete, float64(work)*1e9, wall)
	if collectErr != nil {
		log.Print(collectErr)
	}
	if parseErr != nil {
		log.Print(parseErr)
	}
	if *enable && !summary.Complete {
		os.Exit(2)
	}
}
