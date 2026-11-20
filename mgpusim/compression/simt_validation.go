package compression

import (
	"fmt"
	"strings"
)

// ValidateSIMTCoverage checks actual admitted source/output accesses for every
// wave owner. The coalescer hook separately checks four 64-byte requests per
// fully active 256-byte access, and checks GLC/SLC on every vector transaction.
func ValidateSIMTCoverage(stats []SIMTWaveStats) error {
	for _, s := range stats {
		if strings.HasSuffix(s.Kernel, "_compress") {
			dense := 63
			if s.Kernel == "gdeflate_dynamic_compress" {
				dense = 126
			}
			if s.Dense256Reads != dense || s.SampleLines != 1 || s.ContinuationLines != 3 {
				return fmt.Errorf("source coverage %s wave%d: dense%d sample%d continuation%d", s.Kernel, s.Wave, s.Dense256Reads, s.SampleLines, s.ContinuationLines)
			}
		} else if strings.HasSuffix(s.Kernel, "_decompress") {
			if s.Dense256Writes != 64 {
				return fmt.Errorf("output coverage %s wave%d: %d iterations", s.Kernel, s.Wave, s.Dense256Writes)
			}
		}
	}
	return nil
}
