package compression

import (
	"bytes"
	"crypto/rand"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"math"
	mathrand "math/rand"
	"os"
	"path/filepath"
	"strconv"
)

type DataProfile struct {
	Name string
	Page []byte
}

// SyntheticProfiles uses deterministic seeds for A..E and crypto/rand for F.
func SyntheticProfiles() ([]DataProfile, error) {
	names := []string{"A_SparseReLU", "B_AlternatingSignGradients", "C_IntegerStencil", "D_RepeatedRecords", "E_SkewedSymbols", "F_CryptoRandom"}
	p := make([]DataProfile, len(names))
	for i, name := range names {
		p[i] = DataProfile{name, make([]byte, PageSize)}
	}
	rng := mathrand.New(mathrand.NewSource(20261022))
	for i := 0; i < PageSize/4; i++ {
		if i%5 == 0 {
			le.PutUint32(p[0].Page[i*4:], math.Float32bits(float32(rng.Float64()*4)))
		}
		v := float32(.012345 * (1 + .0001*float64(i)))
		if i%2 != 0 {
			v = -v
		}
		le.PutUint32(p[1].Page[i*4:], math.Float32bits(v))
		le.PutUint32(p[2].Page[i*4:], uint32(100000+i+2*(i/128)))
	}
	record := []byte("struct{node=0042;parent=0017;label=neural-layer;state=active;}\x00\x00\x00\x00\x00\x00")
	for i := range p[3].Page {
		p[3].Page[i] = record[i%len(record)]
	}
	for i := range p[4].Page {
		// Independent symbols: little dictionary reuse, substantial entropy slack.
		n := rng.Intn(100)
		switch {
		case n < 55:
			p[4].Page[i] = 'e'
		case n < 75:
			p[4].Page[i] = 't'
		default:
			p[4].Page[i] = byte('a' + rng.Intn(24))
		}
	}
	if _, err := rand.Read(p[5].Page); err != nil {
		return nil, err
	}
	return p, nil
}

type CharacterizationRow struct {
	Codec, DataProfile                                                       string
	Z, D, E, CompressionRatio                                                float64
	PerCUCompGBps, FourCUCompLatencyUS, FourCUDecompLatencyUS                float64
	WorkgroupCompLatencyUS, WorkgroupDecompLatencyUS                         float64
	HBMBytesRead, HBMBytesWritten, DecompHBMBytesRead, DecompHBMBytesWritten uint64
	SubChunkMask                                                             uint8
	FrequencyHz                                                              uint64
	CalibrationSource                                                        string
}

// Characterize validates every page round trip before reporting target-derived
// timing, or caller-supplied trace-calibrated timing. Host runtime is not used.
func Characterize(profiles []DataProfile, frequencyHz uint64, overrides map[CodecID]Calibration) ([]CharacterizationRow, error) {
	if frequencyHz == 0 {
		return nil, fmt.Errorf("frequency must be positive")
	}
	var rows []CharacterizationRow
	for _, c := range Portfolio() {
		for _, p := range profiles {
			options := PageOptions{CodecID: c.ID(), FrequencyHz: frequencyHz}
			source := "specification-target"
			if cal, ok := overrides[c.ID()]; ok {
				options.Calibration = &cal
				source = "user-calibration"
			}
			r, err := CompressPageWithOptions(p.Page, options)
			if err != nil {
				return nil, err
			}
			decoded, _, err := DecompressPage(r.Bytes)
			if err != nil {
				return nil, err
			}
			if !bytes.Equal(decoded, p.Page) {
				return nil, fmt.Errorf("round-trip mismatch: %s/%s", c.Name(), p.Name)
			}
			var compCycles uint64
			for _, sub := range r.SubChunks {
				compCycles += sub.ComputeCycles
			}
			m := r.Sample.Metrics
			rows = append(rows, CharacterizationRow{
				Codec: c.Name(), DataProfile: p.Name, Z: m.Z, D: m.D, E: m.E, CompressionRatio: float64(PageSize) / float64(len(r.Bytes)),
				PerCUCompGBps:       float64(PageSize) * float64(frequencyHz) / (float64(compCycles) * 1e9),
				FourCUCompLatencyUS: CyclesToMicroseconds(r.FourCUCompCycles, frequencyHz), FourCUDecompLatencyUS: CyclesToMicroseconds(r.FourCUDecompCycles, frequencyHz),
				WorkgroupCompLatencyUS: CyclesToMicroseconds(r.WorkgroupCompCycles, frequencyHz), WorkgroupDecompLatencyUS: CyclesToMicroseconds(r.WorkgroupDecompCycles, frequencyHz),
				HBMBytesRead: r.HBMBytesRead, HBMBytesWritten: r.HBMBytesWritten, DecompHBMBytesRead: r.DecompHBMBytesRead, DecompHBMBytesWritten: r.DecompHBMBytesWritten,
				SubChunkMask: r.Header.SubChunkMask, FrequencyHz: frequencyHz, CalibrationSource: source,
			})
		}
	}
	return rows, nil
}

