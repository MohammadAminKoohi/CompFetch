package vm

import (
	"fmt"
	"math"
	"math/bits"
	"sort"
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

// MigrationToken names one actual demand operation (or one 64 KiB-fragment
// multi-page batch when PageMask != 0) and its committed source.
// Allocation and Mapping are page lifetimes; Epoch is distinct from PPC epochs.
// Keeping PageMask as a uint16 preserves value comparability of MigrationToken.
type MigrationToken struct {
	PID                                                                               PID
	VAddr, Allocation, Mapping, Epoch, SourceGPU, SourcePA, DestinationGPU, PageBytes uint64
	RequestID                                                                         string
	PageMask                                                                          uint16 `json:",omitempty"`
}

// FragmentPageMask validates 1..16 unique 4 KiB-aligned pages belonging to one
// 64 KiB fragment and returns the lowest page VAddr and its 16-bit mask.
func FragmentPageMask(vaddrs []uint64) (uint64, uint16, error) {
	if len(vaddrs) == 0 || len(vaddrs) > 16 {
		return 0, 0, fmt.Errorf("fragment batch size %d out of range [1,16]", len(vaddrs))
	}
	fragBase := vaddrs[0] &^ 0xFFFF
	var mask uint16
	for _, va := range vaddrs {
		if va%4096 != 0 {
			return 0, 0, fmt.Errorf("unaligned batch vaddr %#x", va)
		}
		if (va &^ 0xFFFF) != fragBase {
			return 0, 0, fmt.Errorf("vaddr %#x crosses 64 KiB fragment %#x", va, fragBase)
		}
		bit := uint16(1) << ((va - fragBase) / 4096)
		if mask&bit != 0 {
			return 0, 0, fmt.Errorf("duplicate batch vaddr %#x", va)
		}
		mask |= bit
	}
	firstVA := fragBase + uint64(bits.TrailingZeros16(mask))*4096
	return firstVA, mask, nil
}

// PageCount returns the number of 4 KiB pages covered by this token (1..16).
func (t MigrationToken) PageCount() int {
	if t.PageMask == 0 {
		return 1
	}
	return bits.OnesCount16(t.PageMask)
}

// IsBatch reports whether this token covers more than one 4 KiB page.
func (t MigrationToken) IsBatch() bool { return t.PageCount() > 1 }

// FragmentBaseVA returns the 64 KiB-aligned base virtual address of the fragment.
func (t MigrationToken) FragmentBaseVA() uint64 { return t.VAddr &^ 0xFFFF }

// BatchVAddrs returns the sorted slice of 4 KiB page virtual addresses covered.
func (t MigrationToken) BatchVAddrs() []uint64 {
	if t.PageMask == 0 {
		return []uint64{t.VAddr}
	}
	base := t.FragmentBaseVA()
	out := make([]uint64, 0, bits.OnesCount16(t.PageMask))
	for i := uint64(0); i < 16; i++ {
		if t.PageMask&(1<<i) != 0 {
			out = append(out, base+i*4096)
		}
	}
	return out
}

// ContainsVAddr reports whether va is one of the 4 KiB pages covered by t.
func (t MigrationToken) ContainsVAddr(va uint64) bool {
	if va%4096 != 0 {
		return false
	}
	if t.PageMask == 0 {
		return va == t.VAddr
	}
	base := t.FragmentBaseVA()
	if (va &^ 0xFFFF) != base {
		return false
	}
	idx := (va - base) / 4096
	return idx < 16 && (t.PageMask&(1<<idx)) != 0
}

// OverlapsVAddrs reports whether any (pid, va) overlaps t's covered pages.
func (t MigrationToken) OverlapsVAddrs(pid PID, vaddrs []uint64) bool {
	if t.PID != pid {
		return false
	}
	for _, va := range vaddrs {
		if t.ContainsVAddr(va) {
			return true
		}
	}
	return false
}

func (t MigrationToken) Validate() error {
	if t.PID == 0 || t.VAddr%4096 != 0 || t.Allocation == 0 || t.Mapping == 0 || t.Epoch == 0 || t.RequestID == "" || t.SourceGPU < 1 || t.SourceGPU > 8 || t.DestinationGPU < 1 || t.DestinationGPU > 8 || t.SourceGPU == t.DestinationGPU || t.SourcePA == 0 || t.SourcePA%4096 != 0 {
		return fmt.Errorf("invalid migration identity")
	}
	if t.PageMask == 0 {
		if t.PageBytes != 4096 {
			return fmt.Errorf("invalid migration identity")
		}
		return nil
	}
	count := bits.OnesCount16(t.PageMask)
	if count < 1 || count > 16 || t.PageBytes != uint64(count)*4096 {
		return fmt.Errorf("invalid batch migration page mask/bytes")
	}
	firstVA := t.FragmentBaseVA() + uint64(bits.TrailingZeros16(t.PageMask))*4096
	if t.VAddr != firstVA {
		return fmt.Errorf("batch migration VAddr must equal lowest masked page")
	}
	return nil
}

type MigrationConfig struct {
	GPUs, MaxOperations int
	MaxConcurrent       int // 0 or 1 = serial; 2 = up to 2 strictly disjoint epochs.
}

func DefaultMigrationConfig(gpus int) MigrationConfig {
	return MigrationConfig{GPUs: gpus, MaxOperations: 256, MaxConcurrent: 1}
}

func DefaultConcurrentMigrationConfig(gpus int) MigrationConfig {
	return MigrationConfig{GPUs: gpus, MaxOperations: 256, MaxConcurrent: 2}
}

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
	SourceRetired     bool     `json:",omitempty"`
	SourceReleased    bool     `json:",omitempty"`
	EarlyRestart      bool     `json:",omitempty"`
	PageSelective     bool     `json:",omitempty"`
	BatchVAddrs       []uint64 `json:",omitempty"`
	BatchSources      []Page   `json:",omitempty"`
	BatchPending      []Page   `json:",omitempty"`
	BatchCommitted    []Page   `json:",omitempty"`
	Participants      []uint64 `json:",omitempty"`
}

