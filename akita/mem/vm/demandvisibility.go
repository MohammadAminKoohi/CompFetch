package vm

import (
	"fmt"
	"math"
	"sort"
	"sync"
)

// DemandVisibilityConfig enables no behavior until explicitly installed on a
// cold, serial platform. Latency is MMU cycles, not a calibrated paper constant.
type DemandVisibilityConfig struct {
	GPUs, MaxPages, MaxServices, MaxWaiters, MaxRequests int
	LatencyCycles                                        int
	UnifiedEpochs                                        bool // default OFF; registered unified pages require native epochs.
}

func DefaultDemandVisibilityConfig(gpus int) DemandVisibilityConfig {
	return DemandVisibilityConfig{GPUs: gpus, MaxPages: 256, MaxServices: 16, MaxWaiters: 64, MaxRequests: 10000, LatencyCycles: 32}
}

// VisibilityToken names an immutable stationary mapping and its permitted access.
// Generations are service-owned lifetimes, not claimed migration/frame epochs.
type VisibilityToken struct {
	Allocation, Mapping                                     uint64
	PID                                                     PID
	VAddr, PAddr, PageBytes, Owner, Incarnation, Generation uint64
	Writable                                                bool
	Unified                                                 bool   `json:",omitempty"`
	Epoch                                                   uint64 `json:",omitempty"`
}

// VisibilityProof is actual admitted-service evidence. Token=nil explicitly
// denotes unavailable allocation evidence for a correlated negative response.
type VisibilityProof struct {
	Token            *VisibilityToken       `json:"token"`
	Requester        uint64                 `json:"requester_gpu"`
	RequestID        string                 `json:"translation_request_id"`
	ServiceID        string                 `json:"service_id"`
	Status           string                 `json:"status"`
	Missing          bool                   `json:"requester_was_absent"`
	Previous         *VisibilityToken       `json:"previous_token,omitempty"`
	Migration        *MigrationSnapshot     `json:"migration,omitempty"`
	ColdRegistration *ColdRegistrationProof `json:"cold_registration,omitempty"`
}

// ColdRegistrationProof certifies the exact native stationary binding accepted
// before CU admission. It does not authorize live remapping or migration.
type ColdRegistrationProof struct {
	Page              Page
	Binding           MappingIdentity
	BeforeCUAdmission bool
}

func (r *visibilityPage) coldProof() *ColdRegistrationProof {
	if r.coldRegistration == nil {
		return nil
	}
	copy := *r.coldRegistration
	return &copy
}

// ValidateBindingEvidence keeps later mapping versions closed unless their
// native completed epoch or explicitly finalized cold registration is present.
func (p VisibilityProof) ValidateBindingEvidence() error {
	t := p.Token
	if t == nil {
		if p.ColdRegistration != nil {
			return fmt.Errorf("cold registration without token")
		}
		return nil
	}
	if t.Allocation == 0 || t.Mapping == 0 {
		return fmt.Errorf("missing native binding lifetime")
	}
	if c := p.ColdRegistration; c != nil {
		page := c.Page
		if !c.BeforeCUAdmission || t.Unified || t.Epoch != 0 || t.Mapping != 2 || c.Binding != (MappingIdentity{Allocation: t.Allocation, Version: t.Mapping}) || !page.Valid || page.Unified || page.IsMigrating || page.IsPinned || page.PID != t.PID || page.VAddr != t.VAddr || page.PAddr != t.PAddr || page.DeviceID != t.Owner || page.PageSize != t.PageBytes || page.PageSize != 4096 || page.VAddr%4096 != 0 || page.PAddr == 0 || page.PAddr%4096 != 0 || page.DeviceID < 1 || page.DeviceID > 8 {
			return fmt.Errorf("invalid cold finalized registration evidence")
		}
		return nil
	}
	if t.Mapping != 1 && (!t.Unified || t.Epoch == 0) {
		return fmt.Errorf("missing or unsupported native binding lifetime")
	}
	return nil
}

