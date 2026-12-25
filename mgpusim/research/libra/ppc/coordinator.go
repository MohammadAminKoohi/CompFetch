// Literature Provenance:
//   - LIBRA (Huang, Guo & Xu, ISCA '26): Equation 2 cost-aware multi-GPU page migration
//     and prefetch coordinator. Extended here with closed-loop 2-bit PTE compressibility
//     feedback and the coupled 89-FF congestion gate.
//     Ref: LIBRA.pdf
package ppc

import (
	"fmt"
	"math"
	"math/big"
	"sort"
	"sync"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
)

type regionHintKey struct {
	PID       uint64
	RegionVPN uint64 // 64 KiB aligned AMD GCN3/Vega PTE fragment (VPN >> 4, 16 pages)
}

type congestionSample struct {
	Page  PageKey
	TimeS float64
}

// Coordinator serializes logical proposals and preserves observed ownership.
type Coordinator struct {
	mu                sync.Mutex
	cfg               Config
	pages             map[PageKey]*record
	regionHints       map[regionHintKey]uint8
	regionExtents     map[regionHintKey]uint64
	congestionWindow  map[int][]congestionSample
	observedLinkBW    map[int]float64
	onVictimCompacted func(gpu int, page PageKey, compBytes int)
	onHintWake        func(page PageKey, hint uint8)
	paCache           map[PageKey]*gritPAEntry
	paTable           map[PageKey]*gritPAEntry
	gritNeighborHints map[neighborGroupKey]gritScheme
	paClock           uint64
	gritClockHand     int
	capacities        map[int]*capacityState
	requests          map[requestKey]requestRecord
	terminals         map[string]terminal
	ownerEvents       map[string]string
	last              *mmp.Cause
	serial, epoch     uint64
	stats             Stats
}

// New creates no assumed owners, counts, capacity or cost evidence.
func New(cfg Config) (*Coordinator, error) {
	if e := cfg.validate(); e != nil {
		return nil, e
	}
	cfg.GPUs = canonicalGPU(cfg.GPUs)
	if cfg.Costs != nil {
		v := *cfg.Costs
		cfg.Costs = &v
	}
	if cfg.Compressibility.Enabled {
		if cfg.Compressibility.ScaleDen == 0 {
			cfg.Compressibility.ScaleDen = 100
		}
		if cfg.Compressibility.ModerateScaleNum == 0 {
			cfg.Compressibility.ModerateScaleNum = 50
		}
		if cfg.Compressibility.HighScaleNum == 0 {
			cfg.Compressibility.HighScaleNum = 25
		}
		if cfg.Compressibility.IncompressibleScaleNum == 0 {
			cfg.Compressibility.IncompressibleScaleNum = 200
		}
		if cfg.Compressibility.CongestionGateEnabled {
			if cfg.Compressibility.CongestionMinPages == 0 {
				cfg.Compressibility.CongestionMinPages = 4
			}
			if cfg.Compressibility.CongestionWindowS <= 0 {
				cfg.Compressibility.CongestionWindowS = 100e-6
			}
		}
		if cfg.Compressibility.ReferenceLinkBWGBps <= 0 {
			cfg.Compressibility.ReferenceLinkBWGBps = 16.0
		}
		if cfg.Compressibility.BaseCtrlLatencyNS == 0 {
			cfg.Compressibility.BaseCtrlLatencyNS = 3000
		}
		if cfg.Compressibility.BaseRTTNS == 0 {
			cfg.Compressibility.BaseRTTNS = 500
		}
		if cfg.Compressibility.BaseLocalCopyNS == 0 {
			cfg.Compressibility.BaseLocalCopyNS = 250
		}
		if cfg.Compressibility.ConcurrencyPairs <= 0 {
			cfg.Compressibility.ConcurrencyPairs = 1
		}
	}
	if cfg.CompressedPool.Enabled {
		cfg.CompressedPool = normalizeCompressedPoolConfig(cfg.CompressedPool)
	}
	if cfg.Batch.Enabled {
		if cfg.Batch.WireBudgetBytes == 0 {
			cfg.Batch.WireBudgetBytes = DefaultWireBudgetBytes
		}
		if cfg.Batch.MaxBatchPages <= 0 {
			if cfg.Batch.UncompressedOnly {
				cfg.Batch.MaxBatchPages = 4
			} else {
				cfg.Batch.MaxBatchPages = 16
			}
		}
	}
	if cfg.Eviction.Enabled {
		if cfg.Eviction.EvictCostNS == 0 && cfg.Costs != nil {
			cfg.Eviction.EvictCostNS = cfg.Costs.Migration.Value
		} else if cfg.Eviction.EvictCostNS == 0 {
			cfg.Eviction.EvictCostNS = 4648
		}
		if cfg.Eviction.ThrashLimit == 0 {
			cfg.Eviction.ThrashLimit = 2
		}
	}
	if cfg.Policy == "grit" {
		if cfg.GRIT.FaultThreshold == 0 {
			cfg.GRIT.FaultThreshold = 4
		}
		if cfg.GRIT.AccessCounterThreshold == 0 {
			cfg.GRIT.AccessCounterThreshold = 256
		}
		if cfg.GRIT.NeighborGroupPages == 0 {
			cfg.GRIT.NeighborGroupPages = 8
		}
		if cfg.GRIT.PACacheEntries <= 0 {
			cfg.GRIT.PACacheEntries = 64
		}
	}
	return &Coordinator{cfg: cfg, pages: map[PageKey]*record{}, regionHints: map[regionHintKey]uint8{}, regionExtents: map[regionHintKey]uint64{}, congestionWindow: map[int][]congestionSample{}, observedLinkBW: map[int]float64{}, paCache: map[PageKey]*gritPAEntry{}, paTable: map[PageKey]*gritPAEntry{}, gritNeighborHints: map[neighborGroupKey]gritScheme{}, capacities: map[int]*capacityState{}, requests: map[requestKey]requestRecord{}, terminals: map[string]terminal{}, ownerEvents: map[string]string{}}, nil
}

// SetObservedLinkBW updates the causally observed effective link bandwidth
// (in GB/s) for a GPU, used by the unit-fixed link-BW break-even gate when
// Compressibility.LinkBWGateEnabled is true.
func (c *Coordinator) SetObservedLinkBW(gpu int, bwGBps float64) {
	if !c.gpu(gpu) || bwGBps <= 0 || math.IsNaN(bwGBps) || math.IsInf(bwGBps, 0) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.observedLinkBW == nil {
		c.observedLinkBW = map[int]float64{}
	}
	c.observedLinkBW[gpu] = bwGBps
}

// ObservedLinkBW returns the causally recorded effective link bandwidth for gpu.
func (c *Coordinator) ObservedLinkBW(gpu int) (float64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.observedLinkBW == nil {
		return 0, false
	}
	bw, ok := c.observedLinkBW[gpu]
	return bw, ok && bw > 0
}

