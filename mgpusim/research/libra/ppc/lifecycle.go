package ppc

import (
	"fmt"
	"math"
	"sort"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
)

// RecordPhysicalAdmission freezes an already proposed native action while the
// authentic native operation is active. Counts may retire without canceling
// that physical operation. It neither changes owner nor confirms completion.
func (c *Coordinator) RecordPhysicalAdmission(page PageKey, decision, native string, from, to int, cause mmp.Cause) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	r := c.pages[page]
	if r == nil || r.Pending == nil || r.Pending.ID != decision || (r.Pending.Action != Migrate && r.Pending.Action != MapRemotePTEOnly && r.Pending.Action != PromoteLocalPool && r.Pending.Action != DemoteLocalPool) || r.Pending.From == nil || *r.Pending.From != from || r.Pending.To != to || native == "" {
		return fmt.Errorf("native admission does not match original proposal")
	}
	if r.PhysicalRequest != "" {
		if r.PhysicalRequest == native {
			return nil
		}
		return fmt.Errorf("conflicting physical admission")
	}
	if err := c.order(cause); err != nil {
		return err
	}
	r.PhysicalRequest = native
	c.last = &cause
	return nil
}

// InvalidateMonitor withdraws estimates whose actual local monitor was retired.
// It creates no replacement count or action and changes no authoritative owner.
func (c *Coordinator) InvalidateMonitor(t mmp.MonitorToken, cause mmp.Cause) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.order(cause); err != nil {
		return err
	}
	for _, k := range c.sortedPages() {
		r := c.pages[k]
		changed := false
		for gpu, estimate := range r.Demands {
			if estimate.Monitor != nil && estimate.Monitor.Token == t {
				estimate.Value = nil
				estimate.Evidence = "retired_local_monitor"
				estimate.Cause = cause
				r.Demands[gpu] = estimate
				changed = true
			}
		}
		if changed && r.Pending != nil && r.PhysicalRequest == "" {
			c.cancelPending(r, "retired_local_monitor")
		}
	}
	c.last = &cause
	return nil
}

func (c *Coordinator) release(d *Decision) {
	switch d.Action {
	case Migrate:
		cap := c.capacities[d.To]
		if cap.Reserved > 0 {
			cap.Reserved--
		}
		if d.EvictVictim != nil && cap.evictReserved != nil {
			if vic, ok := cap.evictReserved[d.ID]; ok {
				delete(cap.evictReserved, d.ID)
				delete(cap.evictVictims, vic)
			}
		}
		if p := cap.pool; p != nil {
			res := d.ReservedExtents
			if res == 0 {
				res = p.cfg.ExtentsPerFrame
			}
			if p.reservedExtents >= res {
				p.reservedExtents -= res
			} else {
				p.reservedExtents = 0
			}
			delete(p.pending, d.ID)
		}
	case PromoteLocalPool:
		if cap := c.capacities[d.To]; cap != nil && cap.pool != nil {
			delete(cap.pool.pendingPromotes, d.ID)
		}
	}
}
func (c *Coordinator) cancelPending(r *record, why string) {
	d := r.Pending
	c.release(d)
	r.PhysicalRequest = ""
	c.terminals[d.ID] = terminal{Status: why}
	r.Pending = nil
	c.stats.Cancelled++
}