func (p VisibilityProof) ValidateFault(pid PID, vpn, gpu uint64, request string) error {
	t := p.Token
	if err := p.ValidateBindingEvidence(); err != nil {
		return err
	}
	if pid == 0 || request == "" || gpu < 1 || gpu > 8 || t == nil || t.PID != pid || t.PageBytes != 4096 || t.VAddr%4096 != 0 || t.VAddr/4096 != vpn || t.PAddr == 0 || t.PAddr%4096 != 0 || t.Owner < 1 || t.Owner > 8 || t.Owner == gpu || t.Incarnation == 0 || t.Generation == 0 || p.Requester != gpu || p.RequestID != request || p.ServiceID == "" || !p.Missing || p.Status != "absent_admitted" {
		return fmt.Errorf("invalid Tier-1 visibility-fault proof")
	}
	if t.Epoch != 0 {
		if p.Migration == nil {
			return fmt.Errorf("missing completed visibility epoch")
		}
		return p.ValidateEpochEvidence(p.Migration.Times["complete"])
	}
	return nil
}

// ValidateEpochEvidence checks the actual committed bridge; retained source
// storage alone cannot certify a new owner, grant, or old-token replacement.
func (p VisibilityProof) ValidateEpochEvidence(now float64) error {
	if err := p.ValidateBindingEvidence(); err != nil {
		return err
	}
	t := p.Token
	if t == nil || t.Epoch == 0 {
		if p.Previous != nil || p.Migration != nil {
			return fmt.Errorf("unexpected visibility epoch proof")
		}
		return nil
	}
	s := p.Migration
	if !t.Unified || s == nil || s.Stage != "complete" || s.ValidateEvidence(now) != nil || s.Token.PID != t.PID || !s.Token.ContainsVAddr(t.VAddr) || s.Token.Epoch != t.Epoch || s.Bytes != s.Token.PageBytes {
		return fmt.Errorf("invalid completed visibility epoch")
	}
	if s.Token.IsBatch() {
		matchedCommitted := false
		for _, bp := range s.BatchPending {
			if bp.VAddr == t.VAddr && bp.PAddr == t.PAddr && bp.DeviceID == t.Owner {
				matchedCommitted = true
				break
			}
		}
		if !matchedCommitted && (s.Token.VAddr != t.VAddr || s.Committed.PAddr != t.PAddr || s.Committed.DeviceID != t.Owner) {
			return fmt.Errorf("invalid completed visibility epoch")
		}
	} else if s.Token.VAddr != t.VAddr || s.Token.Allocation != t.Allocation || s.Token.Mapping+1 != t.Mapping || s.Committed.PAddr != t.PAddr || s.Committed.DeviceID != t.Owner || s.Bytes != 4096 {
		return fmt.Errorf("invalid completed visibility epoch")
	}
	if old := p.Previous; old != nil {
		if !old.Unified || old.PID != t.PID || old.VAddr != t.VAddr || old.Owner != s.Token.SourceGPU || old.Generation >= t.Generation || old.Incarnation != t.Incarnation {
			return fmt.Errorf("invalid previous visibility token")
		}
		if s.Token.IsBatch() {
			matchedSrc := false
			for _, bs := range s.BatchSources {
				if bs.VAddr == old.VAddr && bs.PAddr == old.PAddr {
					matchedSrc = true
					break
				}
			}
			if !matchedSrc && (s.Token.VAddr != old.VAddr || s.Token.SourcePA != old.PAddr) {
				return fmt.Errorf("invalid previous visibility token")
			}
		} else if old.Allocation != t.Allocation || old.Mapping != s.Token.Mapping || old.PAddr != s.Token.SourcePA {
			return fmt.Errorf("invalid previous visibility token")
		}
	}
	return nil
}

type visibilityKey struct {
	pid     PID
	va, gpu uint64
}
type visibilityPage struct {
	token            VisibilityToken
	ready, holders   map[uint64]bool
	closing          *MigrationToken
	nextGeneration   uint64
	completed        *MigrationSnapshot
	coldRegistration *ColdRegistrationProof
	poolState        string // "", "demoting", "pool_resident", "promoting"
	poolExtent       uint64
	poolPromoted     bool
}

// A shared timed service may retain an old demand through a native epoch.
// Policy waiters keep their own immutable admission proof: an old PTE cannot
// cross that epoch, and a new PTE must not inherit an older demand's lifetime.
type visibilityWaiter struct {
	request   *TranslationReq
	proactive *VisibilityProof
}

type visibilityPending struct {
	key           visibilityKey
	proof         VisibilityProof
	req           []visibilityWaiter
	remaining     int
	faultObserved bool
}

