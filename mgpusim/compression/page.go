package compression

import (
	"fmt"
	"hash/crc32"
	"math"
)

const HeaderMagic uint32 = 0x31504d43     // "CMP1" in little endian
const SIMTHeaderMagic uint32 = 0x31504d53 // "SMP1": optimized GPU stream formats

// Header is serialized explicitly; Go struct alignment is never used on wire.
type Header struct {
	Magic               uint32
	CodecID             CodecID
	SubChunkMask        uint8
	Reserved            uint16
	OriginalVA          uint64
	TotalCompressedSize uint32 // includes the 64-byte header
	SubChunkSizes       [4]uint16
	CRC32Checksums      [4]uint32 // IEEE CRC32 of original, uncompressed bytes
	ProfileMetrics      [20]byte  // quantized Z,D,E followed by 17 zero bytes
}

func quantize(v float64) byte { return byte(math.Round(math.Max(0, math.Min(1, v)) * 255)) }

func (h Header) MarshalBinary() ([]byte, error) {
	if err := h.validate(); err != nil {
		return nil, err
	}
	b := make([]byte, HeaderSize)
	le.PutUint32(b, h.Magic)
	b[4], b[5] = byte(h.CodecID), h.SubChunkMask
	le.PutUint16(b[6:], h.Reserved)
	le.PutUint64(b[8:], h.OriginalVA)
	le.PutUint32(b[16:], h.TotalCompressedSize)
	for i := 0; i < 4; i++ {
		le.PutUint16(b[20+2*i:], h.SubChunkSizes[i])
		le.PutUint32(b[28+4*i:], h.CRC32Checksums[i])
	}
	copy(b[44:], h.ProfileMetrics[:])
	return b, nil
}

func ParseHeader(b []byte) (Header, error) {
	var h Header
	if len(b) < HeaderSize {
		return h, fmt.Errorf("truncated page header")
	}
	h.Magic, h.CodecID, h.SubChunkMask, h.Reserved = le.Uint32(b), CodecID(b[4]), b[5], le.Uint16(b[6:])
	h.OriginalVA, h.TotalCompressedSize = le.Uint64(b[8:]), le.Uint32(b[16:])
	for i := 0; i < 4; i++ {
		h.SubChunkSizes[i], h.CRC32Checksums[i] = le.Uint16(b[20+2*i:]), le.Uint32(b[28+4*i:])
	}
	copy(h.ProfileMetrics[:], b[44:64])
	return h, h.validate()
}

func (h Header) validate() error {
	if (h.Magic != HeaderMagic && h.Magic != SIMTHeaderMagic) || h.CodecID > CodecGDeflate || h.Reserved != 0 || h.SubChunkMask&0xf0 != 0 || (h.Magic == SIMTHeaderMagic && h.CodecID > CodecGDeflate) {
		return fmt.Errorf("invalid page header identity/flags")
	}
	if h.CodecID == CodecBypass && h.SubChunkMask != 0 {
		return fmt.Errorf("bypass cannot mark compressed sub-chunks")
	}
	for _, v := range h.ProfileMetrics[3:] {
		if v != 0 {
			return fmt.Errorf("nonzero profile padding")
		}
	}
	total := uint32(HeaderSize)
	for i, n := range h.SubChunkSizes {
		if n == 0 || n > SubChunkSize {
			return fmt.Errorf("invalid sub-chunk %d length %d", i, n)
		}
		compressed := h.SubChunkMask&(1<<i) != 0
		if compressed && n >= SubChunkSize || !compressed && n != SubChunkSize {
			return fmt.Errorf("sub-chunk %d mask/length mismatch", i)
		}
		total += uint32(n)
	}
	if total != h.TotalCompressedSize {
		return fmt.Errorf("page total length mismatch")
	}
	return nil
}

// PayloadOffset supports four-way cut-through transfer without decoding earlier
// sub-chunks. Offsets are relative to the beginning of the 64-byte header.
func (h Header) PayloadOffset(index int) (int, error) {
	if index < 0 || index >= SubChunkCount {
		return 0, fmt.Errorf("invalid sub-chunk index")
	}
	if err := h.validate(); err != nil {
		return 0, err
	}
	offset := HeaderSize
	for i := 0; i < index; i++ {
		offset += int(h.SubChunkSizes[i])
	}
	return offset, nil
}

type SubChunkResult struct {
	SubChunkIdx     int
	CompressedBytes []byte // actual stored bytes; raw when compression expands
	OriginalSize    int
	CompressedSize  int
	ComputeCycles   uint64
	DecompCycles    uint64
	HBMBytesRead    uint64
	HBMBytesWritten uint64
}

type PageOptions struct {
	CodecID     CodecID
	OriginalVA  uint64
	FrequencyHz uint64 // zero uses DefaultFrequencyHz
	Adaptive    bool
	LZFallback  CodecID
	Calibration *Calibration // optional trace-derived override for selected codec
}

type PageResult struct {
	Bytes       []byte
	Header      Header
	Sample      Sample
	SubChunks   [4]SubChunkResult
	FrequencyHz uint64
	// A single workgroup's four wavefronts reside on ONE CU. Workgroup cycles
	// serialize the per-CU service of all four sub-chunks. FourCU cycles are a
	// separate projection requiring four independent workgroups on four CUs.
	WorkgroupCompCycles, WorkgroupDecompCycles uint64
	FourCUCompCycles, FourCUDecompCycles       uint64
	HBMBytesRead, HBMBytesWritten              uint64
	DecompHBMBytesRead, DecompHBMBytesWritten  uint64
}

func CompressPage(page []byte, id CodecID, originalVA uint64) (*PageResult, error) {
	return CompressPageWithOptions(page, PageOptions{CodecID: id, OriginalVA: originalVA})
}

