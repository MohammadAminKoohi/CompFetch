// Small real workloads with optional, default-off Phase 3 observation.
package main

import (
	"compress/gzip"
	"context"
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
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/traceadapter"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"github.com/sarchlab/mgpusim/v3/research/libra/replay"
	"github.com/sarchlab/mgpusim/v3/research/libra/shadow"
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
	shadowOn := flag.Bool("libra-shadow", false, "Enable read-only live MMP/estimator/PPC; default OFF")
	shadowMode := flag.String("shadow-mode", "native_observed", "native_observed or controlled_diagnostic (synthetic logical triggers)")
	shadowProxy := flag.Bool("shadow-proxy", false, "Explicit owner-verified Tier-1 local demand-send proxy; no HW counters")
	max := flag.Uint64("max-records", 200000, "Maximum recorded events")
	links := flag.Uint64("max-links", 1000000, "Maximum ancestry entries")
	engineEvents := flag.Bool("engine-events", false, "Record engine event order for repeatability")
	roiObserve := flag.Bool("roi-observe", false, "Observe bounded real kernel launch/GPU completion/driver receipt boundaries")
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
	var roi *kernelROI
	if *roiObserve {
		roi = attachKernelROI(p)
	}
	var traceFile *os.File
	var err error
	if *enable || *shadowOn {
		traceFile, err = os.Create(filepath.Join(*out, "trace.jsonl"))
		if err != nil {
			log.Fatal(err)
		}
	}
	var c *lt.Collector
	var live *shadow.Live
	var liveConfig replay.ShadowConfig
	var frames, audit *os.File
	if *shadowOn {
		if err = os.WriteFile(filepath.Join(*out, "INCOMPLETE"), []byte("live capture not verified\n"), 0644); err != nil {
			log.Fatal(err)
		}
		frames, err = os.Create(filepath.Join(*out, "frames.jsonl"))
		if err != nil {
			log.Fatal(err)
		}
		audit, err = os.Create(filepath.Join(*out, "audit.jsonl"))
		if err != nil {
			log.Fatal(err)
		}
		ids := make([]int, *gpus)
		for i := range ids {
			ids[i] = i + 1
		}
		liveConfig = replay.DefaultShadowConfig(ids)
		liveConfig.Mode = *shadowMode
		liveConfig.Trace.MaxRecords = *max
		if *shadowMode == "controlled_diagnostic" {
			liveConfig.Trace.TriggerMode = traceadapter.SyntheticFirstMiss
		}
		liveConfig.Proxy = *shadowProxy
		if *shadowProxy {
			liveConfig.Estimator.Label = mmp.Tier1DemandProxy
		}
		live, err = shadow.Attach(p, shadow.Config{Enabled: true, Runtime: liveConfig, MaxLinks: *links, Trace: traceFile, Frames: frames, Audit: audit, Context: context.Background()})
	} else {
		c, err = lt.Attach(p, lt.Config{Enabled: *enable, MaxRecords: *max, MaxLinks: *links, Writer: traceFile})
	}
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
	simStart := p.Engine.CurrentTime()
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
	var liveResult *shadow.Result
	if live != nil {
		r := live.Finish()
		liveResult = &r
		summary = r.Trace
		if !r.Complete {
			collectErr = fmt.Errorf("shadow INCOMPLETE: %s", r.Error)
		}
		for _, f := range []*os.File{frames, audit} {
			if e := f.Close(); e != nil {
				collectErr = e
				r.Complete = false
			}
		}
	}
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
	report["sim_start_ns"] = float64(simStart) * 1e9
	if roi != nil {
		report["kernel_boundaries"] = roi.entries
		if e := roi.finish(); e != nil {
			report["kernel_roi_complete"] = false
			report["kernel_roi_error"] = e.Error()
			collectErr = e
		} else {
			report["kernel_roi_complete"] = true
		}
	}
	report["shadow"] = liveResult
	if *shadowOn {
		report["trace_enabled"] = true
		report["shadow_config"] = liveConfig
		if collectErr == nil && parseErr == nil && liveResult.Complete {
			th, e := replay.Hash(filepath.Join(*out, "trace.jsonl"))
			if e != nil {
				log.Fatal(e)
			}
			fh, e := replay.Hash(filepath.Join(*out, "frames.jsonl"))
			if e != nil {
				log.Fatal(e)
			}
			m := replay.ShadowManifest{Version: 1, Complete: true, Config: liveConfig, TraceSHA256: th, FrameSHA256: fh, State: liveResult.State}
			b, e := json.MarshalIndent(m, "", "  ")
			if e != nil {
				log.Fatal(e)
			}
			if e = os.WriteFile(filepath.Join(*out, "capture.json"), append(b, '\n'), 0644); e != nil {
				log.Fatal(e)
			}
			rf, e := os.Create(filepath.Join(*out, "replay-audit.jsonl"))
			if e != nil {
				log.Fatal(e)
			}
			_, e = replay.VerifyShadowFiles(context.Background(), filepath.Join(*out, "capture.json"), filepath.Join(*out, "trace.jsonl"), filepath.Join(*out, "frames.jsonl"), func(a pipeline.Audit) error { return json.NewEncoder(rf).Encode(a) })
			if closeErr := rf.Close(); e == nil {
				e = closeErr
			}
			if e != nil {
				collectErr = e
				liveResult.Complete = false
			} else {
				report["live_offline_exact_parity"] = true
			}
		}
		if collectErr == nil && parseErr == nil && liveResult.Complete {
			if err = os.Remove(filepath.Join(*out, "INCOMPLETE")); err != nil {
				log.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(*out, "COMPLETE"), []byte("authentic live capture and exact P6 replay parity verified\n"), 0644); err != nil {
				log.Fatal(err)
			}
		}
	}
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
	fmt.Printf("benchmark=%s correct=true trace=%t shadow=%t recorded=%d complete=%t workload_end_ns=%.0f wall_seconds=%.6f\n", *bench, *enable || *shadowOn, *shadowOn, summary.Recorded, summary.Complete, float64(work)*1e9, wall)
	if collectErr != nil {
		log.Print(collectErr)
	}
	if parseErr != nil {
		log.Print(parseErr)
	}
	if ((*enable || *shadowOn) && !summary.Complete) || collectErr != nil || parseErr != nil {
		os.Exit(2)
	}
}
