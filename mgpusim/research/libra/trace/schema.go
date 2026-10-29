// Package trace implements bounded, read-only Tier-1 observation, not LIBRA.
package trace

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
)

const Version = 1

// Pointer fields deliberately encode unavailable observations as JSON null.
type Record struct {
	SchemaVersion   int     `json:"schema_version"`
	EventID         uint64  `json:"event_id"`
	Time            float64 `json:"sim_time_s"`
	GPU             int     `json:"gpu_id"`
	CU              int     `json:"sm_id"`
	CUName          string  `json:"cu_name"`
	PID             uint32  `json:"process_id"`
	RequestID       string  `json:"request_id"`
	RootID          string  `json:"root_request_id"`
	RelatedID       *string `json:"related_request_id"`
	VA              uint64  `json:"virtual_address"`
	VPN             uint64  `json:"vpn"`
	PageBytes       uint64  `json:"page_bytes"`
	Type            string  `json:"event_type"`
	Level           *string `json:"source_tlb_level"`
	OwnerBefore     *uint64 `json:"page_owner_before"`
	OwnerAfter      *uint64 `json:"page_owner_after"`
	Write           *bool   `json:"is_write"`
	Class           string  `json:"classification"`
	PhysicalAddress *uint64 `json:"physical_address"`
	Path            string  `json:"access_path"`
	Component       string  `json:"component"`
}

var types = map[string]bool{"demand_access": true, "tlb_hit": true, "tlb_miss": true, "tlb_merge": true, "page_walk": true, "pte_map": true, "remote_access": true, "migration_trigger": true, "migration_start": true, "migration_complete": true}

func (r Record) Validate() error {
	if r.SchemaVersion != Version {
		return fmt.Errorf("unsupported schema_version %d", r.SchemaVersion)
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
	if !types[r.Type] {
		return fmt.Errorf("unsupported event_type %q (far_fault/prefetch not available in this schema)", r.Type)
	}
	if r.PageBytes != 4096 || r.VA/r.PageBytes != r.VPN {
		return fmt.Errorf("invalid page size or VPN")
	}
	if r.Path != "vector" && r.Path != "scalar" && r.Path != "instruction" {
		return fmt.Errorf("invalid access_path")
	}
	if r.Type == "demand_access" {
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
	var previousID uint64
	var previousTime float64
	active := map[string]Record{}
	roots := map[string]Record{}
	downstream := map[string]bool{}
	walks := map[string]Record{}
	for line := 1; ; line++ {
		raw, err := br.ReadSlice('\n')
		if err == io.EOF && len(raw) == 0 {
			if len(active) > 0 {
				return fmt.Errorf("record %d: trace ends with pending migration", line)
			}
			return nil
		}
		fail := func(e error) error { return fmt.Errorf("record %d: %w", line, e) }
		if err != nil {
			return fail(fmt.Errorf("truncated or oversized JSONL record: %w", err))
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
		if e := r.Validate(); e != nil {
			return fail(e)
		}
		if r.EventID != previousID+1 {
			return fail(fmt.Errorf("duplicate, missing, or reordered event_id"))
		}
		if r.Time < previousTime {
			return fail(fmt.Errorf("decreasing simulation time"))
		}
		if r.Type == "demand_access" {
			if r.RequestID != r.RootID {
				return fail(fmt.Errorf("demand root/request mismatch"))
			}
			if _, exists := roots[r.RootID]; exists {
				return fail(fmt.Errorf("duplicate demand request"))
			}
			if len(roots) >= 1000000 {
				return fail(fmt.Errorf("parser root bound exceeded"))
			}
			roots[r.RootID] = r
		} else {
			root, ok := roots[r.RootID]
			if !ok || root.GPU != r.GPU || root.CU != r.CU || root.PID != r.PID || root.Path != r.Path || root.VPN != r.VPN || *root.Write != *r.Write {
				return fail(fmt.Errorf("missing or inconsistent originating request"))
			}
		}
		if r.Type == "tlb_miss" {
			if len(downstream) >= 1000000 {
				return fail(fmt.Errorf("parser transaction bound exceeded"))
			}
			downstream[*r.RelatedID] = true
		}
		if r.Type == "tlb_merge" && !downstream[*r.RelatedID] {
			return fail(fmt.Errorf("merge has no observed downstream transaction"))
		}
		if r.Type == "page_walk" {
			if !downstream[r.RequestID] {
				return fail(fmt.Errorf("walk has no observed TLB miss"))
			}
			walks[r.RequestID] = r
		}
		if r.Type == "pte_map" {
			w, ok := walks[r.RequestID]
			if !ok || w.RootID != r.RootID {
				return fail(fmt.Errorf("map has no matching walk"))
			}
			delete(walks, r.RequestID)
		}
		if r.Type == "migration_start" {
			if _, ok := active[*r.RelatedID]; ok {
				return fail(fmt.Errorf("duplicate migration start"))
			}
			if len(active) >= 4096 {
				return fail(fmt.Errorf("too many pending migrations"))
			}
			active[*r.RelatedID] = r
		}
		if r.Type == "migration_complete" {
			s, ok := active[*r.RelatedID]
			if !ok || s.PID != r.PID || s.VPN != r.VPN || s.RootID != r.RootID {
				return fail(fmt.Errorf("migration completion without matching start"))
			}
			delete(active, *r.RelatedID)
		}
		previousID = r.EventID
		previousTime = r.Time
		if visit != nil {
			if e := visit(r); e != nil {
				return fail(e)
			}
		}
	}
}
