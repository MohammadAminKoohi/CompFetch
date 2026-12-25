// Literature Provenance (Strict NoDup F = U + P Local HBM Compressed Victim Pool):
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
// Compressed Victim Pool (PoolResident=1, strictly disjoint from active U frames).
type CompressedPageInfo struct {
	Page            PageKey
	CompressedBytes int
	StoredExtents   uint64
}

// PoolGPUStats exposes per-GPU strict NoDup F = U + P Equal-Total-VRAM accounting.
type PoolGPUStats struct {
	GPU                   int
	NoDup                 bool
	BudgetFrames          uint64
	BudgetExtents         uint64
	BudgetBytes           uint64
	ExtentBytes           uint64
	MinActiveFrames       uint64
	ActiveFrames          uint64
	PoolFrames            uint64
	SwapFrames            uint64
	CompressedPages       uint64
	UncompressedPages     uint64
	VictimsCompacted      uint64
	ElasticUncompPages    uint64
	PromotionsDemand      uint64
	PromotionsSpeculative uint64
	SpeculativeCapped     uint64
	SpeculativeInFlight   uint64
	Demotions             uint64
	UsedDataExtents       uint64
	UsedActiveExtents     uint64
	UsedPoolDataExtents   uint64
	UsedMetaExtents       uint64
	UsedStagingExtents    uint64
	PeakActiveFrames      uint64
	PeakPoolFrames        uint64
	PeakCombinedFrames    uint64
	PeakDataExtents       uint64
	PeakMetaExtents       uint64
	PeakStagingExtents    uint64
	PeakTotalExtents      uint64
	PeakTotalBytes        uint64
	ReservedExtents       uint64
}

type poolPageEntry struct {
	Page            PageKey
	CompressedBytes int
	CompExtents     uint64 // MinCompressedExtents..ExtentsPerFrame based on actual lossless bytes
	StoredExtents   uint64 // ExtentsPerFrame if in U (!PoolResident), else CompExtents (<ExtentsPerFrame) in P
	PoolResident    bool   // strict disjoint NoDup: true iff in P (never simultaneously in U)
	RefBit          bool   // CLOCK reference bit for active-window U eviction
	Pinned          bool   // active-wave pinning: pinned active frames cannot be demoted
	InClock         bool   // present in uncompOrder slice
}

type pendingPoolReservation struct {
	Page        PageKey
	ReservedExt uint64
}

type poolState struct {
	cfg                   CompressedPoolConfig
	totalExtents          uint64
	usedDataExtents       uint64
	activeExtents         uint64
	poolDataExtents       uint64
	reservedExtents       uint64
	numActive             uint64
	numCompressed         uint64
	entries               map[PageKey]*poolPageEntry
	pending               map[string]pendingPoolReservation
	pendingPromotes       map[string]PromoteKind
	uncompOrder           []PageKey
	clockHand             int
	victimsCompacted      uint64
	elasticUncompPages    uint64
	promotionsDemand      uint64
	promotionsSpeculative uint64
	speculativeCapped     uint64
	demotions             uint64
	peakActiveFrames      uint64
	peakPoolFrames        uint64
	peakCombinedFrames    uint64
	peakDataExtents       uint64
	peakMetaExtents       uint64
	peakStagingExtents    uint64
	peakTotalExtents      uint64
}

func normalizeCompressedPoolConfig(cfg CompressedPoolConfig) CompressedPoolConfig {
	if !cfg.Enabled {
		return cfg
	}
	cfg.NoDup = true // Strict disjoint F = U + P is always enforced.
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
		cfg.StagingFrames = 1 // <= 1 swap frame strictly inside F * 4096 B
	}
	if cfg.MetadataBytesPerPage == 0 {
		cfg.MetadataBytesPerPage = 16
	}
	if cfg.MinActiveFrames == 0 {
		cfg.MinActiveFrames = 16
	}
	if cfg.MaxSpeculativeUnpacks <= 0 {
		cfg.MaxSpeculativeUnpacks = 2
	}
	return cfg
}

func newPoolState(cfg CompressedPoolConfig, freePages uint64) *poolState {
	cfg = normalizeCompressedPoolConfig(cfg)
	return &poolState{
		cfg:             cfg,
		totalExtents:    freePages * cfg.ExtentsPerFrame,
		entries:         make(map[PageKey]*poolPageEntry),
		pending:         make(map[string]pendingPoolReservation),
		pendingPromotes: make(map[string]PromoteKind),
	}
}

