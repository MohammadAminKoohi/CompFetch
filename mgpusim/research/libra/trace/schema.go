// Package trace implements bounded, read-only Tier-1 observation, not LIBRA.
package trace

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"io"
	"math"
)

const Version = 1

// Pointer fields deliberately encode unavailable observations as JSON null.
type Record struct {
	RetryOf         *string               `json:"retry_of,omitempty"` // actual immutable CU retry parent
	Migration       *vm.MigrationSnapshot `json:"migration,omitempty"`
	Mapping         *vm.MappingIdentity   `json:"mapping_identity,omitempty"`
	Fault           *string               `json:"translation_failure,omitempty"`
	Visibility      *vm.VisibilityProof   `json:"visibility,omitempty"`
	SchemaVersion   int                   `json:"schema_version"`
	EventID         uint64                `json:"event_id"`
	Time            float64               `json:"sim_time_s"`
	GPU             int                   `json:"gpu_id"`
	CU              int                   `json:"sm_id"`
	CUName          string                `json:"cu_name"`
	PID             uint32                `json:"process_id"`
	RequestID       string                `json:"request_id"`
	RootID          string                `json:"root_request_id"`
	RelatedID       *string               `json:"related_request_id"`
	VA              uint64                `json:"virtual_address"`
	VPN             uint64                `json:"vpn"`
	PageBytes       uint64                `json:"page_bytes"`
	Type            string                `json:"event_type"`
	Level           *string               `json:"source_tlb_level"`
	OwnerBefore     *uint64               `json:"page_owner_before"`
	OwnerAfter      *uint64               `json:"page_owner_after"`
	Write           *bool                 `json:"is_write"`
	Class           string                `json:"classification"`
	PhysicalAddress *uint64               `json:"physical_address"`
	Path            string                `json:"access_path"`
	Component       string                `json:"component"`
}

var types = map[string]bool{"demand_complete": true, "migration_epoch": true, "translation_failure": true, "demand_access": true, "tlb_hit": true, "tlb_miss": true, "tlb_merge": true, "page_walk": true, "pte_map": true, "remote_access": true, "migration_trigger": true, "migration_start": true, "migration_complete": true}

