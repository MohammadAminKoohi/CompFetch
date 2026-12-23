// Literature Provenance (Block-Level Lossless Codecs — Zero-Mask & BDI):
//   - BDI (Pekhimenko et al., PACT '12): Base-Delta-Immediate compression (base + signed deltas).
//     Ref: docs/references/2012_PACT_BDI_Pekhimenko.pdf
package compression

import (
	"encoding/binary"
	"fmt"
	"math/bits"
)

var le = binary.LittleEndian

type reader struct {
	data []byte
	pos  int
}

func (r *reader) take(n int) ([]byte, error) {
	if n < 0 || n > len(r.data)-r.pos {
		return nil, fmt.Errorf("truncated codec stream at %d", r.pos)
	}
	b := r.data[r.pos : r.pos+n]
	r.pos += n
	return b, nil
}
func (r *reader) done() error {
	if r.pos != len(r.data) {
		return fmt.Errorf("trailing codec bytes: %d", len(r.data)-r.pos)
	}
	return nil
}
func put32(dst []byte, v uint32) []byte { return le.AppendUint32(dst, v) }
func put64(dst []byte, v uint64) []byte { return le.AppendUint64(dst, v) }

func compressZero(src []byte) []byte {
	out := make([]byte, 0, len(src))
	for start := 0; start < len(src); start += 256 {
		var mask uint64
		for lane := 0; lane < 64; lane++ {
			if le.Uint32(src[start+4*lane:]) != 0 {
				mask |= 1 << lane
			}
		}
		out = put64(out, mask)
		for lane := 0; lane < 64; lane++ {
			if mask&(1<<lane) != 0 {
				out = append(out, src[start+4*lane:start+4*lane+4]...)
			}
		}
	}
	return out
}

func decompressZero(src []byte, size int) ([]byte, error) {
	r := reader{data: src}
	out := make([]byte, size)
	for start := 0; start < size; start += 256 {
		b, err := r.take(8)
		if err != nil {
			return nil, err
		}
		mask := le.Uint64(b)
		for lane := 0; lane < 64; lane++ {
			if mask&(1<<lane) != 0 {
				b, err = r.take(4)
				if err != nil {
					return nil, err
				}
				copy(out[start+4*lane:], b)
			}
		}
	}
	return out, r.done()
}

// BDI block: mode/width byte, base u32, 64-bit explicit-value mask, packed
// signed deltas. Mode bit 7 selects implicit base rather than implicit zero.
// This single mask can elide either zero or repeated-base words unambiguously.
func compressBDI(src []byte) []byte {
	out := make([]byte, 0, len(src))
	for start := 0; start < len(src); start += 256 {
		var words [64]uint32
		var base uint32
		for i := range words {
			words[i] = le.Uint32(src[start+4*i:])
			if base == 0 && words[i] != 0 {
				base = words[i]
			}
		}
		bestLen := 1 << 30
		var bestMask uint64
		var bestWidth, bestMode byte
		for mode := byte(0); mode < 2; mode++ {
			implicit := uint32(0)
			if mode == 1 {
				implicit = base
			}
			width := byte(1)
			var mask uint64
			for i, v := range words {
				if v == implicit {
					continue
				}
				mask |= 1 << i
				d := int64(int32(v)) - int64(int32(base))
				if d < -32768 || d > 32767 {
					width = 4
				} else if (d < -128 || d > 127) && width < 2 {
					width = 2
				}
			}
			n := bits.OnesCount64(mask) * int(width)
			if n < bestLen {
				bestLen, bestMask, bestWidth, bestMode = n, mask, width, mode
			}
		}
		out = append(out, bestWidth|bestMode<<7)
		out = put32(out, base)
		out = put64(out, bestMask)
		for i, v := range words {
			if bestMask&(1<<i) != 0 {
				d := v - base
				switch bestWidth {
				case 1:
					out = append(out, byte(d))
				case 2:
					out = le.AppendUint16(out, uint16(d))
				case 4:
					out = put32(out, d)
				}
			}
		}
	}
	return out
}

func decompressBDI(src []byte, size int) ([]byte, error) {
	r := reader{data: src}
	out := make([]byte, size)
	for start := 0; start < size; start += 256 {
		b, err := r.take(13)
		if err != nil {
			return nil, err
		}
		mode, width := b[0]>>7, b[0]&0x7f
		if width != 1 && width != 2 && width != 4 {
			return nil, fmt.Errorf("invalid BDI width %d", width)
		}
		base, mask := le.Uint32(b[1:]), le.Uint64(b[5:])
		for lane := 0; lane < 64; lane++ {
			v := uint32(0)
			if mode == 1 {
				v = base
			}
			if mask&(1<<lane) != 0 {
				b, err = r.take(int(width))
				if err != nil {
					return nil, err
				}
				var d uint32
				switch width {
				case 1:
					d = uint32(int32(int8(b[0])))
				case 2:
					d = uint32(int32(int16(le.Uint16(b))))
				case 4:
					d = le.Uint32(b)
				}
				v = base + d
			}
			le.PutUint32(out[start+4*lane:], v)
		}
	}
	return out, r.done()
}

