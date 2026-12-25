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

// csrSparsePage generates a deterministic 64 KiB CSR sparse matrix / SpMV tile
// for the given page index with varying block sparsity (60%-95% zero 64-byte
// cache lines) and distinct per-page row/col indices and FP32 values.
func csrSparsePage(pageIdx int) []byte {
	page := make([]byte, codec.PageSize)
	rng := mathrand.New(mathrand.NewSource(2026121501 + int64(pageIdx)*1000003))
	// Vary block sparsity deterministically across 60%..95% zero 64B blocks.
	sparsityPct := 60 + ((pageIdx*11 + rng.Intn(7)) % 36)
	rowBase := uint32(pageIdx * 256)
	for blk := 0; blk < codec.PageSize/64; blk++ {
		if rng.Intn(100) < sparsityPct {
			continue
		}
		off := blk * 64
		rowPtr := rowBase + uint32(blk)
		col0 := uint32((blk*13 + pageIdx*7 + rng.Intn(17)) & 0x3fff)
		col1 := col0 + uint32(1+rng.Intn(5))
		val0 := float32(0.125+float64(pageIdx%13)*0.03125+float64(rng.Intn(100))*0.01) * float32(1-2*(rng.Intn(2)))
		val1 := float32(0.0625 + float64(rng.Intn(200))*0.005)
		binary.LittleEndian.PutUint32(page[off+0:], rowPtr)
		binary.LittleEndian.PutUint32(page[off+4:], col0)
		binary.LittleEndian.PutUint32(page[off+8:], col1)
		binary.LittleEndian.PutUint32(page[off+12:], math.Float32bits(val0))
		binary.LittleEndian.PutUint32(page[off+16:], math.Float32bits(val1))
	}
	return page
}

// ProfileCSRSparse returns page 0 of the diverse CSR sparse matrix / SpMV profile.
func ProfileCSRSparse() codec.DataProfile {
	return codec.DataProfile{Name: "CSR_Sparse_Tile", Page: csrSparsePage(0)}
}

// llmKVCachePage generates a deterministic 64 KiB page modeling realistic
// finite FP32 LLM KV-cache / activation values with clustered IEEE-754
// exponents (|x| in [0.0625, 1.0)) and non-zero pseudorandom 23-bit mantissas
// (never zeroing the lower 16 bits or repeating constant 0x3e3e0000).
func llmKVCachePage(pageIdx int) []byte {
	page := make([]byte, codec.PageSize)
	rng := mathrand.New(mathrand.NewSource(2026121502 + int64(pageIdx)*1000003))
	// Per-page base exponent cluster in 0x7b..0x7e (finite normal FP32).
	expBase := 0x7b + (pageIdx % 3)
	for i := 0; i < codec.PageSize/4; i++ {
		sign := uint32(rng.Intn(2))
		exp := uint32(expBase + rng.Intn(3))
		mant := uint32(1 + rng.Intn((1<<23)-1))
		// Guarantee non-zero lower 16 bits on every element.
		if (mant & 0xffff) == 0 {
			mant |= uint32(1 + rng.Intn(0xfe))
		}
		word := (sign << 31) | (exp << 23) | mant
		binary.LittleEndian.PutUint32(page[i*4:], word)
	}
	return page
}

// ProfileLLMKVCache returns page 0 of the realistic FP32 LLM KV-cache profile.
func ProfileLLMKVCache() codec.DataProfile {
	return codec.DataProfile{Name: "LLM_KVCache_Tensor", Page: llmKVCachePage(0)}
}

// llmKVBF16Page generates a deterministic 64 KiB page modeling realistic
// packed BF16 LLM KV-cache tensors (2 BF16 values per uint32 word, 32,768
// elements/page) with clustered IEEE-754 exponents (3 adjacent exponents per
// page), random signs, and full pseudorandom 7-bit mantissas.
func llmKVBF16Page(pageIdx int) []byte {
	page := make([]byte, codec.PageSize)
	rng := mathrand.New(mathrand.NewSource(2026121504 + int64(pageIdx)*1000003))
	expBase := 0x7b + (pageIdx % 3)
	for i := 0; i < codec.PageSize/4; i++ {
		s0 := uint32(rng.Intn(2)) << 15
		e0 := uint32(expBase+rng.Intn(3)) << 7
		m0 := uint32(rng.Intn(128))
		s1 := uint32(rng.Intn(2)) << 15
		e1 := uint32(expBase+rng.Intn(3)) << 7
		m1 := uint32(rng.Intn(128))
		binary.LittleEndian.PutUint32(page[i*4:], (s0|e0|m0)|((s1|e1|m1)<<16))
	}
	return page
}