// SetHintWakeHook registers an optional callback fired with every sibling page
// in the same 64 KiB fragment (VPN >> 4) that becomes ready to Resume immediately
// upon RecordCompressibilityHint resolving the fragment's 2-bit hint.
func (c *Coordinator) SetHintWakeHook(fn func(page PageKey, hint uint8)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.onHintWake = fn
}

// AwaitingHintSiblings returns all pages in the same 64 KiB fragment (VPN >> 4)
// that are currently waiting on AwaitingHint and have no active Pending proposal,
// sorted deterministically by (PID, VPN).
func (c *Coordinator) AwaitingHintSiblings(page PageKey) []PageKey {
	if !c.validPage(page) {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	frag := page.VPN >> 4
	var out []PageKey
	for _, k := range c.sortedPages() {
		if k.PID != page.PID || (k.VPN>>4) != frag {
			continue
		}
		r := c.pages[k]
		if r != nil && r.Pending == nil && r.AwaitingHint {
			out = append(out, k)
		}
	}
	return out
}

// RecordCompressibilityHint updates a page's causal 2-bit PTE compressibility
// hint and its enclosing 64 KiB fragment (VPN >> 4) prior from real inline SDMA/RDMA observation.
// Any AwaitingHint siblings in the same 64 KiB fragment are woken immediately once resolved.
func (c *Coordinator) RecordCompressibilityHint(page PageKey, hint uint8) {
	if !c.validPage(page) || hint > HintHigh {
		return
	}
	c.mu.Lock()
	if r := c.pages[page]; r != nil {
		r.CompressibilityHint = hint
	} else if len(c.pages) < c.cfg.MaxPages {
		c.page(page).CompressibilityHint = hint
	}
	var woken []PageKey
	if hint != HintUntested {
		frag := page.VPN >> 4
		c.regionHints[regionHintKey{PID: page.PID, RegionVPN: frag}] = hint
		for _, k := range c.sortedPages() {
			if k.PID != page.PID || (k.VPN>>4) != frag {
				continue
			}
			sib := c.pages[k]
			if sib == nil || !sib.AwaitingHint {
				continue
			}
			sib.AwaitingHint = false
			if sib.AwaitingCapacityGPU > 0 {
				sib.AwaitingCapacity = true
			}
			if !c.hasPendingLocked(k) {
				woken = append(woken, k)
			}
		}
	}
	wakeHook := c.onHintWake
	c.mu.Unlock()
	if wakeHook != nil {
		for _, k := range woken {
			wakeHook(k, hint)
		}
	}
}

// EffectiveCompressibilityHint returns the causal 2-bit PTE hint for page,
// falling back to the enclosing 64 KiB fragment (VPN >> 4) prior when the PTE is Untested (00).
func (c *Coordinator) EffectiveCompressibilityHint(page PageKey) uint8 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.effectiveHintLocked(page)
}

func (c *Coordinator) effectiveHintLocked(page PageKey) uint8 {
	if r := c.pages[page]; r != nil && r.CompressibilityHint != HintUntested {
		return r.CompressibilityHint
	}
	if h, ok := c.regionHints[regionHintKey{PID: page.PID, RegionVPN: page.VPN >> 4}]; ok && h != HintUntested {
		return h
	}
	return HintUntested
}

func (c *Coordinator) recordCongestionPageLocked(gpu int, page PageKey, nowS float64) {
	if !c.cfg.Compressibility.CongestionGateEnabled {
		return
	}
	win := c.congestionWindow[gpu]
	winS := c.cfg.Compressibility.CongestionWindowS
	if winS <= 0 {
		winS = 100e-6
	}
	cutoff := nowS - winS
	keep := 0
	for keep < len(win) && win[keep].TimeS < cutoff {
		keep++
	}
	if keep > 0 {
		win = win[keep:]
	}
	win = append(win, congestionSample{Page: page, TimeS: nowS})
	c.congestionWindow[gpu] = win
}

func (c *Coordinator) isRequesterCongestedLocked(gpu int, nowS float64) bool {
	if !c.cfg.Compressibility.CongestionGateEnabled {
		return true
	}
	win := c.congestionWindow[gpu]
	winS := c.cfg.Compressibility.CongestionWindowS
	if winS <= 0 {
		winS = 100e-6
	}
	cutoff := nowS - winS
	keep := 0
	for keep < len(win) && win[keep].TimeS < cutoff {
		keep++
	}
	if keep > 0 {
		win = win[keep:]
		c.congestionWindow[gpu] = win
	}
	minPages := c.cfg.Compressibility.CongestionMinPages
	if minPages == 0 {
		minPages = 4
	}
	distinct := make(map[PageKey]struct{}, len(win))
	for _, s := range win {
		distinct[s.Page] = struct{}{}
		if uint64(len(distinct)) >= minPages {
			return true
		}
	}
	return false
}

func (c *Coordinator) effectiveCostsForHint(base Costs, hint uint8, congested bool) (Costs, bool) {
	eff := base
	if !c.cfg.Compressibility.Enabled || hint == HintUntested {
		return eff, false
	}
	den := c.cfg.Compressibility.ScaleDen
	if den == 0 {
		den = 100
	}
	switch hint {
	case HintHigh:
		if !congested {
			return eff, true
		}
		scaled := base.Migration.Value * c.cfg.Compressibility.HighScaleNum / den
		if scaled == 0 {
			scaled = 1
		}
		eff.Migration.Value = scaled
	case HintModerate:
		if !congested {
			return eff, true
		}
		scaled := base.Migration.Value * c.cfg.Compressibility.ModerateScaleNum / den
		if scaled == 0 {
			scaled = 1
		}
		eff.Migration.Value = scaled
	case HintIncompressible:
		if c.cfg.Compressibility.BypassIncompressibleToRDMA {
			scaled := base.Migration.Value * c.cfg.Compressibility.IncompressibleScaleNum / den
			if scaled < base.Migration.Value {
				scaled = base.Migration.Value
			}
			eff.Migration.Value = scaled
		}
	}
	return eff, false
}

func (c *Coordinator) effectiveCostsForLinkAndHint(base Costs, page PageKey, gpu int, hint uint8, congested bool) (Costs, bool) {
	return c.effectiveCostsForLinkHintAndBatch(base, page, gpu, hint, congested, 1)
}

