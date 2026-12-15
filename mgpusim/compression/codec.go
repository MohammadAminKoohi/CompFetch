// Package compression implements the Phase 1 software codec portfolio and an
// explicit analytical SIMT cost model. It does not alter cache/storage semantics.
package compression

import (
	"fmt"
)

const (
	PageSize       = 65536
	SubChunkSize   = 16384
	SubChunkCount  = 4
	HeaderSize     = 64
	CacheLineSize  = 64
	WavefrontLanes = 64
)

type CodecID uint8

const (
	CodecBypass CodecID = iota
	CodecZeroMask
	CodecSIMTBDI
	CodecWavefrontBPC
	CodecWarpLZ4
	CodecGDeflate
	CodecFPShuffle
)

// Codec operates on one 16 KiB sub-chunk or one 64 KiB page. Page containers
// always invoke it independently for each sub-chunk. Decompress requires the
// original size; all decoders reject trailing, truncated and oversized data.
type Codec interface {
	ID() CodecID
	Name() string
	Compress([]byte) ([]byte, error)
	Decompress(encoded []byte, originalSize int) ([]byte, error)
	Estimate(originalSize, storedSize int, frequencyHz uint64) (TimingEstimate, error)
}

type codec struct{ id CodecID }

func NewCodec(id CodecID) (Codec, error) {
	if id > CodecFPShuffle {
		return nil, fmt.Errorf("unknown codec %d", id)
	}
	return codec{id}, nil
}

func Portfolio() []Codec {
	var result []Codec
	for id := CodecZeroMask; id <= CodecGDeflate; id++ {
		result = append(result, codec{id})
	}
	return result
}

func (c codec) ID() CodecID { return c.id }
func (c codec) Name() string {
	return [...]string{"Bypass", "Zero-Mask", "SIMT-BDI", "Wavefront-BPC", "Warp-LZ4", "GDeflate", "FP-Shuffle"}[c.id]
}

func validSize(n int) bool { return n == SubChunkSize || n == PageSize }

func (c codec) Compress(src []byte) ([]byte, error) {
	if !validSize(len(src)) {
		return nil, fmt.Errorf("input size %d: want 16384 or 65536", len(src))
	}
	switch c.id {
	case CodecBypass:
		return append([]byte(nil), src...), nil
	case CodecZeroMask:
		return compressZero(src), nil
	case CodecSIMTBDI:
		return compressBDI(src), nil
	case CodecWavefrontBPC:
		return compressBPC(src), nil
	case CodecWarpLZ4:
		if len(src) == PageSize {
			var out []byte
			for i := 0; i < SubChunkCount; i++ {
				block := compressLZ4(src[i*SubChunkSize : (i+1)*SubChunkSize])
				out = le.AppendUint16(out, uint16(len(block)))
				out = append(out, block...)
			}
			return out, nil
		}
		return compressLZ4(src), nil
	case CodecGDeflate:
		return compressGDeflate(src)
	case CodecFPShuffle:
		return compressFPShuffle(src), nil
	}
	return nil, fmt.Errorf("unknown codec %d", c.id)
}

func (c codec) Decompress(src []byte, originalSize int) ([]byte, error) {
	if !validSize(originalSize) {
		return nil, fmt.Errorf("invalid original size %d", originalSize)
	}
	// Bound every decoder before allocating. None of the formats can exceed 2x.
	if len(src) == 0 || len(src) > 2*originalSize {
		return nil, fmt.Errorf("invalid encoded size %d", len(src))
	}
	switch c.id {
	case CodecBypass:
		if len(src) != originalSize {
			return nil, fmt.Errorf("raw length mismatch")
		}
		return append([]byte(nil), src...), nil
	case CodecZeroMask:
		return decompressZero(src, originalSize)
	case CodecSIMTBDI:
		return decompressBDI(src, originalSize)
	case CodecWavefrontBPC:
		return decompressBPC(src, originalSize)
	case CodecWarpLZ4:
		if originalSize == PageSize {
			r := reader{data: src}
			out := make([]byte, 0, PageSize)
			for i := 0; i < SubChunkCount; i++ {
				b, err := r.take(2)
				if err != nil {
					return nil, err
				}
				block, err := r.take(int(le.Uint16(b)))
				if err != nil {
					return nil, err
				}
				decoded, err := decompressLZ4(block, SubChunkSize)
				if err != nil {
					return nil, err
				}
				out = append(out, decoded...)
			}
			return out, r.done()
		}
		return decompressLZ4(src, originalSize)
	case CodecGDeflate:
		return decompressGDeflate(src, originalSize)
	case CodecFPShuffle:
		return decompressFPShuffle(src, originalSize)
	}
	return nil, fmt.Errorf("unknown codec %d", c.id)
}
