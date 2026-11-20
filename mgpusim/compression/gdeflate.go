package compression

import (
	"fmt"
	"math/bits"
)

// Genuine raw GDeflate pages, not DEFLATE or the DirectStorage tile container.
// Histogram-selected two-tier Huffman encoder; stored/fixed/dynamic decoder.
const GDeflateRawFormat = "gdeflate-raw-page-v1"
const GDeflateFixedFormat = "gdeflate-raw-fixed-minimatch-v1"
const GDeflateDynamicFormat = "gdeflate-raw-two-tier-minimatch-v1"

type gfWriter struct {
	buf                                 [32]uint64
	used, free, slot, nextSlot, pending [32]int
	out                                 []byte
	codes                               [286]uint32
	widths                              [286]int
}

func newGFWriter() *gfWriter {
	w := &gfWriter{out: make([]byte, 128)}
	for i := 0; i < 32; i++ {
		w.free[i] = 32
		w.slot[i] = i * 4
		w.nextSlot[i] = -1
	}
	for i := 0; i < 286; i++ {
		w.codes[i], w.widths[i] = gfFixed(i)
	}
	return w
}
func (w *gfWriter) header(src []byte, dynamic bool) {
	if !dynamic {
		w.put(0, 3, 3)
		return
	}
	var frequency [256]int
	for _, v := range src {
		frequency[v]++
	}
	a, b := -1, -1
	for i := 0; i < 256; i++ {
		if a < 0 || frequency[i] > frequency[a] {
			b = a
			a = i
		} else if b < 0 || frequency[i] > frequency[b] {
			b = i
		}
	}
	if a > b {
		a, b = b, a
	}
	var lengths [318]int
	for i := 0; i < 286; i++ {
		var code, n int
		if i == a || i == b {
			n = 2
			if i == b {
				code = 1
			}
		} else {
			rank := i
			if i > a {
				rank--
			}
			if i > b {
				rank--
			}
			if rank < 228 {
				n = 9
				code = 256 + rank
			} else {
				n = 10
				code = 968 + rank - 228
			}
		}
		lengths[i] = n
		w.codes[i] = gfReverse(uint32(code), n)
		w.widths[i] = n
	}
	for i := 286; i < 318; i++ {
		lengths[i] = 5
	}
	w.put(0, 5, 3)
	w.put(0, 29|(31<<5)|(15<<10), 14)
	for i := 0; i < 19; i++ {
		value := uint32(4)
		if i < 3 {
			value = 0
		}
		w.put(i, value, 3)
	}
	for i, n := range lengths {
		w.put(i&31, gfReverse(uint32(n), 4), 4)
	}
}
func (w *gfWriter) symbol(lane, symbol int) { w.put(lane, w.codes[symbol], w.widths[symbol]) }

func (w *gfWriter) put(lane int, value uint32, n int) {
	w.buf[lane] |= uint64(value) << w.used[lane]
	w.used[lane] += n
	w.free[lane] -= n
	if w.used[lane] >= 32 {
		le.PutUint32(w.out[w.slot[lane]:], uint32(w.buf[lane]))
		w.buf[lane] >>= 32
		w.used[lane] -= 32
		w.slot[lane] = w.nextSlot[lane]
		w.nextSlot[lane] = -1
	}
	if w.free[lane] < 32 && w.nextSlot[lane] < 0 {
		w.nextSlot[lane] = len(w.out)
		w.out = append(w.out, 0, 0, 0, 0)
		w.free[lane] += 32
	}
}
func gfReverse(x uint32, n int) uint32 { return bits.Reverse32(x) >> (32 - n) }
func gfFixed(symbol int) (uint32, int) {
	switch {
	case symbol < 144:
		return gfReverse(uint32(48+symbol), 8), 8
	case symbol < 256:
		return gfReverse(uint32(400+symbol-144), 9), 9
	case symbol < 280:
		return gfReverse(uint32(symbol-256), 7), 7
	default:
		return gfReverse(uint32(192+symbol-280), 8), 8
	}
}
func gfLength(symbol int) (base, extra int) {
	slot := symbol - 257
	if slot < 8 {
		return slot + 3, 0
	}
	if slot == 28 {
		return 3, 16
	}
	n := slot/4 - 1
	return (1 << (n + 2)) + 3 + ((slot & 3) << n), n
}
func gfDistance(symbol int) (base, extra int) {
	if symbol < 4 {
		return symbol + 1, 0
	}
	n := symbol/2 - 1
	return ((2 + (symbol & 1)) << n) + 1, n
}
func (w *gfWriter) distance(lane int) {
	d := w.pending[lane]
	code := 0
	for code < 31 {
		base, _ := gfDistance(code + 1)
		if base > d {
			break
		}
		code++
	}
	base, extra := gfDistance(code)
	w.put(lane, gfReverse(uint32(code), 5), 5)
	w.put(lane, uint32(d-base), extra)
	w.pending[lane] = 0
}

