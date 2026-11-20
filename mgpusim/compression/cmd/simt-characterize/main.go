// Command simt-characterize measures executed gfx803 kernels. It never applies
// throughput targets to simulator clocks or reports host wall time as GPU time.
package main

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/sarchlab/mgpusim/v3/compression"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

func main() {
	mode := flag.String("mode", "all", "all, codecs, occupancy, probes, or interference")
	dir := flag.String("out", "compression/results", "artifact directory")
	local := flag.Uint("local", 256, "isolated launch workgroup size (64 or 256)")
	inputs := flag.String("inputs", "", "frozen input directory; defaults to -out")
	flag.Parse()
	if *local != 64 && *local != 256 {
		fmt.Fprintln(os.Stderr, "local must be 64 or 256")
		os.Exit(1)
	}
	if *inputs == "" {
		*inputs = *dir
	}
	if err := run(*mode, *dir, uint16(*local), *inputs); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(mode, dir string, localSize uint16, inputs string) error {
	if mode != "all" && mode != "codecs" && mode != "occupancy" && mode != "probes" && mode != "interference" {
		return fmt.Errorf("invalid mode")
	}
	profiles, err := compression.SyntheticProfiles()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	if err = os.MkdirAll(inputs, 0755); err != nil {
		return err
	}
	for i, profile := range profiles {
		path := filepath.Join(inputs, profile.Name+".bin")
		if data, e := os.ReadFile(path); e == nil {
			if len(data) != compression.PageSize {
				return fmt.Errorf("invalid frozen input %s", path)
			}
			profiles[i].Page = data
		} else if os.IsNotExist(e) {
			if e = os.WriteFile(path, profile.Page, 0644); e != nil {
				return e
			}
		} else {
			return e
		}
	}

	rows := [][]string{{"Experiment", "CodecID", "Variant", "DataProfile", "Pages", "LocalSize", "RequestedWorkgroupsPerCU", "Kernel", "Format", "CodeSHA256", "Source", "DriverCompSeconds", "DriverDecompSeconds", "CUCompCycles", "CUDecompCycles", "PerCU_Comp_GBps", "CUs", "PeakResidentWavesPerCU", "MeanResidentWavesPerCU", "InputBytes", "CandidateBytes", "FramedTransferBytes", "FallbackSubChunks", "Instructions", "CUReadTransactions", "CUWriteTransactions", "CUReadBytes", "CUWriteBytes", "DirtyBytes", "Z", "D", "E", "DataSHA256", "CompHBMReadBytes", "CompHBMWriteBytes", "DecompHBMReadBytes", "DecompHBMWriteBytes", "CalibrationProtocol"}}
	var allStats []compression.SIMTWaveStats
	measure := func(experiment string, id compression.CodecID, variant compression.SIMTVariant, profile compression.DataProfile, n int, local uint16, probe string) error {
		return timingCase(func(p *runner.Platform, ctx *driver.Context, o *compression.SIMTObserver, hbm *compression.SIMTHBMObserver) error {
			pages := make([][]byte, n)
			for i := range pages {
				pages[i] = profile.Page
			}
			o.Reset()
			r, err := compression.SIMTBatchRoundTrip(p.Driver, ctx, p.Engine, pages, compression.SIMTBatchOptions{CodecID: id, Variant: variant, LocalSize: local, Probe: probe, PhaseHook: hbm.Boundary})
			if err != nil {
				return err
			}
			if len(o.Errors) > 0 {
				return fmt.Errorf("trace %v", o.Errors)
			}
			stats := o.Snapshot()
			if err := compression.ValidateSIMTCoverage(stats); err != nil {
				return err
			}
			for i := range stats {
				stats[i].DataProfile = profile.Name
			}
			c, err := compression.SummarizeSIMT(stats, r.Kernel, r.InputBytes, 1e9)
			if err != nil {
				return err
			}
			var d compression.SIMTDispatchMetrics
			if probe == "" {
				d, err = compression.SummarizeSIMT(stats, compression.SIMTDecodeKernelName(r.Kernel), r.InputBytes, 1e9)
				if err != nil {
					return err
				}
			}
			if probe != "" {
				c.PerCU_GBps = 0
			}
			allStats = append(allStats, stats...)
			transfer, fallback := n*compression.HeaderSize, 0
			for _, b := range r.Encoded {
				size := len(b)
				if size >= compression.SubChunkSize {
					size = compression.SubChunkSize
					fallback++
				}
				transfer += size
			}
			if id == compression.CodecBypass {
				transfer = r.InputBytes
				fallback = 0
			}
			if probe != "" {
				transfer = 0
			}
			m, _ := compression.MicroSample(profile.Page)
			rows = append(rows, []string{experiment, fmt.Sprint(id), string(variant), profile.Name, fmt.Sprint(n), fmt.Sprint(local), fmt.Sprintf("%.2f", float64(n*4*64)/float64(local)/4), r.Kernel, r.Format, compression.SIMTCodeSHA256(), "mgpusim-gfx803-driver-interval", f(r.CompressSeconds), f(r.DecompressSeconds), fmt.Sprint(c.Cycles), fmt.Sprint(d.Cycles), f(c.PerCU_GBps), fmt.Sprint(c.CUs), fmt.Sprint(c.PeakResidentWaves), f(c.MeanResidentWaves), fmt.Sprint(r.InputBytes), fmt.Sprint(r.EncodedBytes), fmt.Sprint(transfer), fmt.Sprint(fallback), fmt.Sprint(c.Instructions), fmt.Sprint(c.ReadTransactions), fmt.Sprint(c.WriteTransactions), fmt.Sprint(c.ReadBytes), fmt.Sprint(c.WriteBytes), fmt.Sprint(c.DirtyBytes), f(m.Metrics.Z), f(m.Metrics.D), f(m.Metrics.E), fmt.Sprintf("%x", sha256.Sum256(profile.Page)), fmt.Sprint(hbm.Phases["compress"].ReadBytes), fmt.Sprint(hbm.Phases["compress"].WriteBytes), fmt.Sprint(hbm.Phases["decompress"].ReadBytes), fmt.Sprint(hbm.Phases["decompress"].WriteBytes), compression.SIMTCalibrationProtocol})
			fmt.Printf("%s codec%d %s %s pages%d local%d CUcycles=%d/%d GB/s/CU=%.3f resident peak%d mean%.2f\n", experiment, id, variant, profile.Name, n, local, c.Cycles, d.Cycles, c.PerCU_GBps, c.PeakResidentWaves, c.MeanResidentWaves)
			return nil
		})
	}
	if mode == "all" || mode == "codecs" {
		for id := compression.CodecBypass; id <= compression.CodecGDeflate; id++ {
			for _, profile := range profiles {
				for _, v := range []compression.SIMTVariant{compression.SIMTReference, compression.SIMTOptimized} {
					if err := measure("isolated", id, v, profile, 1, localSize, ""); err != nil {
						return err
					}
				}
			}
		}
	}
	if mode == "all" || mode == "occupancy" {
		for _, id := range []compression.CodecID{compression.CodecBypass, compression.CodecZeroMask} {
			for _, v := range []compression.SIMTVariant{compression.SIMTReference, compression.SIMTOptimized} {
				for _, n := range []int{4, 8, 16, 32} {
					if err := measure("occupancy", id, v, profiles[0], n, 256, ""); err != nil {
						return err
					}
				}
			}
		}
	}
	if mode == "all" || mode == "probes" {
		for _, probe := range []string{"alu", "ballot", "shuffle", "lds"} {
			if err := measure("primitive-"+probe, compression.CodecBypass, compression.SIMTOptimized, profiles[0], 4, 256, probe); err != nil {
				return err
			}
		}
	}
	if mode == "all" || mode == "interference" {
		ir := [][]string{{"BackgroundPages", "QueueOrder", "ForegroundElapsedSeconds", "ForegroundCUSeconds", "ForegroundPenaltySeconds", "ForegroundSlowdown", "ConcurrentOnSameCU", "CodeSHA256", "CalibrationProtocol"}}
		baseline := 0.0
		for _, n := range []int{0, 4, 8, 16, 32} {
			for _, bgFirst := range []bool{false, true} {
				if n == 0 && bgFirst {
					continue
				}
				if err := timingCase(func(p *runner.Platform, ctx *driver.Context, o *compression.SIMTObserver, hbm *compression.SIMTHBMObserver) error {
					start, err := compression.SIMTCoRun(p.Driver, ctx, p.Engine, profiles[5].Page, profiles[0].Page, n, bgFirst)
					if err != nil {
						return err
					}
					stats := o.Snapshot()
					if len(o.Errors) > 0 {
						return fmt.Errorf("co-run trace %v", o.Errors)
					}
					fg, err := compression.SummarizeSIMT(stats, "raw_fast_compress", 4*compression.PageSize, 1e9)
					if err != nil {
						return err
					}
					last := start
					for _, s := range stats {
						if s.Kernel == "raw_fast_compress" {
							last = math.Max(last, float64(s.LastComplete))
						}
					}
					elapsed := last - start + 1e-9
					if n == 0 {
						baseline = elapsed
					}
					ir = append(ir, []string{fmt.Sprint(n), fmt.Sprintf("background-first=%t", bgFirst), f(elapsed), f(fg.Seconds), f(math.Max(0, elapsed-baseline)), f(elapsed / baseline), fmt.Sprint(compression.SIMTHasCoRunOverlap(stats, "raw_fast_compress", "zero_fast_compress")), compression.SIMTCodeSHA256(), compression.SIMTCalibrationProtocol})
					fmt.Printf("co-run backgroundPages%d backgroundFirst%t foreground %.3fus slowdown%.3f overlap%t\n", n, bgFirst, elapsed*1e6, elapsed/baseline, compression.SIMTHasCoRunOverlap(stats, "raw_fast_compress", "zero_fast_compress"))
					allStats = append(allStats, stats...)
					return nil
				}); err != nil {
					return err
				}
			}
		}
		file, err := os.Create(filepath.Join(dir, "phase1_interference.csv"))
		if err != nil {
			return err
		}
		w := csv.NewWriter(file)
		w.WriteAll(ir)
		err = w.Error()
		ce := file.Close()
		if err != nil {
			return err
		}
		if ce != nil {
			return ce
		}
	}

	reportName := "phase1_" + mode + ".csv"
	if mode == "interference" {
		reportName = "phase1_interference_dispatches.csv"
	}
	file, err := os.Create(filepath.Join(dir, reportName))
	if err != nil {
		return err
	}
	w := csv.NewWriter(file)
	w.WriteAll(rows)
	err = w.Error()
	ce := file.Close()
	if err != nil {
		return err
	}
	if ce != nil {
		return ce
	}
	b, err := json.MarshalIndent(allStats, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "phase1_"+mode+"_waves.json"), b, 0644)
}
func f(x float64) string { return fmt.Sprintf("%.12g", x) }

func timingCase(f func(*runner.Platform, *driver.Context, *compression.SIMTObserver, *compression.SIMTHBMObserver) error) error {
	p := runner.MakeR9NanoBuilder().WithNumGPU(1).WithComputeUnitsPerGPU(1, 4).Build()
	ctx := p.Driver.Init()
	p.Driver.SelectGPU(ctx, 1)
	o := compression.NewSIMTObserver(p.Engine, 1e9)
	hbm := compression.NewSIMTHBMObserver()
	for _, g := range p.GPUs {
		for _, controller := range g.MemControllers {
			controller.AcceptHook(hbm)
		}
		for _, cu := range g.CUs {
			cu.AcceptHook(o)
		}
	}
	p.Driver.Run()
	defer p.Driver.Terminate()
	defer p.Engine.Finished()
	return f(p, ctx, o, hbm)
}