func (c *Coordinator) effectiveCostsForLinkHintAndBatch(base Costs, page PageKey, gpu int, hint uint8, congested bool, readyBatch int) (Costs, bool) {
	if !c.cfg.Compressibility.LinkBWGateEnabled {
		return c.effectiveCostsForHint(base, hint, congested)
	}
	eff := base
	refBW := c.cfg.Compressibility.ReferenceLinkBWGBps
	if refBW <= 0 {
		refBW = 16.0
	}
	bw := refBW
	if c.observedLinkBW != nil {
		if obs := c.observedLinkBW[gpu]; obs > 0 {
			bw = obs
		}
	}
	if bw < 0.5 {
		bw = 0.5
	}
	// CRITICAL unit fix (#138): r.Demands is MMAT counts (0..255), NOT 64B cache-line
	// RDMA demands. Scale calibrated C_rem(BW_eff) = C_rem_ref * (16 / BW_eff) ns/count.
	scaledRem := uint64(math.Round(float64(base.Remote.Value) * (refBW / bw)))
	if scaledRem == 0 {
		scaledRem = 1
	}
	eff.Remote.Value = scaledRem

	if !c.cfg.Compressibility.Enabled {
		return eff, false
	}

	den := c.cfg.Compressibility.ScaleDen
	if den == 0 {
		den = 100
	}
	batchB, wireBytes, _ := c.maxBatchForFragmentLocked(page)
	if batchB < 1 {
		batchB = 1
	}
	// Never amortize per-batch control/RTT overhead over more pages than are
	// actually ready and contiguous in this 64 KiB fragment.
	effB := batchB
	if readyBatch < 1 {
		readyBatch = 1
	}
	if readyBatch < effB {
		effB = readyBatch
	}
	tCtrl := float64(c.cfg.Compressibility.BaseCtrlLatencyNS)
	if tCtrl == 0 {
		tCtrl = 3000
	}
	tRTT := float64(c.cfg.Compressibility.BaseRTTNS)
	if tRTT == 0 {
		tRTT = 500
	}
	tLocal := float64(c.cfg.Compressibility.BaseLocalCopyNS)
	if tLocal == 0 {
		tLocal = 250
	}
	pairs := float64(c.cfg.Compressibility.ConcurrencyPairs)
	if pairs < 1 {
		pairs = 1
	}
	// Uncompressed/baseline C_mig(BW_eff, B=1) for congestion-gated bypass.
	rawWireNS := 4096.0 / bw
	cMigRaw := (tCtrl+tRTT)/pairs + tLocal/pairs + rawWireNS
	if cMigRaw < 1 {
		cMigRaw = 1
	}

	switch hint {
	case HintHigh, HintModerate:
		if !congested {
			eff.Migration.Value = uint64(math.Round(cMigRaw))
			return eff, true
		}
		wireNS := float64(wireBytes) / bw
		cMig := (tCtrl+tRTT)/(float64(effB)*pairs) + tLocal/pairs + wireNS
		if cMig < 1 {
			cMig = 1
		}
		eff.Migration.Value = uint64(math.Round(cMig))
	case HintIncompressible:
		cMig := cMigRaw
		if c.cfg.Compressibility.BypassIncompressibleToRDMA {
			cMig = cMigRaw * float64(c.cfg.Compressibility.IncompressibleScaleNum) / float64(den)
			if cMig < cMigRaw {
				cMig = cMigRaw
			}
		}
		eff.Migration.Value = uint64(math.Round(cMig))
	default:
		// HintUntested: no compressibility evidence yet, so never assume batch
		// amortization (B>1) or concurrency pair discounts.
		cMig := tCtrl + tRTT + tLocal + rawWireNS
		if cMig < 1 {
			cMig = 1
		}
		eff.Migration.Value = uint64(math.Round(cMig))
	}
	return eff, false
}

// contiguousReadyRun returns the length of the contiguous VPN run containing
// page within the same 64 KiB PTE fragment (VPN >> 4) among candidates that are
// ready in the current submission.
func contiguousReadyRun(entries []mmp.Candidate, page PageKey) int {
	frag := page.VPN >> 4
	var vpns []uint64
	seen := false
	for _, e := range entries {
		if (e.VPN >> 4) != frag {
			continue
		}
		if e.VPN == page.VPN {
			seen = true
		}
		vpns = append(vpns, e.VPN)
	}
	if !seen || len(vpns) <= 1 {
		return 1
	}
	sort.Slice(vpns, func(i, j int) bool { return vpns[i] < vpns[j] })
	// Deduplicate in place.
	u := vpns[:0]
	for _, v := range vpns {
		if len(u) == 0 || u[len(u)-1] != v {
			u = append(u, v)
		}
	}
	idx := sort.Search(len(u), func(i int) bool { return u[i] >= page.VPN })
	if idx >= len(u) || u[idx] != page.VPN {
		return 1
	}
	lo := idx
	for lo > 0 && u[lo-1]+1 == u[lo] {
		lo--
	}
	hi := idx
	for hi+1 < len(u) && u[hi]+1 == u[hi+1] {
		hi++
	}
	return hi - lo + 1
}

// maxBatchForFragmentLocked computes the wire-budgeted batch size B for page's
// 64 KiB PTE fragment (VPN >> 4) under W_max (default 16,384 B):
//   - GRIT: B = 1
//   - Fair T2+Batch (UncompressedOnly): B <= 4 (4,096 B/pg)
//   - T3 (2-bit hint / measured extent): B = 4..16
func (c *Coordinator) maxBatchForFragmentLocked(page PageKey) (maxB int, estBytesPerPage uint64, hint uint8) {
	hint = c.effectiveHintLocked(page)
	if c.cfg.Policy == "grit" {
		return 1, 4096, hint
	}
	if !c.cfg.Batch.Enabled {
		return 1, 4096, hint
	}
	wMax := c.cfg.Batch.WireBudgetBytes
	if wMax == 0 {
		wMax = DefaultWireBudgetBytes
	}
	hardCap := c.cfg.Batch.MaxBatchPages
	if hardCap <= 0 {
		if c.cfg.Batch.UncompressedOnly {
			hardCap = 4
		} else {
			hardCap = 16
		}
	}
	if c.cfg.Batch.UncompressedOnly || !c.cfg.Compressibility.Enabled {
		estBytesPerPage = 4096
		b := int(wMax / estBytesPerPage)
		if b < 1 {
			b = 1
		}
		if b > hardCap {
			b = hardCap
		}
		return b, estBytesPerPage, hint
	}
	if fragExt := c.effectiveFragmentExtentsLocked(page); fragExt > 0 {
		estBytesPerPage = fragExt * 512
		if estBytesPerPage < 512 {
			estBytesPerPage = 512
		}
		if estBytesPerPage > 4096 {
			estBytesPerPage = 4096
		}
	} else {
		switch hint {
		case HintHigh:
			estBytesPerPage = 1024 // B = 16 at W_max = 16,384 B
		case HintModerate:
			estBytesPerPage = 2048 // B = 8 at W_max = 16,384 B
		default:
			estBytesPerPage = 4096 // B = 4 at W_max = 16,384 B
		}
	}
	b := int(wMax / estBytesPerPage)
	if b < 1 {
		b = 1
	}
	if b > hardCap {
		b = hardCap
	}
	return b, estBytesPerPage, hint
}