func (s MigrationSnapshot) Clone() MigrationSnapshot {
	if s.Pending != nil {
		p := *s.Pending
		s.Pending = &p
	}
	if len(s.BatchVAddrs) > 0 {
		s.BatchVAddrs = append([]uint64(nil), s.BatchVAddrs...)
	}
	if len(s.BatchSources) > 0 {
		s.BatchSources = append([]Page(nil), s.BatchSources...)
	}
	if len(s.BatchPending) > 0 {
		s.BatchPending = append([]Page(nil), s.BatchPending...)
	}
	if len(s.BatchCommitted) > 0 {
		s.BatchCommitted = append([]Page(nil), s.BatchCommitted...)
	}
	if len(s.Participants) > 0 {
		s.Participants = append([]uint64(nil), s.Participants...)
	}
	s.Times = cloneTimes(s.Times)
	return s
}

func (s MigrationSnapshot) targetVAddrs() []uint64 {
	if len(s.BatchVAddrs) > 0 {
		return s.BatchVAddrs
	}
	return s.Token.BatchVAddrs()
}

func (s MigrationSnapshot) participantSet() []uint64 {
	if len(s.Participants) > 0 {
		return s.Participants
	}
	return sortedUniqueGPUs([]uint64{s.Token.SourceGPU, s.Token.DestinationGPU})
}

