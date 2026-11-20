package runner

import (
	"fmt"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/timing/cu"
)

// EnableDMAOrdering binds the existing driver to actual native queues. Global
// ordinary cache reset remains global; this is not selective coherence.
func (p *Platform) EnableDMAOrdering() error {
	if _, ok := p.Engine.(*sim.SerialEngine); !ok || p.Engine.CurrentTime() != 0 {
		return fmt.Errorf("DMA ordering requires cold serial setup")
	}
	physical, e := p.physicalIdleCheck(true)
	if e != nil {
		return e
	}
	var refs []func() bool
	for _, g := range p.GPUs {
		for _, u := range g.CUs {
			refs = append(refs, u.(*cu.ComputeUnit).DMAProducerIdle)
		}
		for _, port := range g.CommandProcessor.AddressTranslators {
			q, ok := port.Component().(interface{ ReferencesIdle() bool })
			if !ok {
				return fmt.Errorf("no DMA reference proof for %T", port.Component())
			}
			refs = append(refs, q.ReferencesIdle)
		}
		for _, group := range [][]TraceableComponent{g.L1VTLBs, g.L1STLBs, g.L1ITLBs, g.L2TLBs} {
			for _, c := range group {
				q, ok := c.(interface{ ReferencesIdle() bool })
				if !ok {
					return fmt.Errorf("unsupported DMA translation path")
				}
				refs = append(refs, q.ReferencesIdle)
			}
		}
	}
	ready := func() bool {
		for _, f := range refs {
			if !f() {
				return false
			}
		}
		return physical()
	}
	if !physical() {
		return fmt.Errorf("DMA physical queues not cold")
	}
	for i, f := range refs {
		if !f() {
			return fmt.Errorf("DMA reference %d not cold", i)
		}
	}
	if e := p.Driver.EnableDMAOrdering(ready); e != nil {
		return e
	}
	activity := func(h sim.HookCtx) {
		if h.Pos == sim.HookPosPortMsgSend || h.Pos == sim.HookPosPortMsgRecvd {
			if _, ok := h.Item.(mem.AccessReq); ok {
				p.Driver.NoteCacheActivity()
			}
		}
	}
	for _, g := range p.GPUs {
		for _, u := range g.CUs {
			c := u.(*cu.ComputeUnit)
			for _, port := range []sim.Port{c.ToVectorMem, c.ToScalarMem, c.ToInstMem} {
				port.AcceptHook(&dmaHook{activity})
			}
		}
		for _, group := range [][]TraceableComponent{g.L1VCaches, g.L1SCaches, g.L1ICaches, g.L2Caches} {
			for _, c := range group {
				c.(sim.PortOwner).GetPortByName("Top").AcceptHook(&dmaHook{activity})
			}
		}
	}
	p.Engine.AcceptHook(&dmaHook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosAfterEvent {
			p.Driver.WakeDMAIfReady()
		}
	}})
	return nil
}

type dmaHook struct{ f func(sim.HookCtx) }

func (h *dmaHook) Func(c sim.HookCtx) { h.f(c) }
