package phase2

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	mathrand "math/rand"

	codec "github.com/sarchlab/mgpusim/v3/compression"
)

// Variant names supported by BuildWorkloadVariant and compfetch-sw-eval.
const (
	VariantRawDemand           = "raw-demand"
	VariantRawPrefetch         = "raw-prefetch"
	VariantCompDemand          = "comp-demand"
	VariantCompPrefetch        = "comp-prefetch"
	VariantCompFetchSW         = "compfetch-sw"
	VariantCompFetchSWDed      = "compfetch-sw-dedicated"
	VariantCompFetchSWCRC      = "compfetch-sw-crc"
)

// AllVariants lists the 7 evaluation variants in canonical order.
var AllVariants = []string{
	VariantRawDemand,
	VariantRawPrefetch,
	VariantCompDemand,
	VariantCompPrefetch,
	VariantCompFetchSW,
	VariantCompFetchSWDed,
	VariantCompFetchSWCRC,
}

// WorkloadCase defines a reproducible multi-GPU evaluation case.
type WorkloadCase struct {
	Name        string
	Regime      string
	Description string
	Profile     func() codec.DataProfile
	Base        ScenarioOptions
}

// ProfileCSRSparse returns a deterministic 64 KiB page modeling a CSR sparse
// matrix / SpMV tile (~75% zero 64-byte blocks + structured row/col indices and
// FP32 values), exercising Zero-Mask and BDI.
func ProfileCSRSparse() codec.DataProfile {
	page := make([]byte, codec.PageSize)
	rng := mathrand.New(mathrand.NewSource(2026121501))
	// Each 256B step has four 64B cache lines: lines 0..2 are empty (75% zero),
	// line 3 holds structured CSR metadata (rowPtr, colIdx0, colIdx1) and an FP32 value.
	for step := 0; step < codec.PageSize/256; step++ {
		off := step*256 + 192 // 4th 64-byte block
		rowPtr := uint32(step * 4)
		col0 := uint32((step*13 + rng.Intn(7)) & 0x3fff)
		col1 := col0 + uint32(1+rng.Intn(5))
		val := float32(0.25 + float64(rng.Intn(100))*0.01)
		binary.LittleEndian.PutUint32(page[off+0:], rowPtr)
		binary.LittleEndian.PutUint32(page[off+4:], col0)
		binary.LittleEndian.PutUint32(page[off+8:], col1)
		binary.LittleEndian.PutUint32(page[off+12:], math.Float32bits(val))
	}
	return codec.DataProfile{Name: "CSR_Sparse_Tile", Page: page}
}

// ProfileLLMKVCache returns a deterministic 64 KiB page modeling a BF16/FP32
// LLM KV-cache / activation tensor with clustered high exponent bytes and
// non-zero mantissas, exercising FP-Shuffle.
func ProfileLLMKVCache() codec.DataProfile {
	page := make([]byte, codec.PageSize)
	rng := mathrand.New(mathrand.NewSource(2026121502))
	// BF16-promoted-to-FP32 activations: lower 16 bits are zero, upper 16 bits
	// share a clustered exponent byte (0x3e..0x3f) with smooth mantissa variation
	// on lane 0 of each 4-word group so FP-Shuffle transposes exponent/mantissa
	// bytes into 1-byte BDI deltas.
	for g := 0; g < codec.PageSize/16; g++ {
		for k := 0; k < 4; k++ {
			exp := uint32(0x3e)
			m := uint32(0x3e)
			if k == 0 {
				exp = uint32(0x3e + (g & 1))
				m = uint32(0x20 + rng.Intn(64))
			}
			word := (exp << 24) | (m << 16)
			binary.LittleEndian.PutUint32(page[g*16+k*4:], word)
		}
	}
	return codec.DataProfile{Name: "LLM_KVCache_Tensor", Page: page}
}

// ProfileStencil2D returns a deterministic 64 KiB page modeling a 2D scientific
// stencil grid with smooth spatial integer/FP32 deltas, exercising BDI.
func ProfileStencil2D() codec.DataProfile {
	page := make([]byte, codec.PageSize)
	const base = uint32(100000)
	// 128x128 2D grid (16384 uint32s): ~87.5% steady background at base,
	// ~12.5% active stencil wavefront with small 1-byte spatial deltas.
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			idx := y*128 + x
			v := base
			if (x%8) < 2 && (y%4) < 2 {
				delta := uint32((x%8)*7 + (y%4)*5 + ((x + y) % 11))
				v = base + delta
			}
			binary.LittleEndian.PutUint32(page[idx*4:], v)
		}
	}
	return codec.DataProfile{Name: "Stencil2D_Grid", Page: page}
}