// DemandVisibility owns only stationary translation readiness and finite service.
// It never allocates/copies memory, executes PPC, or emits simulator observations.
type DemandVisibility struct {
	started                                                  bool
	mu                                                       sync.Mutex
	pt                                                       PageTable
	cfg                                                      DemandVisibilityConfig
	pages                                                    map[visibilityKey]*visibilityPage
	inc                                                      map[PID]uint64
	sealed                                                   map[PID]bool
	queue                                                    []*visibilityPending
	done                                                     map[string]bool
	serial                                                   uint64
	waiters                                                  int
	Faults, Grants, Completed, Failures, Retries, Duplicates uint64
	ProactiveServices                                        uint64
	onPoolPromoteDemand                                      func(pid PID, va uint64, requesterGPU uint64)
}

// SetPoolPromoteHandler registers an optional callback fired when a demand
// translation misses a page held in "demoting" or "pool_resident" state.
func (v *DemandVisibility) SetPoolPromoteHandler(fn func(pid PID, va uint64, requesterGPU uint64)) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.onPoolPromoteDemand = fn
}

func NewDemandVisibility(pt PageTable, cfg DemandVisibilityConfig) (*DemandVisibility, error) {
	if cfg.GPUs < 1 || cfg.GPUs > 8 || cfg.MaxPages < 1 || cfg.MaxPages > 4096 || cfg.MaxServices < 1 || cfg.MaxServices > 256 || cfg.MaxWaiters < cfg.MaxServices || cfg.MaxWaiters > 4096 || cfg.MaxRequests < cfg.MaxWaiters || cfg.MaxRequests > 1000000 || cfg.LatencyCycles < 1 || cfg.LatencyCycles > 100000 {
		return nil, fmt.Errorf("invalid bounded visibility configuration")
	}
	concrete, ok := pt.(*pageTableImpl)
	if !ok || concrete.mutationGuard != nil {
		return nil, fmt.Errorf("visibility requires unguarded stock page table")
	}
	v := &DemandVisibility{pt: pt, cfg: cfg, pages: map[visibilityKey]*visibilityPage{}, inc: map[PID]uint64{}, sealed: map[PID]bool{}, done: map[string]bool{}}
	concrete.mutationGuard = v.CheckMutation
	concrete.visibility = v
	return v, nil
}

func (v *DemandVisibility) RegisterPage(pid PID, va uint64, writable bool) (VisibilityToken, error) {
	return v.registerPage(pid, va, writable, nil)
}

// RegisterFinalizedPage is a narrow cold-setup extension for the existing
// AllocateMemory+Distribute benchmark. Both snapshots must exactly match the
// native table's current version-2, non-unified page. The ordinary RegisterPage
// guard remains unchanged. The caller must use the existing cold serial setup;
// after registration the same mutation guard protects this stationary mapping.
func (v *DemandVisibility) RegisterFinalizedPage(page Page, binding MappingIdentity, writable bool) (VisibilityToken, error) {
	return v.registerPage(page.PID, page.VAddr, writable, &ColdRegistrationProof{Page: page, Binding: binding, BeforeCUAdmission: true})
}

func (v *DemandVisibility) registerPage(pid PID, va uint64, writable bool, finalized *ColdRegistrationProof) (VisibilityToken, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.started {
		return VisibilityToken{}, fmt.Errorf("registration is cold setup only; CU admission has started")
	}
	if pid == 0 || va%4096 != 0 || len(v.pages) >= v.cfg.MaxPages || v.serial == math.MaxUint64 {
		return VisibilityToken{}, fmt.Errorf("invalid registration or bound")
	}
	key := visibilityKey{pid, va, 0}
	if _, ok := v.pages[key]; ok {
		return VisibilityToken{}, fmt.Errorf("page already registered")
	}
	p, ok := v.pt.Find(pid, va)
	epochs := v.pt.(*pageTableImpl).migrations
	if !ok || !p.Valid || p.Unified && (!v.cfg.UnifiedEpochs || (v.cfg.GPUs != 2 && v.cfg.GPUs != 4) || epochs == nil || epochs.GPUCount() != v.cfg.GPUs) || p.IsMigrating || p.IsPinned || p.PageSize != 4096 || p.PAddr%4096 != 0 || p.DeviceID < 1 || p.DeviceID > uint64(v.cfg.GPUs) {
		return VisibilityToken{}, fmt.Errorf("unsupported stationary page")
	}
	binding := v.pt.(*pageTableImpl).binding(pid, va)
	if binding.allocation == 0 || finalized == nil && binding.version != 1 {
		return VisibilityToken{}, fmt.Errorf("remapped or reused mapping not supported")
	}
	if finalized != nil && (p.Unified || binding.version != 2 || finalized.Page != p || finalized.Binding != (MappingIdentity{Allocation: binding.allocation, Version: binding.version})) {
		return VisibilityToken{}, fmt.Errorf("finalized stationary native identity mismatch")
	}
	if v.inc[pid] == 0 {
		if len(v.inc) >= v.cfg.MaxPages {
			return VisibilityToken{}, fmt.Errorf("process bound")
		}
		v.inc[pid] = 1
	}
	v.serial++
	t := VisibilityToken{PID: pid, VAddr: va, PAddr: p.PAddr, PageBytes: 4096, Owner: p.DeviceID, Incarnation: v.inc[pid], Generation: v.serial, Writable: writable, Allocation: binding.allocation, Mapping: binding.version, Unified: p.Unified}
	v.pages[key] = &visibilityPage{token: t, ready: map[uint64]bool{p.DeviceID: true}, holders: map[uint64]bool{}, coldRegistration: finalized}
	return t, nil
}

