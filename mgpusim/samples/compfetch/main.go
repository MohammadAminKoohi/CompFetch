// CompFetch kernel-only correctness and latency harness.
package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"github.com/sarchlab/mgpusim/v3/benchmarks/compfetch"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"log"
	"math/rand"
	"os"
	"path/filepath"
)

func main() {
	codec := flag.String("codec", "all", "codec name or all")
	mode := flag.String("mode", "emu", "emu or timing")
	pattern := flag.String("pattern", "ramp", "zeros, random, ramp, runs, or text")
	size := flag.Int("chunk-size", 256, "bytes per chunk (0..65536)")
	count := flag.Int("chunks", 1, "independent chunks")
	device := flag.Int("device", 1, "simulated GPU ID (1-based)")
	dump := flag.String("dump-dir", "", "optional directory for source and encoded chunks")
	flag.Parse()
	if *size < 0 || *size > compfetch.MaxChunk || *count < 1 || *count > 256 || *device < 1 || *device > 16 {
		log.Fatal("invalid size, count, or device")
	}
	if *mode != "emu" && *mode != "timing" {
		log.Fatal("mode must be emu or timing")
	}
	var p *runner.Platform
	if *mode == "timing" {
		p = runner.MakeR9NanoBuilder().WithNumGPU(*device).Build()
	} else {
		p = runner.MakeEmuBuilder().WithNumGPU(*device).Build()
	}
	ctx := p.Driver.Init()
	p.Driver.SelectGPU(ctx, *device)
	p.Driver.Run()
	defer p.Engine.Finished()
	defer p.Driver.Terminate()
	chunks := make([][]byte, *count)
	rng := rand.New(rand.NewSource(1))
	for j := range chunks {
		b := make([]byte, *size)
		switch *pattern {
		case "zeros":
		case "random":
			rng.Read(b)
		case "ramp", "runs":
			for i := 0; i < len(b); i += 4 {
				v := uint32(i/4 + j)
				if *pattern == "runs" {
					v = uint32(i/64 + j)
				}
				var w [4]byte
				binary.LittleEndian.PutUint32(w[:], v)
				copy(b[i:], w[:])
			}
		case "text":
			for i := range b {
				b[i] = "CompFetch lossless GPU compression. "[i%35]
			}
		default:
			log.Fatal("unknown pattern")
		}
		chunks[j] = b
	}
	names := compfetch.Names
	if *codec != "all" {
		names = []string{*codec}
	}
	if *dump != "" {
		if err := os.MkdirAll(*dump, 0755); err != nil {
			log.Fatal(err)
		}
	}
	for _, name := range names {
		r, err := compfetch.RoundTrip(p.Driver, ctx, p.Engine, name, chunks)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("codec=%s mode=%s input_bytes=%d encoded_bytes=%d verified=true", name, *mode, r.InputBytes, r.EncodedBytes)
		if *mode == "timing" {
			fmt.Printf(" compress_seconds=%.12f decompress_seconds=%.12f", r.CompressSeconds, r.DecompressSeconds)
		}
		fmt.Println()
		if *dump != "" {
			for i, b := range r.Encoded {
				for suffix, data := range map[string][]byte{"input": chunks[i], "encoded": b} {
					if err := os.WriteFile(filepath.Join(*dump, fmt.Sprintf("%s-%d.%s", name, i, suffix)), data, 0644); err != nil {
						log.Fatal(err)
					}
				}
			}
		}
	}
}
