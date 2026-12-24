// Literature Provenance:
//   - GRIT (Wang et al., HPCA '24): fine-grained dynamic page placement baseline
//     using Page-Access Cache (PA-Cache) backed by PA-Table, R/W-aware scheme
//     selection, access-counter-gated migration, and 8-page neighboring-aware
//     prediction.
//     Ref: docs/references/2024_HPCA_GRIT_Wang.pdf
//
// Modeling Limitations (explicitly documented):
//  1. Single-owner MMU adaptation: the underlying MGPUSim/Akita page table has
//     a single physical owner per page, so multi-reader read-only duplication
//     cannot install two independent resident copies. Read-only multi-reader
//     pages therefore use non-destructive shared remote mapping
//     (MapRemotePTEOnly, reason "grit_ro_shared_remote_map") rather than
//     emitting a destructive Migrate labeled as a duplicate copy.
//  2. Missing R/W flag on mmp.Event / mmp.Cause: neither mmp.Event nor
//     mmp.Cause carries a read/write access-type bit. Untagged demand faults
//     are therefore tracked conservatively without fabricating write counts:
//     if multiple distinct GPUs read the page with no observed writes (via
//     RecordGRITAccess), it uses shared remote mapping; if only a single
//     remote requester accesses the page with no write counts available, it
//     falls back to fault-triggered reactive migration after FaultThreshold
//     (default 4) remote faults. When write counts are supplied via
//     RecordGRITAccess, migration is gated on single-dominant-writer status
//     and AccessCounterThreshold (default 256).
//  3. Complete independence from LIBRA: decideGRIT never reads r.Demands
//     (MMAT estimates) and never attaches UsedSourceEvidence.
package ppc

import (
	"math"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
)

type gritScheme uint8

const (
	gritSchemeUnclassified gritScheme = iota
	gritSchemeRemoteMap               // read-only multi-reader or contended shared remote mapping
	gritSchemeMigrate                 // access-counter-gated or fault-triggered migration
)

type neighborGroupKey struct {
	PID     uint64
	BaseVPN uint64 // aligned base VPN for NeighborGroupPages (default 8-page group)
}

// gritPAEntry models a single Page-Access Cache (PA-Cache) / PA-Table entry
// from GRIT (HPCA '24). Hardware footprint of the 64-entry PA-Cache is ~352 B;
// evicted entries are written back to the backing paTable instead of discarded.
type gritPAEntry struct {
	Page           PageKey
	RemoteFaults   map[int]uint64
	WriteCounts    map[int]uint64
	AccessCounts   map[int]uint64
	Readers        map[int]bool
	Writers        map[int]bool
	HasWrite       bool
	Scheme         gritScheme
	SchemeHint     gritScheme
	MigrationCount uint64
	LastTick       uint64
}

func pageKeyLess(a, b PageKey) bool {
	if a.PID != b.PID {
		return a.PID < b.PID
	}
	return a.VPN < b.VPN
}

func (c *Coordinator) neighborGroupRange(page PageKey) (uint64, uint64) {
	groupPages := c.cfg.GRIT.NeighborGroupPages
	if groupPages == 0 {
		groupPages = 8
	}
	if groupPages&(groupPages-1) == 0 {
		return page.VPN &^ (groupPages - 1), groupPages
	}
	return (page.VPN / groupPages) * groupPages, groupPages
}

func (c *Coordinator) neighborHintLocked(page PageKey) gritScheme {
	if c.gritNeighborHints == nil {
		return gritSchemeUnclassified
	}
	base, _ := c.neighborGroupRange(page)
	return c.gritNeighborHints[neighborGroupKey{PID: page.PID, BaseVPN: base}]
}

func (c *Coordinator) propagateNeighborSchemeLocked(page PageKey, scheme gritScheme) {
	if scheme == gritSchemeUnclassified {
		return
	}
	base, groupPages := c.neighborGroupRange(page)
	if c.gritNeighborHints == nil {
		c.gritNeighborHints = map[neighborGroupKey]gritScheme{}
	}
	c.gritNeighborHints[neighborGroupKey{PID: page.PID, BaseVPN: base}] = scheme
	end := base + groupPages
	if end < base {
		end = math.MaxUint64
	}
	for k, e := range c.paCache {
		if k.PID == page.PID && k.VPN >= base && k.VPN < end && k.VPN != page.VPN {
			e.SchemeHint = scheme
		}
	}
	for k, e := range c.paTable {
		if k.PID == page.PID && k.VPN >= base && k.VPN < end && k.VPN != page.VPN {
			e.SchemeHint = scheme
		}
	}
}