// CheckMutation rejects release/remap even after service completion: real holder
// invalidation is not implemented. Callers must not turn this error into success.
func (v *DemandVisibility) CheckMutation(pid PID, va uint64) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, ok := v.pages[visibilityKey{pid, va, 0}]; ok {
		return fmt.Errorf("stationary visibility registration protects page; lifecycle unsupported")
	}
	return nil
}

// ResetProcess is supported only when no translation has been granted and no
// service is pending. This deliberately excludes resetting live TLB holders.
func (v *DemandVisibility) ResetProcess(pid PID) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.started {
		return fmt.Errorf("reset is cold setup only; real holder invalidation is not implemented")
	}
	if v.inc[pid] == 0 || v.inc[pid] == math.MaxUint64 {
		return fmt.Errorf("invalid process lifetime")
	}
	if v.sealed[pid] {
		return fmt.Errorf("process has admitted CU/translation requests; reset requires unimplemented invalidation")
	}
	for _, s := range v.queue {
		if s.key.pid == pid {
			return fmt.Errorf("process has pending visibility service")
		}
	}
	for k, p := range v.pages {
		if k.pid == pid && len(p.holders) > 0 {
			return fmt.Errorf("process has granted translation holders")
		}
	}
	for k := range v.pages {
		if k.pid == pid {
			delete(v.pages, k)
		}
	}
	v.inc[pid]++
	return nil
}

// SealProcess closes reset admission as soon as a CU sends any real request,
// including requests still in ROB/AT/network before reaching the MMU.
func (v *DemandVisibility) SealProcess(pid PID) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.started = true
	if v.inc[pid] > 0 {
		v.sealed[pid] = true
	}
}

func (v *DemandVisibility) current(req *TranslationReq) (*visibilityPage, string) {
	// Unknown processes are unsupported without touching the stock page table's
	// lazy process-table creation; rejected traffic cannot grow that namespace.
	if v.inc[req.PID] == 0 {
		return nil, "unregistered_or_unsupported"
	}
	p, ok := v.pt.Find(req.PID, req.VAddr)
	if !ok {
		return nil, "global_unallocated"
	}
	r := v.pages[visibilityKey{req.PID, req.VAddr, 0}]
	if r == nil {
		return nil, "unregistered_or_unsupported"
	}
	t := r.token
	if req.DeviceID < 1 || req.DeviceID > uint64(v.cfg.GPUs) {
		return nil, "invalid_requester"
	}
	if req.Write && !t.Writable {
		return nil, "write_permission"
	}
	binding := v.pt.(*pageTableImpl).binding(req.PID, req.VAddr)
	if r.closing != nil {
		if binding.allocation != t.Allocation {
			return nil, "stale_allocation"
		}
		return r, "migration_pending"
	}
	if r.poolState != "" {
		if binding.allocation != t.Allocation {
			return nil, "stale_allocation"
		}
		return r, "pool_promote_pending"
	}
	if binding.allocation != t.Allocation || binding.version != t.Mapping {
		return nil, "stale_or_unsupported_mapping"
	}
	if !p.Valid || p.Unified != t.Unified || p.Unified && !v.cfg.UnifiedEpochs || p.IsMigrating || p.IsPinned && !t.Unified || p.PAddr != t.PAddr || p.DeviceID != t.Owner || p.PageSize != t.PageBytes || v.inc[req.PID] != t.Incarnation {
		return nil, "stale_or_unsupported_mapping"
	}
	return r, ""
}