func CompressPageWithOptions(page []byte, options PageOptions) (*PageResult, error) {
	sample, err := MicroSample(page)
	if err != nil {
		return nil, err
	}
	id := options.CodecID
	if options.Adaptive {
		id = SelectCodec(sample.Metrics, options.LZFallback)
	}
	c, err := NewCodec(id)
	if err != nil {
		return nil, err
	}
	freq := options.FrequencyHz
	if freq == 0 {
		freq = DefaultFrequencyHz
	}
	cal, _ := CalibrationFor(id)
	if options.Calibration != nil {
		cal = *options.Calibration
	}
	r := &PageResult{Sample: sample, FrequencyHz: freq}
	h := Header{Magic: HeaderMagic, CodecID: id, OriginalVA: options.OriginalVA, TotalCompressedSize: HeaderSize}
	h.ProfileMetrics[0], h.ProfileMetrics[1], h.ProfileMetrics[2] = quantize(sample.Metrics.Z), quantize(sample.Metrics.D), quantize(sample.Metrics.E)
	for i := 0; i < SubChunkCount; i++ {
		// Reuse the sampled v0 values for the first line. Only the remaining
		// 16,320 bytes are additional loads in the modeled continuation loop.
		chunk := make([]byte, SubChunkSize)
		for lane, v := range sample.V0[i] {
			le.PutUint32(chunk[lane*4:], v)
		}
		copy(chunk[CacheLineSize:], page[i*SubChunkSize+CacheLineSize:(i+1)*SubChunkSize])
		encoded, err := c.Compress(chunk)
		if err != nil {
			return nil, err
		}
		compressed := id != CodecBypass && len(encoded) < SubChunkSize
		if compressed {
			h.SubChunkMask |= 1 << i
		} else {
			encoded = chunk
		}
		timing, err := cal.Estimate(SubChunkSize, len(encoded), freq)
		if err != nil {
			return nil, err
		}
		if !compressed {
			// Encoding was attempted, but decoding is a raw copy, not entropy
			// decode. Rejected candidate bytes never reach HBM in this model.
			bypass, _ := CalibrationFor(CodecBypass)
			rawTiming, err := bypass.Estimate(SubChunkSize, SubChunkSize, freq)
			if err != nil {
				return nil, err
			}
			timing.DecompCycles = rawTiming.DecompCycles
		}
		r.SubChunks[i] = SubChunkResult{i, encoded, SubChunkSize, len(encoded), timing.ComputeCycles, timing.DecompCycles, timing.HBMBytesRead, timing.HBMBytesWritten}
		h.SubChunkSizes[i], h.CRC32Checksums[i] = uint16(len(encoded)), crc32.ChecksumIEEE(chunk)
		h.TotalCompressedSize += uint32(len(encoded))
		r.WorkgroupCompCycles += timing.ComputeCycles
		r.WorkgroupDecompCycles += timing.DecompCycles
		if timing.ComputeCycles > r.FourCUCompCycles {
			r.FourCUCompCycles = timing.ComputeCycles
		}
		if timing.DecompCycles > r.FourCUDecompCycles {
			r.FourCUDecompCycles = timing.DecompCycles
		}
	}
	r.WorkgroupCompCycles += sample.ComputeCycles
	r.FourCUCompCycles += sample.ComputeCycles
	r.HBMBytesRead, r.HBMBytesWritten = PageSize, uint64(h.TotalCompressedSize)
	r.DecompHBMBytesRead, r.DecompHBMBytesWritten = uint64(h.TotalCompressedSize), PageSize
	r.Header = h
	r.Bytes, err = h.MarshalBinary()
	if err != nil {
		return nil, err
	}
	for _, sub := range r.SubChunks {
		r.Bytes = append(r.Bytes, sub.CompressedBytes...)
	}
	return r, nil
}

// DecompressSubChunk validates one independently transferred payload against
// its original-data CRC, allowing a DMA consumer to decode in any order.
func DecompressSubChunk(h Header, index int, payload []byte) ([]byte, error) {
	if h.Magic != HeaderMagic {
		return nil, fmt.Errorf("CPU reference decoder requires CMP1 format")
	}
	if _, err := h.PayloadOffset(index); err != nil {
		return nil, err
	}
	if len(payload) != int(h.SubChunkSizes[index]) {
		return nil, fmt.Errorf("sub-chunk payload length mismatch")
	}
	id := h.CodecID
	if h.SubChunkMask&(1<<index) == 0 {
		id = CodecBypass
	}
	c, err := NewCodec(id)
	if err != nil {
		return nil, err
	}
	decoded, err := c.Decompress(payload, SubChunkSize)
	if err != nil {
		return nil, fmt.Errorf("sub-chunk %d: %w", index, err)
	}
	if crc32.ChecksumIEEE(decoded) != h.CRC32Checksums[index] {
		return nil, fmt.Errorf("sub-chunk %d CRC32 mismatch", index)
	}
	return decoded, nil
}

func DecompressPage(encoded []byte) ([]byte, Header, error) {
	h, err := ParseHeader(encoded)
	if err != nil {
		return nil, h, err
	}
	if uint64(len(encoded)) != uint64(h.TotalCompressedSize) {
		return nil, h, fmt.Errorf("page payload length mismatch")
	}
	out := make([]byte, 0, PageSize)
	offset := HeaderSize
	for i, n := range h.SubChunkSizes {
		decoded, err := DecompressSubChunk(h, i, encoded[offset:offset+int(n)])
		if err != nil {
			return nil, h, err
		}
		out = append(out, decoded...)
		offset += int(n)
	}
	return out, h, nil
}

// CRC32 returns the IEEE 802.3 CRC-32 checksum of data.
func CRC32(data []byte) uint32 {
	return crc32.ChecksumIEEE(data)
}

