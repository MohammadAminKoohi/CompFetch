// Literature Provenance (BF16/FP32 Sign+Exponent-Plane Codec, id=6):
//   - BPC (Kim et al., ISCA '16): byte/bit-plane transpose for floating-point deltas.
//     Ref: docs/references/2016_ISCA_BPC_Kim.pdf
//   - Falcon (Li et al., arXiv '25): floating-point exponent separation for GPU tensors.
//     Ref: docs/references/2025_arXiv_Falcon_Li.pdf
package compression

import "fmt"

func expBitsForRange(r uint32) uint32 {
	switch {
	case r == 0:
		return 0
	case r <= 1:
		return 1
	case r <= 3:
		return 2
	case r <= 7:
		return 3
	case r <= 15:
		return 4
	default:
		return 8
	}
}

func fpPlaneHeader(words []uint32) uint32 {
	allZero := true
	for _, w := range words {
		if w != 0 {
			allZero = false
			break
		}
	}
	if allZero {
		return 0
	}
	bMin, bMax := uint32(255), uint32(0)
	fMin, fMax := uint32(255), uint32(0)
	for _, w := range words {
		e0 := (w >> 7) & 0xff
		e1 := (w >> 23) & 0xff
		if e0 < bMin {
			bMin = e0
		}
		if e1 < bMin {
			bMin = e1
		}
		if e0 > bMax {
			bMax = e0
		}
		if e1 > bMax {
			bMax = e1
		}
		if e1 < fMin {
			fMin = e1
		}
		if e1 > fMax {
			fMax = e1
		}
	}
	if eb := expBitsForRange(bMax - bMin); eb <= 4 {
		return 1 | (eb << 8) | (bMin << 16)
	}
	if eb := expBitsForRange(fMax - fMin); eb <= 4 {
		return 3 | (eb << 8) | (fMin << 16)
	}
	return 2
}

func fpPlaneBlockSize(hdr uint32) int {
	mode := hdr & 0xff
	eb := int((hdr >> 8) & 0xff)
	switch mode {
	case 0:
		return 0
	case 1:
		return (8 + eb) * 16
	case 3:
		return (24 + eb) * 8
	default:
		return 256
	}
}

func appendBallot(dst []byte, m uint64) []byte {
	var b [8]byte
	le.PutUint32(b[0:], uint32(m))
	le.PutUint32(b[4:], uint32(m>>32))
	return append(dst, b[:]...)
}

func compressFPShuffleSubChunk(src []byte) []byte {
	const headerBytes = 64 * 4
	headers := make([]byte, headerBytes)
	payload := make([]byte, 0, SubChunkSize)
	var words [64]uint32
	for step := 0; step < 64; step++ {
		for lane := 0; lane < 64; lane++ {
			words[lane] = le.Uint32(src[step*256+lane*4:])
		}
		hdr := fpPlaneHeader(words[:])
		le.PutUint32(headers[step*4:], hdr)
		mode := hdr & 0xff
		eb := (hdr >> 8) & 0xff
		minE := (hdr >> 16) & 0xff
		switch mode {
		case 0:
		case 1:
			var s0, s1 uint64
			for lane, w := range words {
				if ((w >> 15) & 1) != 0 {
					s0 |= 1 << uint(lane)
				}
				if ((w >> 31) & 1) != 0 {
					s1 |= 1 << uint(lane)
				}
			}
			payload = appendBallot(payload, s0)
			payload = appendBallot(payload, s1)
			for k := uint32(0); k < eb; k++ {
				var e0, e1 uint64
				for lane, w := range words {
					de0 := ((w >> 7) & 0xff) - minE
					de1 := ((w >> 23) & 0xff) - minE
					if ((de0 >> k) & 1) != 0 {
						e0 |= 1 << uint(lane)
					}
					if ((de1 >> k) & 1) != 0 {
						e1 |= 1 << uint(lane)
					}
				}
				payload = appendBallot(payload, e0)
				payload = appendBallot(payload, e1)
			}
			for k := uint32(0); k < 7; k++ {
				var m0, m1 uint64
				for lane, w := range words {
					if (((w & 0x7f) >> k) & 1) != 0 {
						m0 |= 1 << uint(lane)
					}
					if ((((w >> 16) & 0x7f) >> k) & 1) != 0 {
						m1 |= 1 << uint(lane)
					}
				}
				payload = appendBallot(payload, m0)
				payload = appendBallot(payload, m1)
			}
		case 3:
			var s uint64
			for lane, w := range words {
				if (w >> 31) != 0 {
					s |= 1 << uint(lane)
				}
			}
			payload = appendBallot(payload, s)
			for k := uint32(0); k < eb; k++ {
				var e uint64
				for lane, w := range words {
					de := ((w >> 23) & 0xff) - minE
					if ((de >> k) & 1) != 0 {
						e |= 1 << uint(lane)
					}
				}
				payload = appendBallot(payload, e)
			}
			for k := uint32(0); k < 23; k++ {
				var m uint64
				for lane, w := range words {
					if (((w & 0x7fffff) >> k) & 1) != 0 {
						m |= 1 << uint(lane)
					}
				}
				payload = appendBallot(payload, m)
			}
		default:
			payload = append(payload, src[step*256:(step+1)*256]...)
		}
	}
	out := make([]byte, 0, len(headers)+len(payload))
	out = append(out, headers...)
	out = append(out, payload...)
	return out
}

