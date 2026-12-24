package pipeline

import (
	"fmt"
	"sort"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
)

// LocalCounterConfig enables a conservative modeled population: completed
// L1 vector lookups joined to successful, native-proven local completions.
// Hit-only is retained by default; misses/merges require explicit selection.
// The inspector is read-only on the serial simulator event thread.
type LocalCounterConfig struct {
	GPUPage bool // distinct GPU-page accepted-lookup architecture; Tier1 stays default
	// IncludeMissesAndMerges opts into the separately labeled L1 lookup population.
	// False preserves the original hit-only model.
	IncludeMissesAndMerges bool
	Enabled                bool
	MaxRequests            int
	Inspect                func(vm.PID, uint64) (vm.Page, vm.MappingIdentity, bool)
	UnifiedBinding         func(vm.Page, vm.MappingIdentity) bool // same native visibility authority, optional.
}

// LookupCounterStats describes the expanded population, not a second estimator.
type LookupCounterStats struct {
	Hits, Misses, Merges                         uint64
	EligibleHits, EligibleMisses, EligibleMerges uint64
	NoMonitor, StaleMonitor, Failed, WrongSource uint64
}
type LocalCounterStats struct {
	GPU                                                                                                                  *estimator.GPUState `json:"gpu_page_registers,omitempty"`
	Lookup                                                                                                               *LookupCounterStats `json:",omitempty"`
	Hits, Completed, Counted, Unmonitored, LocalReports, Remote, Unproven, Unmatched, Stale, Duplicate, Rebound, Retired uint64
	Pending                                                                                                              int
}
type counterHit struct {
	Monitor *mmp.MonitorToken
	Record  lt.Record
	Page    vm.Page
	Binding vm.MappingIdentity
}
type counterLease struct {
	Token mmp.MonitorToken
	Page  vm.Page
}

// LocalCounter owns correlation/lease checks only. All counts and threshold
// updates belong to the existing estimator and MMAT, never a parallel counter.
type LocalCounter struct {
	retries   map[string]string
	c         *Connection
	cfg       LocalCounterConfig
	hits      map[string]counterHit
	completed map[string]bool
	leases    map[mmp.MonitorToken]counterLease
	stats     LocalCounterStats
}

func NewLocalCounter(c *Connection, cfg LocalCounterConfig) (*LocalCounter, error) {
	if !cfg.Enabled {
		return nil, nil
	}
	label := mmp.Tier1LocalTLB
	if cfg.IncludeMissesAndMerges {
		label = mmp.Tier1LocalLookups
	}
	if cfg.GPUPage {
		label = mmp.NativeGPUPageLookups
		if !cfg.IncludeMissesAndMerges {
			return nil, fmt.Errorf("GPU page requires native lookup events")
		}
	}
	if c == nil || cfg.Inspect == nil || cfg.MaxRequests < 1 || cfg.MaxRequests > 4000000 || c.cfg.DemandProxy || !c.cfg.Enabled || !c.cfg.Monitoring || c.Estimator.EvidenceLabel() != label {
		return nil, fmt.Errorf("invalid modeled local counter configuration")
	}
	x := &LocalCounter{c: c, cfg: cfg, hits: map[string]counterHit{}, completed: map[string]bool{}, leases: map[mmp.MonitorToken]counterLease{}}
	if cfg.IncludeMissesAndMerges {
		x.stats.Lookup = &LookupCounterStats{}
	}
	return x, nil
}

func (x *LocalCounter) current(pid uint64, vpn uint64) (vm.Page, vm.MappingIdentity, bool) {
	p, b, ok := x.cfg.Inspect(vm.PID(pid), vpn*4096)
	return p, b, ok && p.Valid && (!p.Unified || x.cfg.UnifiedBinding != nil && x.cfg.UnifiedBinding(p, b)) && !p.IsMigrating && p.PageSize == 4096 && p.PID == vm.PID(pid) && p.VAddr == vpn*4096 && b.Allocation > 0 && b.Version > 0
}
func (x *LocalCounter) stamp(r lt.Record, what string) mmp.Cause {
	return mmp.Cause{ID: fmt.Sprintf("local-tlb:%d:%s:%s", r.EventID, r.RootID, what), Sequence: r.EventID, TimeS: r.Time}
}

