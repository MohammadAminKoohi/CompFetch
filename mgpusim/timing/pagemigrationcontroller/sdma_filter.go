// Literature Provenance (Track A Inline Stateless SDMA Filter):
//   - BDI (Pekhimenko et al., PACT '12): base + signed delta encoding.
//     Ref: docs/references/2012_PACT_BDI_Pekhimenko.pdf
//   - BPC (Kim et al., ISCA '16): floating-point byte/bit-plane grouping.
//     Ref: docs/references/2016_ISCA_BPC_Kim.pdf
//   - Falcon (Li et al., arXiv '25): FP32/BF16/FP16 exponent-byte separation.
//     Ref: docs/references/2025_arXiv_Falcon_Li.pdf
//   - HyComp (Arelakis et al., MICRO '15): parallel hybrid codec selection.
//     Ref: docs/references/2015_MICRO_HyComp_Arelakis.pdf
//   - MAG-Aware (Lal et al., IEEE CAL '20): flit-aware bypass gating.
//     Ref: docs/references/2020_CAL_MAG-Aware-Compression_Lal.pdf
//   - HTC (Renz & Lal, CF '25): 0-SRAM high-throughput GPU compression simplifications.
//     Ref: docs/references/2025_CF_HighThroughputCompression_Renz.pdf
package pagemigrationcontroller

import (
	"encoding/binary"
	"fmt"
	"math/bits"

	"github.com/sarchlab/mgpusim/v3/compression"
)

// 2-bit PTE/PDE Compressibility Hint encoding (shared across PMC, Estimator, and PPC):
//
//	0b00 (0): Untested         - no compressibility evidence yet; probe via inline filter
//	0b01 (1): Incompressible   - bypass SDMA compressor (0 ns), prefer RDMA in LIBRA
//	0b10 (2): Moderate         - 20%-60% flit reduction (1.25x-2.5x); proportional C_mig reduction
//	0b11 (3): High             - >=60% flit reduction (>=2.5x); strong C_mig reduction
const (
	HintUntested       uint8 = 0
	HintIncompressible uint8 = 1
	HintModerate       uint8 = 2
	HintHigh           uint8 = 3
)

const (
	sdmaTagFP32Shuffle     byte = 0x50
	sdmaTagBF16Shuffle     byte = 0x51
	sdmaTagFP16Shuffle     byte = 0x52
	sdmaBlockTagStateless  byte = 0x54
	sdmaBlockTagAllZero    byte = 0x41
)

// ClassifyCompressibilityHint maps raw vs. compressed PCIe flit counts to the
// canonical 2-bit PTE/PDE compressibility hint.
func ClassifyCompressibilityHint(rawFlits, compFlits uint64) uint8 {
	if rawFlits == 0 || compFlits >= rawFlits {
		return HintIncompressible
	}
	// flit ratio = compFlits / rawFlits
	// <= 40% flits (>=60% saved, >=2.5x) -> High (11)
	if compFlits*100 <= rawFlits*40 {
		return HintHigh
	}
	// <= 80% flits (>=20% saved, >=1.25x) -> Moderate (10)
	if compFlits*100 <= rawFlits*80 {
		return HintModerate
	}
	return HintIncompressible
}

// ProbeLineCompressedBytes returns the stateless compressed payload size (in bytes,
// capped at 64) for a single 64-byte cache line. Zero SRAM, zero side effects.
func ProbeLineCompressedBytes(line64 []byte, codec string) int {
	if len(line64) != 64 {
		return 64
	}
	if codec == "" {
		codec = "stateless"
	}
	comp, _, ok := CompressSDMAFilterBlock(line64, codec)
	if !ok || len(comp) >= 64 {
		return 64
	}
	return len(comp)
}

// ClassifyProbedBytes maps an average compressed payload size (out of 64 B)
// to the canonical 2-bit PTE/PDE compressibility hint.
func ClassifyProbedBytes(avgCompBytes int) uint8 {
	// <= 26 B (<= 40.6% of 64 B, >= 2.46x) -> High (11)
	if avgCompBytes <= 26 {
		return HintHigh
	}
	// <= 52 B (<= 81.25% of 64 B, >= 1.23x) -> Moderate (10)
	if avgCompBytes <= 52 {
		return HintModerate
	}
	return HintIncompressible
}

// ProbeLineCompressibility runs the stateless inline SDMA filter on a single
// 64-byte cache line (e.g., passive tap on an egress RDMA DataReadyRsp) and
// returns a causal 2-bit PTE/PDE compressibility hint. Zero SRAM, zero side effects.
func ProbeLineCompressibility(line64 []byte, codec string) uint8 {
	if len(line64) != 64 {
		return HintUntested
	}
	return ClassifyProbedBytes(ProbeLineCompressedBytes(line64, codec))
}

