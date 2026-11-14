package vm

import (
	"fmt"
	"math"
	"sync"
)

func validNativeTime(now float64) bool { return now >= 0 && !math.IsNaN(now) && !math.IsInf(now, 0) }

// MappingIdentity is native live-allocation/mapping metadata, not a physical
// frame reuse generation or a new modeled page-table/TLB level.
type MappingIdentity struct{ Allocation, Version uint64 }

// LookupPageBinding does not create a process table on an absent lookup.
func LookupPageBinding(table PageTable, pid PID, va uint64) (Page, MappingIdentity, bool) {
	p, ok := table.(*pageTableImpl)
	if !ok {
		return Page{}, MappingIdentity{}, false
	}
	p.Lock()
	defer p.Unlock()
	va = p.alignToPage(va)
	t := p.tables[pid]
	if t == nil {
		return Page{}, MappingIdentity{}, false
	}
	page, found := t.find(va)
	b := p.bindings[bindingKey{pid, va}]
	return page, MappingIdentity{b.allocation, b.version}, found
}

// MigrationToken names one actual demand operation and its committed source.
// Allocation and Mapping are page lifetimes; Epoch is distinct from PPC epochs.
type MigrationToken struct {
	PID                                                                               PID
	VAddr, Allocation, Mapping, Epoch, SourceGPU, SourcePA, DestinationGPU, PageBytes uint64
	RequestID                                                                         string
}

func (t MigrationToken) Validate() error {
	if t.PID == 0 || t.VAddr%4096 != 0 || t.Allocation == 0 || t.Mapping == 0 || t.Epoch == 0 || t.RequestID == "" || t.SourceGPU < 1 || t.SourceGPU > 8 || t.DestinationGPU < 1 || t.DestinationGPU > 8 || t.SourceGPU == t.DestinationGPU || t.SourcePA == 0 || t.SourcePA%4096 != 0 || t.PageBytes != 4096 {
		return fmt.Errorf("invalid migration identity")
	}
	return nil
}

type MigrationConfig struct{ GPUs, MaxOperations int }

func DefaultMigrationConfig(gpus int) MigrationConfig { return MigrationConfig{gpus, 256} }

// GPUCount returns the immutable configured native participant domain. It does
// not certify completion; the driver's correlated ACK sets still form barriers.
func (m *MigrationEpochs) GPUCount() int { return m.cfg.GPUs }

// MigrationSnapshot is a value copy suitable for read-only native observations.
// Times are simulated seconds. Pending is not an authoritative mapping.
type MigrationSnapshot struct {
	ActionID          string `json:",omitempty"` // Absent on stock demand migrations.
	ProtocolRequestID string
	Token             MigrationToken
	Stage             string
	Source            Page
	Pending           *Page
	Committed         Page
	Bytes             uint64
	Failure           string
	Times             map[string]float64
	SourceRetained    bool
	SourceRetired     bool `json:",omitempty"`
	SourceReleased    bool `json:",omitempty"`
	EarlyRestart      bool `json:",omitempty"`
	PageSelective     bool `json:",omitempty"`
}

func (s MigrationSnapshot) Clone() MigrationSnapshot {
	if s.Pending != nil {
		p := *s.Pending
		s.Pending = &p
	}
	s.Times = cloneTimes(s.Times)
	return s
}
func cloneTimes(m map[string]float64) map[string]float64 {
	n := map[string]float64{}
	for k, v := range m {
		n[k] = v
	}
	return n
}

// MigrationEpochs is shared by the existing MMU/driver. It executes no copy,
// scheduled event or PPC action. Lifecycle mode authorizes the allocator's
// checked source-frame release after native retirement and commit.
type MigrationEpochs struct {
	mu              sync.Mutex
	pt              *pageTableImpl
	cfg             MigrationConfig
	serial          uint64
	active          *MigrationSnapshot
	controlsIssued  bool
	terminal        []MigrationSnapshot
	Rejected        uint64
	physicalIdle    func() bool               // serial, cold-bound inspection of existing physical queues.
	sourceIdle      func(MigrationToken) bool // actual source-copy descendants, for checked reuse.
	restartOverlap  bool                      // default OFF; changes only independent post-copy restart admission.
	pageSelective   bool
	pageIdle        func(MigrationToken) bool
	earlyRestart    bool
	cleanCut        func(MigrationToken) bool
	isolated        func(MigrationToken) bool
	isolationToken  *MigrationToken
	isolationBroken bool
}

