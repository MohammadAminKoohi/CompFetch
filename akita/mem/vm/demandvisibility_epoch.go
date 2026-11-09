package vm

import (
	"fmt"
	"math"
)

// HandlesUnified opts a registered page into demand mapping instead of stock
// on-touch migration. Nonregistered unified and all default-OFF behavior remain.
func (v *DemandVisibility) HandlesUnified(pid PID, va uint64) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	r := v.pages[visibilityKey{pid, va, 0}]
	return v.cfg.UnifiedEpochs && r != nil && r.token.Unified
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

// Reopen only at native Finish: real commit/restart barriers have completed and
// IsMigrating has cleared. Existing pending requests remain in the same queue.
func (v *DemandVisibility) reopenEpoch(s MigrationSnapshot) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	t := s.Token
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
