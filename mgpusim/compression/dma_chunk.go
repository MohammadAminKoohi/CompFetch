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
