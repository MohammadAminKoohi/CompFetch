// Literature Provenance (Local HBM Compressed Victim Pool & Elastic Reclamation):
//   - SMC (Nihaal, ICPP '24): selective memory compression for GPU VRAM oversubscription.
//     Ref: docs/references/2024_ICPP_SMC_Nihaal.pdf
//   - Base-Victim (Gaur, Alameldeen & Subramoney, ISCA '16): retaining evicted victims compressed locally.
//     Ref: docs/references/2016_ISCA_BaseVictimCompression_Gaur.pdf
//   - Buddy Compression (Choukse et al., ISCA '19): fixed-size extent packing (512 B extents).
//     Ref: docs/references/2019_ISCA_Buddy-Compression_Choukse.pdf
//   - LCP (Pekhimenko & Mutlu, MICRO '13): low-latency compressed page lookup metadata.
//     Ref: docs/references/2013_MICRO_LCP_Pekhimenko.pdf
package ppc

import (
	"sort"
)

// CompressedPageInfo describes a page currently residing in a GPU's Local HBM
// Compressed Victim Pool (requiring real local HBM unpack on subsequent access).
type CompressedPageInfo struct {
	Page            PageKey
	CompressedBytes int
	StoredExtents   uint64
}

// PoolGPUStats exposes per-GPU Equal-Total-VRAM accounting for verification.
type PoolGPUStats struct {
	GPU                  int
	BudgetExtents        uint64
	BudgetBytes          uint64
	ExtentBytes          uint64
	CompressedPages      uint64
	UncompressedPages    uint64
	VictimsCompacted     uint64
	ElasticUncompPages   uint64
	UsedDataExtents      uint64
	UsedMetaExtents      uint64
	UsedStagingExtents   uint64
	PeakDataExtents      uint64
	PeakMetaExtents      uint64
	PeakStagingExtents   uint64
	PeakTotalExtents     uint64
	PeakTotalBytes       uint64
	ReservedExtents      uint64
}

type poolPageEntry struct {
	Page            PageKey
	CompressedBytes int
	CompExtents     uint64 // 2..8 based on actual lossless compressed bytes
	StoredExtents   uint64 // 8 if uncompressed in active HBM, else CompExtents (<8) in compressed victim pool
}

type pendingPoolReservation struct {
	Page        PageKey
	ReservedExt uint64
}

type poolState struct {
	cfg                CompressedPoolConfig
	totalExtents       uint64
	usedDataExtents    uint64
	reservedExtents    uint64
	numCompressed      uint64
	entries            map[PageKey]*poolPageEntry
	pending            map[string]pendingPoolReservation
	uncompOrder        []PageKey
	victimsCompacted   uint64
	elasticUncompPages uint64
	peakDataExtents    uint64
	peakMetaExtents    uint64
	peakStagingExtents uint64
	peakTotalExtents   uint64
}

func normalizeCompressedPoolConfig(cfg CompressedPoolConfig) CompressedPoolConfig {
	if !cfg.Enabled {
		return cfg
	}
	if cfg.ExtentBytes == 0 {
		cfg.ExtentBytes = 512
	}
	if cfg.ExtentsPerFrame == 0 {
		cfg.ExtentsPerFrame = 4096 / cfg.ExtentBytes
		if cfg.ExtentsPerFrame == 0 {
			cfg.ExtentsPerFrame = 8
		}
	}
	if cfg.MinCompressedExtents == 0 {
		cfg.MinCompressedExtents = 2
	}
	if cfg.MinCompressedExtents > cfg.ExtentsPerFrame {
		cfg.MinCompressedExtents = cfg.ExtentsPerFrame
	}
	if cfg.StagingFrames == 0 {
		cfg.StagingFrames = 2
	}
	if cfg.MetadataBytesPerPage == 0 {
		cfg.MetadataBytesPerPage = 16
	}
	return cfg
}

func newPoolState(cfg CompressedPoolConfig, freePages uint64) *poolState {
	cfg = normalizeCompressedPoolConfig(cfg)
	return &poolState{
		cfg:          cfg,
		totalExtents: freePages * cfg.ExtentsPerFrame,
		entries:      make(map[PageKey]*poolPageEntry),
		pending:      make(map[string]pendingPoolReservation),
	}
}

func (p *poolState) metaExtents(nComp uint64) uint64 {
	if nComp == 0 {
		return 0 // Elastic Reclamation: 0 metadata extents when pool is empty
	}
	return (nComp*p.cfg.MetadataBytesPerPage + p.cfg.ExtentBytes - 1) / p.cfg.ExtentBytes
}

