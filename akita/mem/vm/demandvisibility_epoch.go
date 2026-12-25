package vm

import (
	"fmt"
	"math"
	"sort"
)

// HandlesUnified opts a registered page into demand mapping instead of stock
// on-touch migration. Nonregistered unified and all default-OFF behavior remain.
func (v *DemandVisibility) HandlesUnified(pid PID, va uint64) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	r := v.pages[visibilityKey{pid, va, 0}]
	return v.cfg.UnifiedEpochs && r != nil && r.token.Unified
}

// IsPoolHeld reports whether (pid, va) is currently held inside the on-die
// local pool demote/resident/promote state machine and must NOT emit
// "global_unallocated".
func (v *DemandVisibility) IsPoolHeld(pid PID, va uint64) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	r := v.pages[visibilityKey{pid, va, 0}]
	return r != nil && r.poolState != ""
}

// IsPoolTransitioned reports whether (pid, va) is currently in the local pool
// or was locally promoted (so an in-flight pre-demote TLB reply should re-walk).
func (v *DemandVisibility) IsPoolTransitioned(pid PID, va uint64) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	r := v.pages[visibilityKey{pid, va, 0}]
	return r != nil && (r.poolState != "" || r.poolPromoted)
}

// HasPendingWaiter reports whether any active MMU walk is currently queued
// inside DemandVisibility waiting for (pid, va).
func (v *DemandVisibility) HasPendingWaiter(pid PID, va uint64) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	for _, s := range v.queue {
		if s.key.pid == pid && s.key.va == va {
			return true
		}
	}
	return false
}

// PoolState returns the current on-die pool state ("", "demoting",
// "pool_resident", or "promoting") and opaque extent handle for (pid, va).
func (v *DemandVisibility) PoolState(pid PID, va uint64) (string, uint64, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	r := v.pages[visibilityKey{pid, va, 0}]
	if r == nil {
		return "", 0, false
	}
	return r.poolState, r.poolExtent, true
}

// Holders returns the sorted unique GPU IDs currently holding or ready for (pid, va).
func (v *DemandVisibility) Holders(pid PID, va uint64) []uint64 {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.holdersLocked(pid, va)
}