func (r Record) Validate() error {
	if r.RetryOf != nil && (r.Type != "demand_access" || *r.RetryOf == "" || *r.RetryOf == r.RootID) {
		return fmt.Errorf("invalid native retry ancestry")
	}
	visibility := r.Type == "visibility_fault" || r.Type == "visibility_grant" || r.Type == "visibility_failure"
	if (r.SchemaVersion != Version && r.SchemaVersion != 2 && r.SchemaVersion != 3) || visibility != (r.SchemaVersion == 2) || visibility != (r.Visibility != nil) {
		return fmt.Errorf("unsupported schema_version %d", r.SchemaVersion)
	}
	if r.SchemaVersion != 3 && (r.Migration != nil || r.Mapping != nil || r.Fault != nil) {
		return fmt.Errorf("native epoch evidence requires schema3")
	}
	if r.Type == "demand_complete" && r.Class == "cu_memory_fault_retrieved" && (r.SchemaVersion != 3 || r.Fault == nil) {
		return fmt.Errorf("failed CU terminal lacks native failure evidence")
	}
	if e := validateMigrationRecord(r); e != nil {
		return e
	}
	if visibility {
		p := r.Visibility
		if r.Level != nil && *r.Level != "L1" && *r.Level != "L2" {
			return fmt.Errorf("invalid visibility source TLB level")
		}
		if err := p.ValidateBindingEvidence(); err != nil {
			return err
		}
		if r.Type != "visibility_failure" {
			if err := p.ValidateEpochEvidence(r.Time); err != nil {
				return err
			}
		}
		if p.Requester != uint64(r.GPU) || p.RequestID != r.RequestID {
			return fmt.Errorf("visibility source correlation")
		}
		if r.Type == "visibility_fault" {
			if err := p.ValidateFault(vm.PID(r.PID), r.VPN, uint64(r.GPU), r.RequestID); err != nil {
				return err
			}
		}
		if r.Type == "visibility_grant" && (p.Token == nil || p.ServiceID == "" || p.Status != "ready_grant" || !p.Missing) {
			return fmt.Errorf("invalid visibility grant")
		}
		if p.Token != nil {
			t := p.Token
			if t.PID != vm.PID(r.PID) || t.VAddr != r.VA || t.PageBytes != r.PageBytes || t.Incarnation == 0 || t.Generation == 0 {
				return fmt.Errorf("visibility token/page mismatch")
			}
		}
		if r.Type == "visibility_failure" && (p.Status == "" || p.Missing) {
			return fmt.Errorf("invalid negative visibility evidence")
		}
		expectedClass := "tier1_stationary_demand_visibility_not_paper_far_fault"
		if p.Token != nil && p.Token.Unified {
			expectedClass = "tier1_epoch_demand_visibility_not_paper_far_fault"
		}
		if r.Class != expectedClass {
			return fmt.Errorf("incorrect visibility classification")
		}
		if p.Token != nil && (r.PhysicalAddress == nil || *r.PhysicalAddress != p.Token.PAddr) {
			return fmt.Errorf("visibility physical evidence mismatch")
		}
		if r.Type == "visibility_fault" && (r.OwnerBefore == nil || *r.OwnerBefore != p.Token.Owner) {
			return fmt.Errorf("visibility owner before mismatch")
		}
		if r.Type == "visibility_grant" && (r.OwnerAfter == nil || *r.OwnerAfter != p.Token.Owner) {
			return fmt.Errorf("visibility owner after mismatch")
		}
	}
	if r.EventID == 0 || r.RequestID == "" || r.RootID == "" || r.Class == "" || r.Component == "" {
		return fmt.Errorf("missing identity/classification/component")
	}
	if r.GPU < 1 || r.CU < 0 || r.CU >= 64 || r.CUName == "" || r.PID == 0 {
		return fmt.Errorf("invalid source GPU/CU/PID")
	}
	if r.CUName != fmt.Sprintf("GPU[%d].SA[%d].CU[%d]", r.GPU, r.CU/4, r.CU%4) {
		return fmt.Errorf("CU registry/name mismatch")
	}
	if math.IsNaN(r.Time) || math.IsInf(r.Time, 0) || r.Time < 0 {
		return fmt.Errorf("invalid simulated timestamp")
	}
	if !types[r.Type] && !visibility {
		return fmt.Errorf("unsupported event_type %q (far_fault/prefetch not available in this schema)", r.Type)
	}
	if r.PageBytes != 4096 || r.VA/r.PageBytes != r.VPN {
		return fmt.Errorf("invalid page size or VPN")
	}
	if r.Path != "vector" && r.Path != "scalar" && r.Path != "instruction" {
		return fmt.Errorf("invalid access_path")
	}
	if r.Type == "demand_access" || r.Type == "demand_complete" {
		suffix := map[string]string{"vector": ".ToVectorMem", "scalar": ".ToScalarMem", "instruction": ".ToInstMem"}[r.Path]
		if r.Component != r.CUName+suffix {
			return fmt.Errorf("source port/access path mismatch")
		}
	}
	if r.Write == nil {
		return fmt.Errorf("missing access kind")
	}
	if r.Type == "tlb_hit" || r.Type == "tlb_miss" || r.Type == "tlb_merge" {
		if r.Level == nil || (*r.Level != "L1" && *r.Level != "L2") {
			return fmt.Errorf("missing TLB level")
		}
	}
	if r.Type != "demand_access" && r.Type != "remote_access" && r.VA%r.PageBytes != 0 {
		return fmt.Errorf("translation address must be page aligned")
	}
	if (r.Type == "tlb_miss" || r.Type == "tlb_merge") && (r.RelatedID == nil || *r.RelatedID == "") {
		return fmt.Errorf("missing downstream request correlation")
	}
	if r.Type == "pte_map" && r.OwnerAfter == nil {
		return fmt.Errorf("missing observed owner")
	}
	if (r.Type == "migration_start" || r.Type == "migration_complete") && (r.RelatedID == nil || *r.RelatedID == "") {
		return fmt.Errorf("missing migration correlation")
	}
	return nil
}

