package pagemigrationcontroller

import (
	"github.com/sarchlab/akita/v3/sim"
)

type epochWrite struct {
	bytes  uint64
	source sim.Port
	sent   bool
}

func (e *PageMigrationController) validEpochCopy() bool {
	r := e.currentMigrationRequest
	if r == nil || r.Migration == nil {
		return false
	}
	a := e.Epochs.ActiveForToken(*r.Migration)
	if a == nil || a.Token != *r.Migration || a.Stage != "copy_started" || a.Pending == nil {
		return false
	}
	if r.PageCount > 1 || len(r.SourcePAddrs) > 0 {
		_, _, perPageSize, totalBytes, errMsg := e.resolveBurstPages(r)
		if errMsg != "" || totalBytes != a.Token.PageBytes || perPageSize%e.onDemandPagingDataTransferSize != 0 {
			return false
		}
		return r.ToReadFromPhysicalAddress == a.Token.SourcePA && r.ToWriteToPhysicalAddress == a.Pending.PAddr
	}
	return r.ToReadFromPhysicalAddress == a.Token.SourcePA && r.ToWriteToPhysicalAddress == a.Pending.PAddr && r.PageSize == a.Token.PageBytes && r.PageSize%e.onDemandPagingDataTransferSize == 0
}
func (e *PageMigrationController) rejectEpochCopy(now sim.VTimeInSec) {
	r := e.currentMigrationRequest
	ack := PageMigrationRspFromPMCBuilder{}.WithSendTime(now).WithSrc(e.ctrlPort).WithDst(r.Src).Build()
	ack.Migration = r.Migration
	ack.RespondTo = r.ID
	ack.Failure = "invalid or stale epoch copy"
	e.RejectedEpochPackets++
	e.toSendToCtrlPort = ack
	e.currentMigrationRequest = nil
}

// InspectEpochCopy is bounded read-only controller accounting for diagnostics.
func (e *PageMigrationController) InspectEpochCopy() (pendingPulls, pendingWrites int, bytes, rejected uint64) {
	return len(e.reqIDToWriteAddressMap), len(e.epochWrites), e.epochBytes, e.RejectedEpochPackets
}