func (c *Coordinator) lookupOrInsertPA(page PageKey) *gritPAEntry {
	if c.paCache == nil {
		c.paCache = map[PageKey]*gritPAEntry{}
	}
	if c.paTable == nil {
		c.paTable = map[PageKey]*gritPAEntry{}
	}
	c.paClock++
	if e, ok := c.paCache[page]; ok {
		e.LastTick = c.paClock
		return e
	}
	// Evict LRU entry if bounded PA-Cache is full, writing state back to paTable.
	maxEntries := c.cfg.GRIT.PACacheEntries
	if maxEntries <= 0 {
		maxEntries = 64
	}
	if len(c.paCache) >= maxEntries {
		var victim PageKey
		var victimEntry *gritPAEntry
		first := true
		for k, v := range c.paCache {
			if first || v.LastTick < victimEntry.LastTick ||
				(v.LastTick == victimEntry.LastTick && pageKeyLess(k, victim)) {
				victim = k
				victimEntry = v
				first = false
			}
		}
		c.paTable[victim] = victimEntry
		delete(c.paCache, victim)
	}
	// Reload previously evicted entry from backing paTable to preserve tracking state.
	if e, ok := c.paTable[page]; ok {
		delete(c.paTable, page)
		e.LastTick = c.paClock
		if e.SchemeHint == gritSchemeUnclassified {
			e.SchemeHint = c.neighborHintLocked(page)
		}
		c.paCache[page] = e
		return e
	}
	e := &gritPAEntry{
		Page:         page,
		RemoteFaults: map[int]uint64{},
		WriteCounts:  map[int]uint64{},
		AccessCounts: map[int]uint64{},
		Readers:      map[int]bool{},
		Writers:      map[int]bool{},
		SchemeHint:   c.neighborHintLocked(page),
		LastTick:     c.paClock,
	}
	c.paCache[page] = e
	return e
}

// RecordGRITAccess records optional R/W-aware access telemetry directly into
// GRIT's independent PA-Cache / PA-Table without consulting or mutating LIBRA's
// MMAT Demands. Use when an upstream trace/hook provides read/write intent.
func (c *Coordinator) RecordGRITAccess(page PageKey, gpu int, isWrite bool, count uint64) {
	if !c.validPage(page) || !c.gpu(gpu) || count == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	pa := c.lookupOrInsertPA(page)
	pa.AccessCounts[gpu] += count
	if isWrite {
		pa.HasWrite = true
		pa.Writers[gpu] = true
		pa.WriteCounts[gpu] += count
	} else {
		pa.Readers[gpu] = true
	}
}

func (c *Coordinator) isDominantWriter(pa *gritPAEntry, requester int) bool {
	reqWrites := pa.WriteCounts[requester]
	if reqWrites == 0 {
		return false
	}
	for gpu, w := range pa.WriteCounts {
		if gpu != requester && w >= reqWrites {
			return false
		}
	}
	return true
}