// CompressSDMAFilterBlock compresses a 64B-aligned transfer block (64B..4096B)
// using the configured Track A inline SDMA codec.
//
// Supported codecs:
//   - "zero", "bdi", "lz4": existing single codecs
//   - "fpshuffle": stateless 0-SRAM BF16/FP16/FP32 exponent-byte-shuffle
//   - "stateless": stateless 0-SRAM Zero-Mask + BDI + BF16/FP16/FP32 exponent-byte-shuffle (no LZ4/SRAM)
//   - "adaptive" (or ""): best of Zero-Mask + BDI + LZ4 + BF16/FP16/FP32 exponent-byte-shuffle
func CompressSDMAFilterBlock(src []byte, codec string) ([]byte, string, bool) {
	if codec == "" {
		codec = "adaptive"
	}
	switch codec {
	case "zero", "zeromask", "bdi", "delta", "lz4":
		return compression.CompressDMABlock(src, codec)
	case "fpshuffle":
		return compressStatelessBlock(src, false)
	case "stateless":
		return compressStatelessBlock(src, true)
	case "adaptive":
		cBase, nameBase, okBase := compression.CompressDMABlock(src, "adaptive")
		cStateless, nameStateless, okStateless := compressStatelessBlock(src, true)
		if okStateless {
			if !okBase {
				return cStateless, nameStateless, true
			}
			// For 64B single-chunk transfers, only override BDI/Zero/LZ4 when stateless
			// actually saves a PCIe flit (or for multi-chunk blocks, whenever strictly smaller).
			if len(src) > 64 && len(cStateless) < len(cBase) {
				return cStateless, nameStateless, true
			}
			if len(src) == 64 && (len(cStateless)+20+63)/64 < (len(cBase)+20+63)/64 {
				return cStateless, nameStateless, true
			}
		}
		return cBase, nameBase, okBase
	default:
		return compression.CompressDMABlock(src, codec)
	}
}

// DecompressSDMAFilterBlock reverses CompressSDMAFilterBlock with bit-exact fidelity.
func DecompressSDMAFilterBlock(src []byte, codec string, originalSize int) ([]byte, error) {
	if len(src) == 0 {
		return nil, fmt.Errorf("cannot decompress empty SDMA block")
	}
	if originalSize == 64 {
		switch src[0] {
		case sdmaTagFP32Shuffle:
			return decompressFP32Shuffle64(src)
		case sdmaTagBF16Shuffle:
			return decompressBF16Shuffle64(src)
		case sdmaTagFP16Shuffle:
			return decompressFP16Shuffle64(src)
		default:
			return compression.DecompressDMAChunk(src, codec, originalSize)
		}
	}
	if src[0] == sdmaBlockTagStateless {
		return decompressStatelessBlock(src, originalSize)
	}
	return compression.DecompressDMABlock(src, codec, originalSize)
}

func compressStatelessChunk64(src []byte, includeZeroBDI bool) ([]byte, string, bool) {
	if len(src) != 64 {
		return src, "raw", false
	}
	best := src
	bestName := "raw"
	bestLen := 64

	if includeZeroBDI {
		if c, name, ok := compression.CompressDMAChunk(src, "bdi"); ok && len(c) < bestLen {
			best, bestName, bestLen = c, name, len(c)
		}
		if c, name, ok := compression.CompressDMAChunk(src, "zero"); ok && len(c) < bestLen {
			best, bestName, bestLen = c, name, len(c)
		}
	}
	if c := compressFP32Shuffle64(src); len(c) < bestLen {
		best, bestName, bestLen = c, "fp32-shuffle", len(c)
	}
	if c := compressBF16Shuffle64(src); len(c) < bestLen {
		best, bestName, bestLen = c, "bf16-shuffle", len(c)
	}
	if c := compressFP16Shuffle64(src); len(c) < bestLen {
		best, bestName, bestLen = c, "fp16-shuffle", len(c)
	}
	if bestLen < 64 {
		return best, bestName, true
	}
	return src, "raw", false
}

func compressStatelessBlock(src []byte, includeZeroBDI bool) ([]byte, string, bool) {
	if len(src) == 64 {
		return compressStatelessChunk64(src, includeZeroBDI)
	}
	if len(src) == 0 || len(src)%64 != 0 || len(src)/64 > 255 {
		return src, "raw", false
	}
	// Whole-block all-zero check (purely combinational OR-reduction across stream).
	allZero := true
	for _, b := range src {
		if b != 0 {
			allZero = false
			break
		}
	}
	if allZero {
		return []byte{sdmaBlockTagAllZero}, "zero-block", true
	}

	numChunks := len(src) / 64
	packed := make([]byte, 0, len(src))
	packed = append(packed, sdmaBlockTagStateless, byte(numChunks))
	anyComp := false
	fpShuffleWins := 0
	for i := 0; i < numChunks; i++ {
		sub := src[i*64 : (i+1)*64]
		csub, cname, ok := compressStatelessChunk64(sub, includeZeroBDI)
		if ok && len(csub) < 64 {
			packed = append(packed, byte(len(csub)))
			packed = append(packed, csub...)
			anyComp = true
			if cname == "fp32-shuffle" || cname == "bf16-shuffle" || cname == "fp16-shuffle" {
				fpShuffleWins++
			}
		} else {
			packed = append(packed, 64)
			packed = append(packed, sub...)
		}
	}
	if anyComp && len(packed) < len(src) {
		codecName := "stateless"
		if !includeZeroBDI || fpShuffleWins*2 >= numChunks {
			codecName = "fpshuffle"
		}
		return packed, codecName, true
	}
	return src, "raw", false
}