// ProfileCryptoRandom returns a deterministic 64 KiB incompressible stream
// generated via SHA-256 counter mode (negative control).
func ProfileCryptoRandom() codec.DataProfile {
	page := make([]byte, codec.PageSize)
	var in [32]byte
	copy(in[:], "compfetch-sw-crypto-random-v1")
	for blk := 0; blk < codec.PageSize/32; blk++ {
		binary.LittleEndian.PutUint64(in[24:], uint64(blk))
		sum := sha256.Sum256(in[:])
		copy(page[blk*32:], sum[:])
	}
	return codec.DataProfile{Name: "CryptoRandom_Stream", Page: page}
}

func seqTrace(ranges ...[2]int) []uint32 {
	var out []uint32
	for _, r := range ranges {
		for p := r[0]; p <= r[1]; p++ {
			out = append(out, uint32(p))
		}
	}
	return out
}

func irregularTrace(pages, length int, seed int64) []uint32 {
	rng := mathrand.New(mathrand.NewSource(seed))
	out := make([]uint32, 0, length)
	prev := -1
	prevStride := 0
	for len(out) < length {
		next := rng.Intn(pages)
		if next == prev || (prev >= 0 && next-prev == prevStride) {
			continue
		}
		if prev >= 0 {
			prevStride = next - prev
		}
		prev = next
		out = append(out, uint32(next))
	}
	return out
}

