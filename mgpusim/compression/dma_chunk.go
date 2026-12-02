package compression

import (
	"fmt"
)

const (
	DMAChunkTagBDIZero  byte = 0x10
	DMAChunkTagBDI8     byte = 0x11
	DMAChunkTagBDI16    byte = 0x12
	DMAChunkTagZeroAll  byte = 0x20
	DMAChunkTagZeroMask byte = 0x21
	DMAChunkTagLZ4      byte = 0x30
	DMABlockTagPacked   byte = 0x40
	DMABlockTagAllZero  byte = 0x41
)

// CompressDMAChunk compresses a 64-byte DMA chunk using the requested codec
// or adaptive selection. Returns the compressed bytes, the name of the codec used,
// and whether the chunk was successfully compressed (smaller than originalSize).
func CompressDMAChunk(src []byte, codec string) ([]byte, string, bool) {
	if len(src) != 64 {
		return src, "raw", false
	}

	switch codec {
	case "bdi", "delta":
		compressed := compressBDIDMA(src)
		if len(compressed) < len(src) {
			return compressed, "bdi", true
		}
		return src, "raw", false

	case "zero", "zeromask":
		compressed := compressZeroDMA(src)
		if len(compressed) < len(src) {
			return compressed, "zero", true
		}
		return src, "raw", false

	case "lz4":
		compressed := compressLZ4DMA(src)
		if len(compressed) < len(src) {
			return compressed, "lz4", true
		}
		return src, "raw", false

	case "adaptive", "":
		bdi := compressBDIDMA(src)
		zm := compressZeroDMA(src)
		lz := compressLZ4DMA(src)

		best := src
		bestCodec := "raw"
		bestLen := len(src)

		if len(bdi) < bestLen {
			best = bdi
			bestCodec = "bdi"
			bestLen = len(bdi)
		}
		if len(zm) < bestLen {
			best = zm
			bestCodec = "zero"
			bestLen = len(zm)
		}
		if len(lz) < bestLen {
			best = lz
			bestCodec = "lz4"
			bestLen = len(lz)
		}

		if bestLen < len(src) {
			return best, bestCodec, true
		}
		return src, "raw", false

	default:
		return src, "raw", false
	}
}

// DecompressDMAChunk decompresses an encoded DMA chunk back into originalSize bytes.
func DecompressDMAChunk(src []byte, codec string, originalSize int) ([]byte, error) {
	if originalSize != 64 {
		return nil, fmt.Errorf("DecompressDMAChunk only supports 64-byte chunks, got %d", originalSize)
	}
	if len(src) == 0 {
		return nil, fmt.Errorf("cannot decompress empty buffer")
	}

	tag := src[0]
	switch tag {
	case DMAChunkTagBDIZero, DMAChunkTagBDI8, DMAChunkTagBDI16:
		return decompressBDIDMA(src)

	case DMAChunkTagZeroAll, DMAChunkTagZeroMask:
		return decompressZeroDMA(src)

	case DMAChunkTagLZ4:
		return decompressLZ4DMA(src, originalSize)

	default:
		if len(src) == originalSize {
			out := make([]byte, originalSize)
			copy(out, src)
			return out, nil
		}
		return nil, fmt.Errorf("unknown DMA chunk tag 0x%02x", tag)
	}
}

func compressBDIDMA(src []byte) []byte {
	var words [16]uint32
	for i := 0; i < 16; i++ {
		words[i] = le.Uint32(src[i*4:])
	}
	base := words[0]

	allZero := true
	allInt8 := true
	allInt16 := true

	for i := 1; i < 16; i++ {
		diff := int64(words[i]) - int64(base)
		if diff != 0 {
			allZero = false
		}
		if diff < -128 || diff > 127 {
			allInt8 = false
		}
		if diff < -32768 || diff > 32767 {
			allInt16 = false
		}
	}

	if allZero {
		out := make([]byte, 5)
		out[0] = DMAChunkTagBDIZero
		le.PutUint32(out[1:], base)
		return out
	}

	if allInt8 {
		out := make([]byte, 21)
		out[0] = DMAChunkTagBDI8
		le.PutUint32(out[1:], base)
		for i := 0; i < 16; i++ {
			out[5+i] = byte(int8(int64(words[i]) - int64(base)))
		}
		return out
	}

	if allInt16 {
		out := make([]byte, 37)
		out[0] = DMAChunkTagBDI16
		le.PutUint32(out[1:], base)
		for i := 0; i < 16; i++ {
			le.PutUint16(out[5+2*i:], uint16(int16(int64(words[i])-int64(base))))
		}
		return out
	}

	return src
}

