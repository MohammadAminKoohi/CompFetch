package pipeline

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"sort"
)

func (x *LocalCounter) pruneGPU(r lt.Record) error {
	tokens := make([]mmp.MonitorToken, 0, len(x.leases))
	all := r.Type == "visibility_fault" || r.Type == "migration_epoch" || r.Type == "migration_trigger" || r.Type == "pte_map"
	for t := range x.leases {
		if !all && t.Source != (mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}) && !(t.PID == uint64(r.PID) && t.GPU == r.GPU && t.VPN == r.VPN) {
			continue
		}
		tokens = append(tokens, t)
	}
	sort.Slice(tokens, func(i, j int) bool { return tokens[i].Generation < tokens[j].Generation })
	for _, t := range tokens {
		lease := x.leases[t]
		p, b, ok := x.current(t.PID, t.VPN)
		if x.c.MMP.MonitorValid(t) && ok && p.DeviceID == uint64(t.GPU) && p.PAddr == lease.Page.PAddr && b.Allocation == t.Allocation && b.Version == t.Mapping {
			continue
		}
		c := x.stamp(r, fmt.Sprintf("gpu_retire:%d", t.Generation))
		if err := x.c.Estimator.Retire(t, c); err != nil {
			return err
		}
		if err := x.c.PPC.InvalidateMonitor(t, c); err != nil {
			return err
		}
		if err := x.c.log("local_counter_retire", c, t); err != nil {
			return err
		}
		delete(x.leases, t)
		x.stats.Retired++
	}
	return nil
}

func (x *LocalCounter) processGPU(r lt.Record) error {
	if err := x.pruneGPU(r); err != nil {
		return err
	}
	if r.Type == "demand_access" && r.RetryOf != nil {
		if x.retries == nil {
			x.retries = map[string]string{}
		}
		if len(x.retries) >= x.cfg.MaxRequests {
			return fmt.Errorf("native retry ledger exhausted")
		}
		root := *r.RetryOf
		if v := x.retries[root]; v != "" {
			root = v
		}
		if root == r.RootID {
			return fmt.Errorf("native retry cycle")
		}
		x.retries[r.RootID] = root
	}
	if r.Path == "instruction" || r.Level == nil || *r.Level != "L1" || (r.Type != "tlb_hit" && r.Type != "tlb_miss" && r.Type != "tlb_merge") {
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
	way, _, err := x.selectMonitor(r, p, b)
	if err != nil {
		return err
	}
	root := r.RootID
	if v := x.retries[root]; v != "" {
		root = v
	}
	owner := r.GPU
	result, err := x.c.Observe(estimator.Observation{LogicalID: root, Page: estimator.Page{PID: uint64(r.PID), GPU: r.GPU, VPN: r.VPN}, Origin: mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}, Cause: x.stamp(r, "gpu_lookup"), Delta: 1, Owner: &owner, Label: mmp.NativeGPUPageLookups, Lifetime: &mmp.PageLifetime{Allocation: b.Allocation, Mapping: b.Version}})
	if err != nil {
		return err
	}
	switch result.Status {
	case "admitted":
		x.stats.Counted++
	case "ignored_duplicate":
		x.stats.Duplicate++
	default:
		x.stats.Unmonitored++
	}
	// Publish the actual observing CU's historical way when available, retaining
	// the existing GPU-resident bridge. A GPU report may also update a subscriber
	// on another CU: that is explicitly native GPU evidence, not a borrowed CU
	// observation. Only the genuinely accessed local page may receive owner data.
	if way >= 0 {
		observer := mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}
		value, proof := x.c.MMP.ReadAccessEstimate(observer, way)
		if value != nil && proof != nil {
			return x.publishGPUOwner(r, observer, way, p, b)
		}
	}
	// An unrelated unknown observer way must not strand a real shared report.
	// Publishing the existing A subscriber's GPU evidence does not fill B's MMAT.

	var subscribers []mmp.MonitorToken
	for t := range x.leases {
		if t.PID == uint64(r.PID) && t.GPU == r.GPU && t.VPN == r.VPN && t.CU != r.CU && x.c.MMP.MonitorValid(t) {
			subscribers = append(subscribers, t)
		}
	}
	sort.Slice(subscribers, func(i, j int) bool { return subscribers[i].Generation < subscribers[j].Generation })
	for _, t := range subscribers {
		v, proof := x.c.MMP.ReadAccessEstimate(t.Source, t.Way)
		if v != nil && proof != nil {
			return x.publishGPUOwner(r, t.Source, t.Way, p, b)
		}
	}
	return nil
}

// GPU-resident initialization remains a real-owner lookup bridge, with the
// original MMAT historical-way semantics. It does not create CPU first touch or
// replace unknown source estimates with zero/candidate-page future knowledge.
func (x *LocalCounter) publishGPUOwner(r lt.Record, source mmp.Source, way int, p vm.Page, b vm.MappingIdentity) error {
	value, proof := x.c.MMP.ReadAccessEstimate(source, way)
	if value == nil || proof == nil {
		return nil
	}
	page := ppc.PageKey{PID: uint64(r.PID), VPN: r.VPN}
	if s, ok := x.c.PPC.Snapshot(page); ok && s.PhysicalRequest != "" {
		return nil
	}
	if s, ok := x.c.PPC.Snapshot(page); ok && s.Owner != nil && *s.Owner == source.GPU {
		old := s.Demands[source.GPU]
		if old.Value != nil && *old.Value == *value && old.Monitor != nil && old.Monitor.Label == mmp.NativeGPUPageLookups && x.c.MMP.MonitorValid(old.Monitor.Token) {
			t := old.Monitor.Token
			mon, life, valid := x.current(t.PID, t.VPN)
			// Retain the real earlier proof; do not invent a fresher report or
			// repeatedly submit identical saturated values to PPC's ledger.
			if valid && mon.DeviceID == uint64(source.GPU) && life.Allocation == t.Allocation && life.Version == t.Mapping {
				return nil
			}
		}
	}
	// Delivery may have been deferred; the proof must already exist.
	if proof.Cause.Sequence > r.EventID || proof.Cause.TimeS > r.Time {
		return fmt.Errorf("future GPU report")
	}
	cause := x.stamp(r, fmt.Sprintf("gpu_local_owner_estimate:%d:%d", source.CU, way))
	owner := r.GPU
	if err := x.c.Owner(ppc.Ownership{Page: page, Owner: &owner, Cause: cause, Evidence: "actual_native_local_gpu_page_lookup_binding_v1"}); err != nil {
		return err
	}
	if err := x.c.PPC.RecordLocalEstimate(page, source, *value, proof, cause); err != nil {
		return err
	}
	x.stats.LocalReports++
	return x.c.log("local_owner_estimate", cause, struct {
		ObservedCU int
		Page       ppc.PageKey
		Source     mmp.Source
		Count      uint64
		Monitor    *mmp.MonitorEvidence
		Binding    vm.MappingIdentity
	}{r.CU, page, source, *value, proof, b})
}