// MaxBatchSizeForPage returns the wire-budgeted batch size B for page's
// 64 KiB fragment (VPN >> 4): B=1 for GRIT, B<=4 for T2+Batch, B=4..16 for T3.
func (c *Coordinator) MaxBatchSizeForPage(page PageKey) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, _, _ := c.maxBatchForFragmentLocked(page)
	return b
}

// FormFragmentBatches groups Migrate decisions into contiguous 64 KiB-fragment
// (VPN >> 4) MigrationBatches within W_max = 16,384 B in strictly deterministic order.
func (c *Coordinator) FormFragmentBatches(decisions []Decision) []MigrationBatch {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.formFragmentBatchesLocked(decisions)
}

func (c *Coordinator) formFragmentBatchesLocked(decisions []Decision) []MigrationBatch {
	type migItem struct {
		d    Decision
		frag uint64
		from int
	}
	var items []migItem
	for _, d := range decisions {
		if d.Action != Migrate {
			continue
		}
		from := 0
		if d.From != nil {
			from = *d.From
		}
		items = append(items, migItem{d: d, frag: d.Request.Page.VPN >> 4, from: from})
	}
	if len(items) == 0 {
		return nil
	}
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.d.Request.Page.PID != b.d.Request.Page.PID {
			return a.d.Request.Page.PID < b.d.Request.Page.PID
		}
		if a.frag != b.frag {
			return a.frag < b.frag
		}
		if a.from != b.from {
			return a.from < b.from
		}
		if a.d.To != b.d.To {
			return a.d.To < b.d.To
		}
		return a.d.Request.Page.VPN < b.d.Request.Page.VPN
	})

	wMax := c.cfg.Batch.WireBudgetBytes
	if wMax == 0 {
		wMax = DefaultWireBudgetBytes
	}

	var batches []MigrationBatch
	var cur *MigrationBatch
	var curMaxB int
	var curEstPerPage uint64
	var curLastVPN uint64

	flush := func() {
		if cur != nil {
			cur.BatchSize = len(cur.Pages)
			batches = append(batches, *cur)
			cur = nil
		}
	}

	for _, it := range items {
		pk := it.d.Request.Page
		maxB, estPerPage, hint := c.maxBatchForFragmentLocked(pk)
		canExtend := cur != nil &&
			cur.PID == pk.PID &&
			cur.FragmentVPN == it.frag &&
			cur.From == it.from &&
			cur.To == it.d.To &&
			pk.VPN == curLastVPN+1 &&
			len(cur.Pages) < curMaxB &&
			cur.EstimatedBytes+curEstPerPage <= wMax
		if !canExtend {
			flush()
			cur = &MigrationBatch{
				PID:         pk.PID,
				FragmentVPN: it.frag,
				From:        it.from,
				To:          it.d.To,
				Hint:        hint,
			}
			curMaxB = maxB
			curEstPerPage = estPerPage
		}
		cur.Pages = append(cur.Pages, pk)
		cur.DecisionIDs = append(cur.DecisionIDs, it.d.ID)
		cur.PageMask |= uint16(1) << (pk.VPN & 0xF)
		cur.EstimatedBytes += curEstPerPage
		curLastVPN = pk.VPN
	}
	flush()
	return batches
}

// PlanFragmentBatch plans a contiguous 64 KiB-fragment batch starting from anchor
// among candidate pages within W_max = 16,384 B.
func (c *Coordinator) PlanFragmentBatch(anchor PageKey, candidates []PageKey) MigrationBatch {
	c.mu.Lock()
	defer c.mu.Unlock()
	frag := anchor.VPN >> 4
	maxB, estPerPage, hint := c.maxBatchForFragmentLocked(anchor)
	wMax := c.cfg.Batch.WireBudgetBytes
	if wMax == 0 {
		wMax = DefaultWireBudgetBytes
	}
	unique := make(map[PageKey]struct{}, len(candidates)+1)
	unique[anchor] = struct{}{}
	for _, k := range candidates {
		if k.PID == anchor.PID && (k.VPN>>4) == frag {
			unique[k] = struct{}{}
		}
	}
	sorted := make([]PageKey, 0, len(unique))
	for k := range unique {
		sorted = append(sorted, k)
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].VPN < sorted[j].VPN })
	mb := MigrationBatch{PID: anchor.PID, FragmentVPN: frag, Hint: hint}
	for _, k := range sorted {
		if len(mb.Pages) >= maxB || mb.EstimatedBytes+estPerPage > wMax {
			break
		}
		if len(mb.Pages) > 0 && k.VPN != mb.Pages[len(mb.Pages)-1].VPN+1 {
			break
		}
		mb.Pages = append(mb.Pages, k)
		mb.PageMask |= uint16(1) << (k.VPN & 0xF)
		mb.EstimatedBytes += estPerPage
	}
	mb.BatchSize = len(mb.Pages)
	return mb
}
func (c *Coordinator) gpu(g int) bool {
	for _, v := range c.cfg.GPUs {
		if v == g {
			return true
		}
	}
	return false
}
func (c *Coordinator) validPage(p PageKey) bool { return p.PID > 0 && p.VPN <= c.cfg.MaxVPN }
func (c *Coordinator) order(s mmp.Cause) error {
	if e := s.Validate(); e != nil {
		return e
	}
	if c.last != nil && (s.Sequence < c.last.Sequence || s.TimeS < c.last.TimeS) {
		return fmt.Errorf("PPC causal order decreases")
	}
	return nil
}
func (c *Coordinator) page(k PageKey) *record {
	r := c.pages[k]
	if r == nil {
		r = &record{PageState: PageState{Page: k, Demands: map[int]Estimate{}, Mappings: map[int]uint64{}}}
		c.pages[k] = r
	}
	return r
}

