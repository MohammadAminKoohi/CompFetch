package compression

import (
	"encoding/binary"
	"fmt"
	"math/bits"
)

const SamplerCycles uint64 = 8

type ProfileMetrics struct {
	Z, D, E float64
	D8, D16 float64
}

// Sample retains only iteration zero: 16 active u32 lanes per wavefront. The
// other 48 lanes are inactive; predecessors never cross sub-chunk boundaries.
type Sample struct {
	V0            [SubChunkCount][CacheLineSize / 4]uint32
	Offsets       [SubChunkCount]int
	Metrics       ProfileMetrics
	ComputeCycles uint64
	HBMBytesRead  uint64
}

func MicroSample(page []byte) (Sample, error) {
	var s Sample
	if len(page) != PageSize {
		return s, fmt.Errorf("sampler needs a 64 KiB page")
	}
	var zeros, d8, d16, exponent int
	for wf := range s.V0 {
		s.Offsets[wf] = wf * SubChunkSize
		for lane := range s.V0[wf] {
			v := binary.LittleEndian.Uint32(page[s.Offsets[wf]+4*lane:])
			s.V0[wf][lane] = v
			if v == 0 {
				zeros++
			}
			if lane == 0 {
				continue
			}
			prev := s.V0[wf][lane-1]
			// Widen before subtracting: opposite int32 extremes are not narrow.
			delta := int64(int32(v)) - int64(int32(prev))
			if delta >= -128 && delta <= 127 {
				d8++
			}
			if delta >= -32768 && delta <= 32767 {
				d16++
			}
			xorVal := v ^ prev
			xorNoSign := xorVal << 1
			if v != 0 && bits.LeadingZeros32(xorNoSign) >= 6 {
				exponent++
			}
		}
	}
	// All fractions use the 64 active sampled words. Four lane-zero words
	// have no predecessor and cannot qualify for D or E (maximum 60/64).
	s.Metrics = ProfileMetrics{Z: float64(zeros) / 64, D: float64(d16) / 64, E: float64(exponent) / 64, D8: float64(d8) / 64, D16: float64(d16) / 64}
	s.ComputeCycles, s.HBMBytesRead = SamplerCycles, 4*CacheLineSize
	return s, nil
}

// SelectCodec implements the ordered Tier-2 gates. The 256-byte sample cannot
// reliably distinguish dictionary reuse from entropy slack, so callers provide
// their Tier-1 LZ-family preference (Warp-LZ4 or GDeflate).
func SelectCodec(m ProfileMetrics, fallback CodecID) CodecID {
	if m.Z >= .50 {
		return CodecZeroMask
	}
	if m.D >= .60 {
		return CodecSIMTBDI
	}
	if m.E >= .50 {
		return CodecWavefrontBPC
	}
	if fallback == CodecGDeflate {
		return fallback
	}
	return CodecWarpLZ4
}
