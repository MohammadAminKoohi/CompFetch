package compression

import (
	"bytes"
	"fmt"
	"hash/crc32"

	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/insts"
)

type SIMTVariant string

const (
	SIMTReference SIMTVariant = "reference"
	SIMTOptimized SIMTVariant = "optimized"
)

func SIMTKernelVariant(id CodecID, decode bool, variant SIMTVariant) (*insts.HsaCo, error) {
	if variant != SIMTReference && variant != SIMTOptimized {
		return nil, fmt.Errorf("invalid SIMT variant %q", variant)
	}
	if variant == SIMTReference && id != CodecBypass {
		return SIMTKernel(id, decode)
	}
	names := map[CodecID]string{CodecBypass: "raw_fast", CodecZeroMask: "zero_fast", CodecSIMTBDI: "bdi_aligned", CodecWavefrontBPC: "bpc_fast", CodecWarpLZ4: "lz4_fast", CodecGDeflate: "gdeflate_dynamic"}
	name, ok := names[id]
	if !ok {
		return nil, fmt.Errorf("no SIMT variant for codec %d", id)
	}
	if variant == SIMTReference {
		name = "raw"
	}
	if decode {
		name += "_decompress"
	} else {
		name += "_compress"
	}
	return loadSIMTKernel(name)
}
func SIMTFormat(id CodecID, variant SIMTVariant) string {
	if id == CodecGDeflate {
		if variant == SIMTReference {
			return GDeflateFixedFormat
		}
		return GDeflateDynamicFormat
	}
	if id == CodecBypass {
		return "raw-16384-v1"
	}
	if id == CodecSIMTBDI && variant == SIMTOptimized {
		return "bdi-aligned16-v2"
	}
	return map[CodecID]string{CodecZeroMask: "zero-mask-v1", CodecSIMTBDI: "bdi-explicit-mask-v1", CodecWavefrontBPC: "bpc-literal-planes-v1", CodecWarpLZ4: "lz4-indexed-256B-minis-v1"}[id]
}

type SIMTBatchOptions struct {
	CodecID   CodecID
	Variant   SIMTVariant
	LocalSize uint16
	// Probe executes one of the primitive probes instead of a codec round trip.
	Probe string
	// Functional-only validation before decoding aids diagnosis of new encoders.
	// Keep false for timing, so verification copies cannot warm decoder caches.
	ValidateBeforeDecode bool
	PhaseHook            func(phase string, begin bool)
}
type SIMTBatchResult struct {
	Encoded                            [][]byte
	CRC32                              []uint32
	SampleCounts                       []uint32
	CompressSeconds, DecompressSeconds float64 // driver-observed intervals
	InputBytes, EncodedBytes           int
	Kernel, Format                     string
	DecompStatus                       []uint32
}