// ProfileLLMKVBF16 returns page 0 of the realistic packed BF16 LLM KV-cache profile.
func ProfileLLMKVBF16() codec.DataProfile {
	return codec.DataProfile{Name: "LLM_KV_BF16_Tensor", Page: llmKVBF16Page(0)}
}

// stencil2DPage generates a deterministic 64 KiB 128x128 2D stencil grid tile
// with distinct per-page smooth base/gradient offsets and spatial wavefront phase.
func stencil2DPage(pageIdx int) []byte {
	page := make([]byte, codec.PageSize)
	rng := mathrand.New(mathrand.NewSource(2026121503 + int64(pageIdx)*1000003))
	base := uint32(100000 + pageIdx*173 + rng.Intn(41))
	xPhase := pageIdx % 8
	yPhase := pageIdx % 4
	gradStep := uint32(1 + (pageIdx % 5))
	for y := 0; y < 128; y++ {
		rowBase := base + uint32(y>>5)*gradStep
		for x := 0; x < 128; x++ {
			idx := y*128 + x
			v := rowBase
			if ((x + xPhase) % 8) < 2 && ((y + yPhase) % 4) < 2 {
				delta := uint32(((x+xPhase)%8)*7 + ((y+yPhase)%4)*5 + ((x + y + pageIdx) % 11))
				v = rowBase + delta
			}
			binary.LittleEndian.PutUint32(page[idx*4:], v)
		}
	}
	return page
}

// ProfileStencil2D returns page 0 of the diverse 2D Stencil grid profile.
func ProfileStencil2D() codec.DataProfile {
	return codec.DataProfile{Name: "Stencil2D_Grid", Page: stencil2DPage(0)}
}

// cryptoRandomPage generates a deterministic incompressible 64 KiB page via
// SHA-256 counter mode keyed by pageIdx.
func cryptoRandomPage(pageIdx int) []byte {
	page := make([]byte, codec.PageSize)
	var in [32]byte
	copy(in[:], "compfetch-sw-cry")
	binary.LittleEndian.PutUint64(in[16:], uint64(pageIdx))
	for blk := 0; blk < codec.PageSize/32; blk++ {
		binary.LittleEndian.PutUint64(in[24:], uint64(blk))
		sum := sha256.Sum256(in[:])
		copy(page[blk*32:], sum[:])
	}
	return page
}

// ProfileCryptoRandom returns page 0 of the incompressible crypto-random stream.
func ProfileCryptoRandom() codec.DataProfile {
	return codec.DataProfile{Name: "CryptoRandom_Stream", Page: cryptoRandomPage(0)}
}

// mixedPhasePage alternates incompressible crypto-random pages (0..31) with
// compressible CSR sparse pages (32+) to genuinely exercise adaptive_update(),
// Elastic Reclamation, and re-probe pool un-reclamation.
func mixedPhasePage(pageIdx int) []byte {
	if pageIdx < 32 {
		return cryptoRandomPage(pageIdx)
	}
	return csrSparsePage(pageIdx)
}

// ProfileMixedPhase returns page 0 of the mixed-phase alternating profile.
func ProfileMixedPhase() codec.DataProfile {
	return codec.DataProfile{Name: "Mixed_Phase_Stream", Page: mixedPhasePage(0)}
}

