package cu

import (
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
)

func (cu *ComputeUnit) failDemand(now sim.VTimeInSec, rsp *mem.AccessFaultRsp) {
	if cu.MemoryFault != nil {
		return
	}
	cu.MemoryFault = rsp
	for i, r := range cu.InFlightVectorMemAccess {
		id := ""
		if r.Read != nil {
			id = r.Read.ID
		}
		if r.Write != nil {
			id = r.Write.ID
		}
		if id == rsp.RespondTo {
			cu.InFlightVectorMemAccess = append(cu.InFlightVectorMemAccess[:i], cu.InFlightVectorMemAccess[i+1:]...)
			break
		}
	}
	for i, r := range cu.InFlightScalarMemAccess {
		if r.Req.ID == rsp.RespondTo {
			cu.InFlightScalarMemAccess = append(cu.InFlightScalarMemAccess[:i], cu.InFlightScalarMemAccess[i+1:]...)
			break
		}
	}
	for i, r := range cu.InFlightInstFetch {
		if r.Req.ID == rsp.RespondTo {
			cu.InFlightInstFetch = append(cu.InFlightInstFetch[:i], cu.InFlightInstFetch[i+1:]...)
			break
		}
	}
	// SerialEngine discards Handler errors. The platform and real-driver checked
	// execution boundary report this terminal failure; no ISA recovery exists.
}
