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
// representatives of successful L1 vector-TLB hits on stationary local pages.
// The inspector is read-only on the serial simulator event thread.
type LocalCounterConfig struct {
	Enabled        bool
	MaxRequests    int
	Inspect        func(vm.PID, uint64) (vm.Page, vm.MappingIdentity, bool)
	UnifiedBinding func(vm.Page, vm.MappingIdentity) bool // same native visibility authority, optional.
}
type LocalCounterStats struct {
	Hits, Completed, Counted, Unmonitored, LocalReports, Remote, Unproven, Unmatched, Stale, Duplicate, Rebound, Retired uint64
	Pending                                                                                                              int
}
type counterHit struct {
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
	if c == nil || cfg.Inspect == nil || cfg.MaxRequests < 1 || cfg.MaxRequests > 1000000 || c.cfg.DemandProxy || !c.cfg.Enabled || !c.cfg.Monitoring || c.Estimator.EvidenceLabel() != mmp.Tier1LocalTLB {
		return nil, fmt.Errorf("invalid modeled local counter configuration")
	}
	return &LocalCounter{c: c, cfg: cfg, hits: map[string]counterHit{}, completed: map[string]bool{}, leases: map[mmp.MonitorToken]counterLease{}}, nil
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
	all := r.Type == "visibility_fault" || r.Type == "migration_trigger"
	sourceCheck := r.Path == "vector" && (r.Type == "demand_complete" || r.Type == "tlb_hit" || r.Type == "tlb_miss")
	pageCheck := r.Type == "pte_map" || r.Type == "migration_epoch"
	var tokens []mmp.MonitorToken
	if all || sourceCheck || pageCheck {
		for t := range x.leases {
			if all || sourceCheck && t.Source == (mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}) || pageCheck && t.PID == uint64(r.PID) && t.VPN == r.VPN {
				tokens = append(tokens, t)
			}
		}
	}
	sort.Slice(tokens, func(i, j int) bool { return tokens[i].Generation < tokens[j].Generation })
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
		x.hits[r.RootID] = counterHit{r, p, b}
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
	p, b, valid := x.current(uint64(r.PID), r.VPN)
	if !valid || p != hit.Page || b != hit.Binding || r.Mapping == nil || *r.Mapping != b || hit.Record.GPU != r.GPU || hit.Record.CU != r.CU || hit.Record.PID != r.PID || hit.Record.VPN != r.VPN || hit.Record.Time > r.Time {
		x.stats.Stale++
		return nil
	}
	source := mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}
	way := x.c.MMP.MatchObservedWay(source, r.VPN)
	// The distance threshold governs acquisition, not a resident monitor's
	// lifetime as its learned sequential stream moves beyond that threshold.
	for t := range x.leases {
		if t.Source == source && t.VPN == r.VPN && x.c.MMP.MonitorValid(t) {
			way = t.Way
			break
		}
	}
	if way < 0 {
		x.stats.Unmatched++
		return nil
	}
	var retained bool
	for t := range x.leases {
		if t.Source == source && t.Way == way && x.c.MMP.MonitorValid(t) {
			retained = true
			break
		}
	}
	if !retained {
		t, err := x.c.Estimator.Bind(source, way, r.VPN, x.stamp(r, "bind"), mmp.PageLifetime{Allocation: b.Allocation, Mapping: b.Version})
		if err != nil {
			return err
		}
		x.leases[t] = counterLease{t, p}
		x.stats.Rebound++
		if err = x.c.log("local_counter_bind", x.stamp(r, "bind"), t); err != nil {
			return err
		}
	}
	owner := r.GPU
	result, err := x.c.Observe(estimator.Observation{Page: estimator.Page{PID: uint64(r.PID), GPU: r.GPU, VPN: r.VPN}, Origin: source, Cause: x.stamp(r, fmt.Sprintf("hit:%d:complete", hit.Record.EventID)), Delta: 1, Owner: &owner, Label: mmp.Tier1LocalTLB, Lifetime: &mmp.PageLifetime{Allocation: b.Allocation, Mapping: b.Version}})
	if err == nil && result.Status == "admitted" {
		x.stats.Counted++
	} else if err == nil {
		x.stats.Unmonitored++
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
			if err = x.c.Owner(ppc.Ownership{Page: ppc.PageKey{PID: uint64(r.PID), VPN: r.VPN}, Owner: &owner, Cause: cause, Evidence: "actual_completed_local_tlb_hit_binding"}); err != nil {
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
	s.Pending = len(x.hits)
	return s
}