func (p *poolState) stagingExtents(nComp uint64) uint64 {
	if nComp == 0 {
		return 0 // Elastic Reclamation: 0 staging frames when pool is empty
	}
	return p.cfg.StagingFrames * p.cfg.ExtentsPerFrame
}

func (p *poolState) totalUsedExtents() uint64 {
	return p.usedDataExtents + p.metaExtents(p.numCompressed) + p.stagingExtents(p.numCompressed)
}

func (p *poolState) freeExtents() uint64 {
	used := p.totalUsedExtents() + p.reservedExtents
	if used >= p.totalExtents {
		return 0
	}
	return p.totalExtents - used
}

func (p *poolState) updatePeaks() {
	m := p.metaExtents(p.numCompressed)
	s := p.stagingExtents(p.numCompressed)
	tot := p.usedDataExtents + m + s
	if p.usedDataExtents > p.peakDataExtents {
		p.peakDataExtents = p.usedDataExtents
	}
	if m > p.peakMetaExtents {
		p.peakMetaExtents = m
	}
	if s > p.peakStagingExtents {
		p.peakStagingExtents = s
	}
	if tot > p.peakTotalExtents {
		p.peakTotalExtents = tot
	}
}

// CompressedExtentsForBytes computes the exact 512 B extent footprint for a
// page from its actual lossless compressed byte size (charging 16 B header).
func (p *poolState) extentsForBytes(compBytes int) uint64 {
	if compBytes <= 0 || compBytes >= 4096 {
		return p.cfg.ExtentsPerFrame
	}
	totalBytes := uint64(compBytes) + 16
	ext := (totalBytes + p.cfg.ExtentBytes - 1) / p.cfg.ExtentBytes
	if ext < p.cfg.MinCompressedExtents {
		ext = p.cfg.MinCompressedExtents
	}
	if ext > p.cfg.ExtentsPerFrame {
		ext = p.cfg.ExtentsPerFrame
	}
	return ext
}

// reserveExtentsForPage always reserves a worst-case full frame (ExtentsPerFrame)
// for an in-flight migration whose true compressed size is unknown until DMA
// completion, preventing mixed-compressibility fragments from overflowing the
// GPU's strict Equal-Total-VRAM budget.
func (p *poolState) reserveExtentsForPage(hint uint8, fragExt uint64) uint64 {
	return p.cfg.ExtentsPerFrame
}

// reserveExtentsForHint returns the conservative extent reservation based
// strictly on the 2-bit PTE compressibility hint.
func (p *poolState) reserveExtentsForHint(hint uint8) uint64 {
	switch hint {
	case HintHigh:
		// <= 40% flits -> <= 1640 B + 16 B -> <= 4 extents (2048 B)
		if 4 < p.cfg.ExtentsPerFrame {
			return 4
		}
		return p.cfg.ExtentsPerFrame
	case HintModerate:
		// <= 80% flits -> moderate compression -> ~5-6 extents
		if 5 < p.cfg.ExtentsPerFrame {
			return 5
		}
		return p.cfg.ExtentsPerFrame
	default:
		// HintUntested (00) or HintIncompressible (01) -> reserve full frame (8 extents)
		return p.cfg.ExtentsPerFrame
	}
}

// canAdmit reports whether the GPU's strict Equal-Total-VRAM budget can admit
// a migration requiring reserveExtents, either directly or by compacting
// compressible uncompressed resident victims into the Local HBM Victim Pool.
//
// Strict invariant: NEVER shrinks an already-pending proposal's reservation
// below pr.ReservedExt, so pending + usedData + meta + staging <= totalExtents
// holds unconditionally across arbitrary mixed-compressibility workloads.
func (p *poolState) canAdmit(reserveExtents uint64, hint uint8) bool {
	fullFrame := p.cfg.ExtentsPerFrame

	projReserved := uint64(0)
	for _, pr := range p.pending {
		projReserved += pr.ReservedExt
	}
	nPending := uint64(len(p.pending))

	// Fast path: fits directly without compacting any resident victim.
	fastMeta := uint64(0)
	if p.numCompressed > 0 {
		fastMeta = p.metaExtents(p.numCompressed + nPending + 1)
	}
	if p.usedDataExtents+projReserved+reserveExtents+fastMeta+p.stagingExtents(p.numCompressed) <= p.totalExtents {
		return true
	}

	// Simulate compacting compressible uncompressed victims (oldest first).
	simData := p.usedDataExtents
	simComp := p.numCompressed
	for _, k := range p.uncompOrder {
		e := p.entries[k]
		if e == nil || e.StoredExtents < fullFrame || e.CompExtents >= fullFrame {
			continue
		}
		simData -= (fullFrame - e.CompExtents)
		simComp++
		if simData+projReserved+reserveExtents+p.metaExtents(simComp+nPending+1)+p.stagingExtents(simComp) <= p.totalExtents {
			return true
		}
	}
	return false
}

