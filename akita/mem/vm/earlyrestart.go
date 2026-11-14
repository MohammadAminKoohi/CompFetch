package vm

import "fmt"

// EnableEarlyRestart is immutable cold setup for the global-cut protocol.
// cleanCut inspects actual closed/empty native components; protected verifies
// the installed source-admission fences and absence of old source cache data.
// Neither callback is a substitute for the actual all-participant ACK joins.
func (m *MigrationEpochs) EnableEarlyRestart(cleanCut, protected func(MigrationToken) bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.earlyRestart || m.pageSelective || m.serial != 0 || m.active != nil || m.physicalIdle == nil || m.sourceIdle == nil || cleanCut == nil || protected == nil {
		return fmt.Errorf("early restart requires cold native lifecycle and isolation inspectors")
	}
	m.earlyRestart, m.cleanCut, m.isolated = true, cleanCut, protected
	return nil
}

// Configuration is immutable before any native work, like LifecycleEnabled.
func (m *MigrationEpochs) EarlyRestartEnabled() bool { return m.earlyRestart }

// CertifySourceIsolation is a separate ordered native transition. The retained
// token and checked component invariants remain necessary until real retirement.
func (m *MigrationEpochs) CertifySourceIsolation(t MigrationToken, now float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !(m.earlyRestart || m.pageSelective) || !m.matches(t) || m.active.Stage != "invalidated" || !m.controlsIssued || !m.currentSource(t) || m.isolationToken != nil {
		return fmt.Errorf("source isolation identity/stage not established")
	}
	if !m.cutTrafficIdle(t) {
		return fmt.Errorf("source physical references remain at isolation")
	}
	if !m.cleanCut(t) {
		return fmt.Errorf("source cache/control cut not established")
	}
	if !m.isolated(t) {
		return fmt.Errorf("source admission/cache protection not established")
	}
	if err := m.advance("isolated", now); err != nil {
		return err
	}
	v := t
	m.isolationToken = &v
	return nil
}

func (m *MigrationEpochs) isolationHolds(t MigrationToken) bool {
	if m.isolationToken == nil || *m.isolationToken != t || m.isolationBroken || m.isolated == nil {
		return false
	}
	if !m.isolated(t) {
		m.isolationBroken = true // no later transient idle state can repair this epoch
		return false
	}
	return true
}

// Restart and copy are independent after isolation. The real restart ACK join
// is an additional immutable fact; early_copy_joined requires BOTH completions.
var earlyMigrationOrder = []string{"admitted", "reserved", "drained", "invalidated", "isolated", "copy_started", "copy_complete", "early_copy_joined", "committed", "complete"}

func (m *MigrationEpochs) RecordEarlyRestartJoin(t MigrationToken, now float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.earlyRestart || !m.matches(t) || !m.currentSource(t) || !m.isolationHolds(t) {
		return fmt.Errorf("invalid early restart join")
	}
	s := m.active
	r, receivers := s.Times["early_receivers_ready"]
	if !receivers || now < r {
		return fmt.Errorf("compute restart before all receivers ready")
	}
	if s.Stage != "isolated" && s.Stage != "copy_started" && s.Stage != "copy_complete" {
		return fmt.Errorf("early restart join outside isolated copy lifetime")
	}
	if _, done := s.Times["early_restarted"]; done || !validNativeTime(now) || now < s.Times["isolated"] || now < s.Times[s.Stage] {
		return fmt.Errorf("duplicate or invalid early restart join")
	}
	s.Times["early_restarted"] = now
	return nil
}

func (m *MigrationEpochs) RecordEarlyReceiverJoin(t MigrationToken, now float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.earlyRestart || !m.matches(t) || !m.currentSource(t) || !m.isolationHolds(t) || m.active.Stage != "isolated" || !validNativeTime(now) || now < m.active.Times["isolated"] {
		return fmt.Errorf("invalid receiver readiness join")
	}
	if _, done := m.active.Times["early_receivers_ready"]; done {
		return fmt.Errorf("duplicate receiver readiness join")
	}
	m.active.Times["early_receivers_ready"] = now
	return nil
}

func (m *MigrationEpochs) JoinEarlyCopy(t MigrationToken, now float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.earlyRestart || !m.matches(t) || !m.currentSource(t) || !m.isolationHolds(t) {
		return fmt.Errorf("invalid early copy join")
	}
	s := m.active
	r, done := s.Times["early_restarted"]
	if s.Stage != "copy_complete" || !s.SourceRetired || !done || !validNativeTime(now) || now < r || now < s.Times["source_retired"] {
		return fmt.Errorf("copy or early restart incomplete")
	}
	return m.advance("early_copy_joined", now)
}

// StageOrder is shared by native evidence/replay validation. It returns a copy;
// observers cannot mutate the authoritative protocol transition order.
func (s MigrationSnapshot) StageOrder() []string {
	order := migrationOrder
	if s.EarlyRestart {
		order = earlyMigrationOrder
	}
	if s.PageSelective {
		order = selectiveMigrationOrder
	}
	return append([]string(nil), order...)
}