// Process runs at the existing BeforeRecord boundary, before a same-event
// trigger. No future event, new simulator event or timing parameter is used.
func (x *LocalCounter) Process(r lt.Record) error {
	if x == nil {
		return nil
	}
	if err := r.Validate(); err != nil {
		return err
	}
	if x.cfg.GPUPage {
		return x.processGPU(r)
	}
	all := r.Type == "visibility_fault" || r.Type == "migration_trigger"
	sourceCheck := r.Path == "vector" && (r.Type == "demand_complete" || r.Type == "tlb_hit" || r.Type == "tlb_miss" || x.cfg.IncludeMissesAndMerges && r.Type == "tlb_merge")
	pageCheck := r.Type == "pte_map" || r.Type == "migration_epoch"
	var tokens []mmp.MonitorToken
	if all || sourceCheck || pageCheck {
		for t := range x.leases {
			if all || sourceCheck && t.Source == (mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}) || pageCheck && t.PID == uint64(r.PID) && t.VPN == r.VPN {
				tokens = append(tokens, t)
			}
		}
	}
	sort.Slice(tokens, func(i, j int) bool {
		if tokens[i].Generation != tokens[j].Generation {
			return tokens[i].Generation < tokens[j].Generation
		}
		return monitorTokenLess(tokens[i], tokens[j])
	})
	for _, t := range tokens {
		lease := x.leases[t]
		p, b, ok := x.current(t.PID, t.VPN)
		if !x.c.MMP.MonitorValid(t) || !ok || p.DeviceID != uint64(t.GPU) || p.PAddr != lease.Page.PAddr || b.Allocation != t.Allocation || b.Version != t.Mapping {
			cause := x.stamp(r, fmt.Sprintf("retire:%d", t.Generation))
			if err := x.c.Estimator.Retire(t, cause); err != nil {
				return err
			}
			if err := x.c.PPC.InvalidateMonitor(t, cause); err != nil {
				return err
			}
			if err := x.c.log("local_counter_retire", cause, t); err != nil {
				return err
			}
			delete(x.leases, t)
			x.stats.Retired++
		}
	}
	if x.cfg.IncludeMissesAndMerges {
		return x.processLookups(r)
	}
	if r.Path != "vector" {
		return nil
	}
	if r.Type == "tlb_hit" && r.Level != nil && *r.Level == "L1" {
		x.stats.Hits++
		if _, exists := x.hits[r.RootID]; exists || x.completed[r.RootID] {
			x.stats.Duplicate++
			return nil
		}
		p, b, ok := x.current(uint64(r.PID), r.VPN)
		if !ok || r.Mapping == nil || *r.Mapping != b {
			x.stats.Unproven++
			return nil
		}
		if p.DeviceID != uint64(r.GPU) {
			x.stats.Remote++
			return nil
		}
		if len(x.hits) >= x.cfg.MaxRequests {
			return fmt.Errorf("local TLB pending bound exceeded")
		}
		x.hits[r.RootID] = counterHit{Record: r, Page: p, Binding: b}
	}
	if r.Type != "demand_complete" {
		return nil
	}
	x.stats.Completed++
	if x.completed[r.RootID] {
		x.stats.Duplicate++
		return nil
	}
	if len(x.completed) >= x.cfg.MaxRequests {
		return fmt.Errorf("local TLB completion bound exceeded")
	}
	x.completed[r.RootID] = true
	hit, ok := x.hits[r.RootID]
	if !ok {
		x.stats.Unmatched++
		return nil
	}
	delete(x.hits, r.RootID)
	if r.Fault != nil {
		x.stats.Stale++
		return nil
	}
	p, b, valid := x.current(uint64(r.PID), r.VPN)
	if !valid || p != hit.Page || b != hit.Binding || r.Mapping == nil || *r.Mapping != b || hit.Record.GPU != r.GPU || hit.Record.CU != r.CU || hit.Record.PID != r.PID || hit.Record.VPN != r.VPN || hit.Record.Time > r.Time {
		x.stats.Stale++
		return nil
	}
	return x.countCompleted(r, hit)
}

func monitorTokenLess(a, b mmp.MonitorToken) bool {
	if a.GPU != b.GPU {
		return a.GPU < b.GPU
	}
	if a.CU != b.CU {
		return a.CU < b.CU
	}
	if a.PID != b.PID {
		return a.PID < b.PID
	}
	if a.Way != b.Way {
		return a.Way < b.Way
	}
	if a.VPN != b.VPN {
		return a.VPN < b.VPN
	}
	if a.Generation != b.Generation {
		return a.Generation < b.Generation
	}
	if a.Allocation != b.Allocation {
		return a.Allocation < b.Allocation
	}
	return a.Mapping < b.Mapping
}

