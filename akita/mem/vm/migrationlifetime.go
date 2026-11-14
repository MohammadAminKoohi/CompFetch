package vm

import (
	"fmt"
	"math"
)

// EnableLifecycle binds actual source-PMC quiescence to the existing global
// physical drain. This serial protocol must be configured before its first epoch.
func (m *MigrationEpochs) EnableLifecycle(sourceIdle func(MigrationToken) bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.physicalIdle == nil || sourceIdle == nil || m.sourceIdle != nil || m.serial != 0 || m.active != nil {
		return fmt.Errorf("lifecycle requires cold physical quiescence")
	}
	m.sourceIdle = sourceIdle
	return nil
}
func (m *MigrationEpochs) LifecycleEnabled() bool { return m.sourceIdle != nil }

// RetireSource is called after the real full-copy ACK, before issuing any GPU
// restart. CU/AT production is still closed; all physical descendants must be
// idle. Later pulls are denied at source admission by the copy-stage token guard.
func (m *MigrationEpochs) RetireSource(t MigrationToken, now float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.active
	ordinaryRetired := m.physicalIdle != nil && (!m.earlyRestart && !m.pageSelective && m.physicalIdle() || (m.earlyRestart || m.pageSelective) && m.isolationHolds(t) && (!m.pageSelective || m.pageIdle(t)))
	if !m.matches(t) || s.Stage != "copy_complete" || s.SourceRetired || !m.currentSource(t) || s.Bytes != t.PageBytes || m.sourceIdle == nil || !ordinaryRetired || !m.sourceIdle(t) || math.IsNaN(now) || math.IsInf(now, 0) || now < s.Times["copy_complete"] {
		return fmt.Errorf("source physical references not retired")
	}
	s.SourceRetired = true
	s.Times["source_retired"] = now
	return nil
}

// ReleaseSource executes exactly one allocator-owned release after committed
// mapping publication and all native restart joins. The callback releases the
// named physical frame, never the logical VA's new destination mapping.
func (m *MigrationEpochs) ReleaseSource(t MigrationToken, now float64, release func()) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.active
	if !m.matches(t) || s.Stage != "committed" || !s.SourceRetired || s.SourceReleased || !s.SourceRetained || release == nil || m.sourceIdle == nil || math.IsNaN(now) || math.IsInf(now, 0) || now < s.Times["committed"] {
		return fmt.Errorf("invalid checked source release")
	}
	p, b, ok := LookupPageBinding(m.pt, t.PID, t.VAddr)
	if !ok || b.Allocation != t.Allocation || b.Version != t.Mapping+1 || p.PAddr != s.Pending.PAddr || p.DeviceID != t.DestinationGPU || p.PAddr == t.SourcePA {
		return fmt.Errorf("source release binding mismatch")
	}
	release()
	s.SourceRetained = false
	s.SourceReleased = true
	s.Times["source_released"] = now
	return nil
}