// RecordOwner consumes a causal observed snapshot. Owner changes invalidate
// pending proposals; reassignment additionally discards old page demand/waiters.
func (c *Coordinator) RecordOwner(o Ownership) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.validPage(o.Page) || o.Evidence == "" || (o.Owner != nil && *o.Owner != 0 && !c.gpu(*o.Owner)) {
		return fmt.Errorf("invalid ownership evidence")
	}
	fp := fingerprint(o)
	eventID := "owner:" + o.Cause.ID
	if old, ok := c.ownerEvents[eventID]; ok {
		if old != fp {
			return fmt.Errorf("ownership ID reused")
		}
		return nil
	}
	if e := c.order(o.Cause); e != nil {
		return e
	}
	if len(c.ownerEvents) >= c.cfg.MaxRequests {
		return fmt.Errorf("ownership ledger full")
	}
	if c.pages[o.Page] == nil && len(c.pages) >= c.cfg.MaxPages {
		return fmt.Errorf("PPC page capacity exhausted")
	}
	r := c.page(o.Page)
	changed := (r.Owner == nil) != (o.Owner == nil) || (r.Owner != nil && o.Owner != nil && *r.Owner != *o.Owner)
	if changed || o.Reassigned {
		if r.Revision == math.MaxUint64 {
			return fmt.Errorf("owner revision exhausted")
		}
		if r.Pending != nil {
			c.cancelPending(r, "owner_changed")
		}
		if r.Revision == math.MaxUint64 {
			return fmt.Errorf("owner revision exhausted")
		}
		r.Revision++
		r.Mappings = map[int]uint64{}
		if o.Reassigned {
			r.Demands = map[int]Estimate{}
			for i := range r.Waiting {
				r.Waiting[i].Invalidated = "page_reassigned"
			}
			r.RecentMigration = false
		}
	}
	r.Owner = ownerCopy(o.Owner)
	if r.HomeOwner == nil && o.Owner != nil {
		r.HomeOwner = ownerCopy(o.Owner)
	}
	r.OwnerEvidence = o.Evidence
	r.RecentUse = true
	c.ownerEvents[eventID] = fp
	c.last = &o.Cause
	return nil
}

// SetCapacity cannot overwrite a snapshot while logical reservations depend on it.
func (c *Coordinator) SetCapacity(v Capacity) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.gpu(v.GPU) || v.Evidence == "" {
		return fmt.Errorf("invalid capacity evidence")
	}
	id := "capacity:" + v.Cause.ID
	fp := fingerprint(v)
	if old, ok := c.ownerEvents[id]; ok {
		if old != fp {
			return fmt.Errorf("capacity ID reused")
		}
		return nil
	}
	if e := c.order(v.Cause); e != nil {
		return e
	}
	if len(c.ownerEvents) >= c.cfg.MaxRequests {
		return fmt.Errorf("evidence ledger full")
	}
	if old := c.capacities[v.GPU]; old != nil && old.Reserved > 0 {
		return fmt.Errorf("capacity has pending reservations")
	}
	cs := &capacityState{Capacity: clone(v)}
	if c.cfg.CompressedPool.Enabled && v.FreePages != nil {
		cs.pool = newPoolState(c.cfg.CompressedPool, *v.FreePages)
	}
	c.capacities[v.GPU] = cs
	c.ownerEvents[id] = fp
	c.last = &v.Cause
	return nil
}
func fingerprint(v interface{}) string { return stringJSON(v) }

// RecordLocalEstimate supplies causal owner-side MMAT evidence for an actually
// completed local access (Tier1) or accepted local lookup (GPU-page profile).
// It never fills requester estimates or issues actions.
// This opt-in native report closes the GPU-resident initialization gap:
// an owner may never generate a visibility fault/prediction for its own page.
func (c *Coordinator) RecordLocalEstimate(page PageKey, source mmp.Source, value uint64, proof *mmp.MonitorEvidence, cause mmp.Cause) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.validPage(page) || !c.gpu(source.GPU) || source.PID != page.PID || source.CU < 0 || source.CU >= c.cfg.CUs || value > c.cfg.CountMax || proof == nil || !proof.Label.NativeLocal() || proof.Token.Source != source || proof.Token.Generation == 0 || proof.Token.Allocation == 0 || proof.Token.Mapping == 0 || proof.Cause.Validate() != nil || proof.Cause.Sequence > cause.Sequence || proof.Cause.TimeS > cause.TimeS {
		return fmt.Errorf("invalid/future local owner estimate")
	}
	if err := cause.Validate(); err != nil {
		return err
	}
	id := "local_count:" + cause.ID
	fp := fingerprint(struct {
		Page   PageKey
		Source mmp.Source
		Value  uint64
		Proof  *mmp.MonitorEvidence
		Cause  mmp.Cause
	}{page, source, value, proof, cause})
	if old, ok := c.ownerEvents[id]; ok {
		if old != fp {
			return fmt.Errorf("local owner count ID reused")
		}
		return nil
	}
	if len(c.ownerEvents) >= c.cfg.MaxRequests {
		return fmt.Errorf("local owner evidence bound exceeded")
	}
	if err := c.order(cause); err != nil {
		return err
	}
	r := c.pages[page]
	if r == nil || r.Owner == nil || *r.Owner != source.GPU {
		return fmt.Errorf("local count report lacks matching owner evidence")
	}
	r.Demands[source.GPU] = Estimate{Value: countCopy(&value), Evidence: string(proof.Label), Monitor: clone(proof), Cause: cause, CU: source.CU}
	c.ownerEvents[id] = fp
	c.last = &cause
	return nil
}

