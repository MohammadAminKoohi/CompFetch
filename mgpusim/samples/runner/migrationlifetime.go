package runner

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
)

// EnableMigrationLifecycle is cold setup for the supported global serial
// two/four-GPU migration path. Hardware capacities and timings are unchanged.
func (p *Platform) EnableMigrationLifecycle() error {
	if p.MigrationEpochs == nil || (len(p.GPUs) != 2 && len(p.GPUs) != 4) {
		return fmt.Errorf("lifecycle requires native two/four GPU epochs")
	}
	if !p.MigrationEpochs.PhysicalQuiescenceEnabled() {
		if e := p.EnablePhysicalQuiescence(); e != nil {
			return e
		}
	}
	for _, g := range p.GPUs {
		if g.PMC.LegacyUnvalidatedPulls {
			return fmt.Errorf("unsafe source compatibility mode")
		}
	}
	return p.MigrationEpochs.EnableLifecycle(func(t vm.MigrationToken) bool {
		var checkGPUs []*GPU
		if snap := p.MigrationEpochs.ActiveForToken(t); snap != nil && len(snap.Participants) > 0 {
			for _, id := range snap.Participants {
				if id >= 1 && id <= uint64(len(p.GPUs)) {
					checkGPUs = append(checkGPUs, p.GPUs[id-1])
				}
			}
		} else {
			checkGPUs = p.GPUs
		}
		for _, g := range checkGPUs {
			if !g.PMC.SourcePhysicalIdle() {
				return false
			}
		}
		return t.SourceGPU >= 1 && t.SourceGPU <= uint64(len(p.GPUs)) && p.GPUs[t.SourceGPU-1].PMC.SourceCopyServed(t)
	})
}
