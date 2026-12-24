package estimator

// 2-bit PTE/PDE Compressibility Hint encoding (locked across PMC, Estimator, and PPC):
//
//	0b00 (0): Untested         - no compressibility observation yet
//	0b01 (1): Incompressible   - bypass SDMA compressor (0 ns), prefer RDMA
//	0b10 (2): Moderate         - 20%-60% flit reduction (1.25x-2.5x)
//	0b11 (3): High             - >=60% flit reduction (>=2.5x)
const (
	CompressHintUntested       uint8 = 0
	CompressHintIncompressible uint8 = 1
	CompressHintModerate       uint8 = 2
	CompressHintHigh           uint8 = 3
)

type pteHintKey struct {
	PID uint64
	VPN uint64
}

type pdeHintKey struct {
	PID       uint64
	RegionVPN uint64 // 64 KiB aligned AMD GCN3/Vega PTE fragment (VPN >> 4, 16 pages)
}

// CompressibilityStats tracks causal 2-bit PTE/PDE feedback activity.
type CompressibilityStats struct {
	Updates             uint64
	PTEHits             uint64
	PDEPriorHits        uint64
	UntestedLookups     uint64
	HighUpdates         uint64
	ModerateUpdates     uint64
	IncompressibleUpdates uint64
}

// RecordPageCompressibilityHint records a causal 2-bit compressibility hint
// observed by the inline SDMA filter (on migration or passive RDMA egress tap).
// Updates both the 4 KiB PTE 2-bit field and the enclosing 64 KiB fragment (VPN >> 4) 2-bit prior.
func (e *Estimator) RecordPageCompressibilityHint(pid, vpn uint64, hint uint8) {
	if pid == 0 || hint > CompressHintHigh {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.pteHints == nil {
		e.pteHints = map[pteHintKey]uint8{}
		e.pdeHints = map[pdeHintKey]uint8{}
	}
	e.pteHints[pteHintKey{PID: pid, VPN: vpn}] = hint
	if hint != CompressHintUntested {
		// Update the 64 KiB PTE-fragment prior causally from observed page transfers.
		e.pdeHints[pdeHintKey{PID: pid, RegionVPN: vpn >> 4}] = hint
	}
	e.compStats.Updates++
	switch hint {
	case CompressHintHigh:
		e.compStats.HighUpdates++
	case CompressHintModerate:
		e.compStats.ModerateUpdates++
	case CompressHintIncompressible:
		e.compStats.IncompressibleUpdates++
	}
}

// PageCompressibilityHint returns the causal 2-bit PTE compressibility hint for
// (pid, vpn), falling back to the 2-bit 64 KiB fragment (VPN >> 4) prior when the PTE is still 00.
func (e *Estimator) PageCompressibilityHint(pid, vpn uint64) uint8 {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.pteHints != nil {
		if h, ok := e.pteHints[pteHintKey{PID: pid, VPN: vpn}]; ok && h != CompressHintUntested {
			e.compStats.PTEHits++
			return h
		}
		if h, ok := e.pdeHints[pdeHintKey{PID: pid, RegionVPN: vpn >> 4}]; ok && h != CompressHintUntested {
			e.compStats.PDEPriorHits++
			return h
		}
	}
	e.compStats.UntestedLookups++
	return CompressHintUntested
}

// CompressibilitySnapshot returns a copy of the causal 2-bit PTE/PDE feedback stats.
func (e *Estimator) CompressibilitySnapshot() CompressibilityStats {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.compStats
}