// Resolve is the only completion path for a proposal. Outcomes must identify the
// exact page/from/to/decision. Duplicate/stale results cannot complete another move.
func (c *Coordinator) Resolve(o Outcome) (OutcomeResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := o.Cause.Validate(); err != nil {
		return OutcomeResult{}, err
	}
	if !c.validPage(o.Page) || o.DecisionID == "" || o.Evidence == "" || (o.Status != "success" && o.Status != "failure" && o.Status != "timeout" && o.Status != "cancel") {
		return OutcomeResult{}, fmt.Errorf("invalid outcome")
	}
	fp := fingerprint(o)
	if old, ok := c.terminals[o.DecisionID]; ok {
		if old.Fingerprint == fp {
			c.stats.DuplicateOutcomes++
			return OutcomeResult{Status: "ignored_duplicate"}, nil
		}
		c.stats.StaleOutcomes++
		return OutcomeResult{Status: "ignored_stale"}, nil
	}
	if e := c.order(o.Cause); e != nil {
		return OutcomeResult{}, e
	}
	r := c.pages[o.Page]
	if r == nil || r.Pending == nil || r.Pending.ID != o.DecisionID {
		c.stats.StaleOutcomes++
		return OutcomeResult{Status: "ignored_stale"}, nil
	}
	d := r.Pending
	if d.From == nil || r.Owner == nil || *d.From != o.From || *r.Owner != o.From || d.To != o.To {
		return OutcomeResult{}, fmt.Errorf("outcome owner/target mismatch")
	}
	if o.Status == "success" && d.Action == Migrate {
		if r.Revision == math.MaxUint64 {
			return OutcomeResult{}, fmt.Errorf("owner revision exhausted")
		}
		if o.SourceReleased && o.From != 0 {
			cap := c.capacities[o.From]
			if cap == nil || cap.FreePages == nil || *cap.FreePages == math.MaxUint64 {
				return OutcomeResult{}, fmt.Errorf("invalid source release proof/accounting")
			}
		}
		cap := c.capacities[d.To]
		if cap.pool != nil {
			if cap.Reserved == 0 {
				return OutcomeResult{}, fmt.Errorf("inconsistent destination reservation")
			}
		} else if cap == nil || cap.FreePages == nil || cap.Reserved == 0 || (*cap.FreePages == 0 && d.EvictVictim == nil) {
			return OutcomeResult{}, fmt.Errorf("inconsistent destination reservation")
		}
	}
	c.release(d)
	r.PhysicalRequest = ""
	var compactedVictims []CompressedPageInfo
	var victimGPU int
	switch o.Status {
	case "success":
		c.stats.Confirmed++
		switch d.Action {
		case Migrate:
			cap := c.capacities[d.To]
			if cap.pool != nil {
				victims, elastic := cap.pool.commitPage(o.Page, o.CompressedBytes)
				compactedVictims = victims
				victimGPU = d.To
				c.stats.PoolVictimsCompacted += uint64(len(victims))
				for _, v := range victims {
					if vr := c.pages[v.Page]; vr != nil {
						vr.PoolResident = true
					}
				}
				r.PoolResident = cap.pool.isPoolResident(o.Page)
				if elastic {
					c.stats.PoolElasticUncompFallbacks++
				}
				if cap.FreePages != nil {
					*cap.FreePages = cap.pool.freeExtents() / cap.pool.cfg.ExtentsPerFrame
				}
				if o.SourceReleased && o.From != 0 {
					if srcCap := c.capacities[o.From]; srcCap != nil {
						if srcCap.pool != nil {
							srcCap.pool.removePage(o.Page)
							if srcCap.FreePages != nil {
								*srcCap.FreePages = srcCap.pool.freeExtents() / srcCap.pool.cfg.ExtentsPerFrame
							}
						} else if srcCap.FreePages != nil {
							*srcCap.FreePages++
						}
					}
				}
			} else if d.EvictVictim != nil {
				// Fair baseline eviction swap: 1 resident victim evicted to HomeOwner (or CPU 0),
				// 1 incoming page admitted into destination -> net FreePages delta == 0.
				if vr := c.pages[*d.EvictVictim]; vr != nil && vr.Owner != nil && *vr.Owner == d.To {
					backOwner := 0
					if vr.HomeOwner != nil && *vr.HomeOwner != d.To {
						backOwner = *vr.HomeOwner
					}
					vr.Owner = &backOwner
					vr.OwnerEvidence = o.Evidence + ":evicted_victim"
					if vr.Revision < math.MaxUint64 {
						vr.Revision++
					}
					vr.RecentMigration = true
					vr.RecentUse = false
					vr.HotBit = false
					vr.PoolResident = false
					vr.Mappings = map[int]uint64{}
					if backOwner != 0 {
						if bCap := c.capacities[backOwner]; bCap != nil && bCap.FreePages != nil && *bCap.FreePages < math.MaxUint64 {
							*bCap.FreePages++
						}
					}
				}
				if o.SourceReleased && o.From != 0 {
					if srcCap := c.capacities[o.From]; srcCap != nil && srcCap.FreePages != nil {
						*srcCap.FreePages++
					}
				}
				r.PoolResident = false
			} else {
				*cap.FreePages--
				if o.SourceReleased && o.From != 0 {
					*c.capacities[o.From].FreePages++
				}
				r.PoolResident = false
			}
			owner := d.To
			r.Owner = &owner
			r.OwnerEvidence = o.Evidence
			r.Revision++
			r.RecentMigration = true
			r.HotBit = false
			r.Mappings = map[int]uint64{}
			if o.RequesterMapped {
				r.Mappings[d.Request.Event.GPU] = r.Revision
			}
		case PromoteLocalPool:
			cap := c.capacities[d.To]
			if cap != nil && cap.pool != nil {
				victims, ok := cap.pool.promotePage(o.Page, d.PromoteKind)
				if ok {
					compactedVictims = victims
					victimGPU = d.To
					c.stats.PoolVictimsCompacted += uint64(len(victims))
					c.stats.PoolDemotions += uint64(len(victims))
					if d.PromoteKind == PromoteSpeculative {
						c.stats.PoolPromotionsSpeculative++
					} else {
						c.stats.PoolPromotionsDemand++
					}
					for _, v := range victims {
						if vr := c.pages[v.Page]; vr != nil {
							vr.PoolResident = true
						}
					}
					r.PoolResident = false
					r.HotBit = true
					if cap.FreePages != nil {
						*cap.FreePages = cap.pool.freeExtents() / cap.pool.cfg.ExtentsPerFrame
					}
				}
			}
		case DemoteLocalPool:
			cap := c.capacities[d.To]
			if cap != nil && cap.pool != nil {
				compBytes := o.CompressedBytes
				if compBytes <= 0 {
					compBytes = d.CompressedBytes
				}
				if cap.pool.demotePage(o.Page, compBytes) {
					r.PoolResident = true
					c.stats.PoolVictimsCompacted++
					c.stats.PoolDemotions++
					if cap.FreePages != nil {
						*cap.FreePages = cap.pool.freeExtents() / cap.pool.cfg.ExtentsPerFrame
					}
				}
			}
		default:
			r.Mappings[d.Request.Event.GPU] = r.Revision
		}
	case "failure":
		c.stats.Failed++
	case "timeout":
		c.stats.TimedOut++
	case "cancel":
		c.stats.Cancelled++
	}
	r.Pending = nil
	r.RecentUse = true
	c.terminals[o.DecisionID] = terminal{Status: o.Status, Fingerprint: fp}
	c.last = &o.Cause
	hookFn := c.onVictimCompacted
	res := OutcomeResult{Status: o.Status, Owner: ownerCopy(r.Owner), Waiting: len(r.Waiting)}
	if hookFn != nil && len(compactedVictims) > 0 {
		for _, v := range compactedVictims {
			hookFn(victimGPU, v.Page, v.CompressedBytes)
		}
	}
	return res, nil
}

