package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	experiment "github.com/sarchlab/mgpusim/v3/benchmarks/phase2"
	codec "github.com/sarchlab/mgpusim/v3/compression"
)

type scenarioCase struct {
	Group, Profile string
	Options        experiment.ScenarioOptions
}
type artifact struct {
	Model        string
	SourceSHA256 map[string]string
	Result       experiment.ScenarioResult
}

func main() {
	group := flag.String("group", "all", "all, oversubscription, link, hbm, compute, random, stride, cost, large")
	selected := flag.String("case", "", "exact case name; empty runs group")
	out := flag.String("out", "", "results directory; defaults to fresh cost-results/cost-prefetch-results")
	flag.Parse()
	if *out == "" {
		*out = "benchmarks/phase2/cost-scan-results"
		if *group == "large" {
			*out = "benchmarks/phase2/large-results"
		}
		if *group == "stride" {
			*out = "benchmarks/phase2/cost-scan-prefetch-results"
		}
	}
	if err := run(*group, *selected, *out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func cases() []scenarioCase {
	var all []scenarioCase
	add := func(group, profile string, o experiment.ScenarioOptions, modes ...string) {
		for _, mode := range modes {
			v := o
			v.Mode = mode
			v.Name += "-" + mode
			all = append(all, scenarioCase{group, profile, v})
		}
	}
	base := experiment.ScenarioOptions{Pressure: "none", WorkingPages: 1, Frames: 1, Trace: []uint32{0}, LinkGBps: 16, HBMBanks: 16}
	for _, profile := range []string{"A_SparseReLU", "C_IntegerStencil"} {
		o := base
		o.Name = "oversub-" + profile
		o.WorkingPages = 20
		o.Frames = 2
		o.AvailableVRAM = 17 * 65536
		o.Trace = nil
		for i := 0; i < 20; i++ {
			o.Trace = append(o.Trace, uint32(i))
		}
		o.Trace = append(o.Trace, 0, 1, 2, 3)
		mode := "zero"
		if profile == "C_IntegerStencil" {
			mode = "bdi"
		}
		add("oversubscription", profile, o, "raw", mode)
	}
	for _, rate := range []float64{.025, .25, 16} {
		o := base
		o.Name = fmt.Sprintf("link-%g", rate)
		o.LinkGBps = rate
		o.WorkingPages = 4
		o.Trace = []uint32{0, 1, 2, 3}
		add("link", "A_SparseReLU", o, "raw", "zero")
	}
	for _, banks := range []int{1, 16} {
		o := base
		o.Name = fmt.Sprintf("hbm-%d", banks)
		o.Pressure = "stream"
		o.HBMBanks = banks
		o.PressureWaves = 48
		o.PressureSteps = 256
		o.PressureRounds = 4
		add("hbm", "A_SparseReLU", o, "raw", "raw-reserved", "zero")
	}
	o := base
	o.Name = "compute"
	o.Pressure = "compute"
	o.ConsumerRounds = 8192
	o.PressureWaves = 48
	o.PressureSteps = 16
	o.PressureRounds = 8192
	add("compute", "A_SparseReLU", o, "raw", "raw-reserved", "zero")
	o = base
	o.Name = "random"
	add("random", "F_CryptoRandom", o, "raw", "zero")
	addStride := func(name, profile string, o experiment.ScenarioOptions, codecMode string) {
		for _, mode := range []string{"raw", codecMode} {
			for _, prefetch := range []bool{false, true} {
				v := o
				v.Mode = mode
				v.StridePrefetch = prefetch
				state := "off"
				if prefetch {
					state = "on"
				}
				v.Name = name + "-" + mode + "-" + state
				all = append(all, scenarioCase{"stride", profile, v})
			}
		}
	}
	o = base
	o.Frames = 2
	o.WorkingPages = 8
	o.Trace = []uint32{0, 1, 2, 3, 4, 5, 6, 7}
	o.ConsumerRounds = 8192
	addStride("stride-sparse-16", "A_SparseReLU", o, "zero")
	o.ConsumerRounds = 0
	addStride("stride-memory-16", "A_SparseReLU", o, "zero")
	o.ConsumerRounds = 8192
	addStride("stride-stencil-16", "C_IntegerStencil", o, "bdi")
	o.LinkGBps = .025
	addStride("stride-sparse-0.025", "A_SparseReLU", o, "zero")
	o.LinkGBps = 16
	o.WorkingPages = 20
	o.AvailableVRAM = 17 * 65536
	o.Trace = nil
	for i := 0; i < 20; i++ {
		o.Trace = append(o.Trace, uint32(i))
	}
	o.Trace = append(o.Trace, 0, 1, 2, 3)
	addStride("stride-oversub", "A_SparseReLU", o, "zero")
	for _, entry := range []struct{ profile, mode string }{{"A_SparseReLU", "zero"}, {"C_IntegerStencil", "bdi"}} {
		o := base
		o.Name = "cost-" + entry.mode
		o.WorkingPages, o.Frames = 2, 2
		o.Trace = []uint32{0, 1}
		add("cost", entry.profile, o, "raw", entry.mode)
		o.DedicatedHelperCUs = true
		o.Name += "-dedicated"
		add("cost", entry.profile, o, entry.mode)
	}

	// Larger streams keep the executed kernels and finite queue geometry fixed.
	for _, spec := range []struct {
		name, profile, mode     string
		pages, accesses, rounds int
		rate                    float64
		budget                  bool
		prefetch                bool
	}{
		{"large32-memory-fast", "A_SparseReLU", "zero", 32, 32, 0, 16, false, true},
		{"large32-overlap-fast", "A_SparseReLU", "zero", 32, 32, 8192, 16, false, true},
		{"large32-memory-limited", "A_SparseReLU", "zero", 32, 32, 0, .25, false, true},
		{"large32-bdi-limited", "C_IntegerStencil", "bdi", 32, 32, 0, .25, false, true},
		{"large64-oversub-limited", "A_SparseReLU", "zero", 64, 80, 8192, .25, true, true},
		{"large256-demand-limited", "A_SparseReLU", "zero", 256, 256, 0, .25, false, false},
		{"large32-random-limited", "F_CryptoRandom", "zero", 32, 32, 0, .25, false, false},
	} {
		for _, mode := range []string{"raw", spec.mode} {
			states := []bool{false}
			if spec.prefetch {
				states = append(states, true)
			}
			for _, prefetch := range states {
				o := base
				o.Mode, o.WorkingPages, o.ConsumerRounds, o.LinkGBps = mode, spec.pages, spec.rounds, spec.rate
				o.Frames, o.StridePrefetch = 2, prefetch
				if spec.budget {
					o.AvailableVRAM = 17 * 65536
					if mode == "raw" {
						o.Frames = 10
					}
				}
				o.Trace = nil
				for i := 0; i < spec.accesses; i++ {
					page := i
					if i >= spec.pages {
						page = (i - spec.pages) % 8
					}
					o.Trace = append(o.Trace, uint32(page))
				}
				state := "off"
				if prefetch {
					state = "on"
				}
				o.Name = spec.name + "-" + mode + "-" + state
				all = append(all, scenarioCase{"large", spec.profile, o})
			}
		}
	}
	return all
}
func fingerprint() (map[string]string, error) {
	hashes := map[string]string{}
	for _, root := range []string{"compression", "timing", "insts", "emu", "driver", "kernels", "protocol", "samples/runner", "benchmarks/phase2", "cmd/scenario-experiment", "../akita"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == ".git" || d.Name() == "node_modules" {
					return filepath.SkipDir
				}
				return nil
			}
			ext := filepath.Ext(path)
			if ext != ".go" && ext != ".cl" && ext != ".clh" && ext != ".hsaco" && d.Name() != "build.sh" {
				return nil
			}
			if strings.Contains(path, "/gpu/") && d.Name() != "scenarios.cl" && d.Name() != "scenarios.hsaco" && d.Name() != "build.sh" {
				return nil
			}
			b, e := os.ReadFile(path)
			if e != nil {
				return e
			}
			hashes[path] = fmt.Sprintf("%x", sha256.Sum256(b))
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	for _, p := range []string{"go.mod", "go.sum", "../akita/go.mod", "../akita/go.sum"} {
		b, e := os.ReadFile(p)
		if e != nil {
			return nil, e
		}
		hashes[p] = fmt.Sprintf("%x", sha256.Sum256(b))
	}
	return hashes, nil
}
func run(group, selected, out string) error {
	sources, err := fingerprint()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(out, 0755); err != nil {
		return err
	}
	matched := 0
	for _, c := range cases() {
		if group != "all" && group != c.Group || selected != "" && selected != c.Options.Name {
			continue
		}
		matched++
		data, e := os.ReadFile(filepath.Join("compression/results", c.Profile+".bin"))
		if e != nil {
			return e
		}
		profile := codec.DataProfile{Name: c.Profile, Page: data}
		path := filepath.Join(out, c.Options.Name+".json")
		if b, e := os.ReadFile(path); e == nil {
			var old artifact
			if e = json.Unmarshal(b, &old); e != nil {
				return e
			}
			if old.Model != experiment.ScenarioProtocol || !reflect.DeepEqual(old.SourceSHA256, sources) || !reflect.DeepEqual(old.Result.Options, c.Options) || !old.Result.Verified || old.Result.ProfileSHA256 != fmt.Sprintf("%x", sha256.Sum256(data)) {
				return fmt.Errorf("stale/unverified result %s; choose fresh directory", path)
			}
			fmt.Println("verified checkpoint", c.Options.Name)
			continue
		} else if !os.IsNotExist(e) {
			return e
		}
		fmt.Println("running", c.Options.Name)
		r, e := experiment.RunScenario(c.Options, profile)
		if e != nil {
			return fmt.Errorf("%s: %w", c.Options.Name, e)
		}
		b, e := json.MarshalIndent(artifact{experiment.ScenarioProtocol, sources, r}, "", "  ")
		if e != nil {
			return e
		}
		if e = os.WriteFile(path+".tmp", append(b, '\n'), 0644); e != nil {
			return e
		}
		if e = os.Rename(path+".tmp", path); e != nil {
			return e
		}
		fmt.Printf("%s app %.3fus background %.3fus joint %.3fus demand-fetches %d hits %d evictions %d wire %d HBM-read %d verified %v host %.1fs\n", r.Options.Name, r.ApplicationUS, r.BackgroundUS, r.JointUS, r.Misses, r.Hits, r.Evictions, r.Source.LinkBytes+r.Destination.LinkBytes, r.HBM.ReadBytes, r.Verified, r.HostSeconds)
		fmt.Printf("prefetch issued%d useful%d late%d unused%d total-pages%d\n", r.PrefetchIssued, r.PrefetchUseful, r.PrefetchLate, r.PrefetchUnused, r.SourcePages)
	}
	if matched == 0 {
		return fmt.Errorf("no matching case")
	}
	return nil
}
