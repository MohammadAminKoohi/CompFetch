package vm

import "fmt"

// EnablePageSelective selects one native protocol before its first operation.
// The inspectors read existing physical parents/queues and page-local state;
// they do not create completion credit or replace native participant joins.
func (m *MigrationEpochs) EnablePageSelective(idle, clean, protected func(MigrationToken) bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.earlyRestart || m.pageSelective || m.serial != 0 || m.active != nil || m.physicalIdle == nil || m.sourceIdle == nil || idle == nil || clean == nil || protected == nil {
		return fmt.Errorf("selective migration requires cold native lifecycle and page inspectors")
	}
	m.pageSelective, m.pageIdle, m.cleanCut, m.isolated = true, idle, clean, protected
	return nil
}
func (m *MigrationEpochs) PageSelectiveEnabled() bool { return m.pageSelective }
func (m *MigrationEpochs) cutTrafficIdle(k MigrationToken) bool {
	if m.pageSelective {
		return m.pageIdle != nil && m.pageIdle(k)
	}
	return m.physicalIdle != nil && m.physicalIdle()
}

// PageTrafficIdle is a query, not a retirement certificate. Dirty residents must
// still be written back and acknowledged by the page cache-control join.
func (m *MigrationEpochs) PageTrafficIdle(k MigrationToken) bool {
	return m.pageSelective && m.pageIdle != nil && m.pageIdle(k)
}

var selectiveMigrationOrder = []string{"admitted", "reserved", "drained", "invalidated", "isolated", "copy_started", "copy_complete", "committed", "complete"}

// The supported native allocator never aliases authoritative frames. Reject a
// foreign/aliased mapping before closing grants, rather than fencing just one VA
// while another VA could still produce ordinary requests to its physical page.
func (m *MigrationEpochs) uniqueSource(k MigrationToken) bool {
	return m.uniqueSources(k, nil)
}

func (m *MigrationEpochs) uniqueSources(k MigrationToken, sources []Page) bool {
	m.pt.Lock()
	defer m.pt.Unlock()
	for pid, table := range m.pt.tables {
		table.Lock()
		for item := table.entries.Front(); item != nil; item = item.Next() {
			p := item.Value.(Page)
			if !p.Valid {
				continue
			}
			if len(sources) == 0 {
				if k.OverlapsSource(p.PAddr, p.PageSize) && (pid != k.PID || !k.ContainsVAddr(p.VAddr)) {
					table.Unlock()
					return false
				}
				continue
			}
			for _, src := range sources {
				if (p.PAddr >= src.PAddr && p.PAddr-src.PAddr < src.PageSize || p.PAddr < src.PAddr && src.PAddr-p.PAddr < p.PageSize) &&
					(pid != k.PID || !k.ContainsVAddr(p.VAddr)) {
					table.Unlock()
					return false
				}
			}
		}
		table.Unlock()
	}
	return true
}
