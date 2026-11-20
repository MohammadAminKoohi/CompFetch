package compression

import (
	"bytes"
	"fmt"
	"hash/crc32"
)

// FrameSIMTPage wraps four OPTIMIZED encoder candidates with the exact 64-byte
// header and per-sub-chunk raw fallback. SMP1 identifies GPU formats so CPU
// reference decoders cannot silently interpret a different BDI/BPC/LZ4 stream.
// This host framing/validation API does not claim measured GPU packing time.
func FrameSIMTPage(original []byte, id CodecID, originalVA uint64, candidates [][]byte) ([]byte, Header, error) {
	var h Header
	if len(original) != PageSize || len(candidates) != 4 || id > CodecGDeflate {
		return nil, h, fmt.Errorf("invalid SIMT page")
	}
	sample, err := MicroSample(original)
	if err != nil {
		return nil, h, err
	}
	h = Header{Magic: SIMTHeaderMagic, CodecID: id, OriginalVA: originalVA, TotalCompressedSize: HeaderSize}
	h.ProfileMetrics[0], h.ProfileMetrics[1], h.ProfileMetrics[2] = quantize(sample.Metrics.Z), quantize(sample.Metrics.D), quantize(sample.Metrics.E)
	var stored [4][]byte
	for i, candidate := range candidates {
		src := original[i*SubChunkSize : (i+1)*SubChunkSize]
		got, err := DecompressSIMTVariant(id, SIMTOptimized, candidate)
		if err != nil || !bytes.Equal(src, got) {
			return nil, h, fmt.Errorf("candidate %d fails bit-exact validation: %v", i, err)
		}
		stored[i] = candidate
		if id != CodecBypass && len(candidate) < SubChunkSize {
			h.SubChunkMask |= 1 << i
		} else {
			stored[i] = src
		}
		h.SubChunkSizes[i] = uint16(len(stored[i]))
		h.CRC32Checksums[i] = crc32.ChecksumIEEE(src)
		h.TotalCompressedSize += uint32(len(stored[i]))
	}
	b, err := h.MarshalBinary()
	if err != nil {
		return nil, h, err
	}
	for _, chunk := range stored {
		b = append(b, chunk...)
	}
	return b, h, nil
}

func DecompressSIMTPage(frame []byte) ([]byte, Header, error) {
	h, err := ParseHeader(frame)
	if err != nil {
		return nil, h, err
	}
	if h.Magic != SIMTHeaderMagic || uint64(len(frame)) != uint64(h.TotalCompressedSize) {
		return nil, h, fmt.Errorf("invalid SMP1 frame")
	}
	out := make([]byte, 0, PageSize)
	for i, n := range h.SubChunkSizes {
		at, _ := h.PayloadOffset(i)
		payload := frame[at : at+int(n)]
		id := h.CodecID
		if h.SubChunkMask&(1<<i) == 0 {
			id = CodecBypass
		}
		chunk, err := DecompressSIMTVariant(id, SIMTOptimized, payload)
		if err != nil {
			return nil, h, err
		}
		if crc32.ChecksumIEEE(chunk) != h.CRC32Checksums[i] {
			return nil, h, fmt.Errorf("SIMT sub-chunk %d CRC mismatch", i)
		}
		out = append(out, chunk...)
	}
	return out, h, nil
}