// EnableRestartOverlap is setup before the first migration. All copy,
// invalidation and restart completion predicates remain required for commit.
func (m *MigrationEpochs) EnableRestartOverlap() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.restartOverlap || m.serial != 0 || m.active != nil {
		return fmt.Errorf("restart overlap requires unused migration authority")
	}
	m.restartOverlap = true
	return nil
}

// RestartOverlapEnabled is the common admission setting for driver and CP.
func (m *MigrationEpochs) RestartOverlapEnabled() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.restartOverlap
}

func NewMigrationEpochs(pt PageTable, cfg MigrationConfig) (*MigrationEpochs, error) {
	p, ok := pt.(*pageTableImpl)
	if !ok || p.migrations != nil || cfg.GPUs < 2 || cfg.GPUs > 8 || cfg.MaxOperations < 1 || cfg.MaxOperations > 4096 {
		return nil, fmt.Errorf("invalid/cold migration configuration")
	}
	m := &MigrationEpochs{pt: p, cfg: cfg}
	prior := p.mutationGuard
	p.mutationGuard = func(pid PID, va uint64) error {
		if prior != nil {
			if e := prior(pid, va); e != nil {
				return e
			}
		}
		return m.CheckMutation(pid, va)
	}
	p.migrations = m
	return m, nil
}
func MigrationAuthority(pt PageTable) *MigrationEpochs {
	if p, ok := pt.(*pageTableImpl); ok {
		return p.migrations
	}
	return nil
}
func (m *MigrationEpochs) CheckMutation(pid PID, va uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active != nil && m.active.Token.PID == pid && m.active.Token.VAddr == va {
		return fmt.Errorf("active migration protects committed page")
	}
	return nil
}
func (m *MigrationEpochs) Begin(pid PID, va, dst uint64, request string, now float64) (MigrationToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active != nil || len(m.terminal) >= m.cfg.MaxOperations || m.serial == math.MaxUint64 || now < 0 || math.IsNaN(now) || math.IsInf(now, 0) {
		return MigrationToken{}, fmt.Errorf("migration busy, bound or epoch exhausted")
	}
	for _, s := range m.terminal {
		if s.Token.RequestID == request {
			return MigrationToken{}, fmt.Errorf("duplicate completed native request")
		}
	}
	p, b, ok := LookupPageBinding(m.pt, pid, va)
	if !ok || !p.Valid || !p.Unified || p.IsPinned || p.PageSize != 4096 || dst > uint64(m.cfg.GPUs) || p.DeviceID < 1 || p.DeviceID > uint64(m.cfg.GPUs) {
		return MigrationToken{}, fmt.Errorf("unsupported demand migration")
	}
	// Stationary registrations must never be upgraded to moving pages. Their
	// ordinary guard already prevented changing Unified before this admission.
	t := MigrationToken{pid, va, b.Allocation, b.Version, m.serial + 1, p.DeviceID, p.PAddr, dst, p.PageSize, request}
	if e := t.Validate(); e != nil {
		return MigrationToken{}, e
	}
	if m.pageSelective && !m.uniqueSource(t) {
		return MigrationToken{}, fmt.Errorf("aliased source is not page-selective eligible")
	}
	if v := m.pt.visibility; v != nil {
		if e := v.closeEpoch(t); e != nil {
			return MigrationToken{}, e
		}
	}
	m.serial++
	m.controlsIssued = false
	m.isolationToken, m.isolationBroken = nil, false
	p.IsMigrating = true
	m.updatePage(p, false)
	m.active = &MigrationSnapshot{Token: t, Stage: "admitted", Source: p, Committed: p, Times: map[string]float64{"admitted": now}, SourceRetained: true, EarlyRestart: m.earlyRestart, PageSelective: m.pageSelective}
	return t, nil
}
func (m *MigrationEpochs) matches(t MigrationToken) bool {
	return m.active != nil && m.active.Token == t
}
func (m *MigrationEpochs) currentSource(t MigrationToken) bool {
	p, b, ok := LookupPageBinding(m.pt, t.PID, t.VAddr)
	return ok && p.Valid && b.Allocation == t.Allocation && b.Version == t.Mapping && p.PAddr == t.SourcePA && p.DeviceID == t.SourceGPU
}
func (m *MigrationEpochs) Reserve(t MigrationToken, p Page, now float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.matches(t) || m.active.Stage != "admitted" || !m.currentSource(t) || p.PID != t.PID || p.VAddr != t.VAddr || !p.Valid || !p.Unified || p.PageSize != t.PageBytes || p.DeviceID != t.DestinationGPU || p.PAddr == 0 || p.PAddr%t.PageBytes != 0 || p.PAddr == t.SourcePA {
		return fmt.Errorf("invalid pending destination")
	}
	if e := m.advance("reserved", now); e != nil {
		return e
	}
	m.active.Pending = &p
	return nil
}