func planeRun(v uint32) (shift, run int, inverse bool, ok bool) {
	for _, inv := range []bool{false, true} {
		x := v
		if inv {
			x = ^x
		}
		if x == 0 {
			continue
		}
		s, n := bits.TrailingZeros32(x), bits.OnesCount32(x)
		if x>>s == uint32((uint64(1)<<n)-1) {
			return s, n, inv, true
		}
	}
	return 0, 0, false, false
}

// BPC rotates sign to plane 0, transposes 32 words, and differences planes
// 1..31 only. The sign plane never participates in the XOR chain. A zero mask
// elides zero planes; packed 2-bit tags encode the remaining planes as literals,
// byte/halfword repetition, or a single run of ones. Tags cost ceil(N/4) bytes.
func compressBPC(src []byte) []byte {
	out := make([]byte, 0, len(src))
	var previous [32]uint32
	for start := 0; start < len(src); start += 128 {
		if start%SubChunkSize == 0 {
			previous = [32]uint32{}
		}
		var planes [32]uint32
		for lane := 0; lane < 32; lane++ {
			v := bits.RotateLeft32(le.Uint32(src[start+4*lane:]), 1)
			for p := range planes {
				planes[p] |= ((v >> p) & 1) << lane
			}
		}
		for p := 1; p < 31; p++ {
			planes[p] ^= planes[p+1]
		}
		// Plane-wise inter-block prediction turns runs of identical planes
		// into zero planes. Sign is predicted only from the prior sign plane.
		for p, v := range planes {
			planes[p] ^= previous[p]
			previous[p] = v
		}
		var zero uint32
		for p, v := range planes {
			if v == 0 {
				zero |= 1 << p
			}
		}
		out = put32(out, zero)
		tagStart := len(out)
		out = append(out, make([]byte, (32-bits.OnesCount32(zero)+3)/4)...)
		tagIndex := 0
		for _, v := range planes {
			if v == 0 {
				continue
			}
			var tag byte
			shift, run, inverse, runOK := planeRun(v)
			switch {
			case v == uint32(byte(v))*0x01010101:
				tag = 1
			case v == uint32(uint16(v))*0x00010001:
				tag = 2
			case runOK:
				tag = 3
			}
			out[tagStart+tagIndex/4] |= tag << (2 * (tagIndex % 4))
			tagIndex++
			if v == uint32(byte(v))*0x01010101 {
				out = append(out, byte(v))
				continue
			}
			if v == uint32(uint16(v))*0x00010001 {
				out = append(out, byte(v), byte(v>>8))
				continue
			}
			if runOK {
				flag := byte(shift)
				if inverse {
					flag |= 128
				}
				out = append(out, flag, byte(run))
				continue
			}
			out = put32(out, v)
		}
	}
	return out
}

func decompressBPC(src []byte, size int) ([]byte, error) {
	r := reader{data: src}
	out := make([]byte, size)
	var previous [32]uint32
	for start := 0; start < size; start += 128 {
		if start%SubChunkSize == 0 {
			previous = [32]uint32{}
		}
		b, err := r.take(4)
		if err != nil {
			return nil, err
		}
		zero := le.Uint32(b)
		n := 32 - bits.OnesCount32(zero)
		tags, err := r.take((n + 3) / 4)
		if err != nil {
			return nil, err
		}
		if n%4 != 0 && tags[len(tags)-1]>>(2*(n%4)) != 0 {
			return nil, fmt.Errorf("nonzero BPC tag padding")
		}
		tagIndex := 0
		var planes [32]uint32
		for p := range planes {
			if zero&(1<<p) != 0 {
				continue
			}
			tag := (tags[tagIndex/4] >> (2 * (tagIndex % 4))) & 3
			tagIndex++
			switch tag {
			case 1:
				b, err = r.take(1)
				if err == nil {
					planes[p] = uint32(b[0]) * 0x01010101
				}
			case 2:
				b, err = r.take(2)
				if err == nil {
					planes[p] = uint32(le.Uint16(b)) * 0x00010001
				}
			case 3:
				b, err = r.take(2)
				if err == nil {
					if b[0]&0x60 != 0 || b[1] == 0 || int(b[0]&31)+int(b[1]) > 32 {
						return nil, fmt.Errorf("invalid BPC run")
					}
					planes[p] = uint32(((uint64(1) << b[1]) - 1) << (b[0] & 31))
					if b[0]&128 != 0 {
						planes[p] = ^planes[p]
					}
				}
			case 0:
				b, err = r.take(4)
				if err == nil {
					planes[p] = le.Uint32(b)
				}
			}
			if err != nil {
				return nil, err
			}
		}
		for p := range planes {
			planes[p] ^= previous[p]
			previous[p] = planes[p]
		}
		for p := 30; p >= 1; p-- {
			planes[p] ^= planes[p+1]
		}
		for lane := 0; lane < 32; lane++ {
			var v uint32
			for p := range planes {
				v |= ((planes[p] >> lane) & 1) << p
			}
			le.PutUint32(out[start+4*lane:], bits.RotateLeft32(v, -1))
		}
	}
	return out, r.done()
}