// Admit returns ready/pending/retry/failure/duplicate. Caller retains its walker
// on retry. Only a newly admitted absent service returns a fault proof.
func (v *DemandVisibility) Admit(req *TranslationReq) (string, *VisibilityProof) {
	var promoteCB func(pid PID, va uint64, requesterGPU uint64)
	state, proof := func() (string, *VisibilityProof) {
		v.mu.Lock()
		defer v.mu.Unlock()
		v.started = true
		if v.inc[req.PID] > 0 {
			v.sealed[req.PID] = true
		}
		if v.done[req.ID] {
			v.Duplicates++
			return "duplicate", nil
		}
		r, why := v.current(req)
		if why != "" && why != "migration_pending" && why != "pool_promote_pending" {
			return "failure", &VisibilityProof{Requester: req.DeviceID, RequestID: req.ID, Status: why}
		}
		if len(v.done)+v.waiters >= v.cfg.MaxRequests {
			return "failure", &VisibilityProof{Requester: req.DeviceID, RequestID: req.ID, Status: "request_ledger_bound"}
		}
		t := r.token
		if why == "" && r.ready[req.DeviceID] {
			return "ready", &VisibilityProof{Token: &t, Requester: req.DeviceID, RequestID: req.ID, Status: "ready", ColdRegistration: r.coldProof()}
		}
		if why == "pool_promote_pending" && v.onPoolPromoteDemand != nil && req.PolicyAction == "" {
			promoteCB = v.onPoolPromoteDemand
		}
		k := visibilityKey{req.PID, req.VAddr, req.DeviceID}
		for _, s := range v.queue {
			if s.key != k {
				continue
			}
			for _, q := range s.req {
				if q.request.ID == req.ID {
					return "pending", nil
				}
			}
			if v.waiters >= v.cfg.MaxWaiters {
				v.Retries++
				return "retry", nil
			}
			proof := VisibilityProof{Token: &t, Requester: req.DeviceID, RequestID: req.ID, ServiceID: s.proof.ServiceID, Status: "absent_admitted", Missing: true, Migration: r.completed, ColdRegistration: r.coldProof()}
			s.addWaiter(req, proof)
			v.waiters++
			return "pending", nil
		}
		if len(v.queue) >= v.cfg.MaxServices || v.waiters >= v.cfg.MaxWaiters {
			v.Retries++
			return "retry", nil
		}
		if v.serial == math.MaxUint64 {
			return "failure", &VisibilityProof{Requester: req.DeviceID, RequestID: req.ID, Status: "generation_exhausted"}
		}
		v.serial++
		p := VisibilityProof{Token: &t, Requester: req.DeviceID, RequestID: req.ID, ServiceID: fmt.Sprintf("visibility-%d", v.serial), Status: "absent_admitted", Missing: true, Migration: r.completed, ColdRegistration: r.coldProof()}
		pending := &visibilityPending{key: k, proof: p, remaining: v.cfg.LatencyCycles, faultObserved: why == "" && req.PolicyAction == ""}
		pending.addWaiter(req, p)
		v.queue = append(v.queue, pending)
		v.waiters++
		if why == "migration_pending" || why == "pool_promote_pending" {
			return "pending", nil
		}
		if req.PolicyAction == "" {
			v.Faults++
		} else {
			v.ProactiveServices++
		}
		return "pending", &p
	}()
	if promoteCB != nil {
		promoteCB(req.PID, req.VAddr, req.DeviceID)
	}
	return state, proof
}

// Tick advances only inside actual MMU ticks; no wall time or fabricated time.
func (v *DemandVisibility) Tick() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	progress := false
	for _, s := range v.queue {
		if p := v.pages[visibilityKey{s.key.pid, s.key.va, 0}]; p != nil && (p.closing != nil || p.poolState != "") {
			continue
		}
		if s.remaining > 0 {
			s.remaining--
			progress = true
		}
	}
	return progress
}

