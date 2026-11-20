package runner

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/cache/writearound"
	"github.com/sarchlab/akita/v3/mem/cache/writethrough"
	"github.com/sarchlab/akita/v3/sim"
)

// EnableRemoteUncacheable selects no requesting-GPU retention of remote data.
// Owner L2 service and instruction caching are unchanged. The paper does not
// specify those policies; this explicit profile is not a paper-equivalence claim.
// Preflight all components before changing any, including with warm rejection.
func (p *Platform) EnableRemoteUncacheable() error {
	if _, ok := p.Engine.(*sim.SerialEngine); !ok || p.Engine.CurrentTime() != 0 || (len(p.GPUs) != 2 && len(p.GPUs) != 4) {
		return fmt.Errorf("remote data profile requires supported serial two/four GPUs")
	}
	if p.MigrationEpochs != nil && p.MigrationEpochs.Active() != nil {
		return fmt.Errorf("active migration")
	}
	for _, g := range p.GPUs {
		for _, c := range g.L1VCaches {
			if !c.(*writearound.Cache).CanSetUncacheableModule(g.RDMAEngine.ToL1) {
				return fmt.Errorf("physical vector cache is not cold")
			}
		}
		for _, c := range g.L1SCaches {
			if !c.(*writethrough.Cache).CanSetUncacheableModule(g.RDMAEngine.ToL1) {
				return fmt.Errorf("physical scalar cache is not cold")
			}
		}
	}
	for _, g := range p.GPUs {
		for _, c := range g.L1VCaches {
			if e := c.(*writearound.Cache).SetUncacheableModule(g.RDMAEngine.ToL1); e != nil {
				return e
			}
		}
		for _, c := range g.L1SCaches {
			if e := c.(*writethrough.Cache).SetUncacheableModule(g.RDMAEngine.ToL1); e != nil {
				return e
			}
		}
	}
	return nil
}
