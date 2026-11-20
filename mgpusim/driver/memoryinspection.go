package driver

import "github.com/sarchlab/akita/v3/mem/vm"

// MemoryInspection is a value-only observation of a mapping and driver migration
// bookkeeping. It does not expose mutable simulator objects.
type MemoryInspection struct {
	Page                                                        vm.Page
	Found                                                       bool
	MigrationActive                                             bool
	CopyActive                                                  bool
	QueuedCopies                                                int
	DrainACK, ShootdownACK, CopyACK, RestartACK, RDMARestartACK uint64
}

// InspectMemory supports opt-in validation. Call only while the engine is
// stopped, or from its serial event thread. It does not synchronize with a
// running parallel engine, change mappings, or schedule simulation work.
// No ordinary benchmark calls this method.
func (d *Driver) InspectMemory(ctx *Context, addr Ptr) MemoryInspection {
	page, found := d.pageTable.Find(ctx.pid, uint64(addr))
	return MemoryInspection{
		Page: page, Found: found,
		MigrationActive: d.isCurrentlyHandlingMigrationReq,
		CopyActive:      d.isCurrentlyMigratingOnePage,
		QueuedCopies:    len(d.migrationReqToSendToCP),
		DrainACK:        d.numRDMADrainACK, ShootdownACK: d.numShootDownACK,
		CopyACK: d.numPagesMigratingACK, RestartACK: d.numRestartACK,
		RDMARestartACK: d.numRDMARestartACK,
	}
}