func decompressBDIDMA(src []byte) ([]byte, error) {
	if len(src) < 5 {
		return nil, fmt.Errorf("truncated BDI DMA chunk: %d bytes", len(src))
	}
	tag := src[0]
	base := le.Uint32(src[1:5])
	out := make([]byte, 64)

	switch tag {
	case DMAChunkTagBDIZero:
		for i := 0; i < 16; i++ {
			le.PutUint32(out[i*4:], base)
		}
		return out, nil

	case DMAChunkTagBDI8:
		if len(src) != 21 {
			return nil, fmt.Errorf("invalid BDI8 chunk length: %d (expected 21)", len(src))
		}
		for i := 0; i < 16; i++ {
			d := int8(src[5+i])
			val := uint32(int64(base) + int64(d))
			le.PutUint32(out[i*4:], val)
		}
		return out, nil

	case DMAChunkTagBDI16:
		if len(src) != 37 {
			return nil, fmt.Errorf("invalid BDI16 chunk length: %d (expected 37)", len(src))
		}
		for i := 0; i < 16; i++ {
			d := int16(le.Uint16(src[5+2*i:]))
			val := uint32(int64(base) + int64(d))
			le.PutUint32(out[i*4:], val)
		}
		return out, nil

	default:
		return nil, fmt.Errorf("unknown BDI tag 0x%02x", tag)
	}
}

func compressZeroDMA(src []byte) []byte {
	var mask uint16
	for i := 0; i < 16; i++ {
		if le.Uint32(src[i*4:]) != 0 {
			mask |= 1 << i
		}
	}

	if mask == 0 {
		out := make([]byte, 3)
		out[0] = DMAChunkTagZeroAll
		le.PutUint16(out[1:], 0)
		return out
	}

	var nonzeros []byte
	for i := 0; i < 16; i++ {
		if mask&(1<<i) != 0 {
			nonzeros = append(nonzeros, src[i*4:i*4+4]...)
		}
	}

	// 1 byte tag + 2 bytes mask + len(nonzeros)
	if len(nonzeros)+3 >= len(src) {
		return src
	}

	out := make([]byte, 3+len(nonzeros))
	out[0] = DMAChunkTagZeroMask
	le.PutUint16(out[1:], mask)
	copy(out[3:], nonzeros)
	return out
}

func decompressZeroDMA(src []byte) ([]byte, error) {
	if len(src) < 3 {
		return nil, fmt.Errorf("truncated ZeroDMA chunk: %d bytes", len(src))
	}
	tag := src[0]
	if tag == DMAChunkTagZeroAll {
		return make([]byte, 64), nil
	}
	if tag != DMAChunkTagZeroMask {
		return nil, fmt.Errorf("invalid zero tag 0x%02x", tag)
	}

	mask := le.Uint16(src[1:3])
	out := make([]byte, 64)
	idx := 3
	for i := 0; i < 16; i++ {
		if mask&(1<<i) != 0 {
			if idx+4 > len(src) {
				return nil, fmt.Errorf("truncated ZeroDMA payload at word %d", i)
			}
			copy(out[i*4:], src[idx:idx+4])
			idx += 4
		}
	}
	if idx != len(src) {
		return nil, fmt.Errorf("trailing bytes in ZeroDMA chunk: %d bytes remain", len(src)-idx)
	}
	return out, nil
}

func compressLZ4DMA(src []byte) []byte {
	block := compressLZ4(src)
	if len(block)+1 >= len(src) {
		return src
	}
	out := make([]byte, 1+len(block))
	out[0] = DMAChunkTagLZ4
	copy(out[1:], block)
	return out
}

func decompressLZ4DMA(src []byte, size int) ([]byte, error) {
	if len(src) < 2 {
		return nil, fmt.Errorf("truncated LZ4 DMA chunk")
	}
	return decompressLZ4(src[1:], size)
}

