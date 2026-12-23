// Literature Provenance (FP-Shuffle Byte-Plane Codec):
//   - BPC (Kim et al., ISCA '16): byte/bit-plane transpose for floating-point deltas.
//     Ref: docs/references/2016_ISCA_BPC_Kim.pdf
//   - Falcon (Li et al., arXiv '25): floating-point exponent separation for GPU tensors.
//     Ref: docs/references/2025_arXiv_Falcon_Li.pdf
package compression

import (
	"fmt"
	"math/bits"
)

func fpShuffle4(w [4]uint32) [4]uint32 {
	var out [4]uint32
	for k := 0; k < 4; k++ {
		shift := uint(k * 8)
		out[k] = ((w[0] >> shift) & 0xff) |
			(((w[1] >> shift) & 0xff) << 8) |
			(((w[2] >> shift) & 0xff) << 16) |
			(((w[3] >> shift) & 0xff) << 24)
	}
	return out
}

func compressFPShuffleSubChunk(src []byte) []byte {
	const headerBytes = 64 * 16
	headers := make([]byte, headerBytes)
	payload := make([]byte, 0, SubChunkSize)
	for step := 0; step < 64; step++ {
		var t [64]uint32
		for g := 0; g < 64; g += 4 {
			var w [4]uint32
			for k := 0; k < 4; k++ {
				w[k] = le.Uint32(src[step*256+(g+k)*4:])
			}
			tr := fpShuffle4(w)
			for k := 0; k < 4; k++ {
				t[g+k] = tr[k]
			}
		}
		var nz uint64
		var base uint32
		hasBase := false
		for i, v := range t {
			if v != 0 {
				nz |= 1 << i
				if !hasBase {
					base = v
					hasBase = true
				}
			}
		}
		width := uint32(1)
		for i, v := range t {
			if (nz & (1 << i)) == 0 {
				continue
			}
			d := int64(int32(v)) - int64(int32(base))
			if d < -32768 || d > 32767 {
				width = 4
				break
			} else if (d < -128 || d > 127) && width < 2 {
				width = 2
			}
		}
		hOff := step * 16
		le.PutUint32(headers[hOff+0:], base)
		le.PutUint32(headers[hOff+4:], uint32(nz))
		le.PutUint32(headers[hOff+8:], uint32(nz>>32))
		le.PutUint32(headers[hOff+12:], width)

		n := bits.OnesCount64(nz)
		padded := (n*int(width) + 3) &^ 3
		start := len(payload)
		payload = append(payload, make([]byte, padded)...)
		idx := 0
		for i, v := range t {
			if (nz & (1 << i)) == 0 {
				continue
			}
			delta := v - base
			off := start + idx*int(width)
			switch width {
			case 1:
				payload[off] = byte(delta)
			case 2:
				le.PutUint16(payload[off:], uint16(delta))
			case 4:
				le.PutUint32(payload[off:], delta)
			}
			idx++
		}
	}
	out := make([]byte, 0, len(headers)+len(payload))
	out = append(out, headers...)
	out = append(out, payload...)
	return out
}

func decompressFPShuffleSubChunk(r *reader, out []byte) error {
	hdr, err := r.take(64 * 16)
	if err != nil {
		return err
	}
	for step := 0; step < 64; step++ {
		hOff := step * 16
		base := le.Uint32(hdr[hOff+0:])
		nz := uint64(le.Uint32(hdr[hOff+4:])) | (uint64(le.Uint32(hdr[hOff+8:])) << 32)
		width := le.Uint32(hdr[hOff+12:])
		if width != 1 && width != 2 && width != 4 {
			return fmt.Errorf("invalid fp-shuffle width %d", width)
		}
		n := bits.OnesCount64(nz)
		padded := (n*int(width) + 3) &^ 3
		pay, err := r.take(padded)
		if err != nil {
			return err
		}
		var t [64]uint32
		idx := 0
		for i := 0; i < 64; i++ {
			if (nz & (1 << i)) == 0 {
				continue
			}
			off := idx * int(width)
			var delta int32
			switch width {
			case 1:
				delta = int32(int8(pay[off]))
			case 2:
				delta = int32(int16(le.Uint16(pay[off:])))
			case 4:
				delta = int32(le.Uint32(pay[off:]))
			}
			t[i] = base + uint32(delta)
			idx++
		}
		for g := 0; g < 64; g += 4 {
			w := fpShuffle4([4]uint32{t[g], t[g+1], t[g+2], t[g+3]})
			for k := 0; k < 4; k++ {
				le.PutUint32(out[step*256+(g+k)*4:], w[k])
			}
		}
	}
	return nil
}

func compressFPShuffle(src []byte) []byte {
	if len(src) == SubChunkSize {
		return compressFPShuffleSubChunk(src)
	}
	out := make([]byte, 0, len(src))
	for i := 0; i < SubChunkCount; i++ {
		out = append(out, compressFPShuffleSubChunk(src[i*SubChunkSize:(i+1)*SubChunkSize])...)
	}
	return out
}

func decompressFPShuffle(src []byte, originalSize int) ([]byte, error) {
	r := reader{data: src}
	out := make([]byte, originalSize)
	chunks := originalSize / SubChunkSize
	for i := 0; i < chunks; i++ {
		if err := decompressFPShuffleSubChunk(&r, out[i*SubChunkSize:(i+1)*SubChunkSize]); err != nil {
			return nil, err
		}
	}
	return out, r.done()
}