func sortedUniqueGPUs(gpus []uint64) []uint64 {
	seen := make(map[uint64]bool, len(gpus))
	out := make([]uint64, 0, len(gpus))
	for _, g := range gpus {
		if g == 0 || seen[g] {
			continue
		}
		seen[g] = true
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func gpuSetsOverlap(a, b []uint64) bool {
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
func cloneTimes(m map[string]float64) map[string]float64 {
	n := map[string]float64{}
	for k, v := range m {
		n[k] = v
	}
	return n
}

type activeEpochState struct {
	snapshot        *MigrationSnapshot
	controlsIssued  bool
	isolationToken  *MigrationToken
	isolationBroken bool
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
	activeMap       map[uint64]*activeEpochState
	activeOrder     []uint64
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

func (m *MigrationEpochs) maxConcurrent() int {
	if m.cfg.MaxConcurrent <= 1 {
		return 1
	}
	return 2
}

// MaxConcurrentEpochs returns the configured disjoint epoch concurrency cap (1 or 2).
func (m *MigrationEpochs) MaxConcurrentEpochs() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.maxConcurrent()
}

// EnableConcurrentEpochs enables up to 2 strictly disjoint concurrent epochs
// before the first migration begins.
func (m *MigrationEpochs) EnableConcurrentEpochs(max int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if max < 1 || max > 2 {
		return fmt.Errorf("concurrent epoch limit %d must be 1 or 2", max)
	}
	if m.serial != 0 || len(m.activeMap) != 0 || m.active != nil {
		return fmt.Errorf("concurrent epochs require cold migration authority")
	}
	m.cfg.MaxConcurrent = max
	return nil
}

func (m *MigrationEpochs) syncPrimaryActiveLocked() {
	if len(m.activeOrder) == 0 {
		m.active = nil
		m.controlsIssued = false
		m.isolationToken = nil
		m.isolationBroken = false
		return
	}
	primary := m.activeMap[m.activeOrder[0]]
	m.active = primary.snapshot
	m.controlsIssued = primary.controlsIssued
	m.isolationToken = primary.isolationToken
	m.isolationBroken = primary.isolationBroken
}

func (m *MigrationEpochs) stateForTokenLocked(t MigrationToken) *activeEpochState {
	if m.activeMap != nil {
		if st, ok := m.activeMap[t.Epoch]; ok && st.snapshot != nil && st.snapshot.Token == t {
			// Pull legacy single-epoch fields written directly by earlyrestart.go / migrationlifetime.go.
			if len(m.activeOrder) == 1 && m.activeOrder[0] == t.Epoch {
				if st.isolationToken == nil && m.isolationToken != nil {
					st.isolationToken = m.isolationToken
				}
				if m.isolationBroken {
					st.isolationBroken = true
				}
			}
			return st
		}
	}
	if m.active != nil && m.active.Token == t && m.activeMap == nil {
		return &activeEpochState{
			snapshot:        m.active,
			controlsIssued:  m.controlsIssued,
			isolationToken:  m.isolationToken,
			isolationBroken: m.isolationBroken,
		}
	}
	return nil
}

// ScopedParticipants returns sorted unique {srcGPU, dstGPU} U Visibility.Holders
// across the target pages.
func (m *MigrationEpochs) ScopedParticipants(srcGPU, dstGPU uint64, pid PID, vaddrs []uint64) []uint64 {
	gpus := []uint64{srcGPU, dstGPU}
	if m.pt != nil && m.pt.visibility != nil {
		gpus = append(gpus, m.pt.visibility.BatchHolders(pid, vaddrs)...)
	}
	return sortedUniqueGPUs(gpus)
}

// CheckDisjoint checks whether a candidate epoch's participant GPUs and
// (PID, VAddr) pages are strictly disjoint from every currently active epoch.
func (m *MigrationEpochs) CheckDisjoint(participants []uint64, pid PID, vaddrs []uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.checkDisjointLocked(participants, pid, vaddrs)
}

func (m *MigrationEpochs) checkDisjointLocked(participants []uint64, pid PID, vaddrs []uint64) error {
	if len(m.activeOrder) >= m.maxConcurrent() {
		return fmt.Errorf("migration epoch concurrency limit (%d) reached", m.maxConcurrent())
	}
	norm := sortedUniqueGPUs(participants)
	for _, epochID := range m.activeOrder {
		other := m.activeMap[epochID].snapshot
		if gpuSetsOverlap(norm, other.participantSet()) {
			return fmt.Errorf("participant GPU overlap with active epoch %d", epochID)
		}
		if other.Token.OverlapsVAddrs(pid, vaddrs) {
			return fmt.Errorf("page overlap with active epoch %d", epochID)
		}
	}
	return nil
}

// EnableRestartOverlap is setup before the first migration. All copy,
// invalidation and restart completion predicates remain required for commit.
func (m *MigrationEpochs) EnableRestartOverlap() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.restartOverlap || m.serial != 0 || len(m.activeMap) != 0 || m.active != nil {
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
	if !ok || p.migrations != nil || cfg.GPUs < 2 || cfg.GPUs > 8 || cfg.MaxOperations < 1 || cfg.MaxOperations > 4096 || cfg.MaxConcurrent < 0 || cfg.MaxConcurrent > 2 {
		return nil, fmt.Errorf("invalid/cold migration configuration")
	}
	m := &MigrationEpochs{pt: p, cfg: cfg, activeMap: map[uint64]*activeEpochState{}}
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
	for _, epochID := range m.activeOrder {
		if m.activeMap[epochID].snapshot.Token.ContainsVAddr(va) && m.activeMap[epochID].snapshot.Token.PID == pid {
			return fmt.Errorf("active migration protects committed page")
		}
	}
	return nil
}

func (m *MigrationEpochs) Begin(pid PID, va, dst uint64, request string, now float64) (MigrationToken, error) {
	return m.BeginBatch(pid, []uint64{va}, dst, request, nil, now)
}

// BeginBatch admits either a single-page migration (len(vaddrs)==1) or a
// contiguous/masked 64 KiB-fragment super-migration (1..16 pages) in one epoch.
// Up to MaxConcurrent (1 or 2) epochs may be active concurrently when their
// participant GPU sets and (PID, VAddr) pages are strictly disjoint.
func (m *MigrationEpochs) BeginBatch(pid PID, vaddrs []uint64, dst uint64, request string, participants []uint64, now float64) (MigrationToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.terminal) >= m.cfg.MaxOperations || m.serial == math.MaxUint64 || !validNativeTime(now) {
		m.Rejected++
		return MigrationToken{}, fmt.Errorf("migration busy, bound or epoch exhausted")
	}
	for _, s := range m.terminal {
		if s.Token.RequestID == request {
			m.Rejected++
			return MigrationToken{}, fmt.Errorf("duplicate completed native request")
		}
	}
	for _, epochID := range m.activeOrder {
		if m.activeMap[epochID].snapshot.Token.RequestID == request {
			m.Rejected++
			return MigrationToken{}, fmt.Errorf("duplicate active native request")
		}
	}
	firstVA, mask, err := FragmentPageMask(vaddrs)
	if err != nil {
		m.Rejected++
		return MigrationToken{}, err
	}
	orderedVAs := make([]uint64, len(vaddrs))
	copy(orderedVAs, vaddrs)
	sort.Slice(orderedVAs, func(i, j int) bool { return orderedVAs[i] < orderedVAs[j] })
	if len(orderedVAs) == 1 {
		mask = 0
	}

	sources := make([]Page, len(orderedVAs))
	var firstBinding MappingIdentity
	var srcGPU uint64
	for i, va := range orderedVAs {
		p, b, ok := LookupPageBinding(m.pt, pid, va)
		if !ok || !p.Valid || !p.Unified || p.IsPinned || p.PageSize != 4096 || dst > uint64(m.cfg.GPUs) || p.DeviceID < 1 || p.DeviceID > uint64(m.cfg.GPUs) {
			m.Rejected++
			return MigrationToken{}, fmt.Errorf("unsupported demand migration")
		}
		if i == 0 {
			srcGPU = p.DeviceID
			firstBinding = b
		} else if p.DeviceID != srcGPU {
			m.Rejected++
			return MigrationToken{}, fmt.Errorf("batch pages must share source GPU")
		}
		sources[i] = p
	}
	var scoped []uint64
	if len(participants) > 0 {
		scoped = sortedUniqueGPUs(append([]uint64{srcGPU, dst}, participants...))
	} else if m.pt != nil && m.pt.visibility != nil && m.pageSelective {
		scoped = m.ScopedParticipants(srcGPU, dst, pid, orderedVAs)
	} else if m.maxConcurrent() > 1 {
		scoped = sortedUniqueGPUs([]uint64{srcGPU, dst})
	}
	if err := m.checkDisjointLocked(scoped, pid, orderedVAs); err != nil {
		m.Rejected++
		return MigrationToken{}, err
	}
	t := MigrationToken{
		PID:            pid,
		VAddr:          firstVA,
		Allocation:     firstBinding.Allocation,
		Mapping:        firstBinding.Version,
		Epoch:          m.serial + 1,
		SourceGPU:      srcGPU,
		SourcePA:       sources[0].PAddr,
		DestinationGPU: dst,
		PageBytes:      uint64(len(orderedVAs)) * 4096,
		RequestID:      request,
		PageMask:       mask,
	}
	if e := t.Validate(); e != nil {
		m.Rejected++
		return MigrationToken{}, e
	}
	if m.pageSelective && !m.uniqueSources(t, sources) {
		m.Rejected++
		return MigrationToken{}, fmt.Errorf("aliased source is not page-selective eligible")
	}
	if v := m.pt.visibility; v != nil {
		if e := v.closeEpoch(t); e != nil {
			m.Rejected++
			return MigrationToken{}, e
		}
	}
	m.serial++
	for i := range sources {
		sources[i].IsMigrating = true
		m.updatePage(sources[i], false)
	}
	snap := &MigrationSnapshot{
		Token:          t,
		Stage:          "admitted",
		Source:         sources[0],
		Committed:      sources[0],
		Times:          map[string]float64{"admitted": now},
		SourceRetained: true,
		EarlyRestart:   m.earlyRestart,
		PageSelective:  m.pageSelective,
	}
	if len(orderedVAs) > 1 {
		snap.BatchVAddrs = orderedVAs
		snap.BatchSources = append([]Page(nil), sources...)
		snap.Participants = scoped
	} else if len(participants) > 0 || m.maxConcurrent() > 1 {
		snap.Participants = scoped
	}
	if m.activeMap == nil {
		m.activeMap = map[uint64]*activeEpochState{}
	}
	m.activeMap[t.Epoch] = &activeEpochState{snapshot: snap}
	m.activeOrder = append(m.activeOrder, t.Epoch)
	sort.Slice(m.activeOrder, func(i, j int) bool { return m.activeOrder[i] < m.activeOrder[j] })
	m.syncPrimaryActiveLocked()
	return t, nil
}

func (m *MigrationEpochs) matches(t MigrationToken) bool {
	return m.stateForTokenLocked(t) != nil
}
func (m *MigrationEpochs) currentSource(t MigrationToken) bool {
	st := m.stateForTokenLocked(t)
	if st == nil {
		return false
	}
	if len(st.snapshot.BatchSources) > 1 {
		for _, src := range st.snapshot.BatchSources {
			p, _, ok := LookupPageBinding(m.pt, t.PID, src.VAddr)
			if !ok || !p.Valid || p.PAddr != src.PAddr || p.DeviceID != t.SourceGPU {
				return false
			}
		}
		return true
	}
	p, b, ok := LookupPageBinding(m.pt, t.PID, t.VAddr)
	return ok && p.Valid && b.Allocation == t.Allocation && b.Version == t.Mapping && p.PAddr == t.SourcePA && p.DeviceID == t.SourceGPU
}
func (m *MigrationEpochs) Reserve(t MigrationToken, p Page, now float64) error {
	return m.ReserveBatch(t, []Page{p}, now)
}
func (m *MigrationEpochs) ReserveBatch(t MigrationToken, pages []Page, now float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.stateForTokenLocked(t)
	if st == nil || st.snapshot.Stage != "admitted" || !m.currentSource(t) {
		return fmt.Errorf("invalid pending destination")
	}
	wantVAs := st.snapshot.targetVAddrs()
	if len(pages) != len(wantVAs) {
		return fmt.Errorf("pending batch count %d != expected %d", len(pages), len(wantVAs))
	}
	for i, p := range pages {
		srcPA := t.SourcePA
		if len(st.snapshot.BatchSources) == len(pages) {
			srcPA = st.snapshot.BatchSources[i].PAddr
		}
		if p.PID != t.PID || p.VAddr != wantVAs[i] || !p.Valid || !p.Unified || p.PageSize != 4096 || p.DeviceID != t.DestinationGPU || p.PAddr == 0 || p.PAddr%4096 != 0 || p.PAddr == srcPA {
			return fmt.Errorf("invalid pending destination")
		}
	}
	if e := m.advanceState(st, "reserved", now); e != nil {
		return e
	}
	p0 := pages[0]
	st.snapshot.Pending = &p0
	if len(pages) > 1 {
		st.snapshot.BatchPending = append([]Page(nil), pages...)
	}
	m.syncPrimaryActiveLocked()
	return nil
}

var migrationOrder = []string{"admitted", "reserved", "drained", "invalidated", "copy_started", "copy_complete", "gpu_restarted", "rdma_restarted", "committed", "complete"}

func (m *MigrationEpochs) advance(stage string, now float64) error {
	if len(m.activeOrder) == 0 {
		return fmt.Errorf("invalid migration transition")
	}
	return m.advanceState(m.activeMap[m.activeOrder[0]], stage, now)
}

func (m *MigrationEpochs) advanceState(st *activeEpochState, stage string, now float64) error {
	s := st.snapshot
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
	st := m.stateForTokenLocked(t)
	if st == nil || !m.currentSource(t) {
		return fmt.Errorf("stale migration transition")
	}
	if stage == "committed" || stage == "complete" || stage == "isolated" || stage == "early_copy_joined" {
		return fmt.Errorf("use committed-mapping barrier")
	}
	if (m.earlyRestart || m.pageSelective) && (stage == "copy_started" || stage == "copy_complete") && !m.isolationHoldsState(st, t) {
		return fmt.Errorf("source isolation invalidated")
	}
	if m.earlyRestart && stage == "copy_started" {
		if _, ready := st.snapshot.Times["early_receivers_ready"]; !ready {
			return fmt.Errorf("copy/compute overlap before receiver readiness")
		}
	}
	if stage == "copy_complete" && bytes != t.PageBytes {
		return fmt.Errorf("incomplete copy bytes")
	}
	if e := m.advanceState(st, stage, now); e != nil {
		return e
	}
	if stage == "copy_complete" {
		st.snapshot.Bytes = bytes
	}
	m.syncPrimaryActiveLocked()
	return nil
}

func (m *MigrationEpochs) isolationHoldsState(st *activeEpochState, t MigrationToken) bool {
	if st == nil || st.isolationToken == nil || *st.isolationToken != t || st.isolationBroken || m.isolated == nil {
		return false
	}
	if !m.isolated(t) {
		st.isolationBroken = true
		m.syncPrimaryActiveLocked()
		return false
	}
	return true
}

// CertifySourceIsolationForToken certifies isolation for one specific epoch,
// supporting up to 2 concurrent disjoint epochs.
func (m *MigrationEpochs) CertifySourceIsolationForToken(t MigrationToken, now float64) error {
	m.mu.Lock()
	st := m.stateForTokenLocked(t)
	if !(m.earlyRestart || m.pageSelective) || st == nil || st.snapshot.Stage != "invalidated" || !st.controlsIssued || !m.currentSource(t) || st.isolationToken != nil {
		m.mu.Unlock()
		return fmt.Errorf("source isolation identity/stage not established")
	}
	cutTrafficIdle := m.cutTrafficIdle
	cleanCut := m.cleanCut
	isolated := m.isolated
	m.mu.Unlock()
	// Run external component callbacks outside m.mu so callbacks (e.g.
	// EnablePageSelective's clean check calling ActiveForToken) cannot self-deadlock.
	if !cutTrafficIdle(t) {
		return fmt.Errorf("source physical references remain at isolation")
	}
	if !cleanCut(t) {
		return fmt.Errorf("source cache/control cut not established")
	}
	if !isolated(t) {
		return fmt.Errorf("source admission/cache protection not established")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	st = m.stateForTokenLocked(t)
	if st == nil || st.snapshot.Stage != "invalidated" || !st.controlsIssued || !m.currentSource(t) || st.isolationToken != nil {
		return fmt.Errorf("source isolation identity/stage not established")
	}
	if err := m.advanceState(st, "isolated", now); err != nil {
		return err
	}
	v := t
	st.isolationToken = &v
	m.syncPrimaryActiveLocked()
	return nil
}

// RetireSourceForToken retires source frames for one specific epoch (single or batch).
func (m *MigrationEpochs) RetireSourceForToken(t MigrationToken, now float64) error {
	m.mu.Lock()
	st := m.stateForTokenLocked(t)
	if st == nil {
		m.mu.Unlock()
		return fmt.Errorf("source physical references not retired")
	}
	s := st.snapshot
	early := m.earlyRestart
	ps := m.pageSelective
	physIdleFn := m.physicalIdle
	pageIdleFn := m.pageIdle
	sourceIdleFn := m.sourceIdle
	curSrc := m.currentSource(t)
	stageOK := s.Stage == "copy_complete" && !s.SourceRetired && curSrc && s.Bytes == t.PageBytes && sourceIdleFn != nil && physIdleFn != nil && validNativeTime(now) && now >= s.Times["copy_complete"]
	m.mu.Unlock()

	if !stageOK {
		return fmt.Errorf("source physical references not retired")
	}
	var ordinaryRetired bool
	if !early && !ps {
		ordinaryRetired = physIdleFn()
	} else {
		m.mu.Lock()
		st2 := m.stateForTokenLocked(t)
		isoOK := st2 != nil && st2.isolationToken != nil && *st2.isolationToken == t && m.isolated != nil && m.isolated(t)
		m.mu.Unlock()
		ordinaryRetired = isoOK && (!ps || (pageIdleFn != nil && pageIdleFn(t)))
	}
	if !ordinaryRetired || !sourceIdleFn(t) {
		return fmt.Errorf("source physical references not retired")
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	st = m.stateForTokenLocked(t)
	if st == nil || st.snapshot.Stage != "copy_complete" || st.snapshot.SourceRetired || !m.currentSource(t) || st.snapshot.Bytes != t.PageBytes || !validNativeTime(now) || now < st.snapshot.Times["copy_complete"] {
		return fmt.Errorf("source physical references not retired")
	}
	st.snapshot.SourceRetired = true
	st.snapshot.Times["source_retired"] = now
	m.syncPrimaryActiveLocked()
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
	st := m.stateForTokenLocked(t)
	return st != nil && st.snapshot.Stage == "admitted" && m.currentSource(t)
}
func (m *MigrationEpochs) Commit(t MigrationToken, now float64) (Page, error) {
	pages, err := m.CommitBatch(t, now)
	if err != nil {
		return Page{}, err
	}
	return pages[0], nil
}
func (m *MigrationEpochs) CommitBatch(t MigrationToken, now float64) ([]Page, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.stateForTokenLocked(t)
	if st == nil {
		return nil, fmt.Errorf("commit barrier not satisfied")
	}
	s := st.snapshot
	stageOK := s.Stage == "rdma_restarted" && !m.earlyRestart && !m.pageSelective || s.Stage == "copy_complete" && m.pageSelective && m.isolationHoldsState(st, t) || s.Stage == "early_copy_joined" && m.earlyRestart && m.isolationHoldsState(st, t)
	if !stageOK || !m.currentSource(t) || s.Pending == nil || s.Bytes != t.PageBytes || t.Mapping == math.MaxUint64 || m.sourceIdle != nil && !s.SourceRetired {
		return nil, fmt.Errorf("commit barrier not satisfied")
	}
	if e := m.advanceState(st, "committed", now); e != nil {
		return nil, e
	}
	pendingPages := s.BatchPending
	if len(pendingPages) == 0 {
		pendingPages = []Page{*s.Pending}
	}
	committed := make([]Page, len(pendingPages))
	for i, p := range pendingPages {
		p.IsMigrating = true
		p.IsPinned = true
		m.updatePage(p, true)
		committed[i] = p
	}
	s.Committed = committed[0]
	if len(committed) > 1 {
		s.BatchCommitted = append([]Page(nil), committed...)
	}
	m.syncPrimaryActiveLocked()
	return committed, nil
}
func (m *MigrationEpochs) CanAbort(t MigrationToken) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.stateForTokenLocked(t)
	return st != nil && !st.controlsIssued && (st.snapshot.Stage == "admitted" || st.snapshot.Stage == "reserved")
}

// StartSynchronization closes pre-command abort admission before any drain is
// queued. A paused or partly drained GPU needs a future explicit recovery path;
// clearing page flags or releasing a destination cannot substitute for it.
func (m *MigrationEpochs) StartSynchronization(t MigrationToken) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.stateForTokenLocked(t)
	if st == nil || st.snapshot.Stage != "reserved" || st.controlsIssued {
		return fmt.Errorf("invalid synchronization admission")
	}
	st.controlsIssued = true
	m.syncPrimaryActiveLocked()
	return nil
}
func (m *MigrationEpochs) Abort(t MigrationToken, reason string, now float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.stateForTokenLocked(t)
	if st == nil || !m.currentSource(t) || reason == "" || !validNativeTime(now) || now < st.snapshot.Times[st.snapshot.Stage] {
		return fmt.Errorf("stale abort")
	}
	if st.controlsIssued || st.snapshot.Stage != "admitted" && st.snapshot.Stage != "reserved" {
		return fmt.Errorf("synchronization/copy cancellation needs a recovery handshake and physical lifetime proof")
	}
	sources := st.snapshot.BatchSources
	if len(sources) == 0 {
		sources = []Page{st.snapshot.Source}
	}
	for i := range sources {
		p := sources[i]
		p.IsMigrating = false
		m.updatePage(p, false)
		sources[i] = p
	}
	st.snapshot.Committed = sources[0]
	if len(sources) > 1 {
		st.snapshot.BatchCommitted = append([]Page(nil), sources...)
	}
	st.snapshot.Stage = "aborted"
	st.snapshot.Failure = reason
	st.snapshot.Times["aborted"] = now
	m.syncPrimaryActiveLocked()
	return nil
}

// ReleaseSources releases all source frames of a committed single or batch epoch.
func (m *MigrationEpochs) ReleaseSources(t MigrationToken, now float64, release func(sourcePAs []uint64)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.stateForTokenLocked(t)
	if st == nil {
		return fmt.Errorf("invalid checked source release")
	}
	s := st.snapshot
	if s.Stage != "committed" || !s.SourceRetired || s.SourceReleased || !s.SourceRetained || release == nil || m.sourceIdle == nil || !validNativeTime(now) || now < s.Times["committed"] {
		return fmt.Errorf("invalid checked source release")
	}
	sources := s.BatchSources
	if len(sources) == 0 {
		sources = []Page{s.Source}
	}
	pending := s.BatchPending
	if len(pending) == 0 {
		pending = []Page{*s.Pending}
	}
	pas := make([]uint64, len(sources))
	for i, src := range sources {
		p, b, ok := LookupPageBinding(m.pt, t.PID, src.VAddr)
		if !ok || b.Version == 0 || p.PAddr != pending[i].PAddr || p.DeviceID != t.DestinationGPU || p.PAddr == src.PAddr {
			return fmt.Errorf("source release binding mismatch")
		}
		pas[i] = src.PAddr
	}
	release(pas)
	s.SourceRetained = false
	s.SourceReleased = true
	s.Times["source_released"] = now
	m.syncPrimaryActiveLocked()
	return nil
}

func (m *MigrationEpochs) Finish(t MigrationToken, now float64) (MigrationSnapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.stateForTokenLocked(t)
	if st == nil {
		return MigrationSnapshot{}, fmt.Errorf("stale completion")
	}
	s := st.snapshot
	if !validNativeTime(now) || now < s.Times[s.Stage] {
		return MigrationSnapshot{}, fmt.Errorf("invalid terminal timestamp")
	}
	if s.Stage == "committed" {
		if m.sourceIdle != nil && !s.SourceReleased {
			return MigrationSnapshot{}, fmt.Errorf("source release incomplete")
		}
		pending := s.BatchPending
		if len(pending) == 0 {
			pending = []Page{*s.Pending}
		}
		committed := make([]Page, len(pending))
		for i, want := range pending {
			p, b, ok := LookupPageBinding(m.pt, t.PID, want.VAddr)
			if !ok || (len(pending) == 1 && (b.Allocation != t.Allocation || b.Version != t.Mapping+1)) || p.PAddr != want.PAddr || p.DeviceID != t.DestinationGPU {
				return MigrationSnapshot{}, fmt.Errorf("committed identity changed")
			}
			committed[i] = p
		}
		if e := m.advanceState(st, "complete", now); e != nil {
			return MigrationSnapshot{}, e
		}
		for i := range committed {
			committed[i].IsMigrating = false
			if s.SourceReleased {
				committed[i].IsPinned = false
			}
			m.updatePage(committed[i], false)
		}
		s.Committed = committed[0]
		if len(committed) > 1 {
			s.BatchCommitted = append([]Page(nil), committed...)
		}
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
	delete(m.activeMap, t.Epoch)
	nextOrder := m.activeOrder[:0]
	for _, id := range m.activeOrder {
		if id != t.Epoch {
			nextOrder = append(nextOrder, id)
		}
	}
	m.activeOrder = nextOrder
	m.syncPrimaryActiveLocked()
	return out, nil
}
func (m *MigrationEpochs) Active() *MigrationSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.activeOrder) == 0 {
		return nil
	}
	s := m.activeMap[m.activeOrder[0]].snapshot.Clone()
	return &s
}

// ActiveCount returns the number of currently active migration epochs.
func (m *MigrationEpochs) ActiveCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.activeOrder)
}