// Resume explicitly reevaluates retained FIFO request identities after completion.
// It stops at the next pending action. It does not replay old estimates over new.
func (c *Coordinator) Resume(k PageKey, s mmp.Cause) ([]Decision, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.validPage(k) {
		return nil, fmt.Errorf("invalid page")
	}
	if e := c.order(s); e != nil {
		return nil, e
	}
	out := []Decision{}
	r := c.pages[k]
	if r == nil {
		return out, nil
	}
	if r.Pending != nil {
		return out, fmt.Errorf("action still pending")
	}
	r.AwaitingHint = false
	r.AwaitingCapacity = false
	r.AwaitingCapacityGPU = 0
	for len(r.Waiting) > 0 && r.Pending == nil {
		req := r.Waiting[0]
		r.Waiting = r.Waiting[1:]
		c.stats.Resumed++
		out = append(out, c.decide(r, req, s, false))
	}
	c.last = &s
	return clone(out), nil
}

// Maintenance implements paper shifts/flags and stale-entry eviction in explicit
// logical epochs. Pending and queued pages survive; unknown estimates stay nil.
func (c *Coordinator) Maintenance(epoch uint64, s mmp.Cause) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if epoch < c.epoch {
		return fmt.Errorf("maintenance epoch decreases")
	}
	if e := c.order(s); e != nil {
		return e
	}
	if epoch == c.epoch {
		return nil
	}
	for _, k := range c.sortedPages() {
		r := c.pages[k]
		previousUse := r.RecentUse
		for g, v := range r.Demands {
			if v.Value != nil {
				n := *v.Value >> c.cfg.DecayShift
				v.Value = &n
				v.Cause = s
				r.Demands[g] = v
			}
		}
		r.RecentMigration = false
		r.RecentUse = false
		if !previousUse {
			r.HotBit = false
		}
		if !previousUse && r.Pending == nil && len(r.Waiting) == 0 && !r.PoolResident {
			delete(c.pages, k)
		}
	}
	c.epoch = epoch
	c.last = &s
	return nil
}
func (c *Coordinator) sortedPages() []PageKey {
	keys := []PageKey{}
	for k := range c.pages {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].PID != keys[j].PID {
			return keys[i].PID < keys[j].PID
		}
		return keys[i].VPN < keys[j].VPN
	})
	return keys
}

