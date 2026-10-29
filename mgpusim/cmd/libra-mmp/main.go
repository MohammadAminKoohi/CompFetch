// libra-mmp runs Phase 4 standalone diagnostics. It performs no prefetching,
// simulator execution, cost estimation, PPC or migration decisions.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/diagnostic"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/traceadapter"
)

func save(name string, v interface{}) {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		log.Fatal(e)
	}
	if e = os.WriteFile(name, append(b, '\n'), 0644); e != nil {
		log.Fatal(e)
	}
}
func decisions(name string, rows []diagnostic.Decision) {
	f, e := os.Create(name)
	if e != nil {
		log.Fatal(e)
	}
	enc := json.NewEncoder(f)
	for _, r := range rows {
		if e = enc.Encode(r); e != nil {
			log.Fatal(e)
		}
	}
	if e = f.Close(); e != nil {
		log.Fatal(e)
	}
}
func main() {
	mode := flag.String("mode", "synthetic", "synthetic or trace")
	trace := flag.String("trace", "", "existing Phase 3 JSONL path")
	manifest := flag.String("manifest", "", "matching complete Phase 3 manifest")
	format := flag.String("manifest-format", "benchmark", "benchmark run.json or controlled outcome JSON")
	selection := flag.String("selection", "data", "data, vector, scalar, instruction, all")
	trigger := flag.String("trigger", "none", "trace mode only: none, stock_migration_trigger_proxy, synthetic_first_miss")
	window := flag.Int("window", 8, "fixed subsequent same-GPU/CU/PID learning-event scoring window")
	bound := flag.Int("max-events", 100000, "bound observations and decisions")
	out := flag.String("out", "", "fresh output directory, required")
	flag.Parse()
	if *mode == "synthetic" {
		flag.Visit(func(f *flag.Flag) {
			if f.Name == "trigger" {
				log.Fatal("-trigger is trace-only; synthetic mode always uses explicitly synthetic triggers")
			}
		})
	}
	if *out == "" || (*mode != "trace" && *mode != "synthetic") {
		log.Fatal("require fresh -out and valid -mode")
	}
	if _, e := os.Stat(*out); !os.IsNotExist(e) {
		log.Fatal("output exists or cannot be inspected")
	}
	cfg := mmp.DefaultConfig()
	if _, e := diagnostic.New(cfg, *window, *bound); e != nil {
		log.Fatal(e)
	}
	if e := os.MkdirAll(*out, 0755); e != nil {
		log.Fatal(e)
	}
	if *mode == "synthetic" {
		for _, pattern := range diagnostic.Patterns() {
			p, e := mmp.New(cfg)
			if e != nil {
				log.Fatal(e)
			}
			study, e := diagnostic.New(cfg, *window, *bound)
			if e != nil {
				log.Fatal(e)
			}
			for _, ev := range pattern.Events {
				if _, e = p.ObserveTLBMiss(ev); e != nil {
					log.Fatal(e)
				}
				if e = study.Observe(ev); e != nil {
					log.Fatal(e)
				}
				r, err := p.TriggerPrediction(mmp.FaultTrigger{Event: ev, Kind: mmp.Synthetic})
				if err != nil {
					log.Fatal(err)
				}
				if e = study.Trigger(r); e != nil {
					log.Fatal(e)
				}
			}
			result := study.Finish()
			dir := filepath.Join(*out, pattern.Name)
			if e = os.MkdirAll(dir, 0755); e != nil {
				log.Fatal(e)
			}
			save(filepath.Join(dir, "input.json"), pattern)
			decisions(filepath.Join(dir, "decisions.jsonl"), result.Decisions)
			save(filepath.Join(dir, "summary.json"), map[string]interface{}{"phase": 4, "evidence_class": "unit_synthetic_prediction_diagnostic", "trigger_source": mmp.Synthetic, "config": cfg, "future_window": result.Window, "candidate_budget": result.Budget, "models": result.Models, "prefetch_operations": 0})
			for _, model := range []string{"next_page", "single_stride", "libra_mmp"} {
				s := result.Models[model]
				fmt.Printf("%s %s observations=%d requests=%d candidates=%d correct=%d scored=%d\n", pattern.Name, model, s.ObservedLearningEvents, s.Requests, s.CandidateInstances, s.CorrectFutureCandidates, s.ScoredCandidates)
			}
		}
		return
	}
	if *trace == "" || *manifest == "" {
		log.Fatal("trace mode requires -trace and -manifest")
	}
	p, e := mmp.New(cfg)
	if e != nil {
		log.Fatal(e)
	}
	study, e := diagnostic.New(cfg, *window, *bound)
	if e != nil {
		log.Fatal(e)
	}
	adapter := traceadapter.DefaultConfig()
	adapter.Selection = traceadapter.Selection(*selection)
	adapter.TriggerMode = traceadapter.TriggerMode(*trigger)
	adapter.MaxRecords = 1000000
	s, e := traceadapter.ReplayFile(*trace, *manifest, *format, p, adapter, func(step traceadapter.Step) error {
		if step.Learning != nil {
			if err := study.Observe(step.Event); err != nil {
				return err
			}
		}
		if step.Prediction != nil {
			return study.Trigger(*step.Prediction)
		}
		return nil
	})
	if e != nil {
		log.Fatal(e)
	}
	result := study.Finish()
	save(filepath.Join(*out, "observations.json"), result.Observations)
	decisions(filepath.Join(*out, "decisions.jsonl"), result.Decisions)
	save(filepath.Join(*out, "summary.json"), map[string]interface{}{"phase": 4, "evidence_class": "offline_prediction_diagnostic_on_recorded_tier1_events", "trace": *trace, "manifest": *manifest, "manifest_format": *format, "adapter": adapter, "config": cfg, "counts": s, "future_window": result.Window, "candidate_budget": result.Budget, "models": result.Models, "genuine_far_faults_available": false, "prefetch_operations": 0})
	fmt.Printf("records=%d L2=%d selected_learning=%d stock_trigger_events=%d logical_triggers=%d requests=%d candidates=%d; no timed prefetch operations\n", s.Records, s.L2Misses, s.Learned, s.StockTriggerEvents, s.OfferedTriggers, s.Requests, s.Candidates)
}