// ActiveEpochs returns clones of all active migration epochs in deterministic
// ascending epoch order.
func (m *MigrationEpochs) ActiveEpochs() []MigrationSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]MigrationSnapshot, 0, len(m.activeOrder))
	for _, id := range m.activeOrder {
		out = append(out, m.activeMap[id].snapshot.Clone())
	}
	return out
}

// ActiveForToken returns the active snapshot matching t, or nil.
func (m *MigrationEpochs) ActiveForToken(t MigrationToken) *MigrationSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.stateForTokenLocked(t)
	if st == nil {
		return nil
	}
	s := st.snapshot.Clone()
	return &s
}

// ActiveForPage returns the active snapshot covering (pid, va), or nil.
func (m *MigrationEpochs) ActiveForPage(pid PID, va uint64) *MigrationSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, id := range m.activeOrder {
		snap := m.activeMap[id].snapshot
		if snap.Token.PID == pid && snap.Token.ContainsVAddr(va) {
			s := snap.Clone()
			return &s
		}
	}
	return nil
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
	for _, id := range m.activeOrder {
		tok := m.activeMap[id].snapshot.Token
		if tok.PID == req.PID && tok.ContainsVAddr(req.VAddr) {
			return false
		}
	}
	current, id, ok := LookupPageBinding(m.pt, req.PID, req.VAddr)
	return ok && *b == id && current.PID == p.PID && current.VAddr == p.VAddr && current.PAddr == p.PAddr && current.DeviceID == p.DeviceID && current.PageSize == p.PageSize && current.Valid == p.Valid && current.Unified == p.Unified
}
func (m *MigrationEpochs) CheckQuiescent() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.activeOrder) > 0 {
		s := m.activeMap[m.activeOrder[0]].snapshot
		return fmt.Errorf("incomplete migration epoch %d stage %s; source retained, no safe cancellation", s.Token.Epoch, s.Stage)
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
	st := m.stateForTokenLocked(t)
	if st == nil || st.snapshot.Stage != "admitted" || id == "" || st.snapshot.ProtocolRequestID != "" {
		return fmt.Errorf("invalid migration protocol identity")
	}
	st.snapshot.ProtocolRequestID = id
	m.syncPrimaryActiveLocked()
	return nil
}

