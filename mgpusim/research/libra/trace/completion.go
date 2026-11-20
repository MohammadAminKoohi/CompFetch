package trace

import (
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/mgpusim/v3/timing/cu"
)

// CUAcceptsResponse is a read-only check at the pre-handler retrieval hook.
// It mirrors native ordered CU handlers: retrieval alone is not completion.
func CUAcceptsResponse(u *cu.ComputeUnit, path string, rsp mem.AccessRsp) bool {
	id := rsp.GetRspTo()
	switch path {
	case "instruction":
		return len(u.InFlightInstFetch) > 0 && u.InFlightInstFetch[0].Req.ID == id
	case "scalar":
		return len(u.InFlightScalarMemAccess) > 0 && u.InFlightScalarMemAccess[0].Req.ID == id
	case "vector":
		if len(u.InFlightVectorMemAccess) == 0 {
			return false
		}
		r := u.InFlightVectorMemAccess[0]
		return r.Read != nil && r.Read.ID == id || r.Write != nil && r.Write.ID == id
	}
	return false
}
