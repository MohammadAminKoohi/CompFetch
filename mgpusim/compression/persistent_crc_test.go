package compression

import (
	"hash/crc32"
	"testing"
)

// Check the strided-lane CRC identity independently of GPU table lookups.
func TestStridedLaneCRCIdentity(t *testing.T) {
	advance := func(crc uint32, n int) uint32 {
		for bit := 0; bit < n*8; bit++ {
			if crc&1 != 0 {
				crc = (crc >> 1) ^ 0xedb88320
			} else {
				crc >>= 1
			}
		}
		return crc
	}
	profiles, err := SyntheticProfiles()
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range profiles {
		for start := 0; start < PageSize; start += SubChunkSize {
			src := profile.Page[start : start+SubChunkSize]
			var lanes [64]uint32
			for step := 0; step < 64; step++ {
				for lane := 0; lane < 64; lane++ {
					at := step*256 + lane*4
					lanes[lane] = advance(lanes[lane], 256) ^ crc32.ChecksumIEEE(src[at:at+4])
				}
			}
			for stride := 1; stride < 64; stride *= 2 {
				for lane := 0; lane < 64; lane += stride * 2 {
					lanes[lane] = advance(lanes[lane], stride*4) ^ lanes[lane+stride]
				}
			}
			if lanes[0] != crc32.ChecksumIEEE(src) {
				t.Fatalf("%s subchunk%d CRC mismatch", profile.Name, start/SubChunkSize)
			}
		}
	}
}