// SIMTBatchRoundTrip runs many pages in a single dispatch. No analytical cost
// feeds timing; the observer provides CU spans, concurrency and memory traffic.
func SIMTBatchRoundTrip(d *driver.Driver, ctx *driver.Context, engine sim.Engine, pages [][]byte, opts SIMTBatchOptions) (SIMTBatchResult, error) {
	var result SIMTBatchResult
	if len(pages) == 0 || len(pages) > 128 || (opts.LocalSize != 64 && opts.LocalSize != 256) {
		return result, fmt.Errorf("need 1..128 pages and local size 64/256")
	}
	input := make([]byte, len(pages)*PageSize)
	for i, p := range pages {
		if len(p) != PageSize {
			return result, fmt.Errorf("page %d is not 64 KiB", i)
		}
		copy(input[i*PageSize:], p)
	}
	comp, err := SIMTKernelVariant(opts.CodecID, false, opts.Variant)
	if err != nil {
		return result, err
	}
	var dec *insts.HsaCo
	if opts.Probe != "" {
		switch opts.Probe {
		case "alu", "ballot", "shuffle", "lds":
			comp, err = loadSIMTKernel("probe_" + opts.Probe)
		default:
			return result, fmt.Errorf("unknown probe")
		}
		if err != nil {
			return result, err
		}
	} else {
		dec, err = SIMTKernelVariant(opts.CodecID, true, opts.Variant)
		if err != nil {
			return result, err
		}
	}
	result.Kernel, result.Format = comp.Symbol.Name, SIMTFormat(opts.CodecID, opts.Variant)
	var allocations []driver.Ptr
	alloc := func(n int) driver.Ptr {
		p := d.AllocateMemory(ctx, uint64(n))
		allocations = append(allocations, p)
		return p
	}
	defer func() {
		for _, p := range allocations {
			_ = d.FreeMemory(ctx, p)
		}
	}()
	waves := len(pages) * 4
	in, out, decoded, sizes, metrics := alloc(len(input)), alloc(waves*SIMTEncodedStride), alloc(len(input)), alloc(waves*4), alloc(waves*12)
	var scratch driver.Ptr
	if opts.CodecID == CodecGDeflate {
		scratch = alloc(waves * GDeflateScratchStride)
		init := make([]byte, waves*GDeflateScratchStride)
		for wave := 0; wave < waves; wave++ {
			le.PutUint32(init[wave*GDeflateScratchStride+SubChunkSize:], 0xffffffff)
		}
		d.MemCopyH2D(ctx, scratch, init)
	}
	d.MemCopyH2D(ctx, in, input)
	a := SIMTCompressArgs{Input: in, Output: out, Sizes: sizes, Metrics: metrics}
	global, local := [3]uint32{uint32(waves * 64), 1, 1}, [3]uint16{opts.LocalSize, 1, 1}
	start := engine.CurrentTime()
	if opts.PhaseHook != nil {
		opts.PhaseHook("compress", true)
	}
	d.LaunchKernel(ctx, comp, global, local, &a)
	middle := engine.CurrentTime()
	if opts.PhaseHook != nil {
		opts.PhaseHook("compress", false)
	}
	end := middle
	if dec != nil {
		if opts.ValidateBeforeDecode {
			lengths := make([]uint32, waves)
			data := make([]byte, waves*SIMTEncodedStride)
			d.MemCopyD2H(ctx, lengths, sizes)
			d.MemCopyD2H(ctx, data, out)
			for wave, n := range lengths {
				if n == 0 || n > SIMTEncodedStride {
					return result, fmt.Errorf("invalid encoded size %d", n)
				}
				got, e := DecompressSIMTVariant(opts.CodecID, opts.Variant, data[wave*SIMTEncodedStride:wave*SIMTEncodedStride+int(n)])
				if e != nil || !bytes.Equal(got, input[wave*SubChunkSize:(wave+1)*SubChunkSize]) {
					for j, length := range lengths {
						if length > 0 && length <= SIMTEncodedStride {
							result.Encoded = append(result.Encoded, append([]byte(nil), data[j*SIMTEncodedStride:j*SIMTEncodedStride+int(length)]...))
						}
					}
					return result, fmt.Errorf("pre-decode wave %d: %v, bit-exact=%t", wave, e, bytes.Equal(got, input[wave*SubChunkSize:(wave+1)*SubChunkSize]))
				}
			}
		}
		b := SIMTDecompressArgs{Input: out, Output: decoded, Sizes: sizes}
		decStart := engine.CurrentTime()
		if opts.PhaseHook != nil {
			opts.PhaseHook("decompress", true)
		}
		if opts.CodecID == CodecGDeflate {
			g := SIMTGDeflateDecompressArgs{Input: out, Output: decoded, Sizes: sizes, Scratch: scratch}
			d.LaunchKernel(ctx, dec, global, local, &g)
		} else {
			d.LaunchKernel(ctx, dec, global, local, &b)
		}
		end = engine.CurrentTime()
		if opts.PhaseHook != nil {
			opts.PhaseHook("decompress", false)
		}
		result.DecompressSeconds = float64(end - decStart)
	}
	result.CompressSeconds = float64(middle - start)
	lengths := make([]uint32, waves)
	data := make([]byte, waves*SIMTEncodedStride)
	result.SampleCounts = make([]uint32, waves*3)
	d.MemCopyD2H(ctx, lengths, sizes)
	d.MemCopyD2H(ctx, data, out)
	d.MemCopyD2H(ctx, result.SampleCounts, metrics)
	if opts.CodecID == CodecGDeflate {
		state := make([]byte, waves*GDeflateScratchStride)
		d.MemCopyD2H(ctx, state, scratch)
		for wave := 0; wave < waves; wave++ {
			status := le.Uint32(state[wave*GDeflateScratchStride+SubChunkSize:])
			result.DecompStatus = append(result.DecompStatus, status)
			if status != 0 {
				return result, fmt.Errorf("GDeflate decoder rejected wave %d: status %d", wave, status)
			}
		}
	}
	var gpuMismatch error
	if dec != nil {
		got := make([]byte, len(input))
		d.MemCopyD2H(ctx, got, decoded)
		if !bytes.Equal(got, input) {
			at := 0
			for at < len(input) && got[at] == input[at] {
				at++
			}
			gpuMismatch = fmt.Errorf("%s GPU decode differs at byte %d: got=%02x want=%02x", comp.Symbol.Name, at, got[at], input[at])
		}
	}
	result.InputBytes = len(input)
	for wave, n := range lengths {
		if n == 0 || n > SIMTEncodedStride {
			return result, fmt.Errorf("bad encoded length in wave %d: %d", wave, n)
		}
		encoded := append([]byte(nil), data[wave*SIMTEncodedStride:wave*SIMTEncodedStride+int(n)]...)
		result.Encoded = append(result.Encoded, encoded)
		result.EncodedBytes += len(encoded)
		if opts.Probe != "" {
			if len(encoded) != 256 {
				return result, fmt.Errorf("probe size mismatch")
			}
			continue
		}
		original, err := DecompressSIMTVariant(opts.CodecID, opts.Variant, encoded)
		if err != nil {
			return result, fmt.Errorf("wave %d Go cross-decode: %w", wave, err)
		}
		if !bytes.Equal(original, input[wave*SubChunkSize:(wave+1)*SubChunkSize]) {
			return result, fmt.Errorf("wave %d Go cross-decode mismatch", wave)
		}
		result.CRC32 = append(result.CRC32, crc32.ChecksumIEEE(original))
	}
	if opts.Probe == "" {
		for i, page := range pages {
			sample, _ := MicroSample(page)
			var z, de, e uint32
			for wave := i * 4; wave < (i+1)*4; wave++ {
				z += result.SampleCounts[wave*3]
				de += result.SampleCounts[wave*3+1]
				e += result.SampleCounts[wave*3+2]
			}
			if float64(z)/64 != sample.Metrics.Z || float64(de)/64 != sample.Metrics.D || float64(e)/64 != sample.Metrics.E {
				return result, fmt.Errorf("page %d sampler mismatch", i)
			}
		}
	}
	if gpuMismatch != nil {
		return result, gpuMismatch
	}
	return result, nil
}