func decompressStatelessBlock(src []byte, originalSize int) ([]byte, error) {
	if len(src) < 2 || src[0] != sdmaBlockTagStateless {
		return nil, fmt.Errorf("invalid stateless SDMA block header")
	}
	numChunks := int(src[1])
	if numChunks*64 != originalSize {
		return nil, fmt.Errorf("stateless block chunk count mismatch: %d*64 != %d", numChunks, originalSize)
	}
	out := make([]byte, originalSize)
	idx := 2
	for i := 0; i < numChunks; i++ {
		if idx >= len(src) {
			return nil, fmt.Errorf("truncated stateless block at chunk %d", i)
		}
		subLen := int(src[idx])
		idx++
		if subLen == 0 || idx+subLen > len(src) {
			return nil, fmt.Errorf("invalid stateless sub-chunk length %d at chunk %d", subLen, i)
		}
		subData := src[idx : idx+subLen]
		idx += subLen
		if subLen == 64 {
			copy(out[i*64:(i+1)*64], subData)
		} else {
			dec, err := DecompressSDMAFilterBlock(subData, "stateless", 64)
			if err != nil {
				return nil, fmt.Errorf("stateless sub-chunk %d decode failed: %w", i, err)
			}
			copy(out[i*64:(i+1)*64], dec)
		}
	}
	if idx != len(src) {
		return nil, fmt.Errorf("trailing bytes in stateless block: %d", len(src)-idx)
	}
	return out, nil
}

// ============================================================================
// Stateless Combinational FP32 Exponent-Byte-Shuffle (16 x FP32 = 64 B)
// ============================================================================
func encodeExpDeltas8(exp []byte) (mode uint8, payload []byte) {
	base := exp[0]
	allEq := true
	all2 := true
	all4 := true
	for _, v := range exp {
		d := int(v) - int(base)
		if d != 0 {
			allEq = false
		}
		if d < -2 || d > 1 {
			all2 = false
		}
		if d < -8 || d > 7 {
			all4 = false
		}
	}
	if allEq {
		return 0, []byte{base}
	}
	if all2 {
		out := make([]byte, 1+(len(exp)+3)/4)
		out[0] = base
		for i, v := range exp {
			u := uint8(int(v) - int(base) + 2) // 0..3
			out[1+i/4] |= u << uint((i%4)*2)
		}
		return 1, out
	}
	if all4 {
		out := make([]byte, 1+(len(exp)+1)/2)
		out[0] = base
		for i, v := range exp {
			u := uint8(int(v) - int(base) + 8) // 0..15
			out[1+i/2] |= u << uint((i%2)*4)
		}
		return 2, out
	}
	out := make([]byte, len(exp))
	copy(out, exp)
	return 3, out
}

func decodeExpDeltas8(src []byte, mode uint8, count int) ([]byte, int, error) {
	exp := make([]byte, count)
	switch mode {
	case 0:
		if len(src) < 1 {
			return nil, 0, fmt.Errorf("truncated exp mode 0")
		}
		for i := range exp {
			exp[i] = src[0]
		}
		return exp, 1, nil
	case 1:
		need := 1 + (count+3)/4
		if len(src) < need {
			return nil, 0, fmt.Errorf("truncated exp mode 1")
		}
		base := int(src[0])
		for i := 0; i < count; i++ {
			u := int((src[1+i/4] >> uint((i%4)*2)) & 0x3)
			exp[i] = byte(base + u - 2)
		}
		return exp, need, nil
	case 2:
		need := 1 + (count+1)/2
		if len(src) < need {
			return nil, 0, fmt.Errorf("truncated exp mode 2")
		}
		base := int(src[0])
		for i := 0; i < count; i++ {
			u := int((src[1+i/2] >> uint((i%2)*4)) & 0xf)
			exp[i] = byte(base + u - 8)
		}
		return exp, need, nil
	case 3:
		if len(src) < count {
			return nil, 0, fmt.Errorf("truncated exp mode 3")
		}
		copy(exp, src[:count])
		return exp, count, nil
	default:
		return nil, 0, fmt.Errorf("invalid exp mode %d", mode)
	}
}

