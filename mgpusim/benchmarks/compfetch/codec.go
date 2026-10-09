// Package compfetch exposes software compression kernels for MGPUSim v3.
// It implements codecs only; scheduling, adaptation, and migration are external.
package compfetch

import (
	"bytes"
	_ "embed"
	"fmt"

	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/insts"
	"github.com/sarchlab/mgpusim/v3/kernels"
)

const MaxChunk = 65536
const ScratchBytes = 65536 + 8*MaxChunk

// Names are stable kernel prefixes, not aliases for external container formats.
var Names = []string{"raw", "bdi", "bpc", "fpc", "cpackz", "rle", "delta", "cascaded", "lz4", "snappy", "gdeflate", "bitshuffle_lz4"}

//go:embed kernels.hsaco
var code []byte

// Args is the common OpenCL ABI, including legacy HSA hidden global offsets.
// ScratchStride is bytes and must equal ScratchBytes per chunk.
// Each work-item owns a chunk; status is 0 OK, 1 capacity, 2 bad stream, 3 bad ABI.
type Args struct {
	Input, Output, InputSizes, OutputSizes, Status, Workspace     driver.Ptr
	SrcStride, DstStride, ScratchStride, Chunks                   uint32
	HiddenGlobalOffsetX, HiddenGlobalOffsetY, HiddenGlobalOffsetZ int64
}

// Kernel returns an actual gfx803 code object suitable for EnqueueLaunchKernel.
func Kernel(codec string, decompress bool) (*insts.HsaCo, error) {
	found := false
	for _, name := range Names {
		if name == codec {
			found = true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("unknown codec %q", codec)
	}
	suffix := "_compress"
	if decompress {
		suffix = "_decompress"
	}
	k := kernels.LoadProgramFromMemory(code, codec+suffix)
	if k == nil {
		return nil, fmt.Errorf("missing kernel %s%s", codec, suffix)
	}
	if k.WIPrivateSegmentByteSize != 0 {
		return nil, fmt.Errorf("%s%s needs unsupported private scratch (%d bytes)", codec, suffix, k.WIPrivateSegmentByteSize)
	}
	return k, nil
}

// Result contains actual device-produced bytes and kernel-only simulated times.
// Times are meaningful only on a timing platform, not the functional emulator.
type Result struct {
	Encoded                            [][]byte
	InputBytes, EncodedBytes           int
	CompressSeconds, DecompressSeconds float64
}

// RoundTrip is a correctness/microbenchmark harness. It does not select a codec,
// migrate data, or schedule overlapping work. Kernel and Args can be used directly
// by a future runtime to retain buffers on device and enqueue asynchronous work.
func RoundTrip(d *driver.Driver, ctx *driver.Context, engine sim.Engine, codec string, chunks [][]byte) (Result, error) {
	var result Result
	if len(chunks) == 0 || len(chunks) > 256 {
		return result, fmt.Errorf("need between 1 and 256 chunks")
	}
	c, err := Kernel(codec, false)
	if err != nil {
		return result, err
	}
	u, err := Kernel(codec, true)
	if err != nil {
		return result, err
	}
	stride := 1
	for _, chunk := range chunks {
		if len(chunk) > MaxChunk {
			return result, fmt.Errorf("chunk exceeds %d bytes", MaxChunk)
		}
		if len(chunk) > stride {
			stride = len(chunk)
		}
		result.InputBytes += len(chunk)
	}
	stride = (stride + 3) &^ 3
	encodedStride := 2*stride + 1024
	input := make([]byte, stride*len(chunks))
	lengths := make([]uint32, len(chunks))
	for i, chunk := range chunks {
		copy(input[i*stride:], chunk)
		lengths[i] = uint32(len(chunk))
	}
	var allocated []driver.Ptr
	alloc := func(n int) driver.Ptr {
		p := d.AllocateMemory(ctx, uint64(n))
		allocated = append(allocated, p)
		return p
	}
	defer func() {
		for _, p := range allocated {
			_ = d.FreeMemory(ctx, p)
		}
	}()
	in, out, decoded := alloc(len(input)), alloc(encodedStride*len(chunks)), alloc(len(input))
	inputSizes, encodedSizes, decodedSizes := alloc(4*len(chunks)), alloc(4*len(chunks)), alloc(4*len(chunks))
	compressStatus, decompressStatus := alloc(4*len(chunks)), alloc(4*len(chunks))
	scratch := alloc(ScratchBytes * len(chunks))
	d.MemCopyH2D(ctx, in, input)
	d.MemCopyH2D(ctx, inputSizes, lengths)
	a := Args{Input: in, Output: out, InputSizes: inputSizes, OutputSizes: encodedSizes,
		Status: compressStatus, Workspace: scratch, SrcStride: uint32(stride), DstStride: uint32(encodedStride),
		ScratchStride: ScratchBytes, Chunks: uint32(len(chunks))}
	global := [3]uint32{uint32((len(chunks) + 63) / 64 * 64), 1, 1}
	local := [3]uint16{64, 1, 1}
	start := engine.CurrentTime()
	d.LaunchKernel(ctx, c, global, local, &a)
	compressed := engine.CurrentTime()
	a.Input = out
	a.Output = decoded
	a.InputSizes = encodedSizes
	a.OutputSizes = decodedSizes
	a.Status = decompressStatus
	a.SrcStride = uint32(encodedStride)
	a.DstStride = uint32(stride)
	d.LaunchKernel(ctx, u, global, local, &a)
	decompressed := engine.CurrentTime()
	result.CompressSeconds = float64(compressed - start)
	result.DecompressSeconds = float64(decompressed - compressed)
	cs, ds, es, sz := make([]uint32, len(chunks)), make([]uint32, len(chunks)), make([]uint32, len(chunks)), make([]uint32, len(chunks))
	d.MemCopyD2H(ctx, cs, compressStatus)
	d.MemCopyD2H(ctx, ds, decompressStatus)
	d.MemCopyD2H(ctx, es, encodedSizes)
	d.MemCopyD2H(ctx, sz, decodedSizes)
	got := make([]byte, len(input))
	packed := make([]byte, encodedStride*len(chunks))
	d.MemCopyD2H(ctx, got, decoded)
	d.MemCopyD2H(ctx, packed, out)
	for i, want := range chunks {
		if cs[i] != 0 || ds[i] != 0 {
			return result, fmt.Errorf("%s chunk %d: compress status=%d, decompress status=%d, encoded size=%d, prefix=%x", codec, i, cs[i], ds[i], es[i], packed[i*encodedStride:i*encodedStride+16])
		}
		if es[i] > uint32(encodedStride) || sz[i] != uint32(len(want)) {
			return result, fmt.Errorf("%s chunk %d: invalid output lengths", codec, i)
		}
		if !bytes.Equal(want, got[i*stride:i*stride+len(want)]) {
			return result, fmt.Errorf("%s chunk %d: lossless verification failed", codec, i)
		}
		result.Encoded = append(result.Encoded, append([]byte(nil), packed[i*encodedStride:i*encodedStride+int(es[i])]...))
		result.EncodedBytes += int(es[i])
	}
	return result, nil
}
