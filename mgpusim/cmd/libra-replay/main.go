// libra-replay is an offline consumer, never a simulator runtime option.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/traceadapter"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	"github.com/sarchlab/mgpusim/v3/research/libra/replay"
)

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	cfg := replay.DefaultConfig()
	fs := flag.NewFlagSet("libra-replay", flag.ContinueOnError)
	fs.SetOutput(stderr)
	config := fs.String("config", "", "strict effective-config JSON (flags override explicitly supplied fields)")
	trace := fs.String("trace", "", "strict P3 JSONL")
	manifest := fs.String("manifest", "", "complete P3 manifest")
	format := fs.String("format", "benchmark", "benchmark|controlled")
	mode := fs.String("mode", "observed_shadow", "observed_shadow|counterfactual|synthetic_fixture|oracle_bound")
	policy := fs.String("policy", "libra", "libra|next_page|single_stride|no_migrate|on_touch|access_counter|oracle_bound")
	trigger := fs.String("trigger", "none", "none|stock_migration_trigger_proxy|synthetic_first_miss")
	selection := fs.String("selection", "data", "data|vector|scalar|instruction|all")
	evidence := fs.String("estimator-evidence", "none", "none|tier1_observed_demand_proxy|synthetic_counter_threshold")
	fixture := fs.String("fixture", "", "explicit synthetic sidecar/fixture JSON")
	integrity := fs.String("integrity", "", "trace/manifest SHA256 binding JSON")
	costs := fs.String("costs", "", "explicit same-unit PPC Costs JSON")
	model := fs.String("model", "", "explicit common analytical scenario JSON")
	window := fs.Int("future-window-events", 8, "subsequent selected L2 observations, same GPU/PID")
	duration := fs.Float64("future-window-time", 0, "optional seconds horizon")
	budget := fs.Int("candidate-budget", 4, "maximum candidates; records corresponding MMP threshold")
	maxRecords := fs.Uint64("max-records", 100000, "bounded input work")
	maxOutput := fs.Uint64("max-output-records", 500000, "bounded audit records")
	out := fs.String("out", "", "fresh output directory (parent must exist)")
	enabled := fs.Bool("enabled", true, "enable standalone estimator/PPC connection")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(stderr, "unexpected positional arguments")
		return 2
	}
	if *config != "" {
		if err := replay.DecodeStrict(*config, &cfg); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	}
	seen := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { seen[f.Name] = true })
	if seen["trace"] {
		cfg.Trace = *trace
	}
	if seen["manifest"] {
		cfg.Manifest = *manifest
	}
	if seen["format"] {
		cfg.Format = *format
	}
	if seen["mode"] {
		cfg.Mode = *mode
	}
	if seen["policy"] {
		cfg.Policy = *policy
	}
	if seen["trigger"] {
		cfg.Trigger = traceadapter.TriggerMode(*trigger)
	}
	if seen["selection"] {
		cfg.Selection = traceadapter.Selection(*selection)
	}
	if seen["estimator-evidence"] {
		cfg.Evidence = *evidence
	}
	if seen["fixture"] {
		cfg.Fixture = *fixture
	}
	if seen["future-window-events"] {
		cfg.FutureWindow = *window
	}
	if seen["future-window-time"] {
		cfg.FutureTime = *duration
	}
	if seen["candidate-budget"] {
		cfg.Budget = *budget
	}
	if seen["max-records"] {
		cfg.MaxRecords = *maxRecords
	}
	if seen["max-output-records"] {
		cfg.MaxOutput = *maxOutput
	}
	if seen["enabled"] {
		cfg.Enabled = *enabled
	}
	if *integrity != "" {
		cfg.Integrity = &replay.Binding{}
		if err := replay.DecodeStrict(*integrity, cfg.Integrity); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	}
	if *costs != "" {
		cfg.Costs = &ppc.Costs{}
		if err := replay.DecodeStrict(*costs, cfg.Costs); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	}
	if *model != "" {
		cfg.Model = &replay.ModelConfig{}
		if err := replay.DecodeStrict(*model, cfg.Model); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	}
	if cfg.Mode == "synthetic_fixture" {
		cfg.InputOrigin = "synthetic_fixture"
	}
	r, err := replay.Publish(ctx, cfg, *out)
	if err != nil {
		fmt.Fprintln(stderr, "replay failed:", err)
		return 1
	}
	json.NewEncoder(stdout).Encode(map[string]interface{}{"evidence_class": r.Class, "mode": r.Mode, "policy": r.Policy, "status": r.Status, "complete": r.Complete, "records": r.Trace.Records, "predictions": len(r.Handoffs), "logical_proposals": r.PPC.Proposals})
	return 0
}
func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr))
}