func encodeBytePlane16(plane *[16]byte) (mode uint8, payload []byte) {
	var mask uint16
	allEq := true
	first := plane[0]
	for i := 0; i < 16; i++ {
		if plane[i] != 0 {
			mask |= 1 << uint(i)
		}
		if plane[i] != first {
			allEq = false
		}
	}
	if mask == 0 {
		return 0, nil
	}
	if allEq {
		return 1, []byte{first}
	}
	nz := bits.OnesCount16(mask)
	if 2+nz < 16 {
		out := make([]byte, 2+nz)
		binary.LittleEndian.PutUint16(out[0:2], mask)
		idx := 2
		for i := 0; i < 16; i++ {
			if mask&(1<<uint(i)) != 0 {
				out[idx] = plane[i]
				idx++
			}
		}
		return 2, out
	}
	out := make([]byte, 16)
	copy(out, plane[:])
	return 3, out
}

func decodeBytePlane16(src []byte, mode uint8) ([16]byte, int, error) {
	var plane [16]byte
	switch mode {
	case 0:
		return plane, 0, nil
	case 1:
		if len(src) < 1 {
			return plane, 0, fmt.Errorf("truncated plane16 mode 1")
		}
		for i := range plane {
			plane[i] = src[0]
		}
		return plane, 1, nil
	case 2:
		if len(src) < 2 {
			return plane, 0, fmt.Errorf("truncated plane16 mode 2 mask")
		}
		mask := binary.LittleEndian.Uint16(src[0:2])
		nz := bits.OnesCount16(mask)
		if len(src) < 2+nz {
			return plane, 0, fmt.Errorf("truncated plane16 mode 2 data")
		}
		idx := 2
		for i := 0; i < 16; i++ {
			if mask&(1<<uint(i)) != 0 {
				plane[i] = src[idx]
				idx++
			}
		}
		return plane, 2 + nz, nil
	case 3:
		if len(src) < 16 {
			return plane, 0, fmt.Errorf("truncated plane16 mode 3")
		}
		copy(plane[:], src[:16])
		return plane, 16, nil
	default:
		return plane, 0, fmt.Errorf("invalid plane16 mode %d", mode)
	}
}

func pack7Bits(vals []byte) []byte {
	totalBits := len(vals) * 7
	out := make([]byte, (totalBits+7)/8)
	bitPos := 0
	for _, v := range vals {
		b := uint16(v & 0x7f)
		byteIdx := bitPos / 8
		bitOff := uint(bitPos % 8)
		out[byteIdx] |= byte(b << bitOff)
		if bitOff > 1 {
			out[byteIdx+1] |= byte(b >> (8 - bitOff))
		}
		bitPos += 7
	}
	return out
}

func unpack7Bits(src []byte, count int) ([]byte, int, error) {
	need := (count*7 + 7) / 8
	if len(src) < need {
		return nil, 0, fmt.Errorf("truncated 7-bit stream")
	}
	out := make([]byte, count)
	bitPos := 0
	for i := 0; i < count; i++ {
		byteIdx := bitPos / 8
		bitOff := uint(bitPos % 8)
		val := uint16(src[byteIdx]) >> bitOff
		if bitOff > 1 {
			val |= uint16(src[byteIdx+1]) << (8 - bitOff)
		}
		out[i] = byte(val & 0x7f)
		bitPos += 7
	}
	return out, need, nil
}

func compressFP32Shuffle64(src []byte) []byte {
	var signMask uint16
	var exp [16]byte
	var m2, m1, m0 [16]byte

	for i := 0; i < 16; i++ {
		w := binary.LittleEndian.Uint32(src[i*4:])
		if (w >> 31) != 0 {
			signMask |= 1 << uint(i)
		}
		exp[i] = byte((w >> 23) & 0xff)
		m2[i] = byte((w >> 15) & 0xff)
		m1[i] = byte((w >> 7) & 0xff)
		m0[i] = byte(w & 0x7f)
	}

	var signMode uint8
	var signPay []byte
	switch signMask {
	case 0:
		signMode = 0
	case 0xffff:
		signMode = 1
	default:
		signMode = 2
		signPay = []byte{byte(signMask), byte(signMask >> 8)}
	}

	expMode, expPay := encodeExpDeltas8(exp[:])
	m2Mode, m2Pay := encodeBytePlane16(&m2)
	m1Mode, m1Pay := encodeBytePlane16(&m1)

	// Encode m0 (16 x 7-bit)
	var m0Mask uint16
	m0Eq := true
	for i := 0; i < 16; i++ {
		if m0[i] != 0 {
			m0Mask |= 1 << uint(i)
		}
		if m0[i] != m0[0] {
			m0Eq = false
		}
	}
	var m0Mode uint8
	var m0Pay []byte
	if m0Mask == 0 {
		m0Mode = 0
	} else if m0Eq {
		m0Mode = 1
		m0Pay = []byte{m0[0]}
	} else if nz := bits.OnesCount16(m0Mask); 2+nz < 14 {
		m0Mode = 2
		m0Pay = make([]byte, 2+nz)
		binary.LittleEndian.PutUint16(m0Pay[0:2], m0Mask)
		idx := 2
		for i := 0; i < 16; i++ {
			if m0Mask&(1<<uint(i)) != 0 {
				m0Pay[idx] = m0[i]
				idx++
			}
		}
	} else {
		m0Mode = 3
		m0Pay = pack7Bits(m0[:]) // 14 B
	}

	totalLen := 3 + len(signPay) + len(expPay) + len(m2Pay) + len(m1Pay) + len(m0Pay)
	if totalLen >= 64 {
		return src
	}

	ctrl := uint16(signMode) | (uint16(expMode) << 2) | (uint16(m2Mode) << 4) | (uint16(m1Mode) << 6) | (uint16(m0Mode) << 8)
	out := make([]byte, 0, totalLen)
	out = append(out, sdmaTagFP32Shuffle, byte(ctrl), byte(ctrl>>8))
	out = append(out, signPay...)
	out = append(out, expPay...)
	out = append(out, m2Pay...)
	out = append(out, m1Pay...)
	out = append(out, m0Pay...)
	return out
}

