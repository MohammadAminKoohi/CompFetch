package compression

import "fmt"

// LZ4 raw blocks, with a 1024-entry int32 hash table (exactly 4 KiB LDS).
// The last five bytes remain literals and the last match starts >=12 bytes
// before the end, satisfying the raw LZ4 block format's termination rules.
func compressLZ4(src []byte) []byte {
	var table [1024]int32
	for i := range table {
		table[i] = -1
	}
	out := make([]byte, 0, len(src))
	anchor, pos := 0, 0
	for pos <= len(src)-12 {
		h := (le.Uint32(src[pos:]) * 2654435761) >> 22
		ref := int(table[h])
		table[h] = int32(pos)
		if ref < 0 || pos-ref > 65535 || le.Uint32(src[ref:]) != le.Uint32(src[pos:]) {
			pos++
			continue
		}
		length := 4
		for pos+length < len(src)-5 && src[ref+length] == src[pos+length] {
			length++
		}
		lit, match := pos-anchor, length-4
		out = append(out, byte(minInt(lit, 15)<<4|minInt(match, 15)))
		if lit >= 15 {
			out = appendLength(out, lit-15)
		}
		out = append(out, src[anchor:pos]...)
		out = le.AppendUint16(out, uint16(pos-ref))
		if match >= 15 {
			out = appendLength(out, match-15)
		}
		end := pos + length
		for p := pos + 1; p < end && p <= len(src)-4; p++ {
			table[(le.Uint32(src[p:])*2654435761)>>22] = int32(p)
		}
		pos, anchor = end, end
	}
	lit := len(src) - anchor
	out = append(out, byte(minInt(lit, 15)<<4))
	if lit >= 15 {
		out = appendLength(out, lit-15)
	}
	out = append(out, src[anchor:]...)
	return out
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func appendLength(dst []byte, n int) []byte {
	for n >= 255 {
		dst = append(dst, 255)
		n -= 255
	}
	return append(dst, byte(n))
}

func decompressLZ4(src []byte, size int) ([]byte, error) {
	r := reader{data: src}
	out := make([]byte, 0, size)
	terminal := false
	length := func(base int) (int, error) {
		if base != 15 {
			return base, nil
		}
		for {
			b, err := r.take(1)
			if err != nil {
				return 0, err
			}
			base += int(b[0])
			if base > size {
				return 0, fmt.Errorf("LZ4 length overflow")
			}
			if b[0] != 255 {
				return base, nil
			}
		}
	}
	for r.pos < len(src) {
		b, err := r.take(1)
		if err != nil {
			return nil, err
		}
		token := b[0]
		n, err := length(int(token >> 4))
		if err != nil {
			return nil, err
		}
		if n > size-len(out) {
			return nil, fmt.Errorf("LZ4 literal overflow")
		}
		b, err = r.take(n)
		if err != nil {
			return nil, err
		}
		out = append(out, b...)
		if r.pos == len(src) {
			if token&15 != 0 {
				return nil, fmt.Errorf("invalid LZ4 terminal token")
			}
			terminal = true
			break
		}
		b, err = r.take(2)
		if err != nil {
			return nil, err
		}
		offset := int(le.Uint16(b))
		if offset == 0 || offset > len(out) {
			return nil, fmt.Errorf("invalid LZ4 offset")
		}
		n, err = length(int(token & 15))
		if err != nil {
			return nil, err
		}
		n += 4
		if n > size-len(out) {
			return nil, fmt.Errorf("LZ4 match overflow")
		}
		for i := 0; i < n; i++ {
			out = append(out, out[len(out)-offset])
		}
	}
	if !terminal {
		return nil, fmt.Errorf("missing LZ4 terminal literal sequence")
	}
	if len(out) != size {
		return nil, fmt.Errorf("LZ4 decoded length %d, want %d", len(out), size)
	}
	return out, r.done()
}
