package phase2

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	codec "github.com/sarchlab/mgpusim/v3/compression"
)

func TestWorkloadProfiles(t *testing.T) {
	profiles := []struct {
		name      string
		fn        func() codec.DataProfile
		codecID   codec.CodecID
		maxExtent int // 0 means expect incompressible / bypassed
	}{
		{"ProfileCSRSparse", ProfileCSRSparse, codec.CodecZeroMask, 3},
		{"ProfileStencil2D", ProfileStencil2D, codec.CodecSIMTBDI, 3},
		// Realistic FP32 LLM KV-cache with non-zero pseudorandom 23-bit mantissas
		// is incompressible under CodecFPShuffle (honest finding).
		{"ProfileLLMKVCache", ProfileLLMKVCache, codec.CodecFPShuffle, 0},
		// Realistic packed BF16 LLM KV-cache (2 BF16/word, 3 adjacent exponents,
		// full random 7-bit mantissas) compresses to 41,984 B (1.56x, 11 extents).
		{"ProfileLLMKVBF16", ProfileLLMKVBF16, codec.CodecFPShuffle, 11},
		{"ProfileCryptoRandom", ProfileCryptoRandom, codec.CodecZeroMask, 0},
		{"ProfileMixedPhase", ProfileMixedPhase, codec.CodecZeroMask, 0},
	}

	for _, tc := range profiles {
		p1 := tc.fn()
		p2 := tc.fn()
		if len(p1.Page) != codec.PageSize {
			t.Fatalf("%s: expected page size %d, got %d", tc.name, codec.PageSize, len(p1.Page))
		}
		if !bytes.Equal(p1.Page, p2.Page) {
			t.Fatalf("%s: profile is not deterministic", tc.name)
		}
		c, err := codec.NewCodec(tc.codecID)
		if err != nil {
			t.Fatalf("%s: NewCodec error: %v", tc.name, err)
		}
		res, err := c.Compress(p1.Page)
		if err != nil {
			t.Fatalf("%s: compress error: %v", tc.name, err)
		}
		extents := (len(res) + 4095) / 4096
		ratio := float64(codec.PageSize) / float64(len(res))
		t.Logf("%s (%s): compressed=%d bytes (extents=%d, ratio=%.2fx)",
			tc.name, c.Name(), len(res), extents, ratio)
		if tc.maxExtent > 0 && extents > tc.maxExtent {
			t.Fatalf("%s: expected <= %d 4KiB extents for pool fit, got %d (%d bytes)",
				tc.name, tc.maxExtent, extents, len(res))
		}
		if tc.maxExtent == 0 && len(res) < codec.PageSize && tc.name != "ProfileLLMKVCache" {
			t.Fatalf("%s: expected incompressible, got %d bytes", tc.name, len(res))
		}
		if tc.name == "ProfileLLMKVCache" && len(res) <= 53248+64 {
			t.Fatalf("%s: expected FP32 KV-cache above 53KB adaptive pool threshold, got %d bytes", tc.name, len(res))
		}
	}

	// Verify ProfileLLMKVCache emits valid finite FP32 floats with non-zero lower 16 bits.
	kv := ProfileLLMKVCache()
	for i := 0; i < codec.PageSize; i += 4 {
		w := binary.LittleEndian.Uint32(kv.Page[i:])
		f := math.Float32frombits(w)
		if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) || f == 0 {
			t.Fatalf("ProfileLLMKVCache word %d invalid float: 0x%08x (%v)", i/4, w, f)
		}
		if (w & 0xffff) == 0 {
			t.Fatalf("ProfileLLMKVCache word %d has zeroed lower 16 bits: 0x%08x", i/4, w)
		}
	}

	// Verify generateWorkingSet produces distinct pages for every named profile.
	for _, fn := range []func() codec.DataProfile{ProfileCSRSparse, ProfileLLMKVCache, ProfileLLMKVBF16, ProfileStencil2D, ProfileCryptoRandom, ProfileMixedPhase} {
		prof := fn()
		ws := generateWorkingSet(prof, 40)
		if len(ws) != 40*codec.PageSize {
			t.Fatalf("%s: bad working set length %d", prof.Name, len(ws))
		}
		seen := map[string]bool{}
		for p := 0; p < 40; p++ {
			pg := ws[p*codec.PageSize : (p+1)*codec.PageSize]
			if seen[string(pg)] {
				t.Fatalf("%s: duplicate generated page at index %d", prof.Name, p)
			}
			seen[string(pg)] = true
		}
	}
}

func TestWorkloadsConfig(t *testing.T) {
	cases := WorkloadCases()
	if len(cases) != 15 {
		t.Fatalf("expected 15 workload cases, got %d", len(cases))
	}

	regimes := map[string]int{}
	for _, wc := range cases {
		regimes[wc.Regime]++
		rawOpts, _, rawInfo, err := BuildWorkloadVariant(wc, VariantRawDemand)
		if err != nil {
			t.Fatalf("%s/%s: %v", wc.Name, VariantRawDemand, err)
		}
		compOpts, _, compInfo, err := BuildWorkloadVariant(wc, VariantCompFetchSW)
		if err != nil {
			t.Fatalf("%s/%s: %v", wc.Name, VariantCompFetchSW, err)
		}
		if rawOpts.AvailableVRAM != compOpts.AvailableVRAM {
			t.Fatalf("%s: unequal AvailableVRAM raw=%d comp=%d",
				wc.Name, rawOpts.AvailableVRAM, compOpts.AvailableVRAM)
		}
		if rawInfo != compInfo {
			t.Fatalf("%s: mismatched budget info raw=%+v comp=%+v", wc.Name, rawInfo, compInfo)
		}

		if wc.Regime == "oversubscription" || wc.Regime == "compute-overlap" || wc.Regime == "contended" || wc.Regime == "mixed-phase" {
			if rawInfo.RawFrames >= wc.Base.WorkingPages {
				t.Fatalf("%s: expected rawFrames (%d) < WorkingPages (%d) for oversubscription",
					wc.Name, rawInfo.RawFrames, wc.Base.WorkingPages)
			}
		}

		for _, variant := range AllVariants {
			opts, _, _, err := BuildWorkloadVariant(wc, variant)
			if err != nil {
				t.Fatalf("%s/%s: %v", wc.Name, variant, err)
			}
			if opts.AvailableVRAM != compInfo.EqualVRAMBudget {
				t.Fatalf("%s/%s: AvailableVRAM=%d != budget=%d",
					wc.Name, variant, opts.AvailableVRAM, compInfo.EqualVRAMBudget)
			}
			est, err := estimateDestinationVRAM(opts)
			if err != nil {
				t.Fatalf("%s/%s: estimateDestinationVRAM: %v", wc.Name, variant, err)
			}
			if est+65536 > opts.AvailableVRAM {
				t.Fatalf("%s/%s: estimated VRAM (%d + 65536) exceeds budget (%d)",
					wc.Name, variant, est, opts.AvailableVRAM)
			}
		}

		t.Logf("%-22s regime=%-16s workingPages=%2d rawFrames=%2d compFrames=%d poolExtents=%3d budget=%d",
			wc.Name, wc.Regime, wc.Base.WorkingPages, rawInfo.RawFrames, compInfo.CompFrames, compInfo.PoolExtents, compInfo.EqualVRAMBudget)
	}

	for _, r := range []string{"oversubscription", "contended", "compute-overlap", "negative-control", "mixed-phase"} {
		if regimes[r] == 0 {
			t.Fatalf("missing regime %q", r)
		}
	}
}
