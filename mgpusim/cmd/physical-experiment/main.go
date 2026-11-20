package main

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	experiment "github.com/sarchlab/mgpusim/v3/benchmarks/phase2"
	codec "github.com/sarchlab/mgpusim/v3/compression"
)

func main() {
	mode := flag.String("mode", "validate", "validate or run")
	selected := flag.Int("codec", -1, "validate only this codec (0..5); default all")
	out := flag.String("out", "benchmarks/phase2/physical-results", "output directory")
	flag.Parse()
	if err := run(*mode, *selected, *out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func save(path string, v interface{}) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err = os.WriteFile(path+".tmp", b, 0644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

type artifact struct {
	Model        string
	CodeSHA256   string
	SourceSHA256 map[string]string
	Rows         []experiment.PhysicalResult
}

func fingerprint() (map[string]string, error) {
	paths := []string{"compression/kernels/persistent.cl", "compression/kernels/persistent_lib.clh", "compression/kernels/persistent.hsaco", "timing/compression/physical/controller.go", "timing/cu/scheduler.go", "timing/cu/scratchpadpreparer.go", "timing/cu/simdunit.go", "timing/cu/ldsunit.go", "timing/cp/internal/resource/curesourceimpl.go", "driver/preparedkernel.go", "benchmarks/phase2/physical.go", "samples/runner/r9nanobuilder.go", "samples/runner/timingplatform.go", "../akita/mem/cache/writeback/directorystage.go", "../akita/mem/cache/writeback/writebufferstage.go", "../akita/noc/networking/pcie/pcie.go"}
	paths = append(paths, "timing/cu/computeunit.go", "timing/cp/commandprocessor.go", "timing/cp/internal/resource/curesourcepool.go", "../akita/mem/vm/mmu/mmu.go", "../akita/mem/vm/tlb/tlb.go", "../akita/mem/vm/addresstranslator/addresstranslator.go", "../akita/mem/vm/pagetable.go", "../akita/mem/vm/protocol.go", "../akita/mem/cache/writearound/cache.go")
	m := map[string]string{}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		m[p] = fmt.Sprintf("%x", sha256.Sum256(b))
	}
	return m, nil
}
func run(mode string, selected int, out string) error {
	if (mode != "validate" && mode != "run") || selected > 5 || selected < -1 {
		return fmt.Errorf("invalid experiment")
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		return err
	}
	sources, err := fingerprint()
	if err != nil {
		return err
	}
	a := artifact{Model: "instruction-executed-persistent-v1", CodeSHA256: codec.PersistentCodeSHA256(), SourceSHA256: sources}
	profiles, err := codec.SyntheticProfiles()
	if err != nil {
		return err
	}
	for i := range profiles {
		b, e := os.ReadFile(filepath.Join("compression/results", profiles[i].Name+".bin"))
		if e != nil {
			return e
		}
		profiles[i].Page = b
	}
	profileHashes := map[string]string{}
	for _, p := range profiles {
		profileHashes[p.Name] = fmt.Sprintf("%x", sha256.Sum256(p.Page))
	}
	filename := mode
	if selected >= 0 {
		filename += "-codec" + strconv.Itoa(selected)
	}
	path := filepath.Join(out, filename+".json")
	if b, e := os.ReadFile(path); e == nil {
		var old artifact
		if e = json.Unmarshal(b, &old); e != nil {
			return e
		}
		b1, _ := json.Marshal(sources)
		b2, _ := json.Marshal(old.SourceSHA256)
		if old.Model != a.Model || old.CodeSHA256 != a.CodeSHA256 || string(b1) != string(b2) {
			return fmt.Errorf("stale physical checkpoint: use a fresh output directory")
		}
		a.Rows = old.Rows
		for _, r := range a.Rows {
			if r.ProfileSHA256 != profileHashes[r.Profile] || r.Execution != a.Model || r.CodeSHA256 != a.CodeSHA256 || !r.Verified {
				return fmt.Errorf("stale or unverified physical row: use a fresh output directory")
			}
		}
	}
	for _, p := range profiles {
		if mode == "run" && p.Name != "A_SparseReLU" && p.Name != "C_IntegerStencil" && p.Name != "F_CryptoRandom" {
			continue
		}
		rates := []float64{16}
		if mode == "run" {
			rates = []float64{.25, 1, 16}
		}
		for _, rate := range rates {
			for id := codec.CodecBypass; id <= codec.CodecGDeflate; id++ {
				if selected >= 0 && int(id) != selected {
					continue
				}
				if mode == "run" && id != codec.CodecBypass && id != codec.CodecZeroMask && !(id == codec.CodecSIMTBDI && p.Name == "C_IntegerStencil") {
					continue
				}
				done := false
				for _, r := range a.Rows {
					if r.Profile == p.Name && r.Codec == id && r.LinkGBps == rate && r.Verified {
						done = true
						break
					}
				}
				if done {
					continue
				}
				r, e := experiment.PhysicalTransfer(p, id, rate, 1)
				if e != nil {
					return fmt.Errorf("%s codec%d: %w", p.Name, id, e)
				}
				a.Rows = append(a.Rows, r)
				fmt.Printf("%s codec%d link%.2f: cold%.3fus warm%.3fus inst%d sleep%d VRAM%d SRAM%d verified%v\n", p.Name, id, rate, r.ColdPipelineUS, r.TransferUS, r.Instructions, r.SleepInstructions, r.QueueVRAMBytes, r.ControllerSRAMBytes, r.Verified)
				if e = save(path, a); e != nil {
					return e
				}
			}
		}
	}
	f, err := os.Create(filepath.Join(out, filename+".csv"))
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	w.Write([]string{"Profile", "Codec", "LinkGBps", "ColdPipelineUS", "WarmTransferUS", "KernelStartupUS", "Instructions", "SleepInstructions", "QueueVRAMBytes", "ControllerSRAMBytes", "LinkBytes", "QueueReadBytes", "QueueWriteBytes", "Verified"})
	for _, r := range a.Rows {
		w.Write([]string{r.Profile, strconv.Itoa(int(r.Codec)), fmt.Sprint(r.LinkGBps), fmt.Sprint(r.ColdPipelineUS), fmt.Sprint(r.TransferUS), fmt.Sprint(r.KernelStartupUS), fmt.Sprint(r.Instructions), fmt.Sprint(r.SleepInstructions), fmt.Sprint(r.QueueVRAMBytes), fmt.Sprint(r.ControllerSRAMBytes), fmt.Sprint(r.Source.LinkBytes + r.Destination.LinkBytes), fmt.Sprint(r.Source.QueueReadBytes + r.Destination.QueueReadBytes), fmt.Sprint(r.Source.QueueWriteBytes + r.Destination.QueueWriteBytes), fmt.Sprint(r.Verified)})
	}
	return w.Error()
}
