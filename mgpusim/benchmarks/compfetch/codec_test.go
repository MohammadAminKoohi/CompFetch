package compfetch_test

import (
	"bytes"
	"encoding/json"
	"math/rand"
	"os"
	"testing"

	"github.com/sarchlab/mgpusim/v3/benchmarks/compfetch"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

func TestKernelABI(t *testing.T) {
	for _, name := range compfetch.Names {
		for _, decode := range []bool{false, true} {
			if k, err := compfetch.Kernel(name, decode); err != nil {
				t.Fatal(err)
			} else {
				t.Logf("%s decode=%t VGPR=%d SGPR=%d private=%d", name, decode, k.WIVgprCount, k.WFSgprCount, k.WIPrivateSegmentByteSize)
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
	page := make([]byte, 4096)
	rng.Read(page)
	chunks := [][]byte{nil, {1}, {0xff, 0, 0x80}, make([]byte, 256), random, []byte("abcabcabcabcabcabcabcabcabcabcabcabcabcabc"), page}
	for _, name := range compfetch.Names {
		t.Run(name, func(t *testing.T) {
			if _, err := compfetch.RoundTrip(p.Driver, ctx, p.Engine, name, chunks); err != nil {
				t.Fatal(err)
			}
		})
	}
	t.Run("external-streams", func(t *testing.T) { testExternal(t, p, ctx) })
}

func TestTiming(t *testing.T) {
	if os.Getenv("COMPFETCH_TIMING_TEST") != "1" {
		t.Skip("set COMPFETCH_TIMING_TEST=1 for timing round trips")
	}
	p := runner.MakeR9NanoBuilder().WithNumGPU(2).Build()
	ctx := p.Driver.Init()
	p.Driver.SelectGPU(ctx, 2)
	p.Driver.Run()
	defer p.Engine.Finished()
	defer p.Driver.Terminate()
	random := make([]byte, 129)
	rand.New(rand.NewSource(49)).Read(random)
	chunks := [][]byte{random, bytes.Repeat([]byte("ABCD"), 32), make([]byte, 128)}
	for _, name := range compfetch.Names {
		t.Run(name, func(t *testing.T) {
			r, err := compfetch.RoundTrip(p.Driver, ctx, p.Engine, name, chunks)
			if err != nil {
				t.Fatal(err)
			}
			if r.CompressSeconds <= 0 || r.DecompressSeconds <= 0 {
				t.Fatal("missing timing intervals")
			}
		})
	}
}

func testExternal(t *testing.T, p *runner.Platform, ctx *driver.Context) {
	var fixtures struct {
		Cases []struct {
			Codec, Label   string
			Input, Encoded []byte
		}
	}
	b, err := os.ReadFile("testdata/interop.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(b, &fixtures); err != nil {
		t.Fatal(err)
	}
	for _, f := range fixtures.Cases {
		t.Run(f.Codec+"/"+f.Label, func(t *testing.T) {
			var allocations []driver.Ptr
			alloc := func(n int) driver.Ptr {
				ptr := p.Driver.AllocateMemory(ctx, uint64(n))
				allocations = append(allocations, ptr)
				return ptr
			}
			defer func() {
				for _, ptr := range allocations {
					_ = p.Driver.FreeMemory(ctx, ptr)
				}
			}()
			srcStride := (len(f.Encoded) + 7) &^ 3
			dstStride := (len(f.Input) + 7) &^ 3
			a := compfetch.Args{Input: alloc(srcStride), Output: alloc(dstStride), InputSizes: alloc(4), OutputSizes: alloc(4), Status: alloc(4), Workspace: alloc(compfetch.ScratchBytes), SrcStride: uint32(srcStride), DstStride: uint32(dstStride), ScratchStride: compfetch.ScratchBytes, Chunks: 1}
			p.Driver.MemCopyH2D(ctx, a.Input, f.Encoded)
			p.Driver.MemCopyH2D(ctx, a.InputSizes, []uint32{uint32(len(f.Encoded))})
			kernel, err := compfetch.Kernel(f.Codec, true)
			if err != nil {
				t.Fatal(err)
			}
			p.Driver.LaunchKernel(ctx, kernel, [3]uint32{64, 1, 1}, [3]uint16{64, 1, 1}, &a)
			status, size := []uint32{99}, []uint32{0}
			p.Driver.MemCopyD2H(ctx, status, a.Status)
			p.Driver.MemCopyD2H(ctx, size, a.OutputSizes)
			got := make([]byte, dstStride)
			p.Driver.MemCopyD2H(ctx, got, a.Output)
			if status[0] != 0 || size[0] != uint32(len(f.Input)) || !bytes.Equal(got[:len(f.Input)], f.Input) {
				t.Fatalf("external decode failed: status=%d size=%d", status[0], size[0])
			}
		})
	}
}