// decideGRIT implements the faithful GRIT (HPCA '24) reactive page placement
// baseline on the exact same native DemandVisibility and MigrationEpochs
// hardware as LIBRA and CompFetch-SDMA, completely independent of LIBRA's
// MMAT estimates and InvalidateMonitor.
//
// Key GRIT architectural properties preserved:
//  1. Reactive only: ignores speculative stride prefetch candidates (no MMP lookahead).
//  2. Uncompressed transfers: transfers full 4 KiB uncompressed pages on migration.
//  3. Bounded 64-entry PA-Cache backed by paTable: LRU evictions write state back.
//  4. R/W-aware scheme selection after FaultThreshold (default 4) remote faults:
//     - Read-only multi-reader pages -> non-destructive MapRemotePTEOnly
//       (single-owner MMU adaptation; never emits a destructive duplicate Migrate).
//     - Written pages -> single-dominant-writer + AccessCounterThreshold (256)
//       gated Migrate (otherwise shared MapRemotePTEOnly).
//     - Untagged single-requester pages (no R/W flag on mmp.Event/mmp.Cause) ->
//       fault-triggered reactive Migrate after FaultThreshold (4) remote faults.
//  5. 8-page Neighboring-Aware Prediction (groupBase = VPN &^ (groupPages-1)):
//     once a page transitions scheme, neighboring entries in paCache/paTable
//     and future lookups in that group inherit the hint deterministically.
func (c *Coordinator) decideGRIT(r *record, req Request, cause mmp.Cause, queue bool) Decision {
	c.stats.Evaluations++
	d := Decision{
		Request: req,
		Cause:   cause,
		From:    ownerCopy(r.Owner),
	}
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
	// GRIT is strictly reactive: no speculative prefetching ahead of demand faults.
	if req.Speculative {
		return finish(NoOp, "grit_reactive_no_prefetch")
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
	if requester == owner {
		return finish(NoOp, "grit_already_local")
	}

	pa := c.lookupOrInsertPA(r.Page)
	pa.RemoteFaults[requester]++
	pa.AccessCounts[requester]++
	// Note: mmp.Event and mmp.Cause carry no read/write flag. Track the actual
	// faulting GPU in Readers without blindly marking owner as a reader, so
	// multi-reader RO classification reflects observed sharing (or explicit
	// RecordGRITAccess calls).
	pa.Readers[requester] = true

	faultThreshold := c.cfg.GRIT.FaultThreshold
	if faultThreshold == 0 {
		faultThreshold = 4
	}
	accessThreshold := c.cfg.GRIT.AccessCounterThreshold
	if accessThreshold == 0 {
		accessThreshold = 256
	}

	remoteMapFallback := func(reason string) Decision {
		if r.Mappings[requester] == r.Revision && r.Revision != 0 {
			return finish(NoOp, "remote_mapping_already_confirmed")
		}
		d.To = owner
		if status := c.mappingStatus(requester); status != "" {
			if status == "mapping_unsupported" {
				return finish(Reject, status)
			}
			return finish(Defer, status)
		}
		c.stats.GRITRemoteMapThrash++
		return c.propose(r, d, MapRemotePTEOnly, reason, finish)
	}

	migratePage := func(reason string) Decision {
		d.To = requester
		capacity := c.capacities[requester]
		if capacity == nil || capacity.FreePages == nil {
			return finish(Defer, "unknown_capacity")
		}
		if *capacity.FreePages <= capacity.Reserved {
			if c.cfg.Eviction.Enabled && owner != 0 && capacity.pool == nil {
				thrashLimit := c.cfg.Eviction.ThrashLimit
				if c.cfg.GRIT.ThrashLimit > 0 {
					thrashLimit = c.cfg.GRIT.ThrashLimit
				}
				if thrashLimit == 0 {
					thrashLimit = 2
				}
				if pa.MigrationCount >= thrashLimit {
					return remoteMapFallback("grit_thrash_remote_map")
				}
				if vic := c.findGRITBimodalCLOCKVictimLocked(requester, r.Page); vic != nil {
					if status := c.mappingStatus(requester); status != "" {
						if status == "mapping_unsupported" {
							return finish(Reject, status)
						}
						return finish(Defer, status)
					}
					vk := *vic
					d.EvictVictim = &vk
					pa.MigrationCount++
					pa.Scheme = gritSchemeMigrate
					c.propagateNeighborSchemeLocked(r.Page, gritSchemeMigrate)
					c.stats.GRITReactiveMigrations++
					c.stats.GRITEvictions++
					return c.propose(r, d, Migrate, "grit_evict_migrate", finish)
				}
			}
			// Under VRAM oversubscription/capacity exhaustion with no eligible victim, GRIT falls back to remote-map.
			return remoteMapFallback("grit_capacity_remote_map")
		}
		if status := c.mappingStatus(requester); status != "" {
			if status == "mapping_unsupported" {
				return finish(Reject, status)
			}
			return finish(Defer, status)
		}
		pa.MigrationCount++
		pa.Scheme = gritSchemeMigrate
		c.propagateNeighborSchemeLocked(r.Page, gritSchemeMigrate)
		c.stats.GRITReactiveMigrations++
		return c.propose(r, d, Migrate, reason, finish)
	}

	// CPU first-touch: migrate directly to requesting GPU.
	if owner == 0 {
		return migratePage("grit_first_touch_migrate")
	}

	multiReaderRO := !pa.HasWrite && len(pa.Readers) >= 2

	// Direct multi-reader read-only evidence takes priority over neighbor hints
	// after FaultThreshold (or immediately if the page/neighbor already classifies as remote-map).
	if multiReaderRO && (pa.RemoteFaults[requester] >= faultThreshold || pa.Scheme == gritSchemeRemoteMap || pa.SchemeHint == gritSchemeRemoteMap) {
		pa.Scheme = gritSchemeRemoteMap
		c.propagateNeighborSchemeLocked(r.Page, gritSchemeRemoteMap)
		reason := "grit_ro_shared_remote_map"
		if pa.RemoteFaults[requester] < faultThreshold && pa.SchemeHint == gritSchemeRemoteMap {
			reason = "grit_neighbor_shared_remote_map"
		}
		return remoteMapFallback(reason)
	}

	// Neighboring-Aware Prediction (HPCA '24 Sec. V-D): apply inherited hint
	// from the enclosing 8-page group for unclassified pages.
	if pa.Scheme == gritSchemeUnclassified && pa.SchemeHint != gritSchemeUnclassified {
		switch pa.SchemeHint {
		case gritSchemeRemoteMap:
			if !pa.HasWrite {
				pa.Scheme = gritSchemeRemoteMap
				return remoteMapFallback("grit_neighbor_shared_remote_map")
			}
		case gritSchemeMigrate:
			if !pa.HasWrite {
				return migratePage("grit_neighbor_migrate")
			}
			if c.isDominantWriter(pa, requester) && pa.WriteCounts[requester] >= accessThreshold {
				return migratePage("grit_neighbor_migrate")
			}
		}
	}

	// Wait until FaultThreshold (default 4) remote faults before classifying.
	if pa.RemoteFaults[requester] < faultThreshold {
		return remoteMapFallback("grit_below_fault_threshold")
	}

	// Written pages: access-counter-gated migration for single dominant writer.
	if pa.HasWrite {
		if !c.isDominantWriter(pa, requester) {
			pa.Scheme = gritSchemeRemoteMap
			c.propagateNeighborSchemeLocked(r.Page, gritSchemeRemoteMap)
			return remoteMapFallback("grit_writer_contended_remote_map")
		}
		if pa.WriteCounts[requester] < accessThreshold {
			return remoteMapFallback("grit_write_below_access_threshold")
		}
		return migratePage("grit_reactive_migrate")
	}

	// Untagged single-requester page (no R/W flag in mmp.Event / mmp.Cause):
	// conservative fault-triggered reactive uncompressed 4 KiB migration.
	return migratePage("grit_reactive_migrate")
}

// findGRITBimodalCLOCKVictimLocked selects a scan-resistant victim owned by gpu
// using deterministic Bimodal-CLOCK:
//   - Pass 0: immediately evict cold unreferenced pages (!RecentUse && !HotBit).
//   - Pass 1: CLOCK second-chance — clear RecentUse on referenced pages, demote
//     HotBit -> cold on unreferenced hot pages (prevents Belady thrashing on
//     cyclic O1 scans while reclaiming cold old-phase pages on phased shifts).
func (c *Coordinator) findGRITBimodalCLOCKVictimLocked(gpu int, incoming PageKey) *PageKey {
	cap := c.capacities[gpu]
	if cap == nil {
		return nil
	}
	var cands []PageKey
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
		cands = append(cands, k)
	}
	n := len(cands)
	if n == 0 {
		return nil
	}
	start := c.gritClockHand % n
	// Pass 0: reclaim cold unreferenced pages immediately.
	for i := 0; i < n; i++ {
		idx := (start + i) % n
		vr := c.pages[cands[idx]]
		if !vr.RecentUse && !vr.HotBit {
			c.gritClockHand = (idx + 1) % n
			vk := cands[idx]
			return &vk
		}
	}
	// Pass 1: Bimodal-CLOCK aging sweep (demote HotBit -> cold WITHOUT clearing
	// RecentUse, so Maintenance never prematurely deletes live owner records).
	for i := 0; i < n; i++ {
		idx := (start + i) % n
		vr := c.pages[cands[idx]]
		if vr.HotBit {
			vr.HotBit = false
			continue
		}
		if vr.RecentUse {
			continue
		}
		c.gritClockHand = (idx + 1) % n
		vk := cands[idx]
		return &vk
	}
	// Second-pass check: do NOT blindly evict hot pages on cyclic scan.
	c.gritClockHand = (start + 1) % n
	return nil
}