// CompressDMABlock compresses a 64B-aligned transfer block (64B..4096B).
// For 64B blocks it delegates directly to CompressDMAChunk. For multi-chunk
// blocks it packs compressed 64B sub-chunks tightly under a single TLP header,
// and also evaluates whole-block all-zero and whole-block LZ4 encodings.
func CompressDMABlock(src []byte, codec string) ([]byte, string, bool) {
	if len(src) == 64 {
		return CompressDMAChunk(src, codec)
	}
	if len(src) == 0 || len(src)%64 != 0 || len(src)/64 > 255 {
		return src, "raw", false
	}

	// Fast whole-block all-zero check (valid for zero, bdi, adaptive)
	if codec == "" || codec == "adaptive" || codec == "zero" || codec == "zeromask" || codec == "bdi" || codec == "delta" {
		allZero := true
		for _, b := range src {
			if b != 0 {
				allZero = false
				break
			}
		}
		if allZero {
			return []byte{DMABlockTagAllZero}, "zero-block", true
		}
	}

	best := src
	bestCodec := "raw"
	bestLen := len(src)

	// Candidate 1: packed 64B sub-chunks
	numChunks := len(src) / 64
	packed := make([]byte, 0, len(src))
	packed = append(packed, DMABlockTagPacked, byte(numChunks))
	anySubCompressed := false
	for i := 0; i < numChunks; i++ {
		sub := src[i*64 : (i+1)*64]
		csub, _, ok := CompressDMAChunk(sub, codec)
		if ok && len(csub) < 64 {
			packed = append(packed, byte(len(csub)))
			packed = append(packed, csub...)
			anySubCompressed = true
		} else {
			packed = append(packed, 64)
			packed = append(packed, sub...)
		}
	}
	if anySubCompressed && len(packed) < bestLen {
		best = packed
		bestCodec = codec
		if bestCodec == "" {
			bestCodec = "adaptive"
		}
		bestLen = len(packed)
	}

	// Candidate 2: whole-block LZ4 across sub-chunk boundaries
	if codec == "" || codec == "adaptive" || codec == "lz4" {
		lz := compressLZ4DMA(src)
		if len(lz) < bestLen {
			best = lz
			bestCodec = "lz4"
			bestLen = len(lz)
		}
	}

	if bestLen < len(src) {
		return best, bestCodec, true
	}
	return src, "raw", false
}

// DecompressDMABlock reverses CompressDMABlock for 64B..4096B blocks.
func DecompressDMABlock(src []byte, codec string, originalSize int) ([]byte, error) {
	if originalSize == 64 {
		return DecompressDMAChunk(src, codec, originalSize)
	}
	if originalSize == 0 || originalSize%64 != 0 {
		return nil, fmt.Errorf("DecompressDMABlock requires 64B-aligned size, got %d", originalSize)
	}
	if len(src) == 0 {
		return nil, fmt.Errorf("cannot decompress empty block")
	}
	switch src[0] {
	case DMABlockTagAllZero:
		if len(src) != 1 {
			return nil, fmt.Errorf("invalid all-zero block length %d", len(src))
		}
		return make([]byte, originalSize), nil

	case DMAChunkTagLZ4:
		return decompressLZ4DMA(src, originalSize)

	case DMABlockTagPacked:
		if len(src) < 2 {
			return nil, fmt.Errorf("truncated packed DMA block")
		}
		numChunks := int(src[1])
		if numChunks*64 != originalSize {
			return nil, fmt.Errorf("packed DMA block chunk count mismatch: %d*64 != %d", numChunks, originalSize)
		}
		out := make([]byte, originalSize)
		idx := 2
		for i := 0; i < numChunks; i++ {
			if idx >= len(src) {
				return nil, fmt.Errorf("truncated packed DMA block at chunk %d", i)
			}
			subLen := int(src[idx])
			idx++
			if subLen == 0 || idx+subLen > len(src) {
				return nil, fmt.Errorf("invalid sub-chunk length %d at chunk %d", subLen, i)
			}
			subData := src[idx : idx+subLen]
			idx += subLen
			if subLen == 64 {
				copy(out[i*64:(i+1)*64], subData)
			} else {
				dec, err := DecompressDMAChunk(subData, codec, 64)
				if err != nil {
					return nil, fmt.Errorf("sub-chunk %d decode failed: %w", i, err)
				}
				copy(out[i*64:(i+1)*64], dec)
			}
		}
		if idx != len(src) {
			return nil, fmt.Errorf("trailing bytes in packed DMA block: %d", len(src)-idx)
		}
		return out, nil

	default:
		if len(src) == originalSize {
			out := make([]byte, originalSize)
			copy(out, src)
			return out, nil
		}
		return nil, fmt.Errorf("unknown DMA block tag 0x%02x", src[0])
	}
}