// WorkloadCases returns all 11 paper evaluation cases across the 4 regimes
// (8 core cases + 3 scaled high-oversubscription / switch-contended cases).
func WorkloadCases() []WorkloadCase {
	return []WorkloadCase{
		// Regime 1: Realistic PCIe Gen 3 (16 GB/s) & Gen 4 (32 GB/s) VRAM Oversubscription with Reuse
		{
			Name:        "oversub-spmv-16g",
			Regime:      "oversubscription",
			Description: "PCIe Gen3 16 GB/s VRAM oversubscription on iterative CSR SpMV tile (48 working pages, 4 reuse epochs)",
			Profile:     ProfileCSRSparse,
			Base: ScenarioOptions{
				Name: "oversub-spmv-16g", Mode: "adaptive", Pressure: "none",
				WorkingPages: 48, Frames: 4, StreamWindow: 4, CompressedPoolExtents: 96,
				ConsumerRounds: 64, LinkGBps: 16, HBMBanks: 16,
				Trace: seqTrace([2]int{0, 47}, [2]int{0, 31}, [2]int{0, 31}, [2]int{0, 31}, [2]int{0, 31}),
			},
		},
		{
			Name:        "oversub-spmv-heavy-16g",
			Regime:      "oversubscription",
			Description: "PCIe Gen3 16 GB/s 253% VRAM oversubscription on iterative CSR SpMV tile (38 working pages vs 15 raw frames, 8 reuse epochs, 85% local HBM pool hits)",
			Profile:     ProfileCSRSparse,
			Base: ScenarioOptions{
				Name: "oversub-spmv-heavy-16g", Mode: "adaptive", Pressure: "none",
				WorkingPages: 38, Frames: 3, StreamWindow: 2, CompressedPoolExtents: 80,
				ConsumerRounds: 64, LinkGBps: 16, HBMBanks: 16,
				Trace: seqTrace([2]int{0, 37}, [2]int{0, 26}, [2]int{0, 26}, [2]int{0, 26}, [2]int{0, 26}, [2]int{0, 26}, [2]int{0, 26}, [2]int{0, 26}, [2]int{0, 26}),
			},
		},
		{
			Name:        "oversub-stencil-16g",
			Regime:      "oversubscription",
			Description: "PCIe Gen3 16 GB/s VRAM oversubscription on iterative 2D Stencil grid (40 working pages, 5 reuse epochs, BDI)",
			Profile:     ProfileStencil2D,
			Base: ScenarioOptions{
				Name: "oversub-stencil-16g", Mode: "bdi", Pressure: "none",
				WorkingPages: 40, Frames: 4, StreamWindow: 4, CompressedPoolExtents: 128,
				ConsumerRounds: 64, LinkGBps: 16, HBMBanks: 16,
				Trace: seqTrace([2]int{0, 39}, [2]int{0, 23}, [2]int{0, 23}, [2]int{0, 23}, [2]int{0, 23}, [2]int{0, 23}),
			},
		},
		{
			Name:        "oversub-llm-32g",
			Regime:      "oversubscription",
			Description: "PCIe Gen4 32 GB/s VRAM oversubscription on multi-token LLM KV-cache tensor (40 working pages, 5 reuse epochs, FP-Shuffle)",
			Profile:     ProfileLLMKVCache,
			Base: ScenarioOptions{
				Name: "oversub-llm-32g", Mode: "fpshuffle", Pressure: "none",
				WorkingPages: 40, Frames: 4, StreamWindow: 4, CompressedPoolExtents: 160,
				ConsumerRounds: 64, LinkGBps: 32, HBMBanks: 16,
				Trace: seqTrace([2]int{0, 39}, [2]int{0, 23}, [2]int{0, 23}, [2]int{0, 23}, [2]int{0, 23}, [2]int{0, 23}),
			},
		},

		// Regime 2: Contended Multi-GPU PCIe Links (4 GB/s & 8 GB/s) + Foreground Compute/Stream Co-Run
		{
			Name:        "contended-spmv-8g",
			Regime:      "contended",
			Description: "Contended 8 GB/s PCIe link (2-GPU switch share) with foreground compute co-run on iterative CSR SpMV tile",
			Profile:     ProfileCSRSparse,
			Base: ScenarioOptions{
				Name: "contended-spmv-8g", Mode: "adaptive", Pressure: "compute",
				WorkingPages: 40, Frames: 4, StreamWindow: 4, CompressedPoolExtents: 96,
				ConsumerRounds: 64, LinkGBps: 8, HBMBanks: 16,
				PressureWaves: 16, PressureSteps: 64, PressureRounds: 256,
				Trace: seqTrace([2]int{0, 39}, [2]int{0, 19}, [2]int{0, 19}, [2]int{0, 19}, [2]int{0, 19}, [2]int{0, 19}),
			},
		},
		{
			Name:        "contended-spmv-4g",
			Regime:      "contended",
			Description: "Contended 4 GB/s PCIe link (4-GPU shared 16 GB/s switch = 4 GB/s/pair) with foreground compute co-run on iterative CSR SpMV tile (40 working pages, 7 reuse epochs)",
			Profile:     ProfileCSRSparse,
			Base: ScenarioOptions{
				Name: "contended-spmv-4g", Mode: "adaptive", Pressure: "compute",
				WorkingPages: 40, Frames: 4, StreamWindow: 4, CompressedPoolExtents: 96,
				ConsumerRounds: 64, LinkGBps: 4, HBMBanks: 16,
				PressureWaves: 16, PressureSteps: 64, PressureRounds: 256,
				Trace: seqTrace([2]int{0, 39}, [2]int{0, 27}, [2]int{0, 27}, [2]int{0, 27}, [2]int{0, 27}, [2]int{0, 27}, [2]int{0, 27}, [2]int{0, 27}),
			},
		},
		{
			Name:        "contended-stencil-8g",
			Regime:      "contended",
			Description: "Contended 8 GB/s PCIe link (2-GPU switch share) with foreground compute co-run on iterative 2D Stencil grid (40 working pages, 7 reuse epochs, BDI)",
			Profile:     ProfileStencil2D,
			Base: ScenarioOptions{
				Name: "contended-stencil-8g", Mode: "bdi", Pressure: "compute",
				WorkingPages: 40, Frames: 4, StreamWindow: 4, CompressedPoolExtents: 128,
				ConsumerRounds: 64, LinkGBps: 8, HBMBanks: 16,
				PressureWaves: 16, PressureSteps: 64, PressureRounds: 256,
				Trace: seqTrace([2]int{0, 39}, [2]int{0, 27}, [2]int{0, 27}, [2]int{0, 27}, [2]int{0, 27}, [2]int{0, 27}, [2]int{0, 27}, [2]int{0, 27}),
			},
		},
		{
			Name:        "contended-llm-4g",
			Regime:      "contended",
			Description: "Contended 4 GB/s PCIe link (4-GPU switch share) with foreground HBM stream co-run on multi-token LLM KV-cache",
			Profile:     ProfileLLMKVCache,
			Base: ScenarioOptions{
				Name: "contended-llm-4g", Mode: "fpshuffle", Pressure: "stream",
				WorkingPages: 40, Frames: 4, StreamWindow: 4, CompressedPoolExtents: 128,
				ConsumerRounds: 64, LinkGBps: 4, HBMBanks: 16,
				PressureWaves: 16, PressureSteps: 32, PressureRounds: 16,
				Trace: seqTrace([2]int{0, 39}, [2]int{0, 19}, [2]int{0, 19}, [2]int{0, 19}, [2]int{0, 19}, [2]int{0, 19}),
			},
		},

		// Regime 3: Compute-Overlap Application (ConsumerRounds=512)
		{
			Name:        "overlap-spmv-16g",
			Regime:      "compute-overlap",
			Description: "Compute-overlap iterative SpMV application (ConsumerRounds=512, 4 reuse epochs) hiding prefetch/decode latency",
			Profile:     ProfileCSRSparse,
			Base: ScenarioOptions{
				Name: "overlap-spmv-16g", Mode: "adaptive", Pressure: "none",
				WorkingPages: 48, Frames: 4, StreamWindow: 4, CompressedPoolExtents: 96,
				ConsumerRounds: 512, LinkGBps: 16, HBMBanks: 16,
				Trace: seqTrace([2]int{0, 47}, [2]int{0, 31}, [2]int{0, 31}, [2]int{0, 31}, [2]int{0, 31}),
			},
		},

		// Regime 4: Mandatory Negative Controls (16 GB/s)
		{
			Name:        "neg-random-16g",
			Regime:      "negative-control",
			Description: "Incompressible crypto-random stream (adaptive bypass + elastic pool-to-frame reclamation keeps ~0% wire expansion)",
			Profile:     ProfileCryptoRandom,
			Base: ScenarioOptions{
				Name: "neg-random-16g", Mode: "adaptive", Pressure: "none",
				WorkingPages: 16, Frames: 4, StreamWindow: 4, CompressedPoolExtents: 192,
				ConsumerRounds: 128, LinkGBps: 16, HBMBanks: 16,
				Trace: seqTrace([2]int{0, 15}, [2]int{0, 15}),
			},
		},
		{
			Name:        "neg-irregular-16g",
			Regime:      "negative-control",
			Description: "Pseudo-random non-strided access trace (feedback prefetcher must throttle down)",
			Profile:     ProfileCSRSparse,
			Base: ScenarioOptions{
				Name: "neg-irregular-16g", Mode: "adaptive", Pressure: "none",
				WorkingPages: 32, Frames: 4, StreamWindow: 4, CompressedPoolExtents: 96,
				ConsumerRounds: 128, LinkGBps: 16, HBMBanks: 16,
				Trace: irregularTrace(32, 48, 2026121599),
			},
		},
	}
}

