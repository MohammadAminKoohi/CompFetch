package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sarchlab/mgpusim/v3/benchmarks/phase2"
)

type evalRecord struct {
	Case            string                `json:"Case"`
	Regime          string                `json:"Regime"`
	Variant         string                `json:"Variant"`
	RawFrames       int                   `json:"RawFrames"`
	CompFrames      int                   `json:"CompFrames"`
	PoolExtents     int                   `json:"PoolExtents"`
	EqualVRAMBudget uint64                `json:"EqualVRAMBudget"`
	Result          phase2.ScenarioResult `json:"Result"`
}

func main() {
	listFlag := flag.Bool("list", false, "list available workload cases and variants")
	caseName := flag.String("case", "", "workload case name")
	variant := flag.String("variant", phase2.VariantCompFetchSW, "variant: "+strings.Join(phase2.AllVariants, "|"))
	modeOverride := flag.String("mode", "", "optional codec mode override for ablations (zero|bdi|fpshuffle|adaptive)")
	outPath := flag.String("out", "", "output JSON file path")
	flag.Parse()

	if *listFlag {
		fmt.Println("Cases:")
		for _, wc := range phase2.WorkloadCases() {
			fmt.Printf("  %-22s [%s] %s\n", wc.Name, wc.Regime, wc.Description)
		}
		fmt.Println("\nVariants:")
		for _, v := range phase2.AllVariants {
			fmt.Printf("  %s\n", v)
		}
		return
	}

	if *caseName == "" {
		fmt.Fprintln(os.Stderr, "error: -case is required (use -list to see cases)")
		os.Exit(2)
	}
	wc, ok := phase2.FindWorkloadCase(*caseName)
	if !ok {
		fmt.Fprintf(os.Stderr, "error: unknown case %q\n", *caseName)
		os.Exit(2)
	}

	if *modeOverride != "" {
		wc.Base.Mode = *modeOverride
	}
	opts, profile, info, err := phase2.BuildWorkloadVariant(wc, *variant)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error building variant: %v\n", err)
		os.Exit(2)
	}

	res, err := phase2.RunScenario(opts, profile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error running scenario %s/%s: %v\n", wc.Name, *variant, err)
		os.Exit(1)
	}
	if !res.Verified {
		fmt.Fprintf(os.Stderr, "error: scenario %s/%s failed verification\n", wc.Name, *variant)
		os.Exit(1)
	}

	rec := evalRecord{
		Case:            wc.Name,
		Regime:          wc.Regime,
		Variant:         *variant,
		RawFrames:       info.RawFrames,
		CompFrames:      info.CompFrames,
		PoolExtents:     info.PoolExtents,
		EqualVRAMBudget: info.EqualVRAMBudget,
		Result:          res,
	}

	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "error marshaling JSON: %v\n", err)
		os.Exit(1)
	}

	if *outPath != "" {
		if dir := filepath.Dir(*outPath); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				fmt.Fprintf(os.Stderr, "error creating output directory: %v\n", err)
				os.Exit(1)
			}
		}
		if err := os.WriteFile(*outPath, append(data, '\n'), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "error writing %s: %v\n", *outPath, err)
			os.Exit(1)
		}
	}

	fmt.Printf("PASS %s/%s regime=%s rawFrames=%d compFrames=%d poolExtents=%d budget=%d appUS=%.3f pcieBytes=%d poolHits=%d localDecodes=%d\n",
		wc.Name, *variant, wc.Regime, info.RawFrames, info.CompFrames, info.PoolExtents, info.EqualVRAMBudget,
		res.ApplicationUS, res.PCIeDeclaredBytes, res.CompressedPoolHits, res.LocalDecodes)
}
