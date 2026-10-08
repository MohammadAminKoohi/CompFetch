package compfetch_test

import (
	"math/rand"
	"os"
	"testing"

	"github.com/sarchlab/mgpusim/v3/benchmarks/compfetch"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

func TestKernelABI(t *testing.T) {
	for _, name := range compfetch.Names {
		for _, decode := range []bool{false, true} {
			if _, err := compfetch.Kernel(name, decode); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// Opt in because real instruction simulation is much slower than native tests.
func TestGPU(t *testing.T) {
	if os.Getenv("COMPFETCH_GPU_TEST") != "1" {
		t.Skip("set COMPFETCH_GPU_TEST=1 for instruction-level round trips")
	}
	p := runner.MakeEmuBuilder().WithNumGPU(1).Build()
	ctx := p.Driver.Init()
	p.Driver.SelectGPU(ctx, 1)
	p.Driver.Run()
	defer p.Engine.Finished()
	defer p.Driver.Terminate()
	rng := rand.New(rand.NewSource(31))
	random := make([]byte, 129)
	rng.Read(random)
	chunks := [][]byte{nil, {1}, {0xff, 0, 0x80}, make([]byte, 256), random, []byte("abcabcabcabcabcabcabcabcabcabcabcabcabcabc")}
	for _, name := range compfetch.Names {
		t.Run(name, func(t *testing.T) {
			if _, err := compfetch.RoundTrip(p.Driver, ctx, p.Engine, name, chunks); err != nil {
				t.Fatal(err)
			}
		})
	}
}