var migrationOrder = []string{"admitted", "reserved", "drained", "invalidated", "copy_started", "copy_complete", "gpu_restarted", "rdma_restarted", "committed", "complete"}

func (m *MigrationEpochs) advance(stage string, now float64) error {
	s := m.active
	if s == nil || now < 0 || math.IsNaN(now) || math.IsInf(now, 0) {
		return fmt.Errorf("invalid migration transition")
	}
	if s.EarlyRestart {
		for _, fact := range []string{"early_receivers_ready", "early_restarted"} {
			if r, ok := s.Times[fact]; ok && now < r {
				return fmt.Errorf("migration time precedes actual restart join")
			}
		}
	}
	order := s.StageOrder()
	for i, p := range order {
		if p == s.Stage && i+1 < len(order) && order[i+1] == stage {
			if now < s.Times[s.Stage] {
				return fmt.Errorf("migration time reversed")
			}
			s.Stage = stage
			s.Times[stage] = now
			return nil
		}
	}
	return fmt.Errorf("migration transition %s -> %s is not ordered", s.Stage, stage)
}
func (m *MigrationEpochs) Advance(t MigrationToken, stage string, now float64, bytes uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.matches(t) || !m.currentSource(t) {
		return fmt.Errorf("stale migration transition")
	}
	if stage == "committed" || stage == "complete" || stage == "isolated" || stage == "early_copy_joined" {
		return fmt.Errorf("use committed-mapping barrier")
	}
	if (m.earlyRestart || m.pageSelective) && (stage == "copy_started" || stage == "copy_complete") && !m.isolationHolds(t) {
		return fmt.Errorf("source isolation invalidated")
	}
	if m.earlyRestart && stage == "copy_started" {
		if _, ready := m.active.Times["early_receivers_ready"]; !ready {
			return fmt.Errorf("copy/compute overlap before receiver readiness")
		}
	}
	if stage == "copy_complete" && bytes != t.PageBytes {
		return fmt.Errorf("incomplete copy bytes")
	}
	if e := m.advance(stage, now); e != nil {
		return e
	}
	if stage == "copy_complete" {
		m.active.Bytes = bytes
	}
	return nil
}

// updatePage is private to the token-checked authority; public mutation remains guarded.
func (m *MigrationEpochs) updatePage(page Page, changed bool) {
	p := m.pt
	p.Lock()
	defer p.Unlock()
	key := bindingKey{page.PID, page.VAddr}
	b := p.bindings[key]
	if changed {
		if b.version == math.MaxUint64 {
			panic("mapping generation exhausted")
		}
		b.version++
		p.bindings[key] = b
	}
	p.tables[page.PID].update(page)
}
func (m *MigrationEpochs) CanReserve(t MigrationToken) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.matches(t) && m.active.Stage == "admitted" && m.currentSource(t)
}
func (m *MigrationEpochs) Commit(t MigrationToken, now float64) (Page, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	stageOK := m.active != nil && (m.active.Stage == "rdma_restarted" && !m.earlyRestart && !m.pageSelective || m.active.Stage == "copy_complete" && m.pageSelective && m.isolationHolds(t) || m.active.Stage == "early_copy_joined" && m.earlyRestart && m.isolationHolds(t))
	if !m.matches(t) || !stageOK || !m.currentSource(t) || m.active.Pending == nil || m.active.Bytes != t.PageBytes || t.Mapping == math.MaxUint64 || m.sourceIdle != nil && !m.active.SourceRetired {
		return Page{}, fmt.Errorf("commit barrier not satisfied")
	}
	if e := m.advance("committed", now); e != nil {
		return Page{}, e
	}
	p := *m.active.Pending
	p.IsMigrating = true
	p.IsPinned = true
	m.updatePage(p, true)
	m.active.Committed = p
	return p, nil
}
func (m *MigrationEpochs) CanAbort(t MigrationToken) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.matches(t) && !m.controlsIssued && (m.active.Stage == "admitted" || m.active.Stage == "reserved")
}