func (m *MigrationEpochs) BindAction(t MigrationToken, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.stateForTokenLocked(t)
	if st == nil || st.snapshot.Stage != "admitted" || id == "" || st.snapshot.ActionID != "" {
		return fmt.Errorf("invalid action binding")
	}
	st.snapshot.ActionID = id
	m.syncPrimaryActiveLocked()
	return nil
}

// LocalPoolDemoteBegin holds MMU translations for (pid, va) in DemandVisibility
// as "demoting" before any local TLB/L1/L2 flush or compression begins.
// CRITICAL: page.Valid is NOT cleared while MMU translations could fault with
// "global_unallocated" -> fatal cu.MemoryFault.
func (m *MigrationEpochs) LocalPoolDemoteBegin(pid PID, va uint64, extent uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, id := range m.activeOrder {
		tok := m.activeMap[id].snapshot.Token
		if tok.PID == pid && tok.ContainsVAddr(va) {
			return fmt.Errorf("cannot demote page during active migration epoch %d", id)
		}
	}
	v := m.pt.visibility
	if v == nil {
		return fmt.Errorf("local pool demote requires DemandVisibility to hold MMU walks")
	}
	return v.BeginPoolDemote(pid, va, extent)
}

// LocalPoolDemoteComplete marks (pid, va) as "pool_resident" in DemandVisibility
// once local flush + compact finish. page.Valid remains true (or held by
// DemandVisibility) so MMU walks wait cleanly instead of faulting.
func (m *MigrationEpochs) LocalPoolDemoteComplete(pid PID, va uint64, extent uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := m.pt.visibility
	if v == nil {
		return fmt.Errorf("local pool demote requires DemandVisibility")
	}
	return v.CompletePoolDemote(pid, va, extent)
}

