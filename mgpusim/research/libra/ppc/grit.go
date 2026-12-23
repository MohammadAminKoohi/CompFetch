// Literature Provenance:
//   - GRIT (Wang et al., HPCA '24): fine-grained dynamic page placement baseline
//     using Page-Access Cache (PA-Cache) and reactive migration.
//     Ref: docs/references/2024_HPCA_GRIT_Wang.pdf
package ppc

import (
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
)

// gritPAEntry models a single Page-Access Cache (PA-Cache) entry from GRIT (HPCA '24).
// Hardware footprint: ~352 B (64 entries tracking fault/access/sharing state).
type gritPAEntry struct {
	Page           PageKey
	RemoteFaults   map[int]uint64
	Readers        map[int]bool
	DuplicatedOn   map[int]bool
	MigrationCount uint64
	LastTick       uint64
}

func (c *Coordinator) lookupOrInsertPA(page PageKey) *gritPAEntry {
	c.paClock++
	if e, ok := c.paCache[page]; ok {
		e.LastTick = c.paClock
		return e
	}
	// Evict LRU entry if bounded PA-Cache is full.
	if len(c.paCache) >= c.cfg.GRIT.PACacheEntries {
		var victim PageKey
		var oldest uint64
		first := true
		for k, v := range c.paCache {
			if first || v.LastTick < oldest {
				oldest = v.LastTick
				victim = k
				first = false
			}
		}
		delete(c.paCache, victim)
	}
	e := &gritPAEntry{
		Page:         page,
		RemoteFaults: map[int]uint64{},
		Readers:      map[int]bool{},
		DuplicatedOn: map[int]bool{},
		LastTick:     c.paClock,
	}
	c.paCache[page] = e
	return e
}

// decideGRIT implements the faithful GRIT (HPCA '24) reactive migrate-vs-duplicate
// uncompressed page placement baseline on the exact same native DemandVisibility
// and MigrationEpochs hardware as LIBRA and CompFetch-SDMA.
//
// Key GRIT architectural properties preserved:
//  1. Reactive only: ignores speculative stride prefetch candidates (no MMP lookahead).
//  2. Uncompressed transfers: transfers full 4 KiB uncompressed pages on migration/duplication.
//  3. Bounded PA-Cache: tracks per-page remote faults, multi-reader sharing, and ping-pong thrashing.
//  4. Migrate-vs-Duplicate-vs-RemoteMap:
//     - Active owner contention or ping-pong thrash >= ThrashLimit -> MapRemotePTEOnly
//     - Multi-reader RO handoff with free capacity -> Duplicate (uncompressed 4 KiB copy)
//     - Exclusive / dominant requester at FaultThreshold -> Reactive Migrate (uncompressed 4 KiB copy)
func (c *Coordinator) decideGRIT(r *record, req Request, cause mmp.Cause, queue bool) Decision {
	c.stats.Evaluations++
	d := Decision{
		Request:               req,
		Cause:                 cause,
		From:                  ownerCopy(r.Owner),
		UsedRequesterEstimate: countCopy(r.Demands[req.Event.GPU].Value),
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
	pa.Readers[requester] = true
	if owner != 0 {
		pa.Readers[owner] = true
	}

	// CPU first-touch: migrate directly to requesting GPU.
	if owner == 0 {
		d.To = requester
		capacity := c.capacities[requester]
		if capacity == nil || capacity.FreePages == nil {
			return finish(Defer, "unknown_capacity")
		}
		if *capacity.FreePages <= capacity.Reserved {
			return finish(Reject, "out_of_capacity")
		}
		if status := c.mappingStatus(requester); status != "" {
			if status == "mapping_unsupported" {
				return finish(Reject, status)
			}
			return finish(Defer, status)
		}
		pa.MigrationCount++
		c.stats.GRITReactiveMigrations++
		return c.propose(r, d, Migrate, "grit_first_touch_migrate", finish)
	}

	// Evaluate owner activity and thrashing state from PA-Cache + local owner counter.
	var ownerCount uint64
	if r.Demands[owner].Value != nil {
		ownerCount = *r.Demands[owner].Value
	}
	var reqCount uint64
	hasReqCount := r.Demands[requester].Value != nil
	if hasReqCount {
		reqCount = *r.Demands[requester].Value
	}
	if estimate := r.Demands[owner]; estimate.Monitor != nil && estimate.Monitor.Label.NativeLocal() {
		receipt := clone(estimate)
		d.UsedSourceEvidence = &receipt
	}

	ownerDominates := false
	if hasReqCount && ownerCount > 0 && ownerCount >= reqCount {
		ownerDominates = true
	} else if !hasReqCount && ownerCount > 16 {
		// Active producer/owner continuing to access page (e.g. N1_owner_continues).
		ownerDominates = true
	}
	thrashing := r.RecentMigration || pa.MigrationCount >= c.cfg.GRIT.ThrashLimit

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

	if ownerDominates || thrashing {
		// Multi-reader RO duplication: if multiple distinct consumers are reading a
		// read-only page whose owner is NOT actively contending (ownerDominates==false),
		// GRIT duplicates an uncompressed copy if destination capacity permits.
		if !ownerDominates && c.cfg.GRIT.AllowDuplicateRO && len(pa.Readers) >= 2 && !pa.DuplicatedOn[requester] && !r.RecentMigration {
			capacity := c.capacities[requester]
			if capacity != nil && capacity.FreePages != nil && *capacity.FreePages > capacity.Reserved {
				if status := c.mappingStatus(requester); status == "" {
					d.To = requester
					pa.DuplicatedOn[requester] = true
					c.stats.GRITDuplicateDecisions++
					return c.propose(r, d, Migrate, "grit_ro_duplicate_copy", finish)
				}
			}
		}
		reason := "grit_contended_remote_map"
		if thrashing {
			reason = "grit_thrash_remote_map"
		}
		return remoteMapFallback(reason)
	}

	if pa.RemoteFaults[requester] < c.cfg.GRIT.FaultThreshold {
		return remoteMapFallback("grit_below_fault_threshold")
	}

	// Reactive uncompressed 4 KiB page migration.
	d.To = requester
	capacity := c.capacities[requester]
	if capacity == nil || capacity.FreePages == nil {
		return finish(Defer, "unknown_capacity")
	}
	if *capacity.FreePages <= capacity.Reserved {
		// Under VRAM oversubscription/capacity exhaustion, GRIT falls back to remote-map.
		return remoteMapFallback("grit_capacity_remote_map")
	}
	if status := c.mappingStatus(requester); status != "" {
		if status == "mapping_unsupported" {
			return finish(Reject, status)
		}
		return finish(Defer, status)
	}
	pa.MigrationCount++
	c.stats.GRITReactiveMigrations++
	return c.propose(r, d, Migrate, "grit_reactive_migrate", finish)
}