func (v *DemandVisibility) holdersLocked(pid PID, va uint64) []uint64 {
	r := v.pages[visibilityKey{pid, va, 0}]
	if r == nil {
		return nil
	}
	seen := make(map[uint64]bool, len(r.holders)+len(r.ready))
	out := make([]uint64, 0, len(r.holders)+len(r.ready))
	for g, ok := range r.holders {
		if ok && !seen[g] {
			seen[g] = true
			out = append(out, g)
		}
	}
	for g, ok := range r.ready {
		if ok && !seen[g] {
			seen[g] = true
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// BatchHolders returns the sorted deduplicated union of holders across vaddrs.
func (v *DemandVisibility) BatchHolders(pid PID, vaddrs []uint64) []uint64 {
	v.mu.Lock()
	defer v.mu.Unlock()
	seen := map[uint64]bool{}
	var out []uint64
	for _, va := range vaddrs {
		for _, g := range v.holdersLocked(pid, va) {
			if !seen[g] {
				seen[g] = true
				out = append(out, g)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// BeginPoolDemote transitions an active page into "demoting" so MMU walks hold
// cleanly on "pool_promote_pending" before any local flush or frame reclamation.
func (v *DemandVisibility) BeginPoolDemote(pid PID, va uint64, extent uint64) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	r := v.pages[visibilityKey{pid, va, 0}]
	if r == nil {
		return fmt.Errorf("page (%d,%#x) not registered in DemandVisibility", pid, va)
	}
	if r.closing != nil {
		return fmt.Errorf("cannot demote page during active migration")
	}
	if r.poolState != "" {
		return fmt.Errorf("page already in pool state %q", r.poolState)
	}
	r.poolState = "demoting"
	r.poolExtent = extent
	return nil
}

// CompletePoolDemote transitions "demoting" -> "pool_resident" after local
// TLB/L1/L2 flush and authentic compression finish.
func (v *DemandVisibility) CompletePoolDemote(pid PID, va uint64, extent uint64) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	r := v.pages[visibilityKey{pid, va, 0}]
	if r == nil || r.poolState != "demoting" {
		return fmt.Errorf("page (%d,%#x) not demoting", pid, va)
	}
	r.poolState = "pool_resident"
	r.poolExtent = extent
	r.holders = map[uint64]bool{}
	r.ready = map[uint64]bool{}
	return nil
}

// CancelPoolDemote aborts a pending demotion before commit, restoring normal access.
func (v *DemandVisibility) CancelPoolDemote(pid PID, va uint64) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	r := v.pages[visibilityKey{pid, va, 0}]
	if r == nil || r.poolState != "demoting" {
		return fmt.Errorf("page (%d,%#x) not demoting", pid, va)
	}
	r.poolState = ""
	r.poolExtent = 0
	for _, pending := range v.queue {
		if pending.key.pid == pid && pending.key.va == va {
			pending.remaining = v.cfg.LatencyCycles
		}
	}
	return nil
}

// BeginPoolPromote transitions "pool_resident" -> "promoting" while unpacking.
func (v *DemandVisibility) BeginPoolPromote(pid PID, va uint64, dstPAddr uint64) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if dstPAddr == 0 || dstPAddr%4096 != 0 {
		return fmt.Errorf("invalid promote destination PA %#x", dstPAddr)
	}
	r := v.pages[visibilityKey{pid, va, 0}]
	if r == nil || r.poolState != "pool_resident" {
		return fmt.Errorf("page (%d,%#x) not pool_resident", pid, va)
	}
	r.poolState = "promoting"
	return nil
}

// CommitPoolPromote updates the token's physical frame and mapping version,
// clears poolState, and wakes queued MMU walks with full native mapping latency.
func (v *DemandVisibility) CommitPoolPromote(pid PID, va uint64, newPAddr uint64, newMapping uint64) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if newPAddr == 0 || newPAddr%4096 != 0 || v.serial == math.MaxUint64 {
		return fmt.Errorf("invalid promote commit parameters")
	}
	r := v.pages[visibilityKey{pid, va, 0}]
	if r == nil || (r.poolState != "promoting" && r.poolState != "pool_resident") {
		return fmt.Errorf("page (%d,%#x) not promoting", pid, va)
	}
	v.serial++
	r.token.PAddr = newPAddr
	r.token.Mapping = newMapping
	r.token.Generation = v.serial
	// Local pool promotion replaces the physical frame locally (same GPU & allocation);
	// clear the prior remote migration epoch snapshot so ValidateEpochEvidence stays consistent.
	r.token.Epoch = 0
	r.completed = nil
	r.poolState = ""
	r.poolExtent = 0
	r.poolPromoted = true
	r.ready = map[uint64]bool{r.token.Owner: true}
	r.holders = map[uint64]bool{}
	for _, pending := range v.queue {
		if pending.key.pid == pid && pending.key.va == va {
			pending.remaining = v.cfg.LatencyCycles
		}
	}
	return nil
}

// CommittedBinding is a read-only native lease check for the existing counter.
// It never grants a translation or changes a count.
func (v *DemandVisibility) CommittedBinding(p Page, b MappingIdentity) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	r, why := v.current(&TranslationReq{PID: p.PID, VAddr: p.VAddr, DeviceID: p.DeviceID})
	return why == "" && r != nil && r.token.Unified && r.token.Allocation == b.Allocation && r.token.Mapping == b.Version && r.token.PAddr == p.PAddr && r.token.Owner == p.DeviceID
}

// Called only by the native epoch authority while serial admission is atomic.
// Lock order is epochs -> visibility -> native table; visibility never locks epochs.
func (v *DemandVisibility) closeEpoch(t MigrationToken) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	vaddrs := t.BatchVAddrs()
	if len(vaddrs) == 1 {
		r := v.pages[visibilityKey{t.PID, t.VAddr, 0}]
		if r == nil {
			return nil
		}
		priorSafe := r.token.Epoch == 0 || MigrationAuthority(v.pt).LifecycleEnabled() && r.completed != nil && r.completed.SourceReleased && r.completed.SourceRetired && r.completed.Token.Epoch == r.token.Epoch
		if !v.cfg.UnifiedEpochs || !r.token.Unified || r.closing != nil || !priorSafe || r.token.Allocation != t.Allocation || r.token.Mapping != t.Mapping || r.token.Owner != t.SourceGPU || r.token.PAddr != t.SourcePA || v.serial == math.MaxUint64 {
			return fmt.Errorf("visibility migration identity/one-shot guard")
		}
		v.serial++
		r.nextGeneration = v.serial
		token := t
		r.closing = &token
		return nil
	}
	// Multi-page fragment batch: validate all registered pages before mutating any.
	var targets []*visibilityPage
	for _, va := range vaddrs {
		r := v.pages[visibilityKey{t.PID, va, 0}]
		if r == nil {
			continue
		}
		if !v.cfg.UnifiedEpochs || !r.token.Unified || r.closing != nil || r.token.Owner != t.SourceGPU || v.serial == math.MaxUint64 {
			return fmt.Errorf("visibility batch migration guard failed for %#x", va)
		}
		targets = append(targets, r)
	}
	token := t
	for _, r := range targets {
		v.serial++
		r.nextGeneration = v.serial
		r.closing = &token
	}
	return nil
}

