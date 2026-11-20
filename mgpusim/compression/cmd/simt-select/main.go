// Command simt-select evaluates a transfer using measured Phase 1 costs.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/sarchlab/mgpusim/v3/compression"
)

func main() {
	lookup := flag.String("lookup", "compression/results/phase1_all.csv", "measured characterization CSV")
	interference := flag.String("interference", "", "optional four-page foreground-copy interference CSV")
	profile := flag.String("profile", "A_SparseReLU", "measured data profile")
	pages := flag.Int("pages", 1, "pages in the measured batch")
	local := flag.Int("local", 256, "workgroup size (64 or 256)")
	link := flag.Float64("link-gbps", 32, "effective transfer bandwidth in decimal GB/s")
	deadline := flag.Float64("deadline-us", 0, "relative deadline, zero disables")
	overhead := flag.Float64("compression-overhead-us", 0, "additional framing/staging time to charge")
	foreground := flag.Bool("foreground-active", false, "require a known foreground penalty")
	budget := flag.Float64("foreground-budget-us", 0, "maximum permitted foreground penalty")
	flag.Parse()
	if err := run(*lookup, *interference, compression.PolicyRequest{Pages: *pages, LocalSize: *local, Profile: *profile, LinkBytesPerSecond: *link * 1e9, DeadlineSeconds: *deadline * 1e-6, CompressionOverheadSeconds: *overhead * 1e-6, ForegroundActive: *foreground, MaxForegroundPenaltySeconds: *budget * 1e-6, CodeSHA256: compression.SIMTCodeSHA256(), Protocol: compression.SIMTCalibrationProtocol}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run(lookup, interference string, q compression.PolicyRequest) error {
	f, err := os.Open(lookup)
	if err != nil {
		return err
	}
	costs, err := compression.ReadMeasuredLookup(f)
	f.Close()
	if err != nil {
		return err
	}
	if interference != "" {
		f, err = os.Open(interference)
		if err != nil {
			return err
		}
		err = compression.ApplyCopyInterference(costs, f)
		f.Close()
		if err != nil {
			return err
		}
	}
	d, err := compression.ChooseMeasuredCodec(q, costs)
	if err != nil {
		return err
	}
	codec, _ := compression.NewCodec(d.Codec)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(struct {
		Name string
		compression.PolicyDecision
	}{codec.Name(), d})
}