func decompressFP32Shuffle64(src []byte) ([]byte, error) {
	if len(src) < 3 || src[0] != sdmaTagFP32Shuffle {
		return nil, fmt.Errorf("invalid fp32-shuffle header")
	}
	ctrl := binary.LittleEndian.Uint16(src[1:3])
	signMode := uint8(ctrl & 0x3)
	expMode := uint8((ctrl >> 2) & 0x3)
	m2Mode := uint8((ctrl >> 4) & 0x3)
	m1Mode := uint8((ctrl >> 6) & 0x3)
	m0Mode := uint8((ctrl >> 8) & 0x3)

	idx := 3
	var signMask uint16
	switch signMode {
	case 0:
		signMask = 0
	case 1:
		signMask = 0xffff
	case 2:
		if idx+2 > len(src) {
			return nil, fmt.Errorf("truncated fp32 sign mask")
		}
		signMask = binary.LittleEndian.Uint16(src[idx : idx+2])
		idx += 2
	default:
		return nil, fmt.Errorf("invalid fp32 sign mode %d", signMode)
	}

	exp, n, err := decodeExpDeltas8(src[idx:], expMode, 16)
	if err != nil {
		return nil, err
	}
	idx += n

	m2, n, err := decodeBytePlane16(src[idx:], m2Mode)
	if err != nil {
		return nil, err
	}
	idx += n

	m1, n, err := decodeBytePlane16(src[idx:], m1Mode)
	if err != nil {
		return nil, err
	}
	idx += n

	var m0 [16]byte
	switch m0Mode {
	case 0:
		// all zero
	case 1:
		if idx+1 > len(src) {
			return nil, fmt.Errorf("truncated fp32 m0 mode 1")
		}
		for i := range m0 {
			m0[i] = src[idx]
		}
		idx++
	case 2:
		if idx+2 > len(src) {
			return nil, fmt.Errorf("truncated fp32 m0 mode 2")
		}
		mask := binary.LittleEndian.Uint16(src[idx : idx+2])
		idx += 2
		nz := bits.OnesCount16(mask)
		if idx+nz > len(src) {
			return nil, fmt.Errorf("truncated fp32 m0 mode 2 data")
		}
		for i := 0; i < 16; i++ {
			if mask&(1<<uint(i)) != 0 {
				m0[i] = src[idx]
				idx++
			}
		}
	case 3:
		unpacked, n, err := unpack7Bits(src[idx:], 16)
		if err != nil {
			return nil, err
		}
		copy(m0[:], unpacked)
		idx += n
	default:
		return nil, fmt.Errorf("invalid fp32 m0 mode %d", m0Mode)
	}

	if idx != len(src) {
		return nil, fmt.Errorf("trailing bytes in fp32-shuffle: %d", len(src)-idx)
	}

	out := make([]byte, 64)
	for i := 0; i < 16; i++ {
		var w uint32
		if signMask&(1<<uint(i)) != 0 {
			w |= 1 << 31
		}
		w |= uint32(exp[i]) << 23
		w |= uint32(m2[i]) << 15
		w |= uint32(m1[i]) << 7
		w |= uint32(m0[i] & 0x7f)
		binary.LittleEndian.PutUint32(out[i*4:], w)
	}
	return out, nil
}

