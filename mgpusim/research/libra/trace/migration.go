package trace

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

func (c *Collector) observeEpoch(h sim.HookCtx, component string) {
	if h.Pos != vm.HookMigrationEpoch && h.Pos != vm.HookEpochTranslationFailure {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopped {
		return
	}
	if h.Pos == vm.HookEpochTranslationFailure {
		o := h.Item.(vm.EpochTranslationFailure)
		n, ok := c.resolve(o.Req.ID + "_req_out")
		if !ok {
			c.missing()
			return
		}
		n.va = o.Req.VAddr
		n.request = o.Req.ID
		c.emit(n, "translation_failure", "epoch_demand_translation_failure", nil, nil, nil, nil, nil, component, o.Reason)
		return
	}
	s := h.Item.(vm.MigrationSnapshot)
	if s.ActionID != "" && !c.cfg.PolicyEpochs {
		return
	} // Proactive actions are audited by their native executor, never as demand faults.
	n, ok := c.resolve(s.Token.RequestID + "_req_out")
	if !ok {
		c.missing()
		return
	}
	n.va = s.Token.VAddr
	n.request = s.Token.RequestID
	owner, pa := s.Committed.DeviceID, s.Committed.PAddr
	id := s.Token.RequestID
	classification := "stock_single_demand_migration_epoch"
	if s.ActionID != "" {
		classification = "policy_single_migration_epoch"
	}
	c.emit(n, "migration_epoch", classification, nil, &owner, nil, &id, &pa, component, s)
}

func validateMigrationRecord(r Record) error {
	if r.SchemaVersion != 3 {
		if r.Type == "migration_epoch" || r.Type == "translation_failure" {
			return fmt.Errorf("native event requires schema3")
		}
		return nil
	}
	if r.Visibility != nil || r.Mapping == nil && r.Migration == nil && r.Fault == nil {
		return fmt.Errorf("v3 native evidence missing or mixed")
	}
	if r.Mapping != nil && (r.Mapping.Allocation == 0 || r.Mapping.Version == 0) {
		return fmt.Errorf("invalid native allocation/mapping identity")
	}
	if r.Type == "translation_failure" {
		if r.Fault == nil || *r.Fault == "" || r.Class != "epoch_demand_translation_failure" || r.OwnerAfter != nil || r.PhysicalAddress != nil {
			return fmt.Errorf("invalid native negative translation")
		}
	} else if r.Type == "demand_complete" && r.Class == "cu_memory_fault_retrieved" {
		if r.Fault == nil || *r.Fault == "" || r.OwnerAfter != nil || r.PhysicalAddress != nil {
			return fmt.Errorf("invalid failed CU terminal")
		}
	} else if r.Fault != nil {
		return fmt.Errorf("failure field on nonfailure record")
	}
	if r.Type == "migration_epoch" && r.Migration == nil {
		return fmt.Errorf("epoch record lacks proof")
	}
	if s := r.Migration; s != nil {
		if s.ActionID != "" && (r.Type != "migration_epoch" || r.Class != "policy_single_migration_epoch") {
			return fmt.Errorf("policy epoch cannot be classified as a stock demand event")
		}
		if r.Type != "migration_epoch" && r.Type != "migration_trigger" && r.Type != "migration_start" && r.Type != "migration_complete" {
			return fmt.Errorf("epoch on unsupported observation")
		}
		if e := s.ValidateEvidence(r.Time); e != nil {
			return e
		}
		t := s.Token
		// A stock demand targets its requester. A policy action can target a
		// different GPU; Validator.Process still requires the exact observed
		// root's GPU/CU/PID/path, and processEpoch preserves that root/token.
		if r.RelatedID == nil || *r.RelatedID != t.RequestID || t.PID != vm.PID(r.PID) || t.VAddr != r.VA || t.RequestID != r.RequestID || s.ActionID == "" && t.DestinationGPU != uint64(r.GPU) || r.Mapping == nil || r.Mapping.Allocation != t.Allocation {
			return fmt.Errorf("native epoch/source mismatch")
		}
		ver := t.Mapping
		if s.Stage == "committed" || s.Stage == "complete" {
			ver++
		}
		if r.Mapping.Version != ver {
			return fmt.Errorf("native epoch mapping version mismatch")
		}
		if (r.Type == "migration_trigger" || r.Type == "migration_start") && s.Stage != "admitted" || r.Type == "migration_complete" && s.Stage != "complete" {
			return fmt.Errorf("wrong migration observation stage")
		}
		if r.Type == "migration_epoch" && r.Class != "stock_single_demand_migration_epoch" && !(s.ActionID != "" && r.Class == "policy_single_migration_epoch") {
			return fmt.Errorf("incorrect epoch classification")
		}
		if r.PhysicalAddress == nil || *r.PhysicalAddress != s.Committed.PAddr {
			return fmt.Errorf("epoch physical evidence mismatch")
		}
		if r.Type == "migration_complete" {
			if r.OwnerAfter == nil || *r.OwnerAfter != s.Committed.DeviceID || r.OwnerBefore != nil {
				return fmt.Errorf("epoch completed owner mismatch")
			}
		} else if r.OwnerBefore == nil || *r.OwnerBefore != s.Committed.DeviceID || r.OwnerAfter != nil {
			return fmt.Errorf("epoch committed owner snapshot mismatch")
		}
	}
	return nil
}
func (v *Validator) processEpoch(r Record) error {
	if r.Type == "translation_failure" {
		w, ok := v.walks[r.RequestID]
		if !ok || w.RootID != r.RootID {
			return fmt.Errorf("negative translation without matching walk")
		}
		delete(v.walks, r.RequestID)
	}
	s := r.Migration
	if s == nil {
		return nil
	}
	if r.Type == "migration_trigger" {
		return nil
	}
	if v.epochs == nil {
		v.epochs = map[uint64]Record{}
	}
	if r.Type == "migration_start" || s.ActionID != "" && r.Type == "migration_epoch" && s.Stage == "admitted" {
		maxConcurrent := v.maxConcurrent
		if maxConcurrent <= 0 {
			maxConcurrent = 2
		}
		if s.Token.Epoch <= v.lastEpoch || len(v.epochs) >= maxConcurrent {
			return fmt.Errorf("duplicate, stale or conflicting native epoch")
		}
		if _, dup := v.epochs[s.Token.Epoch]; dup {
			return fmt.Errorf("duplicate active native epoch %d", s.Token.Epoch)
		}
		// Validate strict disjointness of participant GPUs AND (PID, VAddr)
		// ranges against every currently active epoch in deterministic order.
		activeIDs := make([]uint64, 0, len(v.epochs))
		for id := range v.epochs {
			activeIDs = append(activeIDs, id)
		}
		sort.Slice(activeIDs, func(i, j int) bool { return activeIDs[i] < activeIDs[j] })
		candGPUs := epochParticipantGPUs(s)
		candVAs := epochTargetVAddrs(s)
		for _, id := range activeIDs {
			other := v.epochs[id].Migration
			if epochGPUsOverlap(candGPUs, epochParticipantGPUs(other)) {
				return fmt.Errorf("conflicting participant GPUs between epochs %d and %d", id, s.Token.Epoch)
			}
			if other.Token.OverlapsVAddrs(s.Token.PID, candVAs) {
				return fmt.Errorf("conflicting (PID, VAddr) range between epochs %d and %d", id, s.Token.Epoch)
			}
		}
		v.lastEpoch = s.Token.Epoch
		v.epochs[s.Token.Epoch] = r
		return nil
	}
	prior, ok := v.epochs[s.Token.Epoch]
	if !ok || prior.Migration.Token != s.Token || prior.Migration.EarlyRestart != s.EarlyRestart || prior.Migration.PageSelective != s.PageSelective || prior.RootID != r.RootID || prior.Migration.ProtocolRequestID != s.ProtocolRequestID || prior.Migration.Source != s.Source {
		return fmt.Errorf("epoch transition without matching start")
	}
	if p := prior.Migration.Pending; p != nil && (s.Pending == nil || *p != *s.Pending) {
		return fmt.Errorf("epoch rewrote reserved destination")
	}
	for name, t := range prior.Migration.Times {
		if value, ok := s.Times[name]; !ok || value != t {
			return fmt.Errorf("epoch rewrote prior barrier time")
		}
	}
	prev := prior.Migration.Stage
	next := s.Stage
	order := s.StageOrder()
	allowed := false
	for i, x := range order {
		if x == prev && i+1 < len(order) && order[i+1] == next {
			allowed = true
		}
	}
	if next == "aborted" && (prev == "admitted" || prev == "reserved" || prev == "drained" || prev == "invalidated") {
		allowed = true
	}
	if prev == "aborted" && next == "failed" {
		allowed = true
	}
	if !allowed {
		return fmt.Errorf("unordered epoch stage %s -> %s", prev, next)
	}
	if next == "failed" || next == "complete" {
		delete(v.epochs, s.Token.Epoch)
		if next == "failed" {
			delete(v.active, s.Token.RequestID)
		}
	} else {
		v.epochs[s.Token.Epoch] = r
	}
	return nil
}

func requiredMigrationFields(fields map[string]json.RawMessage) error {
	object := func(raw json.RawMessage, keys []string, nullable string) (map[string]json.RawMessage, error) {
		var m map[string]json.RawMessage
		if e := json.Unmarshal(raw, &m); e != nil {
			return nil, e
		}
		if m == nil {
			return nil, fmt.Errorf("null native evidence object")
		}
		for _, k := range keys {
			v, ok := m[k]
			if !ok || k != nullable && bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
				return nil, fmt.Errorf("missing/null native field %s", k)
			}
		}
		return m, nil
	}
	if raw, ok := fields["mapping_identity"]; ok {
		if _, e := object(raw, []string{"Allocation", "Version"}, ""); e != nil {
			return e
		}
	}
	if raw, ok := fields["migration"]; ok {
		m, e := object(raw, []string{"ProtocolRequestID", "Token", "Stage", "Source", "Pending", "Committed", "Bytes", "Failure", "Times", "SourceRetained"}, "Pending")
		if e != nil {
			return e
		}
		for _, key := range []string{"SourceRetired", "SourceReleased"} {
			if raw, ok := m[key]; ok && bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
				return fmt.Errorf("null lifetime field %s", key)
			}
		}
		if _, e = object(m["Token"], []string{"PID", "VAddr", "Allocation", "Mapping", "Epoch", "SourceGPU", "SourcePA", "DestinationGPU", "PageBytes", "RequestID"}, ""); e != nil {
			return e
		}
		for _, name := range []string{"Source", "Committed", "Pending"} {
			if name == "Pending" && bytes.Equal(bytes.TrimSpace(m[name]), []byte("null")) {
				continue
			}
			if _, e = object(m[name], []string{"PID", "PAddr", "VAddr", "PageSize", "Valid", "DeviceID", "Unified", "IsMigrating", "IsPinned"}, ""); e != nil {
				return fmt.Errorf("%s: %w", name, e)
			}
		}
		var times map[string]json.RawMessage
		if e = json.Unmarshal(m["Times"], &times); e != nil {
			return e
		}
		for key, value := range times {
			if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
				return fmt.Errorf("null epoch time %s", key)
			}
		}
	}
	return nil
}

func epochParticipantGPUs(s *vm.MigrationSnapshot) []uint64 {
	if len(s.Participants) > 0 {
		return s.Participants
	}
	return []uint64{s.Token.SourceGPU, s.Token.DestinationGPU}
}

func epochTargetVAddrs(s *vm.MigrationSnapshot) []uint64 {
	if len(s.BatchVAddrs) > 0 {
		return s.BatchVAddrs
	}
	return s.Token.BatchVAddrs()
}

func epochGPUsOverlap(a, b []uint64) bool {
	seen := make(map[uint64]bool, len(a))
	for _, g := range a {
		seen[g] = true
	}
	for _, g := range b {
		if seen[g] {
			return true
		}
	}
	return false
}
