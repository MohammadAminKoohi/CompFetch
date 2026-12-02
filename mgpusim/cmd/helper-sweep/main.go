package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/sarchlab/mgpusim/v3/benchmarks/phase2"
	codec "github.com/sarchlab/mgpusim/v3/compression"
)

func main() {
	profileName := flag.String("profile", "A_SparseReLU", "data profile name")
	codecID := flag.Int("codec", 1, "codec id: 0=raw, 1=zero, 2=bdi, 3=bpc")
	linkGBps := flag.Float64("link-gbps", 16.0, "PCIe link bandwidth in GB/s")
	pages := flag.Int("pages", 8, "number of 64KiB pages (1..16)")
	workers := flag.Int("workers", 4, "persistent helper wave64s per GPU (4,8,16,32)")
	helperCUs := flag.Int("helper-cus", 4, "number of helper CUs per GPU")
	totalCUs := flag.Int("total-cus", 16, "total CUs per GPU (4,8,16,32,64)")
	depth := flag.Int("depth", 0, "ring depth per worker (0=auto)")
	pollCycles := flag.Uint64("poll-cycles", 16, "DMA poll interval in cycles")
	outPath := flag.String("out", "", "optional JSON output path")
	flag.Parse()

	profiles, err := codec.SyntheticProfiles()
	if err != nil {
		log.Fatalf("SyntheticProfiles failed: %v", err)
	}
	var profile codec.DataProfile
	found := false
	for _, p := range profiles {
		if p.Name == *profileName {
			profile = p
			found = true
			break
		}
	}
	if !found {
		log.Fatalf("unknown profile %q", *profileName)
	}

	cfg := phase2.PhysicalConfig{
		Pages:      *pages,
		Workers:    *workers,
		HelperCUs:  *helperCUs,
		TotalCUs:   *totalCUs,
		Depth:      *depth,
		PollCycles: *pollCycles,
	}
	res, err := phase2.PhysicalTransferConfigured(profile, codec.CodecID(*codecID), *linkGBps, cfg)
	if err != nil {
		log.Fatalf("PhysicalTransferConfigured failed: %v", err)
	}
	totalBytes := float64(*pages * codec.PageSize)
	effGBps := 0.0
	if res.TransferUS > 0 {
		effGBps = (totalBytes / 1e9) / (res.TransferUS * 1e-6)
	}
	payload := map[string]interface{}{
		"config":             cfg,
		"profile":            res.Profile,
		"codec":              int(res.Codec),
		"link_gbps":          res.LinkGBps,
		"pages":              res.Pages,
		"total_bytes":        int(totalBytes),
		"transfer_us":        res.TransferUS,
		"cold_pipeline_us":   res.ColdPipelineUS,
		"kernel_startup_us":  res.KernelStartupUS,
		"us_per_64k_page":    res.TransferUS / float64(res.Pages),
		"effective_gbps":     effGBps,
		"wire_bytes":         res.Source.LinkBytes,
		"queue_read_bytes":   res.Source.QueueReadBytes + res.Destination.QueueReadBytes,
		"instructions":       res.Instructions,
		"sleep_instructions": res.SleepInstructions,
		"actual_waves":       res.ActualHelperWaves,
		"verified":           res.Verified,
	}
	b, _ := json.MarshalIndent(payload, "", "  ")
	if *outPath != "" {
		if err := os.WriteFile(*outPath, b, 0644); err != nil {
			log.Fatalf("write %s: %v", *outPath, err)
		}
	}
	fmt.Println(string(b))
}
