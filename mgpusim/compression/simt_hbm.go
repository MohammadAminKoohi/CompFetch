package compression

import (
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/akita/v3/tracing"
)

// HBMStats counts requests admitted at DRAM controllers during a launch. Unlike
// CU traffic, this includes instruction/kernarg misses and cache writebacks in
// that interval. Deferred writebacks outside the interval are not attributed.
type HBMStats struct{ ReadRequests, WriteRequests, ReadBytes, WriteBytes uint64 }
type SIMTHBMObserver struct {
	Active string
	Phases map[string]HBMStats
}

func NewSIMTHBMObserver() *SIMTHBMObserver { return &SIMTHBMObserver{Phases: map[string]HBMStats{}} }
func (o *SIMTHBMObserver) Boundary(phase string, begin bool) {
	if begin {
		o.Active = phase
		o.Phases[phase] = HBMStats{}
	} else {
		o.Active = ""
	}
}
func (o *SIMTHBMObserver) Func(ctx sim.HookCtx) {
	if o.Active == "" || ctx.Pos != tracing.HookPosTaskStart {
		return
	}
	task := ctx.Item.(tracing.Task)
	if task.Kind != "req_in" {
		return
	}
	s := o.Phases[o.Active]
	switch req := task.Detail.(type) {
	case *mem.ReadReq:
		s.ReadRequests++
		s.ReadBytes += req.AccessByteSize
	case *mem.WriteReq:
		s.WriteRequests++
		s.WriteBytes += uint64(len(req.Data))
	}
	o.Phases[o.Active] = s
}
