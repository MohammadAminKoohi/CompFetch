package vm

import (
	"fmt"
	"math"
)

// CheckColdAllocation preflights a fresh native range before reserving frames.
// It grants no remap authority. The driver additionally excludes engine/command
// activity; initial placement must precede visibility and migration setup.
func CheckColdAllocation(table PageTable, pid PID, first, pages uint64) error {
	p, ok := table.(*pageTableImpl)
	if !ok {
		return fmt.Errorf("cold allocation requires the native page table")
	}
	p.Lock()
	defer p.Unlock()
	size := uint64(1) << p.log2PageSize
	if pid == 0 || first == 0 || first%size != 0 || pages == 0 || pages > (math.MaxUint64-first)/size || pages > math.MaxUint64-p.birthSerial {
		return fmt.Errorf("invalid or exhausted cold allocation range/lifetime")
	}
	if p.mutationGuard != nil || p.visibility != nil || p.migrations != nil {
		return fmt.Errorf("cold allocation must precede lifetime authority setup")
	}
	if t := p.tables[pid]; t != nil {
		for i := uint64(0); i < pages; i++ {
			if _, found := t.find(first + i*size); found {
				return fmt.Errorf("cold allocation overlaps a native mapping")
			}
		}
	}
	return nil
}