// StartSynchronization closes pre-command abort admission before any drain is
// queued. A paused or partly drained GPU needs a future explicit recovery path;
// clearing page flags or releasing a destination cannot substitute for it.
func (m *MigrationEpochs) StartSynchronization(t MigrationToken) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.matches(t) || m.active.Stage != "reserved" || m.controlsIssued {
		return fmt.Errorf("invalid synchronization admission")
	}
	m.controlsIssued = true
	return nil
}
func (m *MigrationEpochs) Abort(t MigrationToken, reason string, now float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.matches(t) || !m.currentSource(t) || reason == "" || now < 0 || math.IsNaN(now) || math.IsInf(now, 0) || now < m.active.Times[m.active.Stage] {
		return fmt.Errorf("stale abort")
	}
	if m.controlsIssued || m.active.Stage != "admitted" && m.active.Stage != "reserved" {
		return fmt.Errorf("synchronization/copy cancellation needs a recovery handshake and physical lifetime proof")
	}
	p := m.active.Source
	p.IsMigrating = false
	m.updatePage(p, false)
	m.active.Committed = p
	m.active.Stage = "aborted"
	m.active.Failure = reason
	m.active.Times["aborted"] = now
	return nil
}
func (m *MigrationEpochs) Finish(t MigrationToken, now float64) (MigrationSnapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.matches(t) {
		return MigrationSnapshot{}, fmt.Errorf("stale completion")
	}
	s := m.active
	if now < 0 || math.IsNaN(now) || math.IsInf(now, 0) || now < s.Times[s.Stage] {
		return MigrationSnapshot{}, fmt.Errorf("invalid terminal timestamp")
	}
	if s.Stage == "committed" {
		if m.sourceIdle != nil && !s.SourceReleased {
			return MigrationSnapshot{}, fmt.Errorf("source release incomplete")
		}
		p, b, ok := LookupPageBinding(m.pt, t.PID, t.VAddr)
		if !ok || b.Allocation != t.Allocation || b.Version != t.Mapping+1 || p.PAddr != s.Pending.PAddr || p.DeviceID != t.DestinationGPU {
			return MigrationSnapshot{}, fmt.Errorf("committed identity changed")
		}
		if e := m.advance("complete", now); e != nil {
			return MigrationSnapshot{}, e
		}
		p.IsMigrating = false
		if s.SourceReleased {
			p.IsPinned = false
		}
		m.updatePage(p, false)
		s.Committed = p
	} else if s.Stage != "aborted" {
		return MigrationSnapshot{}, fmt.Errorf("incomplete migration cannot finish")
	} else {
		s.Stage = "failed"
		s.Times["failed"] = now
	}
	out := s.Clone()
	if v := m.pt.visibility; v != nil {
		if e := v.reopenEpoch(out); e != nil {
			return MigrationSnapshot{}, e
		}
	}
	m.terminal = append(m.terminal, out)
	m.active = nil
	return out, nil
}
func (m *MigrationEpochs) Active() *MigrationSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active == nil {
		return nil
	}
	s := m.active.Clone()
	return &s
}
func (m *MigrationEpochs) History() []MigrationSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := make([]MigrationSnapshot, len(m.terminal))
	for i, s := range m.terminal {
		r[i] = s.Clone()
	}
	return r
}
func (m *MigrationEpochs) ValidateMapping(req *TranslationReq, p Page, b *MappingIdentity) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if b == nil {
		return false
	}
	current, id, ok := LookupPageBinding(m.pt, req.PID, req.VAddr)
	return ok && (m.active == nil || m.active.Token.PID != req.PID || m.active.Token.VAddr != req.VAddr) && *b == id && current.PID == p.PID && current.VAddr == p.VAddr && current.PAddr == p.PAddr && current.DeviceID == p.DeviceID && current.PageSize == p.PageSize && current.Valid == p.Valid && current.Unified == p.Unified
}
func (m *MigrationEpochs) CheckQuiescent() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active != nil {
		return fmt.Errorf("incomplete migration epoch %d stage %s; source retained, no safe cancellation", m.active.Token.Epoch, m.active.Stage)
	}
	return nil
}

// Lookup observes the authoritative binding now; it is not a physical-packet
// frame token and cannot establish safe source-frame retirement.
func (m *MigrationEpochs) Lookup(pid PID, va uint64) (Page, MappingIdentity, bool) {
	return LookupPageBinding(m.pt, pid, va)
}

// BindProtocol fixes the actual MMU-to-driver message ID before port admission.
func (m *MigrationEpochs) BindProtocol(t MigrationToken, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.matches(t) || m.active.Stage != "admitted" || id == "" || m.active.ProtocolRequestID != "" {
		return fmt.Errorf("invalid migration protocol identity")
	}
	m.active.ProtocolRequestID = id
	return nil
}

func (m *MigrationEpochs) BindAction(t MigrationToken, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.matches(t) || m.active.Stage != "admitted" || id == "" || m.active.ActionID != "" {
		return fmt.Errorf("invalid action binding")
	}
	m.active.ActionID = id
	return nil
}