// commitPage admits a migrated page into the GPU's HBM budget after real PMC
// completion, compacting compressible uncompressed victims if needed.
// Returns the list of victims compacted during this commit.
func (p *poolState) commitPage(page PageKey, compBytes int) (victims []CompressedPageInfo, elasticFallback bool) {
	// If already present (re-migration), remove old footprint first.
	p.removePage(page)

	actualExt := p.extentsForBytes(compBytes)
	fullFrame := p.cfg.ExtentsPerFrame

	// Phase 1: If a full uncompressed frame fits with room to spare (accounting for
	// pending reservations' compressed floor), keep it uncompressed (zero unpack!).
	if p.usedDataExtents+fullFrame+p.metaExtents(p.numCompressed)+p.stagingExtents(p.numCompressed)+p.reservedExtents <= p.totalExtents {
		entry := &poolPageEntry{
			Page:            page,
			CompressedBytes: compBytes,
			CompExtents:     actualExt,
			StoredExtents:   fullFrame,
		}
		p.entries[page] = entry
		p.usedDataExtents += fullFrame
		p.uncompOrder = append(p.uncompOrder, page)
		if actualExt == fullFrame {
			p.elasticUncompPages++
			elasticFallback = true
		}
		p.updatePeaks()
		return nil, elasticFallback
	}

	// Phase 2: Oversubscription pressure!
	// Compressible pages enter the Compressed Victim Pool at actualExt;
	// incompressible pages (actualExt == fullFrame) use Elastic Reclamation (full frame).
	storedExt := actualExt
	incComp := uint64(0)
	if storedExt < fullFrame {
		incComp = 1
	} else {
		p.elasticUncompPages++
		elasticFallback = true
	}

	// Compact oldest compressible uncompressed victims until the new page fits
	// strictly within totalExtents (data + metadata + staging <= totalExtents).
	for p.usedDataExtents+storedExt+p.metaExtents(p.numCompressed+incComp)+p.stagingExtents(p.numCompressed+incComp) > p.totalExtents {
		victim := p.popCompressibleVictim()
		if victim == nil {
			break
		}
		p.usedDataExtents -= (fullFrame - victim.CompExtents)
		victim.StoredExtents = victim.CompExtents
		p.numCompressed++
		p.victimsCompacted++
		victims = append(victims, CompressedPageInfo{
			Page:            victim.Page,
			CompressedBytes: victim.CompressedBytes,
			StoredExtents:   victim.StoredExtents,
		})
	}
	if p.numCompressed == 0 && storedExt < fullFrame && p.usedDataExtents+fullFrame <= p.totalExtents {
		// Avoid activating a 16-extent staging buffer when the pool is still empty
		// and a full uncompressed frame fits within totalExtents.
		storedExt = fullFrame
		incComp = 0
		p.elasticUncompPages++
		elasticFallback = true
	}

	entry := &poolPageEntry{
		Page:            page,
		CompressedBytes: compBytes,
		CompExtents:     actualExt,
		StoredExtents:   storedExt,
	}
	p.entries[page] = entry
	p.usedDataExtents += storedExt
	if storedExt < fullFrame {
		p.numCompressed++
	} else {
		p.uncompOrder = append(p.uncompOrder, page)
	}
	p.updatePeaks()
	return victims, elasticFallback
}

func (p *poolState) popCompressibleVictim() *poolPageEntry {
	for len(p.uncompOrder) > 0 {
		k := p.uncompOrder[0]
		p.uncompOrder = p.uncompOrder[1:]
		e := p.entries[k]
		if e == nil || e.StoredExtents < p.cfg.ExtentsPerFrame {
			continue
		}
		if e.CompExtents >= p.cfg.ExtentsPerFrame {
			// Incompressible page stays in uncompressed HBM via Elastic Reclamation.
			continue
		}
		return e
	}
	return nil
}

