package compression

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"fmt"
	"hash/crc32"
	"math/bits"
	"strings"

	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/insts"
	"github.com/sarchlab/mgpusim/v3/kernels"
)

//go:embed kernels/codecs.hsaco
var simtCode []byte

//go:embed kernels/codecs.cl
var simtSource []byte

//go:embed kernels/optimized.clh
var simtOptimizedSource []byte

//go:embed kernels/gdeflate.clh
var simtGDeflateSource []byte

//go:embed kernels/codecs.sha256
var simtManifest string

func SIMTCodeSHA256() string { return fmt.Sprintf("%x", sha256.Sum256(simtCode)) }

const SIMTEncodedStride = 32768
const GDeflateScratchStride = 16640

type SIMTGDeflateDecompressArgs struct {
	Input, Output, Sizes, Scratch                                 driver.Ptr
	HiddenGlobalOffsetX, HiddenGlobalOffsetY, HiddenGlobalOffsetZ int64
}

type SIMTCompressArgs struct {
	Input, Output, Sizes, Metrics                                 driver.Ptr
	HiddenGlobalOffsetX, HiddenGlobalOffsetY, HiddenGlobalOffsetZ int64
}
type SIMTDecompressArgs struct {
	Input, Output, Sizes                                          driver.Ptr
	HiddenGlobalOffsetX, HiddenGlobalOffsetY, HiddenGlobalOffsetZ int64
}
type SIMTSampleArgs struct {
	Input, Metrics                                                driver.Ptr
	HiddenGlobalOffsetX, HiddenGlobalOffsetY, HiddenGlobalOffsetZ int64
}

func SIMTKernel(id CodecID, decode bool) (*insts.HsaCo, error) {
	names := map[CodecID]string{CodecZeroMask: "zero", CodecSIMTBDI: "bdi", CodecWavefrontBPC: "bpc", CodecWarpLZ4: "lz4", CodecGDeflate: "gdeflate"}
	name, ok := names[id]
	if !ok {
		return nil, fmt.Errorf("no SIMT kernel for codec %d", id)
	}
	if decode {
		name += "_decompress"
	} else {
		name += "_compress"
	}
	return loadSIMTKernel(name)
}
func loadSIMTKernel(name string) (*insts.HsaCo, error) {
	if !strings.Contains(simtManifest, fmt.Sprintf("%x  gdeflate.clh", sha256.Sum256(simtGDeflateSource))) || !strings.Contains(simtManifest, fmt.Sprintf("%x  codecs.cl", sha256.Sum256(simtSource))) || !strings.Contains(simtManifest, fmt.Sprintf("%x  optimized.clh", sha256.Sum256(simtOptimizedSource))) || !strings.Contains(simtManifest, SIMTCodeSHA256()+"  codecs.hsaco") {
		return nil, fmt.Errorf("SIMT source/code mismatch: rebuild compression/kernels/build.sh")
	}
	k := kernels.LoadProgramFromMemory(simtCode, name)
	if k == nil {
		return nil, fmt.Errorf("missing gfx803 kernel %s", name)
	}
	if k.WIPrivateSegmentByteSize != 0 {
		return nil, fmt.Errorf("%s spills %d private bytes", name, k.WIPrivateSegmentByteSize)
	}
	return k, nil
}

type SIMTResult struct {
	Encoded                            [4][]byte
	CRC32                              [4]uint32
	SampleCounts                       [12]uint32
	CompressSeconds, DecompressSeconds float64
}

func SIMTSample(d *driver.Driver, ctx *driver.Context, page []byte) ([12]uint32, error) {
	var result [12]uint32
	if len(page) != PageSize {
		return result, fmt.Errorf("sampler needs a 64 KiB page")
	}
	k, err := loadSIMTKernel("tier2_sample")
	if err != nil {
		return result, err
	}
	input := d.AllocateMemory(ctx, PageSize)
	metrics := d.AllocateMemory(ctx, 48)
	defer d.FreeMemory(ctx, input)
	defer d.FreeMemory(ctx, metrics)
	d.MemCopyH2D(ctx, input, page)
	a := SIMTSampleArgs{Input: input, Metrics: metrics}
	d.LaunchKernel(ctx, k, [3]uint32{256, 1, 1}, [3]uint16{256, 1, 1}, &a)
	d.MemCopyD2H(ctx, result[:], metrics)
	return result, nil
}

