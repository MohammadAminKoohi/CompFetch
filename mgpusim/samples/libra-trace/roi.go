package main

import (
	"fmt"

	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/protocol"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

// kernelROI is an optional measurement observer, separate from P3/shadow flags.
// It watches successful real sends/retrievals, never schedules work. The bound is
// a pilot safeguard, not a hardware queue or modeled timing parameter.
type kernelROI struct {
	p       *runner.Platform
	entries []kernelBoundary
	byID    map[string]int
	err     error
}
type kernelBoundary struct {
	RequestID        string   `json:"request_id"`
	GPU              int      `json:"gpu_id"`
	PID              uint32   `json:"process_id"`
	AdmissionNS      float64  `json:"driver_send_ns"`
	KernelCompleteNS *float64 `json:"gpu_completion_send_ns"`
	DriverCompleteNS *float64 `json:"driver_completion_retrieve_ns"`
}
type roiHook struct{ fn func(sim.HookCtx) }

func (h *roiHook) Func(c sim.HookCtx) { h.fn(c) }

func attachKernelROI(p *runner.Platform) *kernelROI {
	r := &kernelROI{p: p, byID: map[string]int{}}
	dest := map[sim.Port]int{}
	for i, g := range p.GPUs {
		dest[g.CommandProcessor.ToDriver] = i + 1
	}
	p.Driver.GetPortByName("GPU").AcceptHook(&roiHook{func(h sim.HookCtx) {
		if r.err != nil {
			return
		}
		if h.Pos == sim.HookPosPortMsgSend {
			if q, ok := h.Item.(*protocol.LaunchKernelReq); ok {
				gpu, known := dest[q.Dst]
				if !known || q.PID == 0 || q.ID == "" || len(r.entries) >= 1024 {
					r.err = fmt.Errorf("kernel ROI bound/identity")
					return
				}
				if _, old := r.byID[q.ID]; old {
					r.err = fmt.Errorf("duplicate kernel launch")
					return
				}
				r.byID[q.ID] = len(r.entries)
				r.entries = append(r.entries, kernelBoundary{RequestID: q.ID, GPU: gpu, PID: uint32(q.PID), AdmissionNS: float64(p.Engine.CurrentTime()) * 1e9})
			}
		}
		if h.Pos == sim.HookPosPortMsgRetrieve {
			if q, ok := h.Item.(*protocol.LaunchKernelRsp); ok {
				r.complete(q.RspTo, 0, true)
			}
		}
	}})
	for i, g := range p.GPUs {
		gpu := i + 1
		g.CommandProcessor.ToDriver.AcceptHook(&roiHook{func(h sim.HookCtx) {
			if h.Pos == sim.HookPosPortMsgSend {
				if q, ok := h.Item.(*protocol.LaunchKernelRsp); ok {
					r.complete(q.RspTo, gpu, false)
				}
			}
		}})
	}
	return r
}
func (r *kernelROI) complete(id string, gpu int, driver bool) {
	if r.err != nil {
		return
	}
	i, ok := r.byID[id]
	if !ok {
		r.err = fmt.Errorf("uncorrelated kernel completion")
		return
	}
	v := &r.entries[i]
	now := float64(r.p.Engine.CurrentTime()) * 1e9
	if now < v.AdmissionNS {
		r.err = fmt.Errorf("reversed kernel boundary")
		return
	}
	if driver {
		if v.DriverCompleteNS != nil || v.KernelCompleteNS == nil || now < *v.KernelCompleteNS {
			r.err = fmt.Errorf("invalid driver kernel completion order")
			return
		}
		v.DriverCompleteNS = &now
	} else {
		if v.KernelCompleteNS != nil || v.GPU != gpu {
			r.err = fmt.Errorf("duplicate/wrong-GPU kernel completion")
			return
		}
		v.KernelCompleteNS = &now
	}
}
func (r *kernelROI) finish() error {
	if r.err != nil {
		return r.err
	}
	if len(r.entries) == 0 {
		return fmt.Errorf("no kernel ROI observations")
	}
	for _, v := range r.entries {
		if v.KernelCompleteNS == nil || v.DriverCompleteNS == nil {
			return fmt.Errorf("pending kernel ROI")
		}
	}
	return nil
}