// SubmitPrediction accepts the actual MMP object. A known checkpoint estimate
// without live monitor metadata needs an explicit synthetic fixture provenance.
func (c *Coordinator) SubmitPrediction(p mmp.Prediction, fallback string) (Batch, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stats.Batches++
	out := Batch{Source: p.Source, Sequence: p.Sequence, RequestID: p.RequestID, Entries: []Decision{}}
	reject := func(e error) (Batch, error) { c.stats.RejectedBatches++; return out, e }
	if !c.gpu(p.GPU) || p.CU < 0 || p.CU >= c.cfg.CUs || p.PID == 0 || p.RequestID == "" || mmp.ValidateTriggerEvidence(p.Event, p.Kind, p.Visibility) != nil || mmp.ValidateMigrationCause(p.Event, p.Kind, p.Migration) != nil {
		return reject(fmt.Errorf("invalid prediction identity/source"))
	}
	stamp := batchCause(p)
	if e := stamp.Validate(); e != nil {
		return reject(e)
	}
	if p.Suppressed {
		if p.Initiating != nil || len(p.Candidates) != 0 {
			return reject(fmt.Errorf("suppressed prediction contains requests"))
		}
		out.Suppressed = true
		c.stats.SuppressedBatches++
		return out, nil
	}
	if p.Initiating == nil || p.Initiating.VPN != p.VPN || len(p.Candidates) > 100 {
		return reject(fmt.Errorf("invalid initiating/candidate population"))
	}
	key := keyOf(p)
	fp := fingerprint(p) + "/" + fallback
	if previous, ok := c.requests[key]; ok {
		if previous.Fingerprint != fp {
			return reject(fmt.Errorf("prediction identity reused"))
		}
		out.Duplicate = true
		c.stats.DuplicateBatches++
		for _, d := range previous.Batch.Entries {
			d.Action = NoOp
			d.Reason = "duplicate_request"
			d.ID = ""
			out.Entries = append(out.Entries, d)
		}
		return clone(out), nil
	}
	if e := c.order(stamp); e != nil {
		return reject(e)
	}
	if len(c.requests) >= c.cfg.MaxRequests {
		return reject(fmt.Errorf("request ledger exhausted"))
	}
	entries := []mmp.Candidate{}
	seen := map[uint64]mmp.Candidate{}
	var newPages int
	var duplicates uint64
	for _, entry := range append([]mmp.Candidate{*p.Initiating}, p.Candidates...) {
		if !c.validPage(PageKey{p.PID, entry.VPN}) {
			return reject(fmt.Errorf("invalid candidate VPN"))
		}
		if old, ok := seen[entry.VPN]; ok {
			if fingerprint(old) != fingerprint(entry) {
				return reject(fmt.Errorf("conflicting duplicate candidate"))
			}
			duplicates++
			continue
		}
		if entry.EstimatedAccesses != nil {
			proof := entry.EstimateEvidence
			if proof != nil {
				if !proof.Label.Valid() || proof.Token.Source != p.Source || proof.Token.Generation == 0 || proof.Token.VPN > c.cfg.MaxVPN || proof.Cause.Sequence > p.Sequence || proof.Cause.TimeS > p.TimeS || proof.Cause.Validate() != nil {
					return reject(fmt.Errorf("invalid/future estimate provenance"))
				}
			} else if p.Kind != mmp.Synthetic || (fallback != "synthetic_checkpoint" && fallback != "synthetic_ppc_fixture") {
				return reject(fmt.Errorf("known estimate has no explicit provenance"))
			}
		}
		seen[entry.VPN] = entry
		entries = append(entries, entry)
		if c.pages[PageKey{p.PID, entry.VPN}] == nil {
			newPages++
		}
	}
	if len(c.pages)+newPages > c.cfg.MaxPages {
		return reject(fmt.Errorf("PPC page capacity exhausted"))
	}
	c.stats.DuplicatePages += duplicates
	c.last = &stamp
	// Pre-populate the 89-FF sliding-window Congestion Gate with all remote
	// pages present in this prediction batch so sustained stride bursts open
	// immediately while tiny short bursts stay gated.
	if c.cfg.Compressibility.CongestionGateEnabled {
		for _, entry := range entries {
			page := PageKey{p.PID, entry.VPN}
			if r := c.pages[page]; r == nil || r.Owner == nil || *r.Owner != p.GPU {
				c.recordCongestionPageLocked(p.GPU, page, p.TimeS)
			}
		}
	}
	for _, entry := range entries {
		page := PageKey{p.PID, entry.VPN}
		r := c.page(page)
		value := countCopy(entry.EstimatedAccesses)
		if value != nil && *value > c.cfg.CountMax {
			*value = c.cfg.CountMax
		}
		evidence := "unknown_from_mmp"
		if value != nil {
			evidence = fallback
			if entry.EstimateEvidence != nil {
				evidence = string(entry.EstimateEvidence.Label)
			}
		}
		r.Demands[p.GPU] = Estimate{Value: value, Evidence: evidence, Monitor: clone(entry.EstimateEvidence), Cause: stamp, CU: p.CU}
		r.RecentUse = true
		req := Request{Event: p.Event, Kind: p.Kind, Page: page, Speculative: entry.VPN != p.VPN, Reported: countCopy(entry.EstimatedAccesses)}
		c.stats.InputPages++
		d := c.decideWithReadyBatch(r, req, stamp, true, contiguousReadyRun(entries, page))
		out.Entries = append(out.Entries, d)
	}
	if c.cfg.Batch.Enabled && len(out.Entries) > 0 {
		out.MigrationBatches = c.formFragmentBatchesLocked(out.Entries)
		byID := make(map[string]MigrationBatch, len(out.Entries))
		for _, mb := range out.MigrationBatches {
			for _, id := range mb.DecisionIDs {
				byID[id] = mb
			}
		}
		for i := range out.Entries {
			if mb, ok := byID[out.Entries[i].ID]; ok {
				out.Entries[i].BatchSize = mb.BatchSize
				out.Entries[i].FragmentMask = mb.PageMask
				if r := c.pages[out.Entries[i].Request.Page]; r != nil && r.Pending != nil && r.Pending.ID == out.Entries[i].ID {
					r.Pending.BatchSize = mb.BatchSize
					r.Pending.FragmentMask = mb.PageMask
				}
			}
		}
	}
	c.requests[key] = requestRecord{Fingerprint: fp, Batch: clone(out)}
	return clone(out), nil
}

func (c *Coordinator) decide(r *record, req Request, cause mmp.Cause, queue bool) Decision {
	return c.decideWithReadyBatch(r, req, cause, queue, 1)
}