func (x *LocalCounter) selectMonitor(r lt.Record, p vm.Page, b vm.MappingIdentity) (int, *mmp.MonitorToken, error) {
	source := mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}
	way := x.c.MMP.MatchObservedWay(source, r.VPN)
	// Sort lease tokens into a deterministic total order before scanning so Go
	// map iteration randomization cannot change which resident monitor is picked.
	keys := make([]mmp.MonitorToken, 0, len(x.leases))
	for t := range x.leases {
		keys = append(keys, t)
	}
	sort.Slice(keys, func(i, j int) bool { return monitorTokenLess(keys[i], keys[j]) })
	// The distance threshold governs acquisition, not a resident monitor's
	// lifetime as its learned sequential stream moves beyond that threshold.
	for _, t := range keys {
		if t.Source == source && t.VPN == r.VPN && x.c.MMP.MonitorValid(t) {
			way = t.Way
			break
		}
	}
	if way < 0 {
		return -1, nil, nil
	}
	var retained *mmp.MonitorToken
	for _, t := range keys {
		if t.Source == source && t.Way == way && x.c.MMP.MonitorValid(t) {
			v := t
			retained = &v
			break
		}
	}
	if retained == nil {
		t, err := x.c.Estimator.Bind(source, way, r.VPN, x.stamp(r, "bind"), mmp.PageLifetime{Allocation: b.Allocation, Mapping: b.Version})
		if err != nil {
			return -1, nil, err
		}
		x.leases[t] = counterLease{t, p}
		retained = &t
		x.stats.Rebound++
		if err = x.c.log("local_counter_bind", x.stamp(r, "bind"), t); err != nil {
			return -1, nil, err
		}
	}
	return way, retained, nil
}

func (x *LocalCounter) countCompleted(r lt.Record, hit counterHit) error {
	b := hit.Binding
	source := mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}
	var way int
	if x.cfg.IncludeMissesAndMerges {
		if hit.Monitor == nil {
			x.stats.Lookup.NoMonitor++
			x.stats.Unmatched++
			return x.lookupAudit(r, hit, "no_monitor_at_lookup")
		}
		if !x.c.MMP.MonitorValid(*hit.Monitor) {
			x.stats.Lookup.StaleMonitor++
			x.stats.Stale++
			return x.lookupAudit(r, hit, "stale_monitor")
		}
		way = hit.Monitor.Way
	} else {
		var err error
		way, _, err = x.selectMonitor(r, hit.Page, hit.Binding)
		if err != nil {
			return err
		}
		if way < 0 {
			x.stats.Unmatched++
			return nil
		}
	}
	owner := r.GPU
	suffix := fmt.Sprintf("hit:%d:complete", hit.Record.EventID)
	if x.cfg.IncludeMissesAndMerges {
		suffix = fmt.Sprintf("lookup:%s:%d:complete", hit.Record.Type, hit.Record.EventID)
	}
	result, err := x.c.Observe(estimator.Observation{Page: estimator.Page{PID: uint64(r.PID), GPU: r.GPU, VPN: r.VPN}, Origin: source, Cause: x.stamp(r, suffix), Delta: 1, Owner: &owner, Label: x.c.Estimator.EvidenceLabel(), Lifetime: &mmp.PageLifetime{Allocation: b.Allocation, Mapping: b.Version}})
	if err == nil && result.Status == "admitted" {
		x.stats.Counted++
	} else if err == nil {
		x.stats.Unmonitored++
	}
	if err == nil && x.cfg.IncludeMissesAndMerges {
		err = x.lookupAudit(r, hit, result.Status)
	}
	if err == nil {
		// Report only for this actually observed local page, using its owner's
		// own live MMAT way. Never prepopulate unseen future candidate counts.
		value, proof := x.c.MMP.ReadAccessEstimate(source, way)
		if value != nil && proof != nil {
			// A native accepted migration uses frozen admission evidence. Do not
			// publish a new logical owner before its actual physical receipt.
			if state, ok := x.c.PPC.Snapshot(ppc.PageKey{PID: uint64(r.PID), VPN: r.VPN}); ok && state.PhysicalRequest != "" {
				return nil
			}
			cause := x.stamp(r, "local_owner_estimate")
			owner := r.GPU
			if err = x.c.Owner(ppc.Ownership{Page: ppc.PageKey{PID: uint64(r.PID), VPN: r.VPN}, Owner: &owner, Cause: cause, Evidence: x.ownerLabel()}); err != nil {
				return err
			}
			if err = x.c.PPC.RecordLocalEstimate(ppc.PageKey{PID: uint64(r.PID), VPN: r.VPN}, source, *value, proof, cause); err != nil {
				return err
			}
			x.stats.LocalReports++
			err = x.c.log("local_owner_estimate", cause, struct {
				Page    ppc.PageKey
				Source  mmp.Source
				Count   uint64
				Monitor *mmp.MonitorEvidence
				Binding vm.MappingIdentity
			}{ppc.PageKey{PID: uint64(r.PID), VPN: r.VPN}, source, *value, proof, b})
		}
	}
	return err
}