// generateWorkingSet constructs a deterministic multi-page backing allocation
// with distinct per-page contents for known workload profiles. Custom unit-test
// profiles fall back to repeating profile.Page.
func generateWorkingSet(profile codec.DataProfile, pages int) []byte {
	var gen func(int) []byte
	switch profile.Name {
	case "CSR_Sparse_Tile":
		gen = csrSparsePage
	case "LLM_KVCache_Tensor":
		gen = llmKVCachePage
	case "LLM_KV_BF16_Tensor":
		gen = llmKVBF16Page
	case "Stencil2D_Grid":
		gen = stencil2DPage
	case "CryptoRandom_Stream":
		gen = cryptoRandomPage
	case "Mixed_Phase_Stream":
		gen = mixedPhasePage
	}
	out := make([]byte, pages*codec.PageSize)
	for p := 0; p < pages; p++ {
		if gen != nil {
			copy(out[p*codec.PageSize:], gen(p))
		} else {
			copy(out[p*codec.PageSize:], profile.Page)
		}
	}
	return out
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

// WorkloadCases returns all 15 paper evaluation cases across the 5 regimes
// (13 core cases + 2 stress cases: mixed-phase-16g and oversub-spmv-3x-16g).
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
			Description: "PCIe Gen4 32 GB/s VRAM oversubscription on multi-token FP32 LLM KV-cache tensor (40 working pages, 5 reuse epochs, adaptive)",
			Profile:     ProfileLLMKVCache,
			Base: ScenarioOptions{
				Name: "oversub-llm-32g", Mode: "adaptive", Pressure: "none",
				WorkingPages: 40, Frames: 4, StreamWindow: 4, CompressedPoolExtents: 160,
				ConsumerRounds: 64, LinkGBps: 32, HBMBanks: 16,
				Trace: seqTrace([2]int{0, 39}, [2]int{0, 23}, [2]int{0, 23}, [2]int{0, 23}, [2]int{0, 23}, [2]int{0, 23}),
			},
		},
		{
			Name:        "oversub-llm-bf16-8g",
			Regime:      "oversubscription",
			Description: "Contended 8 GB/s PCIe VRAM oversubscription on packed BF16 LLM KV-cache (32 working pages, 5 reuse epochs, adaptive sign/exp-plane)",
			Profile:     ProfileLLMKVBF16,
			Base: ScenarioOptions{
				Name: "oversub-llm-bf16-8g", Mode: "adaptive", Pressure: "none",
				WorkingPages: 32, Frames: 4, StreamWindow: 4, CompressedPoolExtents: 160,
				ConsumerRounds: 64, LinkGBps: 8, HBMBanks: 16,
				Trace: seqTrace([2]int{0, 31}, [2]int{0, 19}, [2]int{0, 19}, [2]int{0, 19}, [2]int{0, 19}, [2]int{0, 19}),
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
			Description: "Contended 4 GB/s PCIe link (4-GPU switch share) with foreground HBM stream co-run on multi-token FP32 LLM KV-cache (adaptive)",
			Profile:     ProfileLLMKVCache,
			Base: ScenarioOptions{
				Name: "contended-llm-4g", Mode: "adaptive", Pressure: "stream",
				WorkingPages: 40, Frames: 4, StreamWindow: 4, CompressedPoolExtents: 128,
				ConsumerRounds: 64, LinkGBps: 4, HBMBanks: 16,
				PressureWaves: 16, PressureSteps: 32, PressureRounds: 16,
				Trace: seqTrace([2]int{0, 39}, [2]int{0, 19}, [2]int{0, 19}, [2]int{0, 19}, [2]int{0, 19}, [2]int{0, 19}),
			},
		},
		{
			Name:        "contended-llm-bf16-4g",
			Regime:      "contended",
			Description: "Contended 4 GB/s PCIe link with foreground HBM stream co-run on packed BF16 LLM KV-cache (adaptive sign/exp-plane)",
			Profile:     ProfileLLMKVBF16,
			Base: ScenarioOptions{
				Name: "contended-llm-bf16-4g", Mode: "adaptive", Pressure: "stream",
				WorkingPages: 32, Frames: 4, StreamWindow: 4, CompressedPoolExtents: 160,
				ConsumerRounds: 64, LinkGBps: 4, HBMBanks: 16,
				PressureWaves: 16, PressureSteps: 32, PressureRounds: 16,
				Trace: seqTrace([2]int{0, 31}, [2]int{0, 19}, [2]int{0, 19}, [2]int{0, 19}, [2]int{0, 19}, [2]int{0, 19}),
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

		// Regime 5: Stress Cases (Mixed-Phase Adaptivity & 3x Capacity Crossover)
		{
			Name:        "mixed-phase-16g",
			Regime:      "mixed-phase",
			Description: "Alternating incompressible (pages 0-31) and sparse CSR (pages 32-47) phases exercising adaptive_update() bypass, Elastic Reclamation, and re-probe pool un-reclamation",
			Profile:     ProfileMixedPhase,
			Base: ScenarioOptions{
				Name: "mixed-phase-16g", Mode: "adaptive", Pressure: "none",
				WorkingPages: 48, Frames: 4, StreamWindow: 4, CompressedPoolExtents: 96,
				ConsumerRounds: 64, LinkGBps: 16, HBMBanks: 16,
				Trace: seqTrace([2]int{0, 47}, [2]int{32, 47}, [2]int{32, 47}, [2]int{32, 47}),
			},
		},
		{
			Name:        "oversub-spmv-3x-16g",
			Regime:      "oversubscription",
			Description: "PCIe Gen3 16 GB/s ~300% VRAM oversubscription on diverse CSR SpMV tiles (48 working pages vs 16 raw frames, 4 reuse epochs)",
			Profile:     ProfileCSRSparse,
			Base: ScenarioOptions{
				Name: "oversub-spmv-3x-16g", Mode: "adaptive", Pressure: "none",
				WorkingPages: 48, Frames: 3, StreamWindow: 2, CompressedPoolExtents: 96,
				ConsumerRounds: 64, LinkGBps: 16, HBMBanks: 16,
				Trace: seqTrace([2]int{0, 47}, [2]int{0, 39}, [2]int{0, 39}, [2]int{0, 39}, [2]int{0, 39}),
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
