package runner

import (
	"fmt"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/addresstranslator"
	"github.com/sarchlab/akita/v3/mem/vm/mmu"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/timing/cu"
	"github.com/sarchlab/mgpusim/v3/timing/rob"
)

type cutCache interface {
	MigrationCleanCut() bool
	MigrationSourceAbsent(vm.PID, uint64, uint64, bool) bool
}

// EnableEarlyRestart is explicit cold selection of the supported global-cut
// protocol. It changes no hardware or policy. All required paths are inspected
// before the authority can admit an early-restart epoch; unsupported paths fail.
func (p *Platform) EnableEarlyRestart() error {
	if _, ok := p.Engine.(*sim.SerialEngine); !ok || p.MigrationEpochs == nil || (len(p.GPUs) != 2 && len(p.GPUs) != 4) || p.MigrationEpochs.EarlyRestartEnabled() {
		return fmt.Errorf("early restart requires cold serial two/four GPU native epochs")
	}
	m := p.MigrationEpochs
	var ats []*addresstranslator.AddressTranslator
	var robs []*rob.ReorderBuffer
	var units []*cu.ComputeUnit
	var tlbs []*tlb.TLB
	var caches []struct {
		c       cutCache
		virtual bool
	}
	seen := map[*addresstranslator.AddressTranslator]bool{}
	for _, g := range p.GPUs {
		if g.PMC.LegacyUnvalidatedPulls {
			return fmt.Errorf("unsafe PMC compatibility mode")
		}
		for _, port := range g.CommandProcessor.AddressTranslators {
			switch c := port.Component().(type) {
			case *addresstranslator.AddressTranslator:
				if !seen[c] {
					if !c.CanBindMigrationFence(m) {
						return fmt.Errorf("AT not cold: %s", c.Name())
					}
					seen[c] = true
					ats = append(ats, c)
				}
			case *rob.ReorderBuffer:
				robs = append(robs, c)
			default:
				return fmt.Errorf("unknown physical producer %T", c)
			}
		}
		for _, c := range g.CUs {
			u, ok := c.(*cu.ComputeUnit)
			if !ok {
				return fmt.Errorf("unknown CU")
			}
			units = append(units, u)
		}
		for _, group := range [][]TraceableComponent{g.L1VTLBs, g.L1STLBs, g.L1ITLBs, g.L2TLBs} {
			for _, c := range group {
				t, ok := c.(*tlb.TLB)
				if !ok || !t.MigrationIsolationCold(m) {
					return fmt.Errorf("translation hierarchy not cold")
				}
				tlbs = append(tlbs, t)
			}
		}
		for index, group := range [][]TraceableComponent{g.L1VCaches, g.L1SCaches, g.L2Caches, g.L1ICaches} {
			for _, c := range group {
				q, ok := c.(cutCache)
				if !ok {
					return fmt.Errorf("no cache isolation inspector for %T", c)
				}
				caches = append(caches, struct {
					c       cutCache
					virtual bool
				}{q, index == 3})
			}
		}
	}
	if len(ats) == 0 || len(units) == 0 || len(caches) == 0 {
		return fmt.Errorf("missing native paths")
	}
	if !m.LifecycleEnabled() {
		if err := p.EnableMigrationLifecycle(); err != nil {
			return err
		}
	}
	clean := func(k vm.MigrationToken) bool {
		for _, g := range p.GPUs {
			if !g.CommandProcessor.MigrationProducerClosed(k) || !g.PMC.SourcePhysicalIdle() {
				return false
			}
		}
		for _, u := range units {
			if !u.MigrationProducerClosed() {
				return false
			}
		}
		for _, r := range robs {
			if !r.MigrationProducerClosed() {
				return false
			}
		}
		for _, a := range ats {
			if !a.MigrationProducerClosed(m) {
				return false
			}
		}
		for _, t := range tlbs {
			if !t.MigrationInvalidated() {
				return false
			}
		}
		for _, c := range caches {
			if !c.c.MigrationCleanCut() {
				return false
			}
		}
		return true
	}
	protected := func(k vm.MigrationToken) bool {
		for _, a := range ats {
			if !a.MigrationSourceAbsent(m, k) {
				return false
			}
		}
		for _, c := range caches {
			pid, base := vm.PID(0), k.SourcePA
			if c.virtual {
				pid, base = k.PID, k.VAddr
			}
			if !c.c.MigrationSourceAbsent(pid, base, k.PageBytes, c.virtual) {
				return false
			}
		}
		return true
	}
	if err := m.EnableEarlyRestart(clean, protected); err != nil {
		return err
	}
	for _, a := range ats {
		if err := a.BindMigrationFence(m); err != nil {
			return err
		}
	}
	mm := p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component().(*mmu.MMU)
	mm.AcceptHook(&earlyRestartWake{p.Engine, ats})
	return nil
}

type earlyRestartWake struct {
	engine sim.Engine
	ats    []*addresstranslator.AddressTranslator
}

func (h *earlyRestartWake) Func(c sim.HookCtx) {
	var s *vm.MigrationSnapshot
	if c.Pos == vm.HookMigrationEpoch {
		v := c.Item.(vm.MigrationSnapshot)
		s = &v
	}
	if c.Pos == vm.HookMigrationComplete {
		s = c.Item.(vm.MigrationObservation).Epoch
	}
	if s == nil || (s.Stage != "complete" && s.Stage != "failed") {
		return
	}
	for _, a := range h.ats {
		a.WakeMigration(s.Token, h.engine.CurrentTime())
	}
}