// CompressGDeflateRaw encodes at most one 64-KiB page with a complete,
// histogram-selected two-tier dynamic Huffman tree and greedy LZ77 matches.
func CompressGDeflateRaw(src []byte) ([]byte, error) { return compressGDeflateRaw(src, true) }
func compressGDeflateRaw(src []byte, dynamic bool) ([]byte, error) {
	if len(src) > PageSize {
		return nil, fmt.Errorf("GDeflate page exceeds 64 KiB")
	}
	w := newGFWriter()
	w.header(src, dynamic)
	var dictionary [1024]int
	p, lane := 0, 0
	for p < len(src) {
		if w.pending[lane] != 0 {
			w.distance(lane)
		} else {
			length, reference := 0, 0
			if p+4 <= len(src) {
				h := (le.Uint32(src[p:]) * 2654435761) >> 22
				q := dictionary[h] - 1
				dictionary[h] = p + 1
				if q >= 0 && le.Uint32(src[q:]) == le.Uint32(src[p:]) {
					reference = q
					length = 4
					for p+length < len(src) && src[q+length] == src[p+length] {
						length++
					}
				}
			}
			if length >= 4 {
				code := 257
				if length >= 258 {
					code = 285
				} else {
					for code < 284 {
						base, _ := gfLength(code + 1)
						if base > length {
							break
						}
						code++
					}
				}
				w.symbol(lane, code)
				base, extra := gfLength(code)
				w.put(lane, uint32(length-base), extra)
				w.pending[lane] = p - reference
				p += length
			} else {
				w.symbol(lane, int(src[p]))
				p++
			}
		}
		lane = (lane + 1) & 31
	}
	for w.pending[lane] != 0 {
		w.distance(lane)
		lane = (lane + 1) & 31
	}
	w.symbol(lane, 256)
	for j := 0; j < 32; j++ {
		if w.pending[lane] != 0 {
			w.distance(lane)
		}
		lane = (lane + 1) & 31
	}
	for i := 0; i < 32; i++ {
		le.PutUint32(w.out[w.slot[i]:], uint32(w.buf[i]))
	}
	return w.out, nil
}

type gfReader struct {
	buf   [32]uint64
	valid [32]int
	next  int
	data  []byte
	err   error
}