var characterizationColumns = []string{"Codec", "DataProfile", "Z", "D", "E", "CompressionRatio", "PerCU_Comp_GBps", "FourCU_Comp_Latency_us", "FourCU_Decomp_Latency_us", "Workgroup_Comp_Latency_us", "Workgroup_Decomp_Latency_us", "HBMBytesRead", "HBMBytesWritten", "DecompHBMBytesRead", "DecompHBMBytesWritten", "SubChunkMask", "FrequencyHz", "CalibrationSource"}

func WriteCharacterizationCSV(w io.Writer, rows []CharacterizationRow) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(characterizationColumns); err != nil {
		return err
	}
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', 6, 64) }
	u := func(v uint64) string { return strconv.FormatUint(v, 10) }
	for _, r := range rows {
		if err := cw.Write([]string{r.Codec, r.DataProfile, f(r.Z), f(r.D), f(r.E), f(r.CompressionRatio), f(r.PerCUCompGBps), f(r.FourCUCompLatencyUS), f(r.FourCUDecompLatencyUS), f(r.WorkgroupCompLatencyUS), f(r.WorkgroupDecompLatencyUS), u(r.HBMBytesRead), u(r.HBMBytesWritten), u(r.DecompHBMBytesRead), u(r.DecompHBMBytesWritten), u(uint64(r.SubChunkMask)), u(r.FrequencyHz), r.CalibrationSource}); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func WriteCharacterizationMarkdown(w io.Writer, rows []CharacterizationRow) error {
	var b bytes.Buffer
	fmt.Fprint(&b, "# Phase 1 codec characterization\n\nRatios include the 64-byte header. Rates use original bytes and decimal GB/s. Default timing is specification-target-derived, not measured GPU execution. Four-CU latency is a projection with independent workgroups; the four-wavefront team itself resides on one CU. See CSV for single-workgroup latency and HBM traffic. Compression latency includes the 8-cycle sampler, excludes memory stalls and launch overhead. Raw fallback uses bypass decode cost.\n\n")
	fmt.Fprintln(&b, "| Codec | DataProfile | Z | D | E | CompressionRatio | PerCU_Comp_GBps | FourCU_Comp_Latency_us | FourCU_Decomp_Latency_us |")
	fmt.Fprintln(&b, "|---|---|---:|---:|---:|---:|---:|---:|---:|")
	for _, r := range rows {
		fmt.Fprintf(&b, "| %s | %s | %.4f | %.4f | %.4f | %.4f | %.4f | %.4f | %.4f |\n", r.Codec, r.DataProfile, r.Z, r.D, r.E, r.CompressionRatio, r.PerCUCompGBps, r.FourCUCompLatencyUS, r.FourCUDecompLatencyUS)
	}
	_, err := w.Write(b.Bytes())
	return err
}

// WriteCharacterizationArtifacts writes the requested CSV/Markdown plus a JSON
// record of the model parameters used, so external trace rates are reviewable.
func WriteCharacterizationArtifacts(dir string, rows []CharacterizationRow, overrides map[CodecID]Calibration) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	for _, artifact := range []struct {
		name  string
		write func(io.Writer) error
	}{
		{"phase1_codec_characterization.csv", func(w io.Writer) error { return WriteCharacterizationCSV(w, rows) }},
		{"phase1_codec_characterization.md", func(w io.Writer) error { return WriteCharacterizationMarkdown(w, rows) }},
		{"phase1_calibration.json", func(w io.Writer) error {
			calibrations := make(map[CodecID]Calibration)
			for _, c := range Portfolio() {
				cal, _ := CalibrationFor(c.ID())
				if override, ok := overrides[c.ID()]; ok {
					cal = override
				}
				calibrations[c.ID()] = cal
			}
			e := json.NewEncoder(w)
			e.SetIndent("", "  ")
			return e.Encode(calibrations)
		}},
	} {
		f, err := os.Create(filepath.Join(dir, artifact.name))
		if err != nil {
			return err
		}
		err = artifact.write(f)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
