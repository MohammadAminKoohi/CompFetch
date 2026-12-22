package ppc

import (
	"fmt"
	"math"
	"sync"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
)

type regionHintKey struct {
	PID       uint64
	RegionVPN uint64 // 64 KiB aligned AMD GCN3/Vega PTE fragment (VPN >> 4, 16 pages)
}

// Coordinator serializes logical proposals and preserves observed ownership.
type Coordinator struct {
	mu            sync.Mutex
	cfg           Config
	pages         map[PageKey]*record
	regionHints   map[regionHintKey]uint8
	paCache       map[PageKey]*gritPAEntry
	paClock       uint64
	capacities    map[int]*capacityState
	requests      map[requestKey]requestRecord
	terminals     map[string]terminal
	ownerEvents   map[string]string
	last          *mmp.Cause
	serial, epoch uint64
	stats         Stats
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
	}
	if cfg.Policy == "grit" {
		if cfg.GRIT.FaultThreshold == 0 {
			cfg.GRIT.FaultThreshold = 1
		}
		if cfg.GRIT.ThrashLimit == 0 {
			cfg.GRIT.ThrashLimit = 2
		}
		if cfg.GRIT.PACacheEntries <= 0 {
			cfg.GRIT.PACacheEntries = 64
		}
	}
	return &Coordinator{cfg: cfg, pages: map[PageKey]*record{}, regionHints: map[regionHintKey]uint8{}, paCache: map[PageKey]*gritPAEntry{}, capacities: map[int]*capacityState{}, requests: map[requestKey]requestRecord{}, terminals: map[string]terminal{}, ownerEvents: map[string]string{}}, nil
}

// RecordCompressibilityHint updates a page's causal 2-bit PTE compressibility
// hint and its enclosing 2 MiB PDE prior from real inline SDMA/RDMA observation.
func (c *Coordinator) RecordCompressibilityHint(page PageKey, hint uint8) {
	if !c.validPage(page) || hint > HintHigh {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if r := c.pages[page]; r != nil {
		r.CompressibilityHint = hint
	} else if len(c.pages) < c.cfg.MaxPages {
		c.page(page).CompressibilityHint = hint
	}
	if hint != HintUntested {
		c.regionHints[regionHintKey{PID: page.PID, RegionVPN: page.VPN >> 4}] = hint
	}
}

// EffectiveCompressibilityHint returns the causal 2-bit PTE hint for page,
// falling back to the enclosing 2 MiB PDE prior when the PTE is Untested (00).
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

func (c *Coordinator) effectiveCostsForHint(base Costs, hint uint8) Costs {
	eff := base
	if !c.cfg.Compressibility.Enabled || hint == HintUntested {
		return eff
	}
	den := c.cfg.Compressibility.ScaleDen
	if den == 0 {
		den = 100
	}
	switch hint {
	case HintHigh:
		scaled := base.Migration.Value * c.cfg.Compressibility.HighScaleNum / den
		if scaled == 0 {
			scaled = 1
		}
		eff.Migration.Value = scaled
	case HintModerate:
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
	return eff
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
	c.capacities[v.GPU] = &capacityState{Capacity: clone(v)}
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
		d := c.decide(r, req, stamp, true)
		out.Entries = append(out.Entries, d)
	}
	c.requests[key] = requestRecord{Fingerprint: fp, Batch: clone(out)}
	return clone(out), nil
}

func (c *Coordinator) decide(r *record, req Request, cause mmp.Cause, queue bool) Decision {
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
	requester := req.Event.GPU
	if r.Demands[requester].Value == nil {
		return finish(Defer, "insufficient_requester_estimate")
	}
	if r.Owner == nil {
		return finish(Defer, "unknown_owner")
	}
	owner := *r.Owner
	destination := requester
	reason := "cpu_first_touch_logical"
	if owner != 0 {
		if r.Demands[owner].Value == nil {
			return finish(Defer, "insufficient_source_estimate")
		}
		if estimate := r.Demands[owner]; estimate.Monitor != nil && estimate.Monitor.Label.NativeLocal() {
			receipt := clone(estimate)
			d.UsedSourceEvidence = &receipt
		}
		if c.cfg.Costs == nil {
			return finish(Defer, "unknown_cost")
		}
		destination = owner
		highest := *r.Demands[owner].Value
		for _, g := range c.cfg.GPUs {
			v := r.Demands[g].Value
			if v != nil && (*v > highest || (*v == highest && destination != owner && g < destination)) {
				highest = *v
				destination = g
			}
		}
		hint := c.effectiveHintLocked(r.Page)
		effectiveCosts := c.effectiveCostsForHint(*c.cfg.Costs, hint)
		if c.cfg.Compressibility.Enabled {
			d.CompressibilityHint = hint
			d.EffectiveMigrationCost = effectiveCosts.Migration.Value
		}
		_, baseProfitable, _ := Equation2(*c.cfg.Costs, *r.Demands[owner].Value, highest)
		benefit, profitable, _ := Equation2(effectiveCosts, *r.Demands[owner].Value, highest)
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
			// (under HintHigh) WOULD be profitable, install MapRemotePTEOnly now
			// and retain a causal waiter in the same 64 KiB PTE fragment to
			// re-evaluate Equation 2 once the first RDMA DataReadyRsp resolves the
			// 2-bit hint (00 -> 01/10/11).
			awaitHint := false
			if c.cfg.Compressibility.Enabled && queue && hint == HintUntested && destination != owner && !r.RecentMigration && (r.Page.VPN>>9) == (req.Event.VPN>>9) {
				highCosts := c.effectiveCostsForHint(*c.cfg.Costs, HintHigh)
				if _, highProfitable, _ := Equation2(highCosts, *r.Demands[owner].Value, highest); highProfitable {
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
	if *capacity.FreePages <= capacity.Reserved {
		return finish(Reject, "out_of_capacity")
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
func (c *Coordinator) propose(r *record, d Decision, a Action, reason string, finish func(Action, string) Decision) Decision {
	if c.serial == math.MaxUint64 || int(c.stats.Proposals) >= c.cfg.MaxActions {
		return finish(Reject, "decision_capacity_exhausted")
	}
	c.serial++
	d.ID = fmt.Sprintf("ppc-%d", c.serial)
	d.Action = a
	d.Reason = reason
	if a == Migrate {
		c.capacities[d.To].Reserved++
		c.stats.MigrationProposals++
	} else {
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
	r := c.pages[k]
	if r == nil {
		return false
	}
	if r.Pending != nil {
		return true
	}
	// If waiting solely for causal 2-bit PTE/fragment hint resolution from the
	// returning RDMA response, stay parked until hint transitions away from 00.
	if r.AwaitingHint && c.effectiveHintLocked(k) == HintUntested {
		return true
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