// Next responds only after latency and caller response-buffer admission. Holder
// registration precedes the ready ACK; one grant event represents one service.
func (v *DemandVisibility) Next() (*TranslationReq, VisibilityProof, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for i, s := range v.queue {
		if s.remaining != 0 {
			continue
		}
		waiter := s.req[0]
		q := waiter.request
		r, why := v.current(q)
		if why == "migration_pending" || why == "pool_promote_pending" {
			continue
		}
		p := s.proof
		if waiter.proactive != nil {
			p = *waiter.proactive
		}
		p.RequestID = q.ID
		p.Status = "ready_grant"
		first := false
		if why == "" && q.PolicyAction != "" && p.Token != nil && *p.Token != r.token {
			why = "stale_pending_proactive_mapping"
		}
		if why != "" {
			p.Status = why
			p.Missing = false
			p.Token = nil
			p.ColdRegistration = nil
			v.Failures++
		} else {
			first = !r.ready[q.DeviceID]
			if r.token.Unified {
				first = s.faultObserved && q.ID == s.proof.RequestID
			}
			if p.Token != nil && *p.Token != r.token {
				old := *p.Token
				p.Previous = &old
				p.Migration = r.completed
			}
			t := r.token
			p.Token = &t
			r.ready[q.DeviceID] = true
			r.holders[q.DeviceID] = true
		}
		if first {
			v.Grants++
		}
		v.done[q.ID] = true
		v.Completed++
		v.waiters--
		s.req = s.req[1:]
		if len(s.req) == 0 {
			v.queue = append(v.queue[:i], v.queue[i+1:]...)
		}
		return q, p, first
	}
	return nil, VisibilityProof{}, false
}

func (v *DemandVisibility) CompleteReady(req *TranslationReq, failure bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.done) < v.cfg.MaxRequests {
		v.done[req.ID] = true
	}
	v.Completed++
	if failure {
		v.Failures++
		return
	}
	if p := v.pages[visibilityKey{req.PID, req.VAddr, 0}]; p != nil {
		p.holders[req.DeviceID] = true
	}
}

func (v *DemandVisibility) Validate(req *TranslationReq, t *VisibilityToken) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	r, why := v.current(req)
	return why == "" && t != nil && *t == r.token && r.ready[req.DeviceID]
}

type VisibilitySnapshot struct {
	Pages, Pending, Waiters, Requests                        int
	Faults, Grants, Completed, Failures, Retries, Duplicates uint64
	Tokens                                                   []VisibilityToken
	Holders                                                  []string
	PendingSample                                            []string
}

func (v *DemandVisibility) Snapshot() VisibilitySnapshot {
	v.mu.Lock()
	defer v.mu.Unlock()
	s := VisibilitySnapshot{Pages: len(v.pages), Pending: len(v.queue), Waiters: v.waiters, Requests: len(v.done), Faults: v.Faults, Grants: v.Grants, Completed: v.Completed, Failures: v.Failures, Retries: v.Retries, Duplicates: v.Duplicates}
	for i, q := range v.queue {
		if i >= 6 {
			break
		}
		ps := ""
		if p := v.pages[visibilityKey{q.key.pid, q.key.va, 0}]; p != nil {
			ps = p.poolState
		}
		pol := ""
		if len(q.req) > 0 {
			pol = q.req[0].request.PolicyAction
		}
		s.PendingSample = append(s.PendingSample, fmt.Sprintf("vpn%d(g=%d,rem=%d,ps=%s,pol=%s,w=%d)", q.key.va/4096, q.key.gpu, q.remaining, ps, pol, len(q.req)))
	}
	for _, p := range v.pages {
		s.Tokens = append(s.Tokens, p.token)
		for g := range p.holders {
			s.Holders = append(s.Holders, fmt.Sprintf("%d:%d:%d", p.token.PID, p.token.VAddr, g))
		}
	}
	sort.Slice(s.Tokens, func(i, j int) bool {
		a, b := s.Tokens[i], s.Tokens[j]
		return a.PID < b.PID || a.PID == b.PID && a.VAddr < b.VAddr
	})
	sort.Strings(s.Holders)
	return s
}

func (s *visibilityPending) addWaiter(req *TranslationReq, proof VisibilityProof) {
	w := visibilityWaiter{request: req}
	if req.PolicyAction != "" {
		// Never alias the page's mutable authoritative token or another waiter.
		token := *proof.Token
		proof.Token = &token
		w.proactive = &proof
	}
	s.req = append(s.req, w)
}
