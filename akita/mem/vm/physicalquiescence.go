package vm

import "fmt"

// EnablePhysicalQuiescence enables the bounded global producer-closure/drain
// protocol. The callback reads existing component queues; no requests are erased.
// Setup must precede any migration on the serial platform.
func (m *MigrationEpochs) EnablePhysicalQuiescence(idle func() bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if idle == nil || m.physicalIdle != nil || m.serial != 0 || m.active != nil {
		return fmt.Errorf("physical quiescence requires cold authority")
	}
	m.physicalIdle = idle
	return nil
}
func (m *MigrationEpochs) PhysicalQuiescenceEnabled() bool { return m.physicalIdle != nil }
func (m *MigrationEpochs) PhysicalTrafficIdle() bool {
	return m.physicalIdle != nil && m.physicalIdle()
}
