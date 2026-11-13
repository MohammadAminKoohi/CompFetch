package runner

import (
	"fmt"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/timing/cp"
	"github.com/sarchlab/mgpusim/v3/timing/rob"
)

// EnablePhysicalQuiescence is default-OFF cold setup for the serial global
// migration protocol. Only existing physical queues are inspected. CPU host
// command admission closes while the native epoch is active.
func (p *Platform) EnablePhysicalQuiescence() error {
	if _, ok := p.Engine.(*sim.SerialEngine); !ok || p.MigrationEpochs == nil {
		return fmt.Errorf("physical quiescence requires serial native epochs")
	}
	idle, e := p.physicalIdleCheck()
	if e != nil {
		return e
	}
	if e := p.MigrationEpochs.EnablePhysicalQuiescence(idle); e != nil {
		return e
	}
	for _, g := range p.GPUs {
		g.RDMAEngine.PhysicalIdle = idle
	}
	return nil
}

// physicalIdleCheck reuses the transport-inclusive native lifetime query.
func (p *Platform) physicalIdleCheck() (func() bool, error) {
	var checks []func() bool
	bind := func(c interface{}) error {
		q, ok := c.(interface{ PhysicalIdle() bool })
		if !ok {
			return fmt.Errorf("no physical queue inspection for %T", c)
		}
		checks = append(checks, q.PhysicalIdle)
		return nil
	}
	for _, g := range p.GPUs {
		for _, group := range [][]TraceableComponent{g.L1VCaches, g.L1SCaches, g.L1ICaches, g.L2Caches, g.MemControllers} {
			for _, c := range group {
				if e := bind(c); e != nil {
					return nil, e
				}
			}
		}
		for _, port := range g.CommandProcessor.AddressTranslators {
			if q, ok := port.Component().(interface{ PhysicalIdle() bool }); ok {
				checks = append(checks, q.PhysicalIdle)
			}
			if _, ok := port.Component().(interface{ PhysicalIdle() bool }); !ok {
				if _, virtual := port.Component().(*rob.ReorderBuffer); !virtual {
					return nil, fmt.Errorf("unsupported producer %T", port.Component())
				}
			}
			// ROB holds virtual requests only; its existing shadow/discard path is unchanged.
		}
		dma, ok := g.CommandProcessor.DMAEngine.Component().(*cp.DMAEngine)
		if !ok {
			return nil, fmt.Errorf("unsupported DMA")
		}
		checks = append(checks, g.CommandProcessor.HostMemoryIdle, dma.PhysicalIdle, g.RDMAEngine.PhysicalRequestsIdle)
	}
	idle := func() bool {
		for _, f := range checks {
			if !f() {
				return false
			}
		}
		return true
	}
	return idle, nil
}
