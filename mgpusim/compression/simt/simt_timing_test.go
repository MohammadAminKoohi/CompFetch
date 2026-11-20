package simt_test

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/sarchlab/mgpusim/v3/compression"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

// This test runs real CU pipelines and the stock cache/TLB/HBM path. It is
// intentionally part of go test ./compression/... rather than opt-in timing.
func TestSIMTCrossCalibration(t *testing.T) {
	profiles, err := compression.SyntheticProfiles()
	if err != nil {
		t.Fatal(err)
	}
	p := runner.MakeR9NanoBuilder().WithNumGPU(1).WithComputeUnitsPerGPU(1, 4).Build()
	ctx := p.Driver.Init()
	p.Driver.SelectGPU(ctx, 1)
	observer := compression.NewSIMTObserver(p.Engine, 1e9)
	for _, gpu := range p.GPUs {
		for _, cu := range gpu.CUs {
			cu.AcceptHook(observer)
		}
	}
	p.Driver.Run()
	defer p.Driver.Terminate()
	defer p.Engine.Finished()
	var records [][]string
	records = append(records, []string{"Codec", "DataProfile", "LocalSize", "CUs", "CompCyclesPer16KB_0", "CompCyclesPer16KB_1", "CompCyclesPer16KB_2", "CompCyclesPer16KB_3", "DecompCyclesPer16KB_0", "DecompCyclesPer16KB_1", "DecompCyclesPer16KB_2", "DecompCyclesPer16KB_3", "CyclesPer64KBPage_Comp", "CyclesPer64KBPage_Decomp", "PerCU_Comp_GBps", "PerCU_Decomp_GBps", "MeasuredCompLatency_us", "MeasuredDecompLatency_us", "TargetCompLatency_us", "TargetDecompLatency_us", "KernelPayloadRatio", "CUReadTransactions", "CUWriteTransactions", "CUReadBytes", "CUWriteBytes", "DirtyBytes", "FrequencyHz", "Source", "Z", "D", "E", "CodeSHA256", "Format"})
	var allStats []compression.SIMTWaveStats
	for id := compression.CodecZeroMask; id <= compression.CodecGDeflate; id++ {
		c, _ := compression.NewCodec(id)
		for _, profile := range profiles {
			for _, local := range []uint16{256, 64} {
				t.Run(fmt.Sprintf("%s/%s/local%d", c.Name(), profile.Name, local), func(t *testing.T) {
					observer.Reset()
					r, err := compression.SIMTRoundTrip(p.Driver, ctx, p.Engine, id, profile.Page, local)
					if err != nil {
						t.Fatal(err)
					}
					if len(observer.Errors) > 0 {
						t.Fatalf("trace invariants: %v", observer.Errors)
					}
					stats := observer.Snapshot()
					if len(stats) != 8 {
						t.Fatalf("want 8 wavefronts, got %d", len(stats))
					}
					for i := range stats {
						stats[i].DataProfile = profile.Name
					}
					allStats = append(allStats, stats...)
					var comp, dec [4]uint64
					var reads, writes, readBytes, writeBytes, dirty uint64
					cus := make(map[string]bool)
					compFirst, decFirst := math.Inf(1), math.Inf(1)
					compLast, decLast := 0.0, 0.0
					compCUFirst, compCULast, decCUFirst, decCULast := map[string]float64{}, map[string]float64{}, map[string]float64{}, map[string]float64{}
					for _, s := range stats {
						if s.Wave < 0 || s.Wave > 3 || s.Cycles == 0 {
							t.Fatalf("invalid observed wave span %+v", s)
						}
						first, last := float64(s.FirstIssue), float64(s.LastComplete)
						if strings.HasSuffix(s.Kernel, "_compress") {
							comp[s.Wave] = s.Cycles
							cus[s.CU] = true
							compFirst = math.Min(compFirst, first)
							compLast = math.Max(compLast, last)
							if prev, ok := compCUFirst[s.CU]; !ok || first < prev {
								compCUFirst[s.CU] = first
							}
							compCULast[s.CU] = math.Max(compCULast[s.CU], last)
							if s.Dense256Reads != 63 || s.SampleLines != 1 || s.ContinuationLines != 3 {
								t.Fatalf("source coverage: %+v", s)
							}
						} else {
							dec[s.Wave] = s.Cycles
							decFirst = math.Min(decFirst, first)
							decLast = math.Max(decLast, last)
							if prev, ok := decCUFirst[s.CU]; !ok || first < prev {
								decCUFirst[s.CU] = first
							}
							decCULast[s.CU] = math.Max(decCULast[s.CU], last)
							if s.Dense256Writes != 64 {
								t.Fatalf("decoded output must issue 64 x four 64B writes: %+v", s)
							}
						}
						reads += s.ReadTransactions
						writes += s.WriteTransactions
						readBytes += s.ReadBytes
						writeBytes += s.WriteBytes
						dirty += s.DirtyBytes
					}
					wantCUs := 1
					if local == 64 {
						wantCUs = 4
					}
					if len(cus) != wantCUs {
						t.Fatalf("local%d used %d CUs, want %d", local, len(cus), wantCUs)
					}
					compCycles := uint64(math.Round((compLast-compFirst)*1e9)) + 1
					decCycles := uint64(math.Round((decLast-decFirst)*1e9)) + 1
					var compService, decService float64
					for name, first := range compCUFirst {
						compService += compCULast[name] - first + 1e-9
					}
					for name, first := range decCUFirst {
						decService += decCULast[name] - first + 1e-9
					}
					target, _ := c.Estimate(compression.SubChunkSize, compression.SubChunkSize, 1e9)
					if local == 256 {
						target, _ = c.Estimate(compression.PageSize, compression.PageSize, 1e9)
					}
					total := 0
					for _, chunk := range r.Encoded {
						total += len(chunk)
					}
					row := []string{c.Name(), profile.Name, fmt.Sprint(local), fmt.Sprint(len(cus))}
					for _, n := range comp {
						row = append(row, fmt.Sprint(n))
					}
					for _, n := range dec {
						row = append(row, fmt.Sprint(n))
					}
					row = append(row, fmt.Sprint(compCycles), fmt.Sprint(decCycles), fmt.Sprintf("%.6f", 65536/(compService*1e9)), fmt.Sprintf("%.6f", 65536/(decService*1e9)), fmt.Sprintf("%.6f", float64(compCycles)/1000), fmt.Sprintf("%.6f", float64(decCycles)/1000), fmt.Sprintf("%.6f", float64(target.ComputeCycles+8)/1000), fmt.Sprintf("%.6f", float64(target.DecompCycles)/1000), fmt.Sprintf("%.6f", 65536.0/float64(total)), fmt.Sprint(reads), fmt.Sprint(writes), fmt.Sprint(readBytes), fmt.Sprint(writeBytes), fmt.Sprint(dirty), "1000000000", "mgpusim-gfx803-cu-span")
					m, _ := compression.MicroSample(profile.Page)
					format := compression.SIMTFormat(id, compression.SIMTReference)
					row = append(row, fmt.Sprintf("%.6f", m.Metrics.Z), fmt.Sprintf("%.6f", m.Metrics.D), fmt.Sprintf("%.6f", m.Metrics.E), compression.SIMTCodeSHA256(), format)
					records = append(records, row)
					t.Logf("comp=%v dec=%v pageCycles=%d/%d CUs=%d CUtransactions=%d/%d", comp, dec, compCycles, decCycles, len(cus), reads, writes)
				})
			}
		}
	}
	if t.Failed() {
		return
	}
	// Keep sampler traffic independent of full-kernel traffic: it must read
	// exactly one 64 B data line per wavefront, including on random pages.
	for _, profile := range profiles {
		observer.Reset()
		counts, err := compression.SIMTSample(p.Driver, ctx, profile.Page)
		if err != nil {
			t.Fatal(err)
		}
		m, _ := compression.MicroSample(profile.Page)
		var z, d, e uint32
		for i := 0; i < 4; i++ {
			z += counts[3*i]
			d += counts[3*i+1]
			e += counts[3*i+2]
		}
		if float64(z)/64 != m.Metrics.Z || float64(d)/64 != m.Metrics.D || float64(e)/64 != m.Metrics.E {
			t.Fatal("standalone sampler differs from Go")
		}
		stats := observer.Snapshot()
		if len(stats) != 4 || len(observer.Errors) != 0 {
			t.Fatalf("sampler trace: %+v %v", stats, observer.Errors)
		}
		for _, s := range stats {
			if s.SampleLines != 1 || s.ReadTransactions != 1 || s.ReadBytes != 64 {
				t.Fatalf("sampler overfetch: %+v", s)
			}
			t.Logf("sampler profile=%s wave=%d cycles=%d bytesRead=%d", profile.Name, s.Wave, s.Cycles, s.ReadBytes)
		}
	}
	dir := os.Getenv("PHASE1_ARTIFACT_DIR")
	if dir == "" {
		dir = ".."
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, "phase1_simt_characterization.csv"))
	if err != nil {
		t.Fatal(err)
	}
	w := csv.NewWriter(f)
	w.WriteAll(records)
	err = w.Error()
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("write report %v %v", err, closeErr)
	}
	sort.Slice(allStats, func(i, j int) bool {
		if allStats[i].Kernel != allStats[j].Kernel {
			return allStats[i].Kernel < allStats[j].Kernel
		}
		return allStats[i].UID < allStats[j].UID
	})
	b, err := json.MarshalIndent(allStats, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "phase1_simt_wavefronts.json"), b, 0644); err != nil {
		t.Fatal(err)
	}
}