// ============================================================================
// Stateless Combinational BF16 Exponent-Byte-Shuffle (32 x BF16 = 64 B)
// ============================================================================
func compressBF16Shuffle64(src []byte) []byte {
	var signMask uint32
	var exp [32]byte
	var mant [32]byte

	for i := 0; i < 32; i++ {
		h := binary.LittleEndian.Uint16(src[i*2:])
		if (h >> 15) != 0 {
			signMask |= 1 << uint(i)
		}
		exp[i] = byte((h >> 7) & 0xff)
		mant[i] = byte(h & 0x7f)
	}

	var signMode uint8
	var signPay []byte
	switch signMask {
	case 0:
		signMode = 0
	case 0xffffffff:
		signMode = 1
	default:
		signMode = 2
		signPay = make([]byte, 4)
		binary.LittleEndian.PutUint32(signPay, signMask)
	}

	expMode, expPay := encodeExpDeltas8(exp[:])

	var mantMask uint32
	mantEq := true
	for i := 0; i < 32; i++ {
		if mant[i] != 0 {
			mantMask |= 1 << uint(i)
		}
		if mant[i] != mant[0] {
			mantEq = false
		}
	}
	var mantMode uint8
	var mantPay []byte
	if mantMask == 0 {
		mantMode = 0
	} else if mantEq {
		mantMode = 1
		mantPay = []byte{mant[0]}
	} else if nz := bits.OnesCount32(mantMask); 4+nz < 28 {
		mantMode = 2
		mantPay = make([]byte, 4+nz)
		binary.LittleEndian.PutUint32(mantPay[0:4], mantMask)
		idx := 4
		for i := 0; i < 32; i++ {
			if mantMask&(1<<uint(i)) != 0 {
				mantPay[idx] = mant[i]
				idx++
			}
		}
	} else {
		mantMode = 3
		mantPay = pack7Bits(mant[:]) // 28 B
	}

	totalLen := 2 + len(signPay) + len(expPay) + len(mantPay)
	if totalLen >= 64 {
		return src
	}

	ctrl := signMode | (expMode << 2) | (mantMode << 4)
	out := make([]byte, 0, totalLen)
	out = append(out, sdmaTagBF16Shuffle, ctrl)
	out = append(out, signPay...)
	out = append(out, expPay...)
	out = append(out, mantPay...)
	return out
}

func decompressBF16Shuffle64(src []byte) ([]byte, error) {
	if len(src) < 2 || src[0] != sdmaTagBF16Shuffle {
		return nil, fmt.Errorf("invalid bf16-shuffle header")
	}
	ctrl := src[1]
	signMode := ctrl & 0x3
	expMode := (ctrl >> 2) & 0x3
	mantMode := (ctrl >> 4) & 0x3

	idx := 2
	var signMask uint32
	switch signMode {
	case 0:
		signMask = 0
	case 1:
		signMask = 0xffffffff
	case 2:
		if idx+4 > len(src) {
			return nil, fmt.Errorf("truncated bf16 sign mask")
		}
		signMask = binary.LittleEndian.Uint32(src[idx : idx+4])
		idx += 4
	default:
		return nil, fmt.Errorf("invalid bf16 sign mode %d", signMode)
	}

	exp, n, err := decodeExpDeltas8(src[idx:], expMode, 32)
	if err != nil {
		return nil, err
	}
	idx += n

	var mant [32]byte
	switch mantMode {
	case 0:
		// all zero
	case 1:
		if idx+1 > len(src) {
			return nil, fmt.Errorf("truncated bf16 mant mode 1")
		}
		for i := range mant {
			mant[i] = src[idx]
		}
		idx++
	case 2:
		if idx+4 > len(src) {
			return nil, fmt.Errorf("truncated bf16 mant mode 2")
		}
		mask := binary.LittleEndian.Uint32(src[idx : idx+4])
		idx += 4
		nz := bits.OnesCount32(mask)
		if idx+nz > len(src) {
			return nil, fmt.Errorf("truncated bf16 mant mode 2 data")
		}
		for i := 0; i < 32; i++ {
			if mask&(1<<uint(i)) != 0 {
				mant[i] = src[idx]
				idx++
			}
		}
	case 3:
		unpacked, n, err := unpack7Bits(src[idx:], 32)
		if err != nil {
			return nil, err
		}
		copy(mant[:], unpacked)
		idx += n
	default:
		return nil, fmt.Errorf("invalid bf16 mant mode %d", mantMode)
	}

	if idx != len(src) {
		return nil, fmt.Errorf("trailing bytes in bf16-shuffle: %d", len(src)-idx)
	}

	out := make([]byte, 64)
	for i := 0; i < 32; i++ {
		var h uint16
		if signMask&(1<<uint(i)) != 0 {
			h |= 1 << 15
		}
		h |= uint16(exp[i]) << 7
		h |= uint16(mant[i] & 0x7f)
		binary.LittleEndian.PutUint16(out[i*2:], h)
	}
	return out, nil
}

// ============================================================================
// Stateless Combinational FP16 Exponent-Byte-Shuffle (32 x FP16 = 64 B)
// ============================================================================
func packNBits16(vals []uint16, width int) []byte {
	totalBits := len(vals) * width
	out := make([]byte, (totalBits+7)/8)
	bitPos := 0
	mask := uint32((1 << uint(width)) - 1)
	for _, v := range vals {
		b := uint32(v) & mask
		byteIdx := bitPos / 8
		bitOff := uint(bitPos % 8)
		shifted := b << bitOff
		out[byteIdx] |= byte(shifted)
		if byteIdx+1 < len(out) {
			out[byteIdx+1] |= byte(shifted >> 8)
		}
		if byteIdx+2 < len(out) {
			out[byteIdx+2] |= byte(shifted >> 16)
		}
		bitPos += width
	}
	return out
}

