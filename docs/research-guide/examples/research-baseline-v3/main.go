// A minimal timing experiment with explicit platform construction and ROI labels.
// Run from mgpusim/:
// go run ../docs/research-guide/examples/research-baseline-v3/main.go -num-gpus 2 -length 1024
package main

import (
	"flag"
	"fmt"
	"log"

	"github.com/sarchlab/mgpusim/v3/benchmarks/heteromark/fir"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

func main() {
	numGPU := flag.Int("num-gpus", 2, "Number of physical GPUs; selected IDs are 1..N.")
	length := flag.Int("length", 1024, "FIR length; must be positive and divisible by GPU count.")
	pageBits := flag.Uint64("page-bits", 12, "Page size exponent; baseline is 12 (4 KiB).")
	flag.Parse()
	if *numGPU < 1 || *length < 1 || *length%*numGPU != 0 {
		log.Fatal("require positive GPU count and length divisible by GPU count")
	}
	if *pageBits < 6 || *pageBits > 22 {
		log.Fatal("this teaching example limits page-bits to 6..22")
	}

	// No monitor is attached, so this standalone experiment needs no HTTP socket.
	// This uses the sibling Akita v3 checkout through the local replacement.
	platform := runner.MakeR9NanoBuilder().
		WithNumGPU(*numGPU).
		WithLog2PageSize(*pageBits).
		Build()
	gpuIDs := make([]int, *numGPU)
	for i := range gpuIDs {
		gpuIDs[i] = i + 1
	}
	benchmark := fir.NewBenchmark(platform.Driver)
	benchmark.Length = *length
	benchmark.SelectGPU(gpuIDs)

	platform.Driver.Run()
	benchmark.Run() // Includes initialization, host copies, and kernel execution.
	workloadEnd := platform.Engine.CurrentTime()
	benchmark.Verify() // Copies results back and checks an independent CPU reference.
	verificationEnd := platform.Engine.CurrentTime()
	platform.Driver.Terminate()
	platform.Engine.Finished()

	fmt.Printf("mode=timing engine=serial gpu_ids=%v length=%d page_bytes=%d\n",
		gpuIDs, *length, uint64(1)<<*pageBits)
	fmt.Printf("workload_end_seconds=%.12f\n", workloadEnd)
	fmt.Printf("verification_copy_interval_seconds=%.12f\n", verificationEnd-workloadEnd)
	fmt.Printf("final_simulated_seconds=%.12f\n", verificationEnd)
}