// LocalPoolPromoteBegin transitions a pool-resident page into "promoting"
// while the on-die PMC unpacks its extents into dstPAddr.
func (m *MigrationEpochs) LocalPoolPromoteBegin(pid PID, va uint64, dstPAddr uint64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	v := m.pt.visibility
	if v == nil {
		return fmt.Errorf("local pool promote requires DemandVisibility")
	}
	return v.BeginPoolPromote(pid, va, dstPAddr)
}

// LocalPoolPromoteCommit atomically remaps VPN <-> dstPAddr inside the page
// table and DemandVisibility, bumping the mapping version and waking all held
// MMU walks without ever emitting "global_unallocated".
func (m *MigrationEpochs) LocalPoolPromoteCommit(pid PID, va uint64, dstPAddr uint64, now float64) (Page, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if dstPAddr == 0 || dstPAddr%4096 != 0 || !validNativeTime(now) {
		return Page{}, fmt.Errorf("invalid local pool promote destination")
	}
	v := m.pt.visibility
	if v == nil {
		return Page{}, fmt.Errorf("local pool promote requires DemandVisibility")
	}
	p, b, ok := LookupPageBinding(m.pt, pid, va)
	if !ok || b.Version == math.MaxUint64 {
		return Page{}, fmt.Errorf("local pool promote page missing or version exhausted")
	}
	p.PAddr = dstPAddr
	p.Valid = true
	p.IsMigrating = false
	m.updatePage(p, true)
	_, updated, _ := LookupPageBinding(m.pt, pid, va)
	if err := v.CommitPoolPromote(pid, va, dstPAddr, updated.Version); err != nil {
		return Page{}, err
	}
	return p, nil
}