// Read streams one record at a time. IDs are sequential collector IDs; this
// permits constant-space duplicate detection. Same-time order is preserved.
func Read(reader io.Reader, visit func(Record) error) error {
	br := bufio.NewReaderSize(reader, 64*1024)
	validator := NewValidator()
	for line := 1; ; line++ {
		raw, err := br.ReadSlice('\n')
		if err == io.EOF && len(raw) == 0 {
			if e := validator.Finish(); e != nil {
				return fmt.Errorf("record %d: %w", line, e)
			}
			return nil
		}
		fail := func(e error) error { return fmt.Errorf("record %d: %w", line, e) }
		if err != nil {
			return fail(fmt.Errorf("truncated or oversized JSONL record: %w", err))
		}
		if e := uniqueJSONKeys(raw); e != nil {
			return fail(e)
		}
		var fields map[string]json.RawMessage
		// encoding/json accepts duplicate keys by default; scientific records do not.
		keys := json.NewDecoder(bytes.NewReader(raw))
		tok, e := keys.Token()
		if e != nil || tok != json.Delim('{') {
			return fail(fmt.Errorf("expected JSON object"))
		}
		seenKeys := map[string]bool{}
		for keys.More() {
			k, e := keys.Token()
			if e != nil {
				return fail(e)
			}
			name, ok := k.(string)
			if !ok || seenKeys[name] {
				return fail(fmt.Errorf("duplicate or invalid field %v", k))
			}
			seenKeys[name] = true
			var value json.RawMessage
			if e = keys.Decode(&value); e != nil {
				return fail(e)
			}
		}
		if e := json.Unmarshal(raw, &fields); e != nil {
			return fail(e)
		}
		required := []string{"schema_version", "event_id", "sim_time_s", "gpu_id", "sm_id", "cu_name", "process_id", "request_id", "root_request_id", "virtual_address", "vpn", "page_bytes", "event_type", "classification", "access_path", "component", "is_write", "related_request_id", "source_tlb_level", "page_owner_before", "page_owner_after", "physical_address"}
		for _, key := range required {
			v, ok := fields[key]
			if !ok {
				return fail(fmt.Errorf("missing %s", key))
			}
			if bytes.Equal(v, []byte("null")) && key != "related_request_id" && key != "source_tlb_level" && key != "page_owner_before" && key != "page_owner_after" && key != "physical_address" {
				return fail(fmt.Errorf("null mandatory %s", key))
			}
		}
		var r Record
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if e := dec.Decode(&r); e != nil {
			return fail(e)
		}
		if r.SchemaVersion == 3 {
			if e := requiredMigrationFields(fields); e != nil {
				return fail(e)
			}
		}
		if r.SchemaVersion == 2 {
			if e := requiredVisibilityFields(fields["visibility"]); e != nil {
				return fail(e)
			}
		}
		if e := validator.Process(r); e != nil {
			return fail(e)
		}
		if visit != nil {
			if e := visit(r); e != nil {
				return fail(e)
			}
		}
	}
}

// Validator is the same bounded causal validator used by Read, exposed for live
// serial observation. It is fail-stop: discard it after any error.
// rootIdentity contains every field compared against later descendants. Full
// original records remain in the capture; retaining their unused payload here
// duplicates provenance without adding a validation invariant.
type rootIdentity struct {
	GPU, CU int
	PID     uint32
	VPN     uint64
	Path    string
	Write   bool
}

type Validator struct {
	completed     map[string]bool
	epochs        map[uint64]Record
	lastEpoch     uint64
	maxConcurrent int
	visibility    map[string]Record
	previousID    uint64
	previousTime  float64
	active, walks map[string]Record
	roots         map[string]rootIdentity
	downstream    map[string]bool
}

func NewValidator() *Validator {
	return NewConcurrentValidator(2)
}