func (c *Coordinator) decideWithReadyBatch(r *record, req Request, cause mmp.Cause, queue bool, readyBatch int) Decision {
	if c.cfg.Policy == "grit" {
		return c.decideGRIT(r, req, cause, queue)
	}
	c.stats.Evaluations++
	d := Decision{Request: req, Cause: cause, From: ownerCopy(r.Owner), UsedRequesterEstimate: countCopy(r.Demands[req.Event.GPU].Value)}
	d.To = -1
	if r.Owner != nil {
		d.To = *r.Owner
	}
	finish := func(a Action, reason string) Decision {
		d.Action = a
		d.Reason = reason
		switch a {
		case NoOp:
			c.stats.NoOps++
		case Defer:
			c.stats.Defers++
		case Reject:
			c.stats.Rejects++
		}
		return d
	}
	if req.Invalidated != "" {
		return finish(Reject, req.Invalidated)
	}
	if r.Pending != nil {
		d.RelatedPending = r.Pending.ID
		if queue {
			r.Waiting = append(r.Waiting, req)
		}
		return finish(Defer, "pending_action")
	}
	if r.Owner == nil {
		return finish(Defer, "unknown_owner")
	}
	requester := req.Event.GPU
	owner := *r.Owner
	// MMP Stride-Driven Async Local Unpack Policy: when a PoolResident page on
	// requester is targeted by an MMP stride prediction (Speculative, cap <= 2)
	// or a demand access (Demand), emit PromoteLocalPool to move it P -> U (NoDup).
	if owner == requester {
		if cap := c.capacities[requester]; cap != nil && cap.pool != nil && cap.pool.isPoolResident(r.Page) {
			entry := cap.pool.entries[r.Page]
			kind := PromoteDemand
			reasonProm := "pool_promote_demand"
			if req.Speculative {
				kind = PromoteSpeculative
				reasonProm = "pool_promote_speculative"
				if cap.pool.speculativeInFlight() >= cap.pool.cfg.MaxSpeculativeUnpacks {
					cap.pool.speculativeCapped++
					c.stats.PoolSpeculativeCapped++
					return finish(NoOp, "pool_speculative_cap_reached")
				}
			}
			d.To = requester
			d.PromoteKind = kind
			d.CompressedBytes = entry.CompressedBytes
			if vic := cap.pool.peekCompressibleVictimExcluding(r.Page); vic != nil {
				vk := vic.Page
				d.DemoteVictim = &vk
			}
			return c.propose(r, d, PromoteLocalPool, reasonProm, finish)
		}
		if cap := c.capacities[requester]; cap != nil && cap.pool != nil {
			cap.pool.touch(r.Page)
		}
		r.HotBit = true
	}
	destination := requester
	reason := "cpu_first_touch_logical"
	var effCosts Costs
	var highestDemand uint64
	if owner != 0 {
		// LIBRA Sec. IV-C2: missing (nil) source or requester estimates default
		// to 0 during Equation 2 evaluation instead of deferring indefinitely.
		// Stored Demands entries retain nil to preserve unknown-vs-zero provenance.
		var ownerCount uint64
		if v := r.Demands[owner].Value; v != nil {
			ownerCount = *v
		}
		if estimate := r.Demands[owner]; estimate.Monitor != nil && estimate.Monitor.Label.NativeLocal() {
			receipt := clone(estimate)
			d.UsedSourceEvidence = &receipt
		}
		if c.cfg.Costs == nil {
			return finish(Defer, "unknown_cost")
		}
		destination = owner
		highest := ownerCount
		for _, g := range c.cfg.GPUs {
			var v uint64
			if p := r.Demands[g].Value; p != nil {
				v = *p
			}
			if v > highest || (v == highest && destination != owner && g < destination) {
				highest = v
				destination = g
			}
		}
		highestDemand = highest
		hint := c.effectiveHintLocked(r.Page)
		congested := c.isRequesterCongestedLocked(requester, cause.TimeS)
		effectiveCosts, costGateBypassed := c.effectiveCostsForLinkHintAndBatch(*c.cfg.Costs, r.Page, requester, hint, congested, readyBatch)
		effCosts = effectiveCosts
		if costGateBypassed && destination != owner {
			c.stats.PTECostGateBypassed++
		}
		if c.cfg.Compressibility.Enabled || c.cfg.Compressibility.LinkBWGateEnabled {
			d.CompressibilityHint = hint
			d.EffectiveMigrationCost = effectiveCosts.Migration.Value
		}
		_, baseProfitable, _ := Equation2(*c.cfg.Costs, ownerCount, highest)
		benefit, profitable, _ := Equation2(effectiveCosts, ownerCount, highest)
		d.Benefit = benefit
		d.CostUnit = c.cfg.Costs.Remote.Unit
		if destination != owner && profitable && !r.RecentMigration {
			reason = "benefit_exceeds_cost"
			if c.cfg.Compressibility.Enabled && !baseProfitable {
				reason = "compressibility_hint_unlocked"
				c.stats.HintUnlockedMigrations++
			}
		} else {
			reason = "not_profitable"
			if c.cfg.Compressibility.Enabled && hint == HintIncompressible && destination != owner && baseProfitable && !profitable && !r.RecentMigration {
				reason = "incompressible_rdma_bypass"
				c.stats.IncompressibleRDMABypass++
			}
			if destination == owner {
				reason = "owner_has_highest_demand"
			}
			if r.RecentMigration {
				reason = "recent_migration"
			}
			if requester == owner {
				return finish(NoOp, "already_local:"+reason)
			}
			if r.Mappings[requester] == r.Revision && r.Revision != 0 {
				return finish(NoOp, "remote_mapping_already_confirmed")
			}
			// Closed-loop 2-bit PTE feedback: if this page is still Untested (00),
			// uncompressed migration was not profitable, BUT compressed migration
			// (under HintHigh) WOULD be profitable (and the Congestion Gate is open),
			// install MapRemotePTEOnly now and retain a causal waiter in the same
			// 64 KiB fragment (VPN >> 4) to re-evaluate Equation 2 once the first RDMA
			// DataReadyRsp resolves the 2-bit hint (00 -> 01/10/11).
			awaitHint := false
			if c.cfg.Compressibility.Enabled && congested && queue && hint == HintUntested && destination != owner && !r.RecentMigration && (r.Page.VPN>>4) == (req.Event.VPN>>4) {
				highCosts, _ := c.effectiveCostsForLinkHintAndBatch(*c.cfg.Costs, r.Page, requester, HintHigh, true, readyBatch)
				if _, highProfitable, _ := Equation2(highCosts, ownerCount, highest); highProfitable {
					awaitHint = true
				}
			}
			destination = owner
			d.To = owner
			if status := c.mappingStatus(requester); status != "" {
				if status == "mapping_unsupported" {
					return finish(Reject, status)
				}
				return finish(Defer, status)
			}
			dec := c.propose(r, d, MapRemotePTEOnly, reason, finish)
			if awaitHint && dec.Action == MapRemotePTEOnly {
				r.Waiting = append(r.Waiting, req)
				r.AwaitingHint = true
			}
			return dec
		}
	}
	d.To = destination
	d.NeedsRequesterMapping = requester != destination
	capacity := c.capacities[destination]
	if capacity == nil || capacity.FreePages == nil {
		return finish(Defer, "unknown_capacity")
	}
	if capacity.pool != nil {
		hint := c.effectiveHintLocked(r.Page)
		fragExt := c.effectiveFragmentExtentsLocked(r.Page)
		reserveExt := capacity.pool.reserveExtentsForPage(hint, fragExt)
		if !capacity.pool.canAdmit(reserveExt, hint) {
			// If physical HBM has unsettled in-flight migrations (whose actual
			// compressed extent counts have not yet been measured/committed) OR
			// this page is still Untested (00), install MapRemotePTEOnly now and
			// park a causal waiter to re-evaluate once pending migrations settle
			// or the first returning 64 B RDMA line resolves compressibility.
			if queue && owner != 0 && requester != owner && (hint == HintUntested || len(capacity.pool.pending) > 0) {
				if status := c.mappingStatus(requester); status == "" {
					d.To = owner
					reasonWait := "pool_await_capacity"
					if hint == HintUntested {
						reasonWait = "pool_await_compressibility_hint"
					}
					dec := c.propose(r, d, MapRemotePTEOnly, reasonWait, finish)
					if dec.Action == MapRemotePTEOnly {
						r.Waiting = append(r.Waiting, req)
						r.AwaitingCapacityGPU = destination
						if hint == HintUntested {
							r.AwaitingHint = true
						} else {
							r.AwaitingCapacity = true
						}
					}
					return dec
				}
			}
			return finish(Reject, "out_of_capacity")
		}
		d.ReservedExtents = reserveExt
	} else {
		if *capacity.FreePages <= capacity.Reserved {
			// Fair T2 cost-aware eviction when pool is disabled and FreePages == 0:
			// (N_new - N_vic) * C_rem > C_evict + C_mig && !RecentMigration
			if c.cfg.Eviction.Enabled && owner != 0 && destination == requester && c.cfg.Costs != nil {
				cEvict := c.cfg.Eviction.EvictCostNS
				if cEvict == 0 {
					cEvict = c.cfg.Costs.Migration.Value
				}
				if c.cfg.Compressibility.LinkBWGateEnabled && effCosts.Remote.Value > 0 && c.cfg.Costs.Remote.Value > 0 {
					refBW := c.cfg.Compressibility.ReferenceLinkBWGBps
					if refBW <= 0 {
						refBW = 16.0
					}
					bw := refBW
					if c.observedLinkBW != nil && c.observedLinkBW[requester] > 0 {
						bw = c.observedLinkBW[requester]
					}
					cEvict = uint64(math.Round(float64(cEvict) * (refBW / bw)))
				}
				if vic := c.findT2EvictVictimLocked(destination, r.Page, highestDemand, effCosts.Remote.Value, cEvict, effCosts.Migration.Value); vic != nil {
					vk := *vic
					d.EvictVictim = &vk
					c.stats.T2Evictions++
					reason = "benefit_exceeds_cost_evict"
				} else {
					return finish(Reject, "out_of_capacity")
				}
			} else {
				return finish(Reject, "out_of_capacity")
			}
		}
	}
	if status := c.mappingStatus(requester); status != "" {
		if status == "mapping_unsupported" {
			return finish(Reject, status)
		}
		return finish(Defer, status)
	}
	return c.propose(r, d, Migrate, reason, finish)
}
func (c *Coordinator) mappingStatus(g int) string {
	v := c.capacities[g]
	if v == nil || v.CanMap == nil {
		return "unknown_mapping_support"
	}
	if !*v.CanMap {
		return "mapping_unsupported"
	}
	return ""
}
func (c *Coordinator) findT2EvictVictimLocked(gpu int, incoming PageKey, nNew, cRem, cEvict, cMig uint64) *PageKey {
	cap := c.capacities[gpu]
	if cap == nil {
		return nil
	}
	var best *PageKey
	var bestDem uint64
	var bestRecent bool
	for _, k := range c.sortedPages() {
		if k == incoming {
			continue
		}
		vr := c.pages[k]
		if vr == nil || vr.Owner == nil || *vr.Owner != gpu || vr.Pending != nil || vr.RecentMigration {
			continue
		}
		if cap.evictVictims != nil {
			if _, taken := cap.evictVictims[k]; taken {
				continue
			}
		}
		var nVic uint64
		if v := vr.Demands[gpu].Value; v != nil {
			nVic = *v
		}
		if nNew <= nVic {
			continue
		}
		// Exact wide arithmetic: (N_new - N_vic) * C_rem > C_evict + C_mig
		diff := new(big.Int).SetUint64(nNew - nVic)
		benefit := new(big.Int).Mul(diff, new(big.Int).SetUint64(cRem))
		cost := new(big.Int).Add(new(big.Int).SetUint64(cEvict), new(big.Int).SetUint64(cMig))
		if benefit.Cmp(cost) <= 0 {
			continue
		}
		if best == nil || nVic < bestDem || (nVic == bestDem && bestRecent && !vr.RecentUse) {
			kc := k
			best = &kc
			bestDem = nVic
			bestRecent = vr.RecentUse
		}
	}
	return best
}