// SIMTRoundTrip executes the compiled gfx803 instructions on the supplied
// platform. Kernel-only driver time includes launch overhead. For CU-active
// cycles and individual cache-line requests, attach SIMTObserver to timing CUs.
// localSize=256 is one four-wavefront team on one CU; localSize=64 launches four
// independent wavefront workgroups, which can occupy four different CUs.
func SIMTRoundTrip(d *driver.Driver, ctx *driver.Context, engine sim.Engine, id CodecID, page []byte, localSize uint16) (SIMTResult, error) {
	var result SIMTResult
	if id == CodecGDeflate {
		r, err := SIMTBatchRoundTrip(d, ctx, engine, [][]byte{page}, SIMTBatchOptions{CodecID: id, Variant: SIMTReference, LocalSize: localSize})
		if err != nil {
			return result, err
		}
		for i := 0; i < 4; i++ {
			result.Encoded[i] = r.Encoded[i]
			result.CRC32[i] = r.CRC32[i]
		}
		copy(result.SampleCounts[:], r.SampleCounts)
		result.CompressSeconds, result.DecompressSeconds = r.CompressSeconds, r.DecompressSeconds
		return result, nil
	}
	if len(page) != PageSize || (localSize != 64 && localSize != 256) {
		return result, fmt.Errorf("need a 64 KiB page and local size 64 or 256")
	}
	compress, err := SIMTKernel(id, false)
	if err != nil {
		return result, err
	}
	decompress, err := SIMTKernel(id, true)
	if err != nil {
		return result, err
	}
	var allocations []driver.Ptr
	alloc := func(n uint64) driver.Ptr {
		p := d.AllocateMemory(ctx, n)
		allocations = append(allocations, p)
		return p
	}
	defer func() {
		for _, p := range allocations {
			_ = d.FreeMemory(ctx, p)
		}
	}()
	input, output, decoded, sizes, metrics := alloc(PageSize), alloc(4*SIMTEncodedStride), alloc(PageSize), alloc(16), alloc(48)
	d.MemCopyH2D(ctx, input, page)
	a := SIMTCompressArgs{Input: input, Output: output, Sizes: sizes, Metrics: metrics}
	start := engine.CurrentTime()
	d.LaunchKernel(ctx, compress, [3]uint32{256, 1, 1}, [3]uint16{localSize, 1, 1}, &a)
	middle := engine.CurrentTime()
	b := SIMTDecompressArgs{Input: output, Output: decoded, Sizes: sizes}
	d.LaunchKernel(ctx, decompress, [3]uint32{256, 1, 1}, [3]uint16{localSize, 1, 1}, &b)
	end := engine.CurrentTime()
	result.CompressSeconds, result.DecompressSeconds = float64(middle-start), float64(end-middle)
	lengths := make([]uint32, 4)
	encoded := make([]byte, 4*SIMTEncodedStride)
	got := make([]byte, PageSize)
	d.MemCopyD2H(ctx, lengths, sizes)
	d.MemCopyD2H(ctx, encoded, output)
	d.MemCopyD2H(ctx, got, decoded)
	d.MemCopyD2H(ctx, result.SampleCounts[:], metrics)
	if !bytes.Equal(page, got) {
		at := 0
		for at < len(page) && page[at] == got[at] {
			at++
		}
		n := int(lengths[0])
		if n > SIMTEncodedStride {
			n = SIMTEncodedStride
		}
		oracle, oracleErr := DecompressSIMTSubChunk(id, encoded[:n])
		var oracleByte byte
		if at < len(oracle) {
			oracleByte = oracle[at]
		}
		return result, fmt.Errorf("SIMT codec %d round-trip mismatch at byte %d: want %02x got %02x; Go-decoded=%02x error=%v sizes=%v prefix=%x", id, at, page[at], got[at], oracleByte, oracleErr, lengths, encoded[:40])
	}
	sample, err := MicroSample(page)
	if err != nil {
		return result, err
	}
	var z, delta, e uint32
	for i := 0; i < 4; i++ {
		z += result.SampleCounts[i*3]
		delta += result.SampleCounts[i*3+1]
		e += result.SampleCounts[i*3+2]
	}
	if float64(z)/64 != sample.Metrics.Z || float64(delta)/64 != sample.Metrics.D || float64(e)/64 != sample.Metrics.E {
		return result, fmt.Errorf("SIMT sampler differs: counts %v metrics %+v", result.SampleCounts, sample.Metrics)
	}
	for i, n := range lengths {
		if n == 0 || n > SIMTEncodedStride {
			return result, fmt.Errorf("invalid SIMT sub-page size %d", n)
		}
		result.Encoded[i] = append([]byte(nil), encoded[i*SIMTEncodedStride:i*SIMTEncodedStride+int(n)]...)
		oracle, err := DecompressSIMTSubChunk(id, result.Encoded[i])
		if err != nil {
			return result, fmt.Errorf("Go cross-decode sub-page %d: %w", i, err)
		}
		want := page[i*SubChunkSize : (i+1)*SubChunkSize]
		if !bytes.Equal(oracle, want) {
			return result, fmt.Errorf("SIMT-to-Go decode mismatch in sub-page %d", i)
		}
		result.CRC32[i] = crc32.ChecksumIEEE(oracle)
	}
	return result, nil
}

