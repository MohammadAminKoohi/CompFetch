// phase1 validates and characterizes the five-codec SIMT portfolio without
// requiring an HSACO toolchain or changing the simulator platform.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/sarchlab/mgpusim/v3/compression"
)

func main() {
	dir := flag.String("output-dir", ".", "directory for CSV, Markdown, and calibration JSON")
	freq := flag.Uint64("frequency-hz", compression.DefaultFrequencyHz, "CU clock frequency in Hz")
	calibration := flag.String("calibration", "", "optional JSON map of codec IDs to measured Calibration values")
	trace := flag.String("trace-csv", "", "optional per-CU active-cycle measurements to fit calibration")
	flag.Parse()
	if err := run(*dir, *calibration, *trace, *freq); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(dir, calibration, trace string, freq uint64) error {
	var overrides map[compression.CodecID]compression.Calibration
	if calibration != "" && trace != "" {
		return fmt.Errorf("choose either -calibration or -trace-csv")
	}
	if trace != "" {
		f, err := os.Open(trace)
		if err != nil {
			return err
		}
		overrides, err = compression.CalibrateFromCSV(f)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	if calibration != "" {
		b, err := os.ReadFile(calibration)
		if err != nil {
			return err
		}
		if err = json.Unmarshal(b, &overrides); err != nil {
			return err
		}
		for id := range overrides {
			if id < compression.CodecZeroMask || id > compression.CodecGDeflate {
				return fmt.Errorf("invalid calibration codec %d", id)
			}
		}
	}
	profiles, err := compression.SyntheticProfiles()
	if err != nil {
		return err
	}
	rows, err := compression.Characterize(profiles, freq, overrides)
	if err != nil {
		return err
	}
	if err = compression.WriteCharacterizationArtifacts(dir, rows, overrides); err != nil {
		return err
	}
	return compression.WriteCharacterizationMarkdown(os.Stdout, rows)
}