func (c *Coordinator) propose(r *record, d Decision, a Action, reason string, finish func(Action, string) Decision) Decision {
	if c.serial == math.MaxUint64 || int(c.stats.Proposals) >= c.cfg.MaxActions {
		return finish(Reject, "decision_capacity_exhausted")
	}
	c.serial++
	d.ID = fmt.Sprintf("ppc-%d", c.serial)
	d.Action = a
	d.Reason = reason
	switch a {
	case Migrate:
		cap := c.capacities[d.To]
		cap.Reserved++
		if d.EvictVictim != nil {
			if cap.evictReserved == nil {
				cap.evictReserved = map[string]PageKey{}
				cap.evictVictims = map[PageKey]string{}
			}
			cap.evictReserved[d.ID] = *d.EvictVictim
			cap.evictVictims[*d.EvictVictim] = d.ID
		}
		if p := cap.pool; p != nil {
			res := d.ReservedExtents
			if res == 0 {
				res = p.cfg.ExtentsPerFrame
				d.ReservedExtents = res
			}
			p.reservedExtents += res
			p.pending[d.ID] = pendingPoolReservation{Page: d.Request.Page, ReservedExt: res}
		}
		c.stats.MigrationProposals++
	case PromoteLocalPool:
		if cap := c.capacities[d.To]; cap != nil && cap.pool != nil {
			cap.pool.pendingPromotes[d.ID] = d.PromoteKind
		}
	case DemoteLocalPool:
		// No extra capacity reservation needed; demotion only shrinks footprint.
	default:
		c.stats.MappingProposals++
	}
	r.Pending = &d
	c.stats.Proposals++
	return d
}

// Snapshot returns a deep copy; proposal creation itself never changes owner.
func (c *Coordinator) Snapshot(k PageKey) (PageState, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	r := c.pages[k]
	if r == nil {
		return PageState{}, false
	}
	return clone(r.PageState), true
}

// HasPending reads the original readiness condition without cloning a page's
// complete FIFO on every simulator event. It grants no execution authority.
func (c *Coordinator) HasPending(k PageKey) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hasPendingLocked(k)
}

func (c *Coordinator) hasPendingLocked(k PageKey) bool {
	r := c.pages[k]
	if r == nil {
		return false
	}
	if r.Pending != nil {
		return true
	}
	// If waiting for causal 2-bit PTE/fragment hint resolution from the
	// returning RDMA response, stay parked until hint transitions away from 00.
	if r.AwaitingHint && c.effectiveHintLocked(k) == HintUntested {
		return true
	}
	// If waiting for unsettled in-flight migrations to settle into compressed
	// HBM extents (either directly via AwaitingCapacity or after AwaitingHint
	// resolves under pool pressure), stay parked while pending migrations exist
	// and capacity is not yet available. Once either capacity opens OR all
	// pending migrations complete (len(pending)==0), wake immediately.
	if r.AwaitingCapacity || (r.AwaitingHint && r.AwaitingCapacityGPU > 0) {
		if cap := c.capacities[r.AwaitingCapacityGPU]; cap != nil && cap.pool != nil && len(cap.pool.pending) > 0 {
			hint := c.effectiveHintLocked(k)
			fragExt := c.effectiveFragmentExtentsLocked(k)
			reserveExt := cap.pool.reserveExtentsForPage(hint, fragExt)
			if !cap.pool.canAdmit(reserveExt, hint) {
				return true
			}
		}
	}
	return false
}

// SnapshotStats reconciles pending actions/queued identities with terminal counts.
func (c *Coordinator) SnapshotStats() Stats {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.stats
	for _, r := range c.pages {
		if r.Pending != nil {
			s.Pending++
		}
		s.Waiting += uint64(len(r.Waiting))
	}
	return s
}