func (p *poolState) removePage(page PageKey) {
	e, ok := p.entries[page]
	if !ok {
		return
	}
	delete(p.entries, page)
	if p.usedDataExtents >= e.StoredExtents {
		p.usedDataExtents -= e.StoredExtents
	} else {
		p.usedDataExtents = 0
	}
	if e.StoredExtents < p.cfg.ExtentsPerFrame && p.numCompressed > 0 {
		p.numCompressed--
	}
}

func (p *poolState) compressedPages() []CompressedPageInfo {
	out := make([]CompressedPageInfo, 0, p.numCompressed)
	for _, e := range p.entries {
		if e.StoredExtents < p.cfg.ExtentsPerFrame {
			out = append(out, CompressedPageInfo{
				Page:            e.Page,
				CompressedBytes: e.CompressedBytes,
				StoredExtents:   e.StoredExtents,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Page.PID != out[j].Page.PID {
			return out[i].Page.PID < out[j].Page.PID
		}
		return out[i].Page.VPN < out[j].Page.VPN
	})
	return out
}

func (p *poolState) snapshot(gpu int) PoolGPUStats {
	var nUncomp uint64
	for _, e := range p.entries {
		if e.StoredExtents >= p.cfg.ExtentsPerFrame {
			nUncomp++
		}
	}
	return PoolGPUStats{
		GPU:                gpu,
		BudgetExtents:      p.totalExtents,
		BudgetBytes:        p.totalExtents * p.cfg.ExtentBytes,
		ExtentBytes:        p.cfg.ExtentBytes,
		CompressedPages:    p.numCompressed,
		UncompressedPages:  nUncomp,
		VictimsCompacted:   p.victimsCompacted,
		ElasticUncompPages: p.elasticUncompPages,
		UsedDataExtents:    p.usedDataExtents,
		UsedMetaExtents:    p.metaExtents(p.numCompressed),
		UsedStagingExtents: p.stagingExtents(p.numCompressed),
		PeakDataExtents:    p.peakDataExtents,
		PeakMetaExtents:    p.peakMetaExtents,
		PeakStagingExtents: p.peakStagingExtents,
		PeakTotalExtents:   p.peakTotalExtents,
		PeakTotalBytes:     p.peakTotalExtents * p.cfg.ExtentBytes,
		ReservedExtents:    p.reservedExtents,
	}
}

// SetVictimCompactionHook registers a callback fired whenever an uncompressed
// resident page is compacted into a GPU's Local HBM Compressed Victim Pool.
func (c *Coordinator) SetVictimCompactionHook(fn func(gpu int, page PageKey, compBytes int)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.onVictimCompacted = fn
}

// RecordFragmentExtents records the causal observed 512 B extent footprint
// (2..8) for a page's 64 KiB PTE fragment from real inline SDMA/RDMA probing.
// Uses a conservative max latch so a heterogeneous/mixed fragment never
// under-reserves an incompressible page below its true worst-case footprint.
func (c *Coordinator) RecordFragmentExtents(page PageKey, ext uint64) {
	if !c.validPage(page) || ext == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.regionExtents == nil {
		c.regionExtents = map[regionHintKey]uint64{}
	}
	rk := regionHintKey{PID: page.PID, RegionVPN: page.VPN >> 4}
	if ext > c.regionExtents[rk] {
		c.regionExtents[rk] = ext
	}
}

func (c *Coordinator) effectiveFragmentExtentsLocked(page PageKey) uint64 {
	if c.regionExtents != nil {
		if ext, ok := c.regionExtents[regionHintKey{PID: page.PID, RegionVPN: page.VPN >> 4}]; ok && ext > 0 {
			return ext
		}
	}
	return 0
}

// PoolSnapshot returns the per-GPU Equal-Total-VRAM compressed pool statistics.
func (c *Coordinator) PoolSnapshot(gpu int) (PoolGPUStats, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cap := c.capacities[gpu]
	if cap == nil || cap.pool == nil {
		return PoolGPUStats{}, false
	}
	return cap.pool.snapshot(gpu), true
}

// CompressedPoolPages returns all pages currently residing in GPU's Local HBM
// Compressed Victim Pool (sorted deterministically by PID, VPN).
func (c *Coordinator) CompressedPoolPages(gpu int) []CompressedPageInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	cap := c.capacities[gpu]
	if cap == nil || cap.pool == nil {
		return nil
	}
	return cap.pool.compressedPages()
}