func (p *poolState) budgetFrames() uint64 {
	return p.totalExtents / p.cfg.ExtentsPerFrame
}

func (p *poolState) effectiveMinActiveFrames() uint64 {
	budget := p.budgetFrames()
	minActive := p.cfg.MinActiveFrames
	if minActive == 0 || budget <= minActive {
		if budget >= 2 {
			return 1
		}
		return 0
	}
	return minActive
}

func (p *poolState) metaExtents(nComp uint64) uint64 {
	if nComp == 0 {
		return 0 // Elastic Reclamation: 0 metadata extents when pool is empty
	}
	return (nComp*p.cfg.MetadataBytesPerPage + p.cfg.ExtentBytes - 1) / p.cfg.ExtentBytes
}

func (p *poolState) stagingExtents(nComp uint64) uint64 {
	if nComp == 0 {
		return 0 // Elastic Reclamation: 0 swap/staging frames when pool is empty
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

func (p *poolState) poolFramesFor(poolData, nComp uint64) uint64 {
	tot := poolData + p.metaExtents(nComp) + p.stagingExtents(nComp)
	if tot == 0 {
		return 0
	}
	return (tot + p.cfg.ExtentsPerFrame - 1) / p.cfg.ExtentsPerFrame
}

func (p *poolState) updatePeaks() {
	m := p.metaExtents(p.numCompressed)
	s := p.stagingExtents(p.numCompressed)
	tot := p.usedDataExtents + m + s
	activeF := p.numActive
	poolF := p.poolFramesFor(p.poolDataExtents, p.numCompressed)
	combinedF := activeF + poolF
	if activeF > p.peakActiveFrames {
		p.peakActiveFrames = activeF
	}
	if poolF > p.peakPoolFrames {
		p.peakPoolFrames = poolF
	}
	if combinedF > p.peakCombinedFrames {
		p.peakCombinedFrames = combinedF
	}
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

func (p *poolState) enqueueClock(e *poolPageEntry) {
	if e.InClock {
		return
	}
	p.uncompOrder = append(p.uncompOrder, e.Page)
	e.InClock = true
}

func (p *poolState) isPoolResident(page PageKey) bool {
	e := p.entries[page]
	return e != nil && e.PoolResident
}

func (p *poolState) speculativeInFlight() int {
	n := 0
	for _, k := range p.pendingPromotes {
		if k == PromoteSpeculative {
			n++
		}
	}
	return n
}

func (p *poolState) touch(page PageKey) {
	if e := p.entries[page]; e != nil && !e.PoolResident {
		e.RefBit = true
	}
}

func (p *poolState) setPinned(page PageKey, pinned bool) {
	if e := p.entries[page]; e != nil {
		e.Pinned = pinned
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
		if 4 < p.cfg.ExtentsPerFrame {
			return 4
		}
		return p.cfg.ExtentsPerFrame
	case HintModerate:
		if 5 < p.cfg.ExtentsPerFrame {
			return 5
		}
		return p.cfg.ExtentsPerFrame
	default:
		return p.cfg.ExtentsPerFrame
	}
}

// canAdmit reports whether the GPU's strict NoDup F = U + P Equal-Total-VRAM
// budget can admit a migration requiring reserveExtents, either directly or by
// compacting unpinned compressible active victims into P while preserving
// U >= MinActiveFrames.
func (p *poolState) canAdmit(reserveExtents uint64, hint uint8) bool {
	fullFrame := p.cfg.ExtentsPerFrame

	projReserved := uint64(0)
	for _, pr := range p.pending {
		projReserved += pr.ReservedExt
	}
	nPending := uint64(len(p.pending))

	// Fast path: fits directly without compacting any active victim.
	fastMeta := uint64(0)
	if p.numCompressed > 0 {
		fastMeta = p.metaExtents(p.numCompressed + nPending + 1)
	}
	if p.usedDataExtents+projReserved+reserveExtents+fastMeta+p.stagingExtents(p.numCompressed) <= p.totalExtents {
		return true
	}

	// Simulate compacting unpinned compressible active victims in deterministic CLOCK order.
	minActive := p.effectiveMinActiveFrames()
	maxPoolExt := p.cfg.MaxPoolFrames * fullFrame
	simData := p.usedDataExtents
	simPoolData := p.poolDataExtents
	simComp := p.numCompressed
	simActive := p.numActive
	n := len(p.uncompOrder)
	for i := 0; i < n; i++ {
		if simActive <= minActive {
			break
		}
		idx := (p.clockHand + i) % n
		k := p.uncompOrder[idx]
		e := p.entries[k]
		if e == nil || e.PoolResident || e.Pinned || e.StoredExtents < fullFrame || e.CompExtents >= fullFrame {
			continue
		}
		if maxPoolExt > 0 && simPoolData+e.CompExtents > maxPoolExt {
			continue
		}
		simData -= (fullFrame - e.CompExtents)
		simPoolData += e.CompExtents
		simComp++
		simActive--
		if simData+projReserved+reserveExtents+p.metaExtents(simComp+nPending+1)+p.stagingExtents(simComp) <= p.totalExtents {
			return true
		}
	}
	return false
}

// commitPage admits a migrated page into the GPU's strict NoDup F = U + P HBM
// budget after real PMC completion, compacting unpinned compressible active
// victims into P via CLOCK if needed.
func (p *poolState) commitPage(page PageKey, compBytes int) (victims []CompressedPageInfo, elasticFallback bool) {
	// Strict NoDup: if already present (re-migration), remove old footprint first.
	p.removePage(page)

	actualExt := p.extentsForBytes(compBytes)
	fullFrame := p.cfg.ExtentsPerFrame
	minActive := p.effectiveMinActiveFrames()

	// Phase 1: If a full uncompressed frame fits in U with room to spare, keep it
	// active (Valid=1, zero unpack overhead, zero pool activation overhead).
	if p.usedDataExtents+fullFrame+p.metaExtents(p.numCompressed)+p.stagingExtents(p.numCompressed)+p.reservedExtents <= p.totalExtents {
		entry := &poolPageEntry{
			Page:            page,
			CompressedBytes: compBytes,
			CompExtents:     actualExt,
			StoredExtents:   fullFrame,
			PoolResident:    false,
			RefBit:          true,
		}
		p.entries[page] = entry
		p.usedDataExtents += fullFrame
		p.activeExtents += fullFrame
		p.numActive++
		p.enqueueClock(entry)
		if actualExt == fullFrame {
			p.elasticUncompPages++
			elasticFallback = true
		}
		p.updatePeaks()
		return nil, elasticFallback
	}

	// Phase 2: Oversubscription pressure!
	// Compressible pages enter P at actualExt (PoolResident=1);
	// incompressible pages (actualExt == fullFrame) use Elastic Reclamation (active U frame).
	storedExt := actualExt
	incComp := uint64(0)
	if storedExt < fullFrame {
		incComp = 1
	} else {
		p.elasticUncompPages++
		elasticFallback = true
	}

	// For an incoming incompressible page entering U, net |U| stays unchanged
	// after compacting 1 victim, so compaction is allowed down to simActive == minActive.
	// For an incoming compressible page entering P, compaction stops at numActive == minActive.
	targetMinActive := minActive
	if storedExt == fullFrame && targetMinActive > 0 {
		targetMinActive--
	}

	for p.usedDataExtents+storedExt+p.metaExtents(p.numCompressed+incComp)+p.stagingExtents(p.numCompressed+incComp) > p.totalExtents {
		if p.numActive <= targetMinActive {
			break
		}
		victim := p.popCompressibleVictimExcluding(page)
		if victim == nil {
			break
		}
		p.demoteEntryLocked(victim)
		victims = append(victims, CompressedPageInfo{
			Page:            victim.Page,
			CompressedBytes: victim.CompressedBytes,
			StoredExtents:   victim.StoredExtents,
		})
	}
	if p.numCompressed == 0 && storedExt < fullFrame && p.usedDataExtents+fullFrame <= p.totalExtents {
		// Avoid activating the swap frame when the pool is still empty and a
		// full uncompressed active frame fits cleanly inside totalExtents.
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
		PoolResident:    storedExt < fullFrame,
		RefBit:          storedExt >= fullFrame,
	}
	p.entries[page] = entry
	p.usedDataExtents += storedExt
	if entry.PoolResident {
		p.poolDataExtents += storedExt
		p.numCompressed++
	} else {
		p.activeExtents += storedExt
		p.numActive++
		p.enqueueClock(entry)
	}
	p.updatePeaks()
	return victims, elasticFallback
}

func (p *poolState) demoteEntryLocked(victim *poolPageEntry) {
	fullFrame := p.cfg.ExtentsPerFrame
	freed := fullFrame - victim.CompExtents
	p.usedDataExtents -= freed
	p.activeExtents -= fullFrame
	p.poolDataExtents += victim.CompExtents
	if p.numActive > 0 {
		p.numActive--
	}
	victim.StoredExtents = victim.CompExtents
	victim.PoolResident = true
	victim.RefBit = false
	p.numCompressed++
	p.victimsCompacted++
}

// demotePage explicitly demotes an unpinned compressible active page from U -> P.
func (p *poolState) demotePage(page PageKey, compBytes int) bool {
	e := p.entries[page]
	if e == nil || e.PoolResident || e.Pinned {
		return false
	}
	fullFrame := p.cfg.ExtentsPerFrame
	actualExt := e.CompExtents
	if compBytes > 0 {
		actualExt = p.extentsForBytes(compBytes)
	}
	if actualExt >= fullFrame {
		return false // Incompressible pages remain in U via Elastic Reclamation.
	}
	if p.numActive <= p.effectiveMinActiveFrames() {
		return false
	}
	if p.usedDataExtents-(fullFrame-actualExt)+p.metaExtents(p.numCompressed+1)+p.stagingExtents(p.numCompressed+1)+p.reservedExtents > p.totalExtents {
		return false
	}
	if compBytes > 0 {
		e.CompressedBytes = compBytes
	}
	e.CompExtents = actualExt
	p.demoteEntryLocked(e)
	p.demotions++
	p.updatePeaks()
	return true
}

// peekCompressibleVictimExcluding returns the next CLOCK victim candidate without mutating state.
func (p *poolState) peekCompressibleVictimExcluding(exclude PageKey) *poolPageEntry {
	n := len(p.uncompOrder)
	if n == 0 {
		return nil
	}
	fullFrame := p.cfg.ExtentsPerFrame
	// First pass: prefer unreferenced (!RefBit) unpinned compressible active pages.
	for pass := 0; pass < 2; pass++ {
		for i := 0; i < n; i++ {
			idx := (p.clockHand + i) % n
			k := p.uncompOrder[idx]
			if k == exclude {
				continue
			}
			e := p.entries[k]
			if e == nil || e.PoolResident || e.Pinned || e.StoredExtents < fullFrame || e.CompExtents >= fullFrame {
				continue
			}
			if pass == 0 && e.RefBit {
				continue
			}
			return e
		}
	}
	return nil
}

// popCompressibleVictimExcluding advances the deterministic CLOCK hand and
// selects an unpinned compressible active page from U to compact into P.
func (p *poolState) popCompressibleVictimExcluding(exclude PageKey) *poolPageEntry {
	if len(p.uncompOrder) == 0 {
		return nil
	}
	fullFrame := p.cfg.ExtentsPerFrame
	// Compact dead/pool-resident entries in-place once the slice grows large.
	if len(p.uncompOrder) > 2*len(p.entries)+16 {
		compacted := p.uncompOrder[:0]
		for _, k := range p.uncompOrder {
			if e := p.entries[k]; e != nil && !e.PoolResident {
				compacted = append(compacted, k)
			} else if e != nil {
				e.InClock = false
			}
		}
		p.uncompOrder = compacted
		p.clockHand = 0
	}
	n := len(p.uncompOrder)
	if n == 0 {
		return nil
	}
	if p.clockHand >= n {
		p.clockHand = 0
	}
	// Up to two full CLOCK sweeps: pass 0 clears RefBit on hot pages (second chance).
	for pass := 0; pass < 2; pass++ {
		for i := 0; i < n; i++ {
			idx := (p.clockHand + i) % n
			k := p.uncompOrder[idx]
			if k == exclude {
				continue
			}
			e := p.entries[k]
			if e == nil || e.PoolResident {
				continue
			}
			if e.Pinned || e.StoredExtents < fullFrame || e.CompExtents >= fullFrame {
				continue
			}
			if e.RefBit && pass == 0 {
				e.RefBit = false
				continue
			}
			p.clockHand = (idx + 1) % n
			return e
		}
	}
	return nil
}

// promotePage moves a PoolResident page from P -> U (NoDup: strictly disjoint),
// demoting unpinned compressible active victims via CLOCK if needed so
// totalUsedExtents() <= totalExtents unconditionally.
func (p *poolState) promotePage(page PageKey, kind PromoteKind) (victims []CompressedPageInfo, ok bool) {
	e := p.entries[page]
	if e == nil || !e.PoolResident {
		return nil, false
	}
	fullFrame := p.cfg.ExtentsPerFrame
	delta := fullFrame - e.CompExtents
	newComp := p.numCompressed - 1

	for p.usedDataExtents+delta+p.metaExtents(newComp)+p.stagingExtents(newComp) > p.totalExtents {
		victim := p.popCompressibleVictimExcluding(page)
		if victim == nil {
			// Roll back any partial demotions? No — demotions strictly reduced footprint and kept invariants intact.
			// Still, cannot safely expand page to fullFrame without exceeding totalExtents.
			return victims, false
		}
		p.demoteEntryLocked(victim)
		p.demotions++
		victims = append(victims, CompressedPageInfo{
			Page:            victim.Page,
			CompressedBytes: victim.CompressedBytes,
			StoredExtents:   victim.StoredExtents,
		})
		newComp = p.numCompressed - 1
	}

	p.poolDataExtents -= e.StoredExtents
	p.usedDataExtents += delta
	p.activeExtents += fullFrame
	if p.numCompressed > 0 {
		p.numCompressed--
	}
	p.numActive++
	e.StoredExtents = fullFrame
	e.PoolResident = false
	e.RefBit = true
	p.enqueueClock(e)
	if kind == PromoteSpeculative {
		p.promotionsSpeculative++
	} else {
		p.promotionsDemand++
	}
	p.updatePeaks()
	return victims, true
}

func (p *poolState) removePage(page PageKey) {
	e, ok := p.entries[page]
	if !ok {
		return
	}
	delete(p.entries, page)
	e.InClock = false
	if p.usedDataExtents >= e.StoredExtents {
		p.usedDataExtents -= e.StoredExtents
	} else {
		p.usedDataExtents = 0
	}
	if e.PoolResident {
		if p.poolDataExtents >= e.StoredExtents {
			p.poolDataExtents -= e.StoredExtents
		} else {
			p.poolDataExtents = 0
		}
		if p.numCompressed > 0 {
			p.numCompressed--
		}
	} else {
		if p.activeExtents >= e.StoredExtents {
			p.activeExtents -= e.StoredExtents
		} else {
			p.activeExtents = 0
		}
		if p.numActive > 0 {
			p.numActive--
		}
	}
}

func (p *poolState) compressedPages() []CompressedPageInfo {
	out := make([]CompressedPageInfo, 0, p.numCompressed)
	for _, e := range p.entries {
		if e.PoolResident {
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
	meta := p.metaExtents(p.numCompressed)
	stage := p.stagingExtents(p.numCompressed)
	swapF := uint64(0)
	if stage > 0 {
		swapF = p.cfg.StagingFrames
	}
	return PoolGPUStats{
		GPU:                   gpu,
		NoDup:                 true,
		BudgetFrames:          p.budgetFrames(),
		BudgetExtents:         p.totalExtents,
		BudgetBytes:           p.totalExtents * p.cfg.ExtentBytes,
		ExtentBytes:           p.cfg.ExtentBytes,
		MinActiveFrames:       p.effectiveMinActiveFrames(),
		ActiveFrames:          p.numActive,
		PoolFrames:            p.poolFramesFor(p.poolDataExtents, p.numCompressed),
		SwapFrames:            swapF,
		CompressedPages:       p.numCompressed,
		UncompressedPages:     p.numActive,
		VictimsCompacted:      p.victimsCompacted,
		ElasticUncompPages:    p.elasticUncompPages,
		PromotionsDemand:      p.promotionsDemand,
		PromotionsSpeculative: p.promotionsSpeculative,
		SpeculativeCapped:     p.speculativeCapped,
		SpeculativeInFlight:   uint64(p.speculativeInFlight()),
		Demotions:             p.demotions,
		UsedDataExtents:       p.usedDataExtents,
		UsedActiveExtents:     p.activeExtents,
		UsedPoolDataExtents:   p.poolDataExtents,
		UsedMetaExtents:       meta,
		UsedStagingExtents:    stage,
		PeakActiveFrames:      p.peakActiveFrames,
		PeakPoolFrames:        p.peakPoolFrames,
		PeakCombinedFrames:    p.peakCombinedFrames,
		PeakDataExtents:       p.peakDataExtents,
		PeakMetaExtents:       p.peakMetaExtents,
		PeakStagingExtents:    p.peakStagingExtents,
		PeakTotalExtents:      p.peakTotalExtents,
		PeakTotalBytes:        p.peakTotalExtents * p.cfg.ExtentBytes,
		ReservedExtents:       p.reservedExtents,
	}
}

// SetVictimCompactionHook registers a callback fired whenever an active
// uncompressed page is compacted from U into a GPU's Local HBM Compressed Victim Pool P.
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

// PoolSnapshot returns the per-GPU strict NoDup F = U + P Equal-Total-VRAM statistics.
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
// Compressed Victim Pool P (sorted deterministically by PID, VPN).
func (c *Coordinator) CompressedPoolPages(gpu int) []CompressedPageInfo {
	c.mu.Lock()
	defer c.mu.Unlock()
	cap := c.capacities[gpu]
	if cap == nil || cap.pool == nil {
		return nil
	}
	return cap.pool.compressedPages()
}

// IsPoolResident reports whether page currently resides compressed in GPU's pool P.
func (c *Coordinator) IsPoolResident(gpu int, page PageKey) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	cap := c.capacities[gpu]
	if cap == nil || cap.pool == nil {
		return false
	}
	return cap.pool.isPoolResident(page)
}

// TouchLocalPage refreshes the CLOCK reference bit for an active resident page
// on gpu (and HotBit for fair baseline eviction).
func (c *Coordinator) TouchLocalPage(gpu int, page PageKey) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if cap := c.capacities[gpu]; cap != nil && cap.pool != nil {
		cap.pool.touch(page)
	}
	if r := c.pages[page]; r != nil && r.Owner != nil && *r.Owner == gpu {
		r.RecentUse = true
		r.HotBit = true
	}
}

// SetPagePinned pins or unpins an active-wave page in GPU's active window U so
// pool compaction never thrashes an active compute wave.
func (c *Coordinator) SetPagePinned(gpu int, page PageKey, pinned bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if cap := c.capacities[gpu]; cap != nil && cap.pool != nil {
		cap.pool.setPinned(page, pinned)
	}
}

// SpeculativePromoteInFlight returns the number of in-flight speculative
// PromoteLocalPool proposals on gpu (capped at MaxSpeculativeUnpacks, default 2).
func (c *Coordinator) SpeculativePromoteInFlight(gpu int) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	cap := c.capacities[gpu]
	if cap == nil || cap.pool == nil {
		return 0
	}
	return cap.pool.speculativeInFlight()
}

// PromoteLocalPage directly promotes a PoolResident page from P -> U (NoDup),
// firing the victim compaction hook for any active pages demoted to make space.
func (c *Coordinator) PromoteLocalPage(gpu int, page PageKey, kind PromoteKind) ([]CompressedPageInfo, bool) {
	c.mu.Lock()
	cap := c.capacities[gpu]
	if cap == nil || cap.pool == nil {
		c.mu.Unlock()
		return nil, false
	}
	victims, ok := cap.pool.promotePage(page, kind)
	if ok {
		if r := c.pages[page]; r != nil {
			r.PoolResident = false
			r.RecentUse = true
			r.HotBit = true
		}
		if kind == PromoteSpeculative {
			c.stats.PoolPromotionsSpeculative++
		} else {
			c.stats.PoolPromotionsDemand++
		}
		c.stats.PoolVictimsCompacted += uint64(len(victims))
		c.stats.PoolDemotions += uint64(len(victims))
		for _, v := range victims {
			if vr := c.pages[v.Page]; vr != nil {
				vr.PoolResident = true
			}
		}
		if cap.FreePages != nil {
			*cap.FreePages = cap.pool.freeExtents() / cap.pool.cfg.ExtentsPerFrame
		}
	}
	hookFn := c.onVictimCompacted
	c.mu.Unlock()
	if hookFn != nil && len(victims) > 0 {
		for _, v := range victims {
			hookFn(gpu, v.Page, v.CompressedBytes)
		}
	}
	return victims, ok
}

// DemoteLocalPage directly demotes an unpinned compressible active page from U -> P.
func (c *Coordinator) DemoteLocalPage(gpu int, page PageKey, compBytes int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	cap := c.capacities[gpu]
	if cap == nil || cap.pool == nil {
		return false
	}
	if !cap.pool.demotePage(page, compBytes) {
		return false
	}
	if r := c.pages[page]; r != nil {
		r.PoolResident = true
	}
	c.stats.PoolVictimsCompacted++
	c.stats.PoolDemotions++
	if cap.FreePages != nil {
		*cap.FreePages = cap.pool.freeExtents() / cap.pool.cfg.ExtentsPerFrame
	}
	return true
}
