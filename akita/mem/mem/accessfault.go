package mem

import "github.com/sarchlab/akita/v3/sim"

// AccessFaultRsp is an explicit failed demand, not data or a successful write.
// Used only by the opt-in stationary translation service. No UVM/ISA recovery
// is implied; a native CU reports a simulation error instead of executing bad data.
type AccessFaultRsp struct {
	sim.MsgMeta
	RespondTo string
	Fault     string
}

func (r *AccessFaultRsp) Meta() *sim.MsgMeta { return &r.MsgMeta }
func (r *AccessFaultRsp) GetRspTo() string   { return r.RespondTo }
func NewAccessFaultRsp(now sim.VTimeInSec, src, dst sim.Port, to, fault string) *AccessFaultRsp {
	r := &AccessFaultRsp{RespondTo: to, Fault: fault}
	r.ID = sim.GetIDGenerator().Generate()
	r.Src = src
	r.Dst = dst
	r.SendTime = now
	r.TrafficBytes = accessRspByteOverhead + len(fault)
	return r
}
