package runner

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/mmu"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/timing/cu"
)

// EnableConcurrentMigrationEpochs is a cold-setup helper that enables up to
// cfg.MaxConcurrent (1 or 2) strictly disjoint concurrent migration epochs.
func (p *Platform) EnableConcurrentMigrationEpochs(cfg vm.MigrationConfig) error {
	if cfg.MaxConcurrent < 1 || cfg.MaxConcurrent > 2 {
		return fmt.Errorf("concurrent epoch limit %d must be 1 or 2", cfg.MaxConcurrent)
	}
	if err := p.EnableMigrationEpochs(cfg); err != nil {
		return err
	}
	return nil
}

// EnableMigrationEpochs is independent, default-OFF cold setup. When combined,
// enable/register stationary visibility first; unified pages then use the demand
// migration path explicitly, not a fabricated stationary visibility grant.
func (p *Platform) EnableMigrationEpochs(cfg vm.MigrationConfig) error {
	if _, ok := p.Engine.(*sim.SerialEngine); !ok {
		return fmt.Errorf("epochs require serial engine")
	}
	if p.MigrationEpochs != nil || cfg.GPUs != len(p.GPUs) || p.Driver.Log2PageSize != 12 {
		return fmt.Errorf("migration platform/config mismatch")
	}
	var list []*tlb.TLB
	for _, g := range p.GPUs {
		for _, group := range [][]TraceableComponent{g.L1VTLBs, g.L1STLBs, g.L1ITLBs, g.L2TLBs} {
			for _, c := range group {
				t := c.(*tlb.TLB)
				if !t.CanEnableEpochs() {
					return fmt.Errorf("migration translation hierarchy not cold")
				}
				list = append(list, t)
			}
		}
	}
	m := p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component().(*mmu.MMU)
	if e := m.EnableMigrationEpochs(cfg); e != nil {
		return e
	}
	if e := p.Driver.EnableMigrationEpochs(m.Epochs); e != nil {
		return e
	}
	p.MigrationEpochs = m.Epochs
	for _, t := range list {
		t.Epochs = m.Epochs
	}
	for _, g := range p.GPUs {
		g.CommandProcessor.MigrationEpochs = m.Epochs
		g.PMC.Epochs = m.Epochs
	}
	p.Driver.SetMemoryFailureCheck(func() error {
		if m.EpochError != nil {
			return m.EpochError
		}
		for _, g := range p.GPUs {
			for _, c := range g.CUs {
				u := c.(*cu.ComputeUnit)
				if f := u.MemoryFault; f != nil {
					return fmt.Errorf("GPU demand failed: component=%s request=%s fault=%s (no ISA recovery)", u.Name(), f.RespondTo, f.Fault)
				}
			}
		}
		return nil
	})
	return nil
}