func newGFReader(data []byte) (*gfReader, error) {
	if len(data) < 128 || len(data)&3 != 0 || len(data) > 2*PageSize {
		return nil, fmt.Errorf("invalid raw GDeflate length")
	}
	r := &gfReader{data: data, next: 128}
	for i := 0; i < 32; i++ {
		r.buf[i] = uint64(le.Uint32(data[i*4:]))
		r.valid[i] = 32
	}
	return r, nil
}
func (r *gfReader) get(lane, n int) uint32 {
	if r.err != nil {
		return 0
	}
	if n < 0 || n > 32 || n > r.valid[lane] {
		r.err = fmt.Errorf("GDeflate bit underflow")
		return 0
	}
	v := uint32(r.buf[lane] & ((uint64(1) << n) - 1))
	r.buf[lane] >>= n
	r.valid[lane] -= n
	return v
}
func (r *gfReader) refill(lane int) {
	if r.err != nil || r.valid[lane] >= 32 {
		return
	}
	if r.next+4 > len(r.data) {
		r.err = fmt.Errorf("truncated GDeflate packet")
		return
	}
	r.buf[lane] |= uint64(le.Uint32(r.data[r.next:])) << r.valid[lane]
	r.next += 4
	r.valid[lane] += 32
}

type gfHuffman struct {
	counts, first, offset [16]int
	symbols               []int
}

func gfMakeHuffman(lengths []int) (gfHuffman, error) {
	var h gfHuffman
	for _, n := range lengths {
		if n < 0 || n > 15 {
			return h, fmt.Errorf("invalid Huffman length")
		}
		if n > 0 {
			h.counts[n]++
		}
	}
	code := 0
	for n := 1; n <= 15; n++ {
		code = (code + h.counts[n-1]) << 1
		if code+h.counts[n] > 1<<n {
			return h, fmt.Errorf("oversubscribed Huffman tree")
		}
		h.first[n] = code
		h.offset[n] = len(h.symbols)
		for symbol, k := range lengths {
			if k == n {
				h.symbols = append(h.symbols, symbol)
			}
		}
	}
	return h, nil
}
func (r *gfReader) symbol(lane int, h *gfHuffman) int {
	code := 0
	for n := 1; n <= 15 && r.err == nil; n++ {
		code = (code << 1) | int(r.get(lane, 1))
		if i := code - h.first[n]; i >= 0 && i < h.counts[n] {
			return h.symbols[h.offset[n]+i]
		}
	}
	if r.err == nil {
		r.err = fmt.Errorf("invalid Huffman symbol")
	}
	return 0
}