// DecompressSIMTSubChunk is an independent Go oracle for device-produced bytes.
// Zero-Mask and BDI reuse the reference formats; the specified literal BPC
// planes and indexed LZ4 minis intentionally have separate format names.
func DecompressSIMTSubChunk(id CodecID, encoded []byte) ([]byte, error) {
	if len(encoded) == 0 || len(encoded) > SIMTEncodedStride {
		return nil, fmt.Errorf("invalid SIMT stream length")
	}
	switch id {
	case CodecGDeflate:
		return DecompressGDeflateRaw(encoded, SubChunkSize)
	case CodecZeroMask, CodecSIMTBDI:
		c, _ := NewCodec(id)
		return c.Decompress(encoded, SubChunkSize)
	case CodecWavefrontBPC:
		r := reader{data: encoded}
		out := make([]byte, SubChunkSize)
		for offset := 0; offset < SubChunkSize; offset += 128 {
			b, err := r.take(4)
			if err != nil {
				return nil, err
			}
			zero := le.Uint32(b)
			var planes [32]uint32
			for p := range planes {
				if zero&(1<<p) == 0 {
					b, err = r.take(4)
					if err != nil {
						return nil, err
					}
					planes[p] = le.Uint32(b)
				}
			}
			for p := 30; p >= 1; p-- {
				planes[p] ^= planes[p+1]
			}
			for lane := 0; lane < 32; lane++ {
				var word uint32
				for p := range planes {
					word |= (planes[p] >> lane & 1) << p
				}
				le.PutUint32(out[offset+lane*4:], bits.RotateLeft32(word, -1))
			}
		}
		return out, r.done()
	case CodecWarpLZ4:
		if len(encoded) < 128 {
			return nil, fmt.Errorf("truncated LZ4 mini directory")
		}
		r := reader{data: encoded, pos: 128}
		out := make([]byte, 0, SubChunkSize)
		for i := 0; i < 64; i++ {
			n := int(le.Uint16(encoded[i*2:]))
			if n == 0 {
				return nil, fmt.Errorf("empty LZ4 mini")
			}
			block, err := r.take(n)
			if err != nil {
				return nil, err
			}
			decoded, err := decompressLZ4(block, 256)
			if err != nil {
				return nil, err
			}
			out = append(out, decoded...)
		}
		return out, r.done()
	}
	return nil, fmt.Errorf("unsupported SIMT codec %d", id)
}