// Reopen only at native Finish: real commit/restart barriers have completed and
// IsMigrating has cleared. Existing pending requests remain in the same queue.
func (v *DemandVisibility) reopenEpoch(s MigrationSnapshot) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	t := s.Token
	vaddrs := s.targetVAddrs()
	if len(vaddrs) > 1 {
		for _, va := range vaddrs {
			r := v.pages[visibilityKey{t.PID, va, 0}]
			if r == nil {
				continue
			}
			if r.closing == nil || *r.closing != t {
				return fmt.Errorf("stale batch visibility reopen for %#x", va)
			}
			p, b, ok := LookupPageBinding(v.pt, t.PID, va)
			if !ok || p.IsMigrating {
				return fmt.Errorf("visibility reopen binding unavailable for %#x", va)
			}
			if s.Stage == "complete" {
				r.token.Mapping = b.Version
				r.token.Owner = p.DeviceID
				r.token.PAddr = p.PAddr
				r.token.Epoch = t.Epoch
				r.token.Generation = r.nextGeneration
				r.ready = map[uint64]bool{p.DeviceID: true}
				r.holders = map[uint64]bool{}
				for _, pending := range v.queue {
					if pending.key.pid == t.PID && pending.key.va == va {
						pending.remaining = v.cfg.LatencyCycles
					}
				}
				copy := s.Clone()
				r.completed = &copy
			}
			r.closing = nil
		}
		return nil
	}
	r := v.pages[visibilityKey{t.PID, t.VAddr, 0}]
	if r == nil {
		return nil
	}
	if r.closing == nil || *r.closing != t {
		return fmt.Errorf("stale visibility reopen")
	}
	p, b, ok := LookupPageBinding(v.pt, t.PID, t.VAddr)
	if !ok || p.IsMigrating || b.Allocation != t.Allocation {
		return fmt.Errorf("visibility reopen binding unavailable")
	}
	if s.Stage == "failed" {
		if b.Version != t.Mapping || p.PAddr != t.SourcePA || p.DeviceID != t.SourceGPU {
			return fmt.Errorf("aborted visibility source changed")
		}
	} else {
		if s.Stage != "complete" || s.Bytes != 4096 || s.ValidateEvidence(s.Times["complete"]) != nil || b.Version != t.Mapping+1 || p != s.Committed || p.DeviceID != t.DestinationGPU {
			return fmt.Errorf("visibility completion barrier unavailable")
		}
		r.token.Mapping = b.Version
		r.token.Owner = p.DeviceID
		r.token.PAddr = p.PAddr
		r.token.Epoch = t.Epoch
		r.token.Generation = r.nextGeneration
		r.ready = map[uint64]bool{p.DeviceID: true}
		r.holders = map[uint64]bool{}
		// Work against the old PTE cannot install a new-version grant. Reuse
		// the same bounded service/queue, with its full native mapping latency.
		for _, pending := range v.queue {
			if pending.key.pid == t.PID && pending.key.va == t.VAddr {
				pending.remaining = v.cfg.LatencyCycles
			}
		}
		copy := s.Clone()
		r.completed = &copy
	}
	r.closing = nil
	return nil
}