// DecompressGDeflateRaw validates a bounded page against its exact original
// length. GDeflate code 285 has base 3 and 16 extra bits, unlike DEFLATE.
func DecompressGDeflateRaw(data []byte, size int) ([]byte, error) {
	if size < 0 || size > PageSize {
		return nil, fmt.Errorf("invalid GDeflate output size")
	}
	r, err := newGFReader(data)
	if err != nil {
		return nil, err
	}
	out := make([]byte, size)
	pos := 0
	var pendingLength, pendingPos [32]int
	copyMatch := func(lane int, h *gfHuffman) {
		code := r.symbol(lane, h)
		if r.err != nil {
			return
		}
		if code > 31 {
			r.err = fmt.Errorf("invalid GDeflate distance code")
			return
		}
		base, extra := gfDistance(code)
		distance := base + int(r.get(lane, extra))
		p, n := pendingPos[lane], pendingLength[lane]
		if r.err != nil {
			return
		}
		if distance <= 0 || distance > p || p+n > size {
			r.err = fmt.Errorf("GDeflate back-reference out of bounds")
			return
		}
		for j := 0; j < n; j++ {
			out[p+j] = out[p+j-distance]
		}
		pendingLength[lane] = 0
	}
	final := false
	for !final && r.err == nil {
		final = r.get(0, 1) != 0
		kind := r.get(0, 2)
		r.refill(0)
		lane := 0
		var lit, dist gfHuffman
		if kind == 0 {
			n := int(r.get(0, 16))
			if n > size-pos {
				return nil, fmt.Errorf("stored GDeflate block exceeds output")
			}
			for j := 0; j < n && r.err == nil; j++ {
				out[pos] = byte(r.get(lane, 8))
				pos++
				r.refill(lane)
				lane = (lane + 1) & 31
			}
		} else if kind == 1 || kind == 2 {
			nl, nd := 288, 32
			lengths := make([]int, 320)
			if kind == 1 {
				for i := 0; i < 288; i++ {
					switch {
					case i < 144:
						lengths[i] = 8
					case i < 256:
						lengths[i] = 9
					case i < 280:
						lengths[i] = 7
					default:
						lengths[i] = 8
					}
				}
				for i := 288; i < 320; i++ {
					lengths[i] = 5
				}
			} else {
				nl = 257 + int(r.get(0, 5))
				nd = 1 + int(r.get(0, 5))
				np := 4 + int(r.get(0, 4))
				r.refill(0)
				order := [19]int{16, 17, 18, 0, 8, 7, 9, 6, 10, 5, 11, 4, 12, 3, 13, 2, 14, 1, 15}
				preLengths := make([]int, 19)
				for i := 0; i < np; i++ {
					preLengths[order[i]] = int(r.get(i, 3))
					r.refill(i)
				}
				pre, e := gfMakeHuffman(preLengths)
				if e != nil {
					return nil, e
				}
				for i := 0; i < nl+nd && r.err == nil; {
					symbol := r.symbol(lane, &pre)
					value, repeat := symbol, 1
					switch symbol {
					case 16:
						if i == 0 {
							return nil, fmt.Errorf("Huffman repeat without predecessor")
						}
						value = lengths[i-1]
						repeat = 3 + int(r.get(lane, 2))
					case 17:
						value = 0
						repeat = 3 + int(r.get(lane, 3))
					case 18:
						value = 0
						repeat = 11 + int(r.get(lane, 7))
					}
					if repeat > nl+nd-i {
						return nil, fmt.Errorf("Huffman repeat exceeds alphabet")
					}
					for j := 0; j < repeat; j++ {
						lengths[i] = value
						i++
					}
					r.refill(lane)
					lane = (lane + 1) & 31
				}
			}
			if r.err != nil {
				break
			}
			if lengths[256] == 0 {
				return nil, fmt.Errorf("missing Huffman end marker")
			}
			lit, err = gfMakeHuffman(lengths[:nl])
			if err != nil {
				return nil, err
			}
			dist, err = gfMakeHuffman(lengths[nl : nl+nd])
			if err != nil {
				return nil, err
			}
			lane = 0
			for r.err == nil {
				if pendingLength[lane] != 0 {
					copyMatch(lane, &dist)
				} else {
					symbol := r.symbol(lane, &lit)
					if r.err != nil {
						break
					}
					if symbol == 256 {
						break
					}
					if symbol < 256 {
						if pos >= size {
							return nil, fmt.Errorf("GDeflate literal exceeds output")
						}
						out[pos] = byte(symbol)
						pos++
					} else {
						if symbol > 285 {
							return nil, fmt.Errorf("invalid GDeflate length code")
						}
						base, extra := gfLength(symbol)
						n := base + int(r.get(lane, extra))
						if n > size-pos {
							return nil, fmt.Errorf("GDeflate match exceeds output")
						}
						pendingLength[lane], pendingPos[lane] = n, pos
						pos += n
					}
				}
				r.refill(lane)
				lane = (lane + 1) & 31
			}
		} else {
			return nil, fmt.Errorf("reserved GDeflate block type")
		}
		for j := 0; j < 32 && r.err == nil; j++ {
			if pendingLength[lane] != 0 {
				copyMatch(lane, &dist)
			}
			r.refill(lane)
			lane = (lane + 1) & 31
		}
	}
	if r.err != nil {
		return nil, r.err
	}
	if pos != size || r.next != len(data) {
		return nil, fmt.Errorf("GDeflate output/packet mismatch: produced=%d expected=%d consumed=%d encoded=%d", pos, size, r.next, len(data))
	}
	return out, nil
}
func compressGDeflate(src []byte) ([]byte, error) { return CompressGDeflateRaw(src) }
func decompressGDeflate(src []byte, size int) ([]byte, error) {
	return DecompressGDeflateRaw(src, size)
}
