package main

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"testing"
)

func TestRunCalibratedArtifacts(t *testing.T) {
	for _, kind := range []string{"json", "trace"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "input")
			calibration, trace := "", ""
			data := ""
			if kind == "json" {
				calibration = input
				data = `{"1":{"CompGBps":1,"DecompGBps":2}}`
			} else {
				trace = input
				data = "CodecID,OriginalBytes,CompCycles,DecompCycles,FrequencyHz\n1,16384,16384,8192,1000000000\n"
			}
			if err := os.WriteFile(input, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			if err := run(dir, calibration, trace, 1000000000); err != nil {
				t.Fatal(err)
			}
			f, err := os.Open(filepath.Join(dir, "phase1_codec_characterization.csv"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			rows, err := csv.NewReader(f).ReadAll()
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != 31 || rows[1][6] != "1.000000" || rows[1][17] != "user-calibration" || rows[7][17] != "specification-target" {
				t.Fatal("calibration/provenance not applied")
			}
		})
	}
}

func TestRunRejectsInvalidInputs(t *testing.T) {
	dir := t.TempDir()
	badJSON := filepath.Join(dir, "bad.json")
	badTrace := filepath.Join(dir, "bad.csv")
	if err := os.WriteFile(badJSON, []byte(`{"6":{"CompGBps":1,"DecompGBps":1}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(badTrace, []byte("bad,header"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		calibration, trace string
		freq               uint64
	}{{"", "", 0}, {badJSON, "", 1e9}, {"", badTrace, 1e9}, {badJSON, badTrace, 1e9}, {"/nonexistent/phase1.json", "", 1e9}, {"", "/nonexistent/phase1.csv", 1e9}} {
		if err := run(dir, tc.calibration, tc.trace, tc.freq); err == nil {
			t.Fatal("accepted invalid CLI input")
		}
	}
}
