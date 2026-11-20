package simt_test

import (
	"fmt"
	"testing"

	"github.com/sarchlab/mgpusim/v3/compression"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

// Exercise partial-line bitmap/payload writes with 32 waves resident per CU.
// Single-page tests do not cover the cache/transaction pressure of this path.
func TestSIMTHighOccupancyZero(t *testing.T) {
	profiles, err := compression.SyntheticProfiles()
	if err != nil {
		t.Fatal(err)
	}
	p := runner.MakeR9NanoBuilder().WithNumGPU(1).WithComputeUnitsPerGPU(1, 4).Build()
	ctx := p.Driver.Init()
	p.Driver.SelectGPU(ctx, 1)
	o := compression.NewSIMTObserver(p.Engine, 1e9)
	for _, g := range p.GPUs {
		for _, cu := range g.CUs {
			cu.AcceptHook(o)
		}
	}
	p.Driver.Run()
	defer p.Driver.Terminate()
	defer p.Engine.Finished()
	pages := make([][]byte, 32)
	for i := range pages {
		pages[i] = profiles[0].Page
	}
	for repeat := 0; repeat < 3; repeat++ {
		for _, variant := range []compression.SIMTVariant{compression.SIMTReference, compression.SIMTOptimized} {
			t.Run(fmt.Sprintf("%s/repeat%d", variant, repeat), func(t *testing.T) {
				o.Reset()
				_, err := compression.SIMTBatchRoundTrip(p.Driver, ctx, p.Engine, pages, compression.SIMTBatchOptions{CodecID: compression.CodecZeroMask, Variant: variant, LocalSize: 256})
				if err != nil {
					t.Fatal(err)
				}
				if len(o.Errors) > 0 {
					t.Fatal(o.Errors)
				}
				if err := compression.ValidateSIMTCoverage(o.Snapshot()); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}