func unpackNBits16(src []byte, count, width int) ([]uint16, int, error) {
	need := (count*width + 7) / 8
	if len(src) < need {
		return nil, 0, fmt.Errorf("truncated %d-bit stream", width)
	}
	out := make([]uint16, count)
	bitPos := 0
	mask := uint32((1 << uint(width)) - 1)
	for i := 0; i < count; i++ {
		byteIdx := bitPos / 8
		bitOff := uint(bitPos % 8)
		var v uint32
		v |= uint32(src[byteIdx])
		if byteIdx+1 < need {
			v |= uint32(src[byteIdx+1]) << 8
		}
		if byteIdx+2 < need {
			v |= uint32(src[byteIdx+2]) << 16
		}
		out[i] = uint16((v >> bitOff) & mask)
		bitPos += width
	}
	return out, need, nil
}

func compressFP16Shuffle64(src []byte) []byte {
	var signMask uint32
	var exp [32]uint16
	var mant [32]uint16

	for i := 0; i < 32; i++ {
		h := binary.LittleEndian.Uint16(src[i*2:])
		if (h >> 15) != 0 {
			signMask |= 1 << uint(i)
		}
		exp[i] = (h >> 10) & 0x1f
		mant[i] = h & 0x3ff
	}

	var signMode uint8
	var signPay []byte
	switch signMask {
	case 0:
		signMode = 0
	case 0xffffffff:
		signMode = 1
	default:
		signMode = 2
		signPay = make([]byte, 4)
		binary.LittleEndian.PutUint32(signPay, signMask)
	}

	// 5-bit exponent plane: 0=allEq(1B), 1=1-bit delta[-1,0](5B), 2=2-bit delta[-2,1](9B), 3=5-bit packed(20B)
	baseExp := exp[0]
	expEq, exp1, exp2 := true, true, true
	for i := 0; i < 32; i++ {
		d := int(exp[i]) - int(baseExp)
		if d != 0 {
			expEq = false
		}
		if d < -1 || d > 0 {
			exp1 = false
		}
		if d < -2 || d > 1 {
			exp2 = false
		}
	}
	var expMode uint8
	var expPay []byte
	if expEq {
		expMode = 0
		expPay = []byte{byte(baseExp)}
	} else if exp1 {
		expMode = 1
		expPay = make([]byte, 5)
		expPay[0] = byte(baseExp)
		for i := 0; i < 32; i++ {
			if int(exp[i]) == int(baseExp) {
				expPay[1+i/8] |= 1 << uint(i%8)
			}
		}
	} else if exp2 {
		expMode = 2
		expPay = make([]byte, 9)
		expPay[0] = byte(baseExp)
		for i := 0; i < 32; i++ {
			u := uint8(int(exp[i]) - int(baseExp) + 2)
			expPay[1+i/4] |= u << uint((i%4)*2)
		}
	} else {
		expMode = 3
		expPay = packNBits16(exp[:], 5) // 20 B
	}

	// 10-bit mantissa plane: 0=allZero(0B), 1=allEq(2B), 2=low6Zero(16B, 32x4b), 3=raw 10-bit packed(40B)
	mantZero, mantEq, mantLow6Zero := true, true, true
	for i := 0; i < 32; i++ {
		if mant[i] != 0 {
			mantZero = false
		}
		if mant[i] != mant[0] {
			mantEq = false
		}
		if (mant[i] & 0x3f) != 0 {
			mantLow6Zero = false
		}
	}
	var mantMode uint8
	var mantPay []byte
	if mantZero {
		mantMode = 0
	} else if mantEq {
		mantMode = 1
		mantPay = []byte{byte(mant[0]), byte(mant[0] >> 8)}
	} else if mantLow6Zero {
		mantMode = 2
		mantPay = make([]byte, 16)
		for i := 0; i < 32; i++ {
			nibble := byte((mant[i] >> 6) & 0xf)
			mantPay[i/2] |= nibble << uint((i%2)*4)
		}
	} else {
		mantMode = 3
		mantPay = packNBits16(mant[:], 10) // 40 B
	}

	totalLen := 2 + len(signPay) + len(expPay) + len(mantPay)
	if totalLen >= 64 {
		return src
	}

	ctrl := signMode | (expMode << 2) | (mantMode << 4)
	out := make([]byte, 0, totalLen)
	out = append(out, sdmaTagFP16Shuffle, ctrl)
	out = append(out, signPay...)
	out = append(out, expPay...)
	out = append(out, mantPay...)
	return out
}