// FindWorkloadCase looks up a WorkloadCase by name.
func FindWorkloadCase(name string) (WorkloadCase, bool) {
	for _, wc := range WorkloadCases() {
		if wc.Name == name {
			return wc, true
		}
	}
	return WorkloadCase{}, false
}

// VariantBudgetInfo summarizes the Equal-Total-VRAM budget for a WorkloadCase.
type VariantBudgetInfo struct {
	RawFrames       int
	CompFrames      int
	PoolExtents     int
	EqualVRAMBudget uint64
}

// BuildWorkloadVariant returns the matched ScenarioOptions, DataProfile, and
// Equal-Total-VRAM budget info for a given WorkloadCase and variant name.
func BuildWorkloadVariant(wc WorkloadCase, variant string) (ScenarioOptions, codec.DataProfile, VariantBudgetInfo, error) {
	profile := wc.Profile()
	compRef := wc.Base
	compRef.StridePrefetch = true
	rawFrames, budget, err := EqualBudgetRawFrames(compRef, profile)
	if err != nil {
		return ScenarioOptions{}, profile, VariantBudgetInfo{}, err
	}
	info := VariantBudgetInfo{
		RawFrames:       rawFrames,
		CompFrames:      wc.Base.Frames,
		PoolExtents:     wc.Base.CompressedPoolExtents,
		EqualVRAMBudget: budget,
	}

	opts := wc.Base
	opts.Name = wc.Name + "/" + variant
	opts.AvailableVRAM = budget

	switch variant {
	case VariantRawDemand:
		opts.Mode = "raw"
		opts.Frames = rawFrames
		opts.CompressedPoolExtents = 0
		opts.StridePrefetch = false
	case VariantRawPrefetch:
		opts.Mode = "raw"
		opts.Frames = rawFrames
		opts.CompressedPoolExtents = 0
		opts.StridePrefetch = true
	case VariantCompDemand:
		opts.CompressedPoolExtents = 0
		opts.StridePrefetch = false
	case VariantCompPrefetch:
		opts.CompressedPoolExtents = 0
		opts.StridePrefetch = true
	case VariantCompFetchSW:
		opts.StridePrefetch = true
	case VariantCompFetchSWDed:
		opts.StridePrefetch = true
		opts.DedicatedHelperCUs = true
	case VariantCompFetchSWCRC:
		opts.StridePrefetch = true
		opts.VerifyCRC = true
	default:
		return ScenarioOptions{}, profile, info, fmt.Errorf("unknown variant %q", variant)
	}

	if err := validateScenario(opts, profile); err != nil {
		return ScenarioOptions{}, profile, info, err
	}
	return opts, profile, info, nil
}
