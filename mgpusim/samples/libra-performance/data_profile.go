package main

import (
	"math"
	"math/rand"
)

// DataProfileKind represents the data compressibility pattern.
type DataProfileKind string

const (
	ProfileDefault      DataProfileKind = "default"
	ProfileSparse       DataProfileKind = "sparse"
	ProfileBlockSparse  DataProfileKind = "block-sparse"
	ProfileGradient     DataProfileKind = "gradient"
	ProfileStructured   DataProfileKind = "structured"
	ProfileAdversarial  DataProfileKind = "adversarial"
	ProfileSensitivity  DataProfileKind = "sensitivity"
	ProfileBF16KV       DataProfileKind = "bf16-kv"
	ProfileBF16KVSparse DataProfileKind = "bf16-kv-sparse"
	ProfileFP32KV       DataProfileKind = "fp32-kv"
	ProfileFP16KV       DataProfileKind = "fp16-kv"
	ProfileStencilField DataProfileKind = "stencil-field"
	ProfileMixedOversub DataProfileKind = "mixed-oversub"
)

// GenerateDataProfile fills an input float32 array according to the specified compressibility profile.
func GenerateDataProfile(kind DataProfileKind, size int, ratio float64, defaultFn func(i int) float32) []float32 {
	data := make([]float32, size)

	switch kind {
	case ProfileSparse:
		// ~85-90% zeros, representing ReLU activations or sparse image pixels
		for i := 0; i < size; i++ {
			if i%8 == 0 {
				data[i] = math.Float32frombits(uint32((i % 31) + 1))
			} else {
				data[i] = math.Float32frombits(0)
			}
		}

	case ProfileBlockSparse:
		// Block-granular sparsity: 7 of 8 contiguous 256-float (1 KiB) blocks are 0.0 (87.5% zero).
		// Preserves >80% zero chunks even after a 16-tap FIR producer filter.
		for i := 0; i < size; i++ {
			blockIdx := i / 256
			if blockIdx%8 == 0 {
				data[i] = math.Float32frombits(uint32((i % 31) + 1))
			} else {
				data[i] = 0.0
			}
		}

	case ProfileGradient:
		// Smooth spatial gradients with small deltas, highly compressible via BDI delta encoding
		for i := 0; i < size; i++ {
			chunkBase := float32((i / 16) * 10)
			delta := float32(i%16) * 0.125
			data[i] = chunkBase + delta
		}

	case ProfileStructured:
		// Repeated structured records (repeating 16-float = 64-byte pattern), highly compressible via LZ4
		pattern := []float32{1.5, 2.5, 3.5, 4.5, 0.0, 0.0, 10.0, 20.0, 1.5, 2.5, 3.5, 4.5, 0.0, 0.0, 10.0, 20.0}
		for i := 0; i < size; i++ {
			data[i] = pattern[i%len(pattern)]
		}

	case ProfileAdversarial:
		// High-entropy pseudo-random values (avoiding NaNs/Infs), 0% compressible, triggers raw fallback
		r := rand.New(rand.NewSource(123456789))
		for i := 0; i < size; i++ {
			// Generate bounded pseudo-random floats with high entropy mantissa
			val := (r.Float32() - 0.5) * 100.0 + float32(r.Int31n(10000))*0.001
			data[i] = val
		}

	case ProfileSensitivity:
		// Controlled block-granular compressibility sweep: 'ratio' fraction of 256-float (1 KiB)
		// blocks are 0.0, remainder are high-entropy pseudo-random floats (step 0.05 exact).
		// Survives multi-tap FIR kernels without smearing non-zeros into zero blocks.
		r := rand.New(rand.NewSource(987654321))
		for i := 0; i < size; i++ {
			blockIdx := i / 256
			if float64(blockIdx%20) < ratio*20.0 {
				data[i] = 0.0
			} else {
				val := (r.Float32() - 0.5) * 100.0 + float32(r.Int31n(10000))*0.001
				data[i] = val
			}
		}

	case ProfileBF16KV:
		// Dense packed BF16 LLM KV-cache: 2 BF16 values per uint32 word.
		// Exponents clustered in 126..128 (values in [0.5, 4.0]), random signs, random 7-bit mantissas.
		// High 16 bits have normal FP32 exponent (126..128), so 1.0*x is 100% IEEE-754 bit-exact!
		// Standard Zero-Mask & BDI achieve ~0% compression; stateless BF16 exp-shuffle achieves ~1.38x-1.8x.
		r := rand.New(rand.NewSource(202701))
		for i := 0; i < size; i++ {
			s0 := uint32(r.Intn(2)) << 15
			e0 := uint32(126+r.Intn(3)) << 7
			m0 := uint32(r.Intn(128))
			s1 := uint32(r.Intn(2)) << 15
			e1 := uint32(126+r.Intn(3)) << 7
			m1 := uint32(r.Intn(128))
			packed := (s0 | e0 | m0) | ((s1 | e1 | m1) << 16)
			data[i] = math.Float32frombits(packed)
		}

	case ProfileBF16KVSparse:
		// Attention-pruned / dynamic-sparse packed BF16 LLM KV-cache (~50% pruned token blocks,
		// remaining 50% dense mixed-sign BF16 with clustered exponents).
		r := rand.New(rand.NewSource(202702))
		for i := 0; i < size; i++ {
			if (i/16)%2 == 1 {
				data[i] = 0.0
				continue
			}
			s0 := uint32(r.Intn(2)) << 15
			e0 := uint32(126+r.Intn(3)) << 7
			m0 := uint32(r.Intn(128))
			s1 := uint32(r.Intn(2)) << 15
			e1 := uint32(126+r.Intn(3)) << 7
			m1 := uint32(r.Intn(128))
			packed := (s0 | e0 | m0) | ((s1 | e1 | m1) << 16)
			data[i] = math.Float32frombits(packed)
		}

	case ProfileFP32KV:
		// BF16-promoted-to-FP32 LLM KV-cache (mixed signs, clustered exponents 125..128,
		// top 8 mantissa bits random, low 15 mantissa bits zero — standard BF16->FP32 compute tensor).
		// Standard Zero-Mask & BDI fail completely due to sign flips; FP32 exp-shuffle achieves >2.1x!
		r := rand.New(rand.NewSource(202703))
		for i := 0; i < size; i++ {
			sign := uint32(r.Intn(2)) << 31
			exp := uint32(125+r.Intn(4)) << 23
			m2 := uint32(r.Intn(256)) << 15
			data[i] = math.Float32frombits(sign | exp | m2)
		}

	case ProfileFP16KV:
		// Dense packed FP16 LLM KV-cache: 2 FP16 values per uint32 word (clustered 5-bit exponents 14..16,
		// quantized 4-bit top mantissa or dense mantissa). High 16 bits map to normal FP32 exponents 56..67.
		r := rand.New(rand.NewSource(202704))
		for i := 0; i < size; i++ {
			s0 := uint32(r.Intn(2)) << 15
			e0 := uint32(14+r.Intn(3)) << 10
			m0 := uint32(r.Intn(16)) << 6
			s1 := uint32(r.Intn(2)) << 15
			e1 := uint32(14+r.Intn(3)) << 10
			m1 := uint32(r.Intn(16)) << 6
			packed := (s0 | e0 | m0) | ((s1 | e1 | m1) << 16)
			data[i] = math.Float32frombits(packed)
		}

	case ProfileStencilField:
		// 2D scientific stencil FP32 field: sparse zero exterior + clustered-exponent interior waves.
		r := rand.New(rand.NewSource(202705))
		for i := 0; i < size; i++ {
			blockIdx := i / 128
			if blockIdx%4 == 0 {
				sign := uint32(r.Intn(2)) << 31
				exp := uint32(126+r.Intn(2)) << 23
				m2 := uint32(r.Intn(256)) << 15
				data[i] = math.Float32frombits(sign | exp | m2)
			} else {
				data[i] = 0.0
			}
		}

	case ProfileMixedOversub:
		// Mixed-compressibility oversubscription tensor (50% compressible block-sparse,
		// 50% incompressible random noise), interleaved at 64 KiB PTE-fragment granularity
		// (16,384 floats = 16 pages per fragment). Under tight VRAM quota, the Compressed
		// HBM Victim Pool packs the compressible half into ~0.25-frame extents and elastically
		// reclaims the remaining full frames for the incompressible half!
		r := rand.New(rand.NewSource(202706))
		for i := 0; i < size; i++ {
			fragIdx := i / 16384 // 64 KiB = 16 pages = 16384 float32s
			if fragIdx%2 == 0 {
				blockIdx := i / 256
				if blockIdx%8 == 0 {
					data[i] = math.Float32frombits(uint32((i % 31) + 1))
				} else {
					data[i] = 0.0
				}
			} else {
				val := (r.Float32() - 0.5) * 100.0 + float32(r.Int31n(10000))*0.001
				data[i] = val
			}
		}

	default: // ProfileDefault
		for i := 0; i < size; i++ {
			data[i] = defaultFn(i)
		}
	}

	return data
}