func decompressFP16Shuffle64(src []byte) ([]byte, error) {
	if len(src) < 2 || src[0] != sdmaTagFP16Shuffle {
		return nil, fmt.Errorf("invalid fp16-shuffle header")
	}
	ctrl := src[1]
	signMode := ctrl & 0x3
	expMode := (ctrl >> 2) & 0x3
	mantMode := (ctrl >> 4) & 0x3

	idx := 2
	var signMask uint32
	switch signMode {
	case 0:
		signMask = 0
	case 1:
		signMask = 0xffffffff
	case 2:
		if idx+4 > len(src) {
			return nil, fmt.Errorf("truncated fp16 sign mask")
		}
		signMask = binary.LittleEndian.Uint32(src[idx : idx+4])
		idx += 4
	default:
		return nil, fmt.Errorf("invalid fp16 sign mode %d", signMode)
	}

	var exp [32]uint16
	switch expMode {
	case 0:
		if idx+1 > len(src) {
			return nil, fmt.Errorf("truncated fp16 exp mode 0")
		}
		for i := range exp {
			exp[i] = uint16(src[idx] & 0x1f)
		}
		idx++
	case 1:
		if idx+5 > len(src) {
			return nil, fmt.Errorf("truncated fp16 exp mode 1")
		}
		base := int(src[idx])
		for i := 0; i < 32; i++ {
			if (src[idx+1+i/8] & (1 << uint(i%8))) != 0 {
				exp[i] = uint16(base)
			} else {
				exp[i] = uint16(base - 1)
			}
		}
		idx += 5
	case 2:
		if idx+9 > len(src) {
			return nil, fmt.Errorf("truncated fp16 exp mode 2")
		}
		base := int(src[idx])
		for i := 0; i < 32; i++ {
			u := int((src[idx+1+i/4] >> uint((i%4)*2)) & 0x3)
			exp[i] = uint16(base + u - 2)
		}
		idx += 9
	case 3:
		unpacked, n, err := unpackNBits16(src[idx:], 32, 5)
		if err != nil {
			return nil, err
		}
		copy(exp[:], unpacked)
		idx += n
	default:
		return nil, fmt.Errorf("invalid fp16 exp mode %d", expMode)
	}

	var mant [32]uint16
	switch mantMode {
	case 0:
		// all zero
	case 1:
		if idx+2 > len(src) {
			return nil, fmt.Errorf("truncated fp16 mant mode 1")
		}
		v := binary.LittleEndian.Uint16(src[idx : idx+2]) & 0x3ff
		for i := range mant {
			mant[i] = v
		}
		idx += 2
	case 2:
		if idx+16 > len(src) {
			return nil, fmt.Errorf("truncated fp16 mant mode 2")
		}
		for i := 0; i < 32; i++ {
			nibble := (src[idx+i/2] >> uint((i%2)*4)) & 0xf
			mant[i] = uint16(nibble) << 6
		}
		idx += 16
	case 3:
		unpacked, n, err := unpackNBits16(src[idx:], 32, 10)
		if err != nil {
			return nil, err
		}
		copy(mant[:], unpacked)
		idx += n
	default:
		return nil, fmt.Errorf("invalid fp16 mant mode %d", mantMode)
	}

	if idx != len(src) {
		return nil, fmt.Errorf("trailing bytes in fp16-shuffle: %d", len(src)-idx)
	}

	out := make([]byte, 64)
	for i := 0; i < 32; i++ {
		var h uint16
		if signMask&(1<<uint(i)) != 0 {
			h |= 1 << 15
		}
		h |= (exp[i] & 0x1f) << 10
		h |= mant[i] & 0x3ff
		binary.LittleEndian.PutUint16(out[i*2:], h)
	}
	return out, nil
}

// CompressedExtentCount maps an actual lossless compressed 4 KiB page payload
// size (from CompressSDMAFilterBlock) to physical sub-page HBM extents, charging
// a 16-byte per-page extent header inside the allocated extent footprint.
//
// Incompressible pages (compBytes <= 0 or compBytes >= 4096) return
// extentsPerFrame (1.0 full uncompressed frame) via Elastic Reclamation.
func CompressedExtentCount(compBytes int, extentBytes, minExtents, extentsPerFrame uint64) uint64 {
	if extentBytes == 0 {
		extentBytes = 512
	}
	if extentsPerFrame == 0 {
		extentsPerFrame = 4096 / extentBytes
	}
	if minExtents == 0 {
		minExtents = 2
	}
	if minExtents > extentsPerFrame {
		minExtents = extentsPerFrame
	}
	if compBytes <= 0 || compBytes >= 4096 {
		return extentsPerFrame
	}
	// Charge 16-byte per-page compressed extent header (codec tag, length, CRC32).
	totalBytes := uint64(compBytes) + 16
	ext := (totalBytes + extentBytes - 1) / extentBytes
	if ext < minExtents {
		ext = minExtents
	}
	if ext > extentsPerFrame {
		ext = extentsPerFrame
	}
	return ext
}