func decompressFPShuffleSubChunk(r *reader, out []byte) error {
	hdrBytes, err := r.take(64 * 4)
	if err != nil {
		return err
	}
	for step := 0; step < 64; step++ {
		hdr := le.Uint32(hdrBytes[step*4:])
		mode := hdr & 0xff
		eb := (hdr >> 8) & 0xff
		minE := (hdr >> 16) & 0xff
		if (mode == 1 || mode == 3) && eb > 4 {
			return fmt.Errorf("invalid fp-plane ebits %d", eb)
		}
		if mode > 3 {
			return fmt.Errorf("invalid fp-plane mode %d", mode)
		}
		pay, err := r.take(fpPlaneBlockSize(hdr))
		if err != nil {
			return err
		}
		switch mode {
		case 0:
			dst := out[step*256 : (step+1)*256]
			for i := range dst {
				dst[i] = 0
			}
		case 1:
			s0 := le.Uint64(pay[0:])
			s1 := le.Uint64(pay[8:])
			for lane := 0; lane < 64; lane++ {
				bit := uint(lane)
				var de0, de1 uint32
				off := 16
				for k := uint32(0); k < eb; k++ {
					de0 |= uint32((le.Uint64(pay[off:])>>bit)&1) << k
					de1 |= uint32((le.Uint64(pay[off+8:])>>bit)&1) << k
					off += 16
				}
				var m0, m1 uint32
				for k := uint32(0); k < 7; k++ {
					m0 |= uint32((le.Uint64(pay[off:])>>bit)&1) << k
					m1 |= uint32((le.Uint64(pay[off+8:])>>bit)&1) << k
					off += 16
				}
				b0 := (uint32((s0>>bit)&1) << 15) | ((minE + de0) << 7) | m0
				b1 := (uint32((s1>>bit)&1) << 15) | ((minE + de1) << 7) | m1
				le.PutUint32(out[step*256+lane*4:], b0|(b1<<16))
			}
		case 3:
			s := le.Uint64(pay[0:])
			for lane := 0; lane < 64; lane++ {
				bit := uint(lane)
				var de uint32
				off := 8
				for k := uint32(0); k < eb; k++ {
					de |= uint32((le.Uint64(pay[off:])>>bit)&1) << k
					off += 8
				}
				var m uint32
				for k := uint32(0); k < 23; k++ {
					m |= uint32((le.Uint64(pay[off:])>>bit)&1) << k
					off += 8
				}
				w := (uint32((s>>bit)&1) << 31) | ((minE + de) << 23) | m
				le.PutUint32(out[step*256+lane*4:], w)
			}
		case 2:
			copy(out[step*256:(step+1)*256], pay)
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