// NewConcurrentValidator creates a trace validator permitting up to
// maxConcurrent (1 or 2) strictly disjoint concurrent migration epochs.
func NewConcurrentValidator(maxConcurrent int) *Validator {
	if maxConcurrent < 1 {
		maxConcurrent = 1
	}
	if maxConcurrent > 2 {
		maxConcurrent = 2
	}
	return &Validator{completed: map[string]bool{}, maxConcurrent: maxConcurrent, visibility: map[string]Record{}, active: map[string]Record{}, roots: map[string]rootIdentity{}, walks: map[string]Record{}, downstream: map[string]bool{}}
}
func (v *Validator) Finish() error {
	if len(v.epochs) > 0 {
		return fmt.Errorf("trace ends with pending native epoch")
	}
	if len(v.visibility) > 0 {
		return fmt.Errorf("trace ends with pending visibility service")
	}
	if len(v.active) > 0 {
		return fmt.Errorf("trace ends with pending migration")
	}
	return nil
}
func (v *Validator) Process(r Record) error {
	if e := r.Validate(); e != nil {
		return e
	}
	if r.EventID != v.previousID+1 {
		return fmt.Errorf("duplicate, missing, or reordered event_id")
	}
	if r.Time < v.previousTime {
		return fmt.Errorf("decreasing simulation time")
	}
	if r.Type == "demand_access" {
		if r.RequestID != r.RootID {
			return fmt.Errorf("demand root/request mismatch")
		}
		if _, exists := v.roots[r.RootID]; exists {
			return fmt.Errorf("duplicate demand request")
		}
		if len(v.roots) >= 4000000 {
			return fmt.Errorf("parser root bound exceeded")
		}
		v.roots[r.RootID] = rootIdentity{GPU: r.GPU, CU: r.CU, PID: r.PID, VPN: r.VPN, Path: r.Path, Write: *r.Write}
	} else {
		root, ok := v.roots[r.RootID]
		policyPage := r.Type == "migration_epoch" && r.Migration != nil && r.Migration.ActionID != "" && r.Class == "policy_single_migration_epoch"
		if !ok || root.GPU != r.GPU || root.CU != r.CU || root.PID != r.PID || root.Path != r.Path || root.VPN != r.VPN && !policyPage || root.Write != *r.Write {
			return fmt.Errorf("missing or inconsistent originating request")
		}
	}
	if r.Type == "demand_complete" {
		terminal := r.Class == "cu_memory_response_retrieved" && r.Fault == nil || r.Class == "cu_memory_fault_retrieved" && r.Fault != nil
		if r.RequestID != r.RootID || !terminal || v.completed[r.RootID] {
			return fmt.Errorf("duplicate or uncorrelated CU completion")
		}
		v.completed[r.RootID] = true
	}
	if r.Type == "tlb_miss" {
		if len(v.downstream) >= 4000000 {
			return fmt.Errorf("parser transaction bound exceeded")
		}
		v.downstream[*r.RelatedID] = true
	}
	if r.Type == "tlb_merge" && !v.downstream[*r.RelatedID] {
		return fmt.Errorf("merge has no observed downstream transaction")
	}
	if r.Type == "page_walk" {
		if !v.downstream[r.RequestID] {
			return fmt.Errorf("walk has no observed TLB miss")
		}
		v.walks[r.RequestID] = r
	}
	if r.Type == "pte_map" {
		w, ok := v.walks[r.RequestID]
		if !ok || w.RootID != r.RootID {
			return fmt.Errorf("map has no matching walk")
		}
		delete(v.walks, r.RequestID)
	}
	if r.Type == "visibility_fault" {
		w, ok := v.walks[r.RequestID]
		if !ok || w.RootID != r.RootID || len(v.visibility) >= 4096 {
			return fmt.Errorf("visibility fault without matching walk or service bound")
		}
		if _, ok := v.visibility[r.Visibility.ServiceID]; ok {
			return fmt.Errorf("duplicate visibility service")
		}
		v.visibility[r.Visibility.ServiceID] = r
	}
	if r.Type == "visibility_grant" {
		f, ok := v.visibility[r.Visibility.ServiceID]
		matching := ok && r.Visibility.Token != nil && *f.Visibility.Token == *r.Visibility.Token
		if ok && r.Visibility.Previous != nil && *f.Visibility.Token == *r.Visibility.Previous && r.Visibility.ValidateEpochEvidence(r.Time) == nil {
			matching = true
		}
		if !matching || f.RootID != r.RootID || f.RequestID != r.RequestID {
			return fmt.Errorf("visibility grant without matching fault/token")
		}
		delete(v.visibility, r.Visibility.ServiceID)
	}
	if r.Type == "visibility_failure" {
		delete(v.visibility, r.Visibility.ServiceID)
		if _, ok := v.walks[r.RequestID]; !ok && (r.Level == nil || (*r.Level != "L1" && *r.Level != "L2") || r.Visibility.Status != "write_permission") {
			return fmt.Errorf("negative mapping without walk")
		}
		delete(v.walks, r.RequestID)
	}
	if r.Type == "migration_start" {
		if _, ok := v.active[*r.RelatedID]; ok {
			return fmt.Errorf("duplicate migration start")
		}
		if len(v.active) >= 4096 {
			return fmt.Errorf("too many pending migrations")
		}
		v.active[*r.RelatedID] = r
	}
	if r.Type == "migration_complete" {
		s, ok := v.active[*r.RelatedID]
		if !ok || s.PID != r.PID || s.VPN != r.VPN || s.RootID != r.RootID {
			return fmt.Errorf("migration completion without matching start")
		}
		delete(v.active, *r.RelatedID)
	}
	if e := v.processEpoch(r); e != nil {
		return e
	}
	v.previousID = r.EventID
	v.previousTime = r.Time
	return nil
}