func (x *LocalCounter) Snapshot() LocalCounterStats {
	if x == nil {
		return LocalCounterStats{}
	}
	s := x.stats
	if x.cfg.GPUPage {
		s.GPU = x.c.Estimator.NativeGPUState()
	}
	if s.Lookup != nil {
		v := *s.Lookup
		s.Lookup = &v
	}
	s.Pending = len(x.hits)
	return s
}

func (x *LocalCounter) ownerLabel() string {
	if x.cfg.IncludeMissesAndMerges {
		return "actual_completed_local_l1_lookup_binding_v1"
	}
	return "actual_completed_local_tlb_hit_binding"
}
func (x *LocalCounter) lookupAudit(r lt.Record, lookup counterHit, status string) error {
	if !x.cfg.IncludeMissesAndMerges {
		return nil
	}
	return x.c.log("local_counter_lookup_completion", x.stamp(r, "lookup_completion"), struct {
		Lookup     lt.Record
		Completion lt.Record
		Monitor    *mmp.MonitorToken
		Status     string
	}{lookup.Record, r, lookup.Monitor, status})
}
func (x *LocalCounter) processLookups(r lt.Record) error {
	if r.Path != "vector" {
		return nil
	}
	lookup := r.Level != nil && *r.Level == "L1" && (r.Type == "tlb_hit" || r.Type == "tlb_miss" || r.Type == "tlb_merge")
	if lookup {
		if _, exists := x.hits[r.RootID]; exists || x.completed[r.RootID] {
			x.stats.Duplicate++
			return nil
		}
		switch r.Type {
		case "tlb_hit":
			x.stats.Hits++
			x.stats.Lookup.Hits++
		case "tlb_miss":
			x.stats.Lookup.Misses++
		case "tlb_merge":
			x.stats.Lookup.Merges++
		}
		p, b, ok := x.current(uint64(r.PID), r.VPN)
		if !ok || r.Mapping == nil || *r.Mapping != b {
			x.stats.Unproven++
			return nil
		}
		if p.DeviceID != uint64(r.GPU) {
			x.stats.Remote++
			return nil
		}
		if len(x.hits) >= x.cfg.MaxRequests {
			return fmt.Errorf("local L1 lookup pending bound exceeded")
		}
		_, token, err := x.selectMonitor(r, p, b)
		if err != nil {
			return err
		}
		x.hits[r.RootID] = counterHit{Record: r, Page: p, Binding: b, Monitor: token}
		return nil
	}
	if r.Type != "demand_complete" {
		return nil
	}
	x.stats.Completed++
	if x.completed[r.RootID] {
		x.stats.Duplicate++
		return nil
	}
	hit, found := x.hits[r.RootID]
	// A mismatched terminal must not consume another source's legitimate waiter.
	if found && (hit.Record.GPU != r.GPU || hit.Record.CU != r.CU || hit.Record.PID != r.PID || hit.Record.VPN != r.VPN || hit.Record.Path != r.Path || *hit.Record.Write != *r.Write || hit.Record.EventID >= r.EventID || hit.Record.Time > r.Time) {
		x.stats.Lookup.WrongSource++
		return nil
	}
	if len(x.completed) >= x.cfg.MaxRequests {
		return fmt.Errorf("local L1 lookup completion bound exceeded")
	}
	x.completed[r.RootID] = true
	delete(x.hits, r.RootID)
	if r.Fault != nil || r.Class != "cu_memory_response_retrieved" {
		x.stats.Lookup.Failed++
		if found {
			return x.lookupAudit(r, hit, "failed_completion")
		}
		return nil
	}
	if !found {
		x.stats.Unmatched++
		return nil
	}
	p, b, ok := x.current(uint64(r.PID), r.VPN)
	if !ok || p != hit.Page || b != hit.Binding || p.DeviceID != uint64(r.GPU) || r.Mapping == nil || *r.Mapping != b {
		x.stats.Stale++
		return x.lookupAudit(r, hit, "stale_native_binding")
	}
	switch hit.Record.Type {
	case "tlb_hit":
		x.stats.Lookup.EligibleHits++
	case "tlb_miss":
		x.stats.Lookup.EligibleMisses++
	case "tlb_merge":
		x.stats.Lookup.EligibleMerges++
	}
	return x.countCompleted(r, hit)
}