// CheckMaintenance preflights causal order/epoch before another component ages.
func (c *Coordinator) CheckMaintenance(epoch uint64, s mmp.Cause) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if epoch < c.epoch {
		return fmt.Errorf("maintenance epoch decreases")
	}
	return c.order(s)
}

// ResetProcess cancels pending proposals before dropping that PID's logical state.
// Decision IDs are never reused, so later outcomes cannot target a new process.
func (c *Coordinator) ResetProcess(pid uint64, s mmp.Cause) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if pid == 0 {
		return fmt.Errorf("invalid PID")
	}
	if e := c.order(s); e != nil {
		return e
	}
	for _, k := range c.sortedPages() {
		if k.PID == pid {
			if c.pages[k].Pending != nil {
				c.cancelPending(c.pages[k], "process_reset")
			}
			delete(c.pages, k)
		}
	}
	for k := range c.requests {
		if k.PID == pid {
			delete(c.requests, k)
		}
	}
	for k := range c.regionHints {
		if k.PID == pid {
			delete(c.regionHints, k)
		}
	}
	for k := range c.regionExtents {
		if k.PID == pid {
			delete(c.regionExtents, k)
		}
	}
	for gpu, win := range c.congestionWindow {
		filtered := win[:0]
		for _, s := range win {
			if s.Page.PID != pid {
				filtered = append(filtered, s)
			}
		}
		c.congestionWindow[gpu] = filtered
	}
	for k := range c.paCache {
		if k.PID == pid {
			delete(c.paCache, k)
		}
	}
	for k := range c.paTable {
		if k.PID == pid {
			delete(c.paTable, k)
		}
	}
	for k := range c.gritNeighborHints {
		if k.PID == pid {
			delete(c.gritNeighborHints, k)
		}
	}
	c.last = &s
	return nil
}

// CheckResetProcess rejects invalid identity/order before another component
// retires its monitoring state. Callers serialize the checked operation.
func (c *Coordinator) CheckResetProcess(pid uint64, s mmp.Cause) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if pid == 0 {
		return fmt.Errorf("invalid PID")
	}
	return c.order(s)
}

// Reset starts a fresh workload and clears evidence/capacity but retains the
// monotonically increasing proposal serial to prevent old-outcome ABA.
func (c *Coordinator) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pages = map[PageKey]*record{}
	c.regionHints = map[regionHintKey]uint8{}
	c.regionExtents = map[regionHintKey]uint64{}
	c.congestionWindow = map[int][]congestionSample{}
	c.paCache = map[PageKey]*gritPAEntry{}
	c.paTable = map[PageKey]*gritPAEntry{}
	c.gritNeighborHints = map[neighborGroupKey]gritScheme{}
	c.paClock = 0
	c.gritClockHand = 0
	c.observedLinkBW = map[int]float64{}
	c.capacities = map[int]*capacityState{}
	c.requests = map[requestKey]requestRecord{}
	c.terminals = map[string]terminal{}
	c.ownerEvents = map[string]string{}
	c.last = nil
	c.epoch = 0
	c.stats = Stats{}
}

// CapacitySnapshot exposes reservations without exposing mutable evidence.
func (c *Coordinator) CapacitySnapshot(g int) (Capacity, uint64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := c.capacities[g]
	if v == nil {
		return Capacity{}, 0, false
	}
	return clone(v.Capacity), v.Reserved, true
}
