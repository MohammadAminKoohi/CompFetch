package pagemigrationcontroller

import (
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

// Source correlation is bounded to the current copy's 64 chunks. Completed
// entries prevent duplicate admission; they are replaced only by a new epoch.
type sourcePull struct {
	token                     vm.MigrationToken
	address                   uint64
	requester, memory         sim.Port
	sent, readDone, responded bool
	compressed                bool
}

func (e *PageMigrationController) admitSourcePull(r *DataPullReq) bool {
	if r.Migration == nil {
		return false
	}
	a := e.Epochs.ActiveForToken(*r.Migration)
	if a == nil || a.Stage != "copy_started" || a.Pending == nil || *r.Migration != a.Token || r.ID == "" || r.Dst != e.remotePort || e.RemotePMCAddressTable == nil {
		return false
	}
	t := a.Token
	page, b, ok := e.Epochs.Lookup(t.PID, t.VAddr)
	if !ok || b.Allocation != t.Allocation || b.Version != t.Mapping || page.PAddr != t.SourcePA || page.DeviceID != t.SourceGPU || e.RemotePMCAddressTable.Find(t.SourcePA) != e.remotePort || e.RemotePMCAddressTable.Find(a.Pending.PAddr) != r.Src {
		return false
	}
	if r.DataTransferSize != e.onDemandPagingDataTransferSize {
		return false
	}
	validAddr := false
	if t.IsBatch() && len(a.BatchSources) > 0 {
		for _, sp := range a.BatchSources {
			if r.ToReadFromPhyAddress >= sp.PAddr && r.ToReadFromPhyAddress-sp.PAddr < 4096 && (r.ToReadFromPhyAddress-sp.PAddr)%e.onDemandPagingDataTransferSize == 0 {
				validAddr = true
				break
			}
		}
	} else if r.ToReadFromPhyAddress >= t.SourcePA {
		off := r.ToReadFromPhyAddress - t.SourcePA
		validAddr = off < t.PageBytes && off%e.onDemandPagingDataTransferSize == 0 && r.DataTransferSize <= t.PageBytes-off
	}
	if !validAddr {
		return false
	}
	if e.sourceToken == nil || *e.sourceToken != t {
		for _, p := range e.sourcePulls {
			if !p.responded {
				return false
			}
		}
		e.sourcePulls = map[string]*sourcePull{}
		token := t
		e.sourceToken = &token
	}
	for id, p := range e.sourcePulls {
		if id == r.ID || p.address == r.ToReadFromPhyAddress {
			return false
		}
	}
	e.sourcePulls[r.ID] = &sourcePull{token: t, address: r.ToReadFromPhyAddress, requester: r.Src, memory: e.MemCtrlFinder.Find(r.ToReadFromPhyAddress), compressed: r.Compressed}
	return true
}

// SourcePhysicalIdle includes admitted pulls until their real memory response
// has been returned. Queued stale pulls cannot create a physical descendant.
func (e *PageMigrationController) SourcePhysicalIdle() bool {
	linkIdle := sim.DirectPortIdle(e.localMemPort)
	if e.Epochs != nil && (e.Epochs.EarlyRestartEnabled() || e.Epochs.PageSelectiveEnabled()) {
		linkIdle = sim.DirectPortTrafficIdle(e.localMemPort)
	}
	if e.LegacyUnvalidatedPulls || len(e.currentPullReqFromAnotherPMC) != 0 || len(e.toSendLocalMemPort) != 0 || len(e.dataReadyRspFromMemCtrl) != 0 || len(e.toRspToAnotherPMC) != 0 || len(e.writeReqLocalMemPort) != 0 || e.receivedWriteDoneFromMemCtrl != nil || !linkIdle {
		return false
	}
	for _, p := range e.sourcePulls {
		if !p.responded {
			return false
		}
	}
	return true
}

// SourceCopyServed is the exact current source's full set of real read/response
// descendants. Destination byte credit alone cannot satisfy this predicate.
func (e *PageMigrationController) SourceCopyServed(t vm.MigrationToken) bool {
	if e.sourceToken == nil || *e.sourceToken != t || uint64(len(e.sourcePulls)) != t.PageBytes/e.onDemandPagingDataTransferSize {
		return false
	}
	for _, p := range e.sourcePulls {
		if p.token != t || !p.sent || !p.readDone || !p.responded {
			return false
		}
	}
	return e.SourcePhysicalIdle()
}