func DecompressSIMTVariant(id CodecID, variant SIMTVariant, encoded []byte) ([]byte, error) {
	if variant != SIMTReference && variant != SIMTOptimized {
		return nil, fmt.Errorf("invalid SIMT variant")
	}
	if id == CodecBypass {
		if len(encoded) != SubChunkSize {
			return nil, fmt.Errorf("raw size mismatch")
		}
		return append([]byte(nil), encoded...), nil
	}
	if id != CodecSIMTBDI || variant == SIMTReference {
		return DecompressSIMTSubChunk(id, encoded)
	}
	if variant != SIMTOptimized || len(encoded) > SIMTEncodedStride {
		return nil, fmt.Errorf("invalid BDI variant")
	}
	r := reader{data: encoded}
	out := make([]byte, SubChunkSize)
	for offset := 0; offset < SubChunkSize; offset += 256 {
		h, err := r.take(16)
		if err != nil {
			return nil, err
		}
		base, mask, width := le.Uint32(h), le.Uint64(h[4:]), int(le.Uint32(h[12:]))
		if width != 1 && width != 2 && width != 4 {
			return nil, fmt.Errorf("invalid aligned BDI width")
		}
		count := 0
		for lane := 0; lane < 64; lane++ {
			if mask&(1<<lane) == 0 {
				continue
			}
			b, err := r.take(width)
			if err != nil {
				return nil, err
			}
			count += width
			var delta uint32
			switch width {
			case 1:
				delta = uint32(int32(int8(b[0])))
			case 2:
				delta = uint32(int32(int16(le.Uint16(b))))
			case 4:
				delta = le.Uint32(b)
			}
			le.PutUint32(out[offset+lane*4:], base+delta)
		}
		padding, err := r.take((-count) & 3)
		if err != nil {
			return nil, err
		}
		for _, b := range padding {
			if b != 0 {
				return nil, fmt.Errorf("nonzero BDI padding")
			}
		}
	}
	return out, r.done()
}
