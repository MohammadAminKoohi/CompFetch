package runner

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/cache/writearound"
	"github.com/sarchlab/akita/v3/mem/cache/writeback"
	"github.com/sarchlab/akita/v3/mem/cache/writethrough"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/addresstranslator"
	"github.com/sarchlab/akita/v3/mem/vm/mmu"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/timing/cp"
	"github.com/sarchlab/mgpusim/v3/timing/rob"
)

type pagePhysical interface{ PagePhysicalIdle(vm.MigrationToken) bool }
type pageCache interface {
	PageFenceBound(*vm.MigrationEpochs) bool
	MigrationSourceAbsent(vm.PID, uint64, uint64, bool) bool
}

// EnablePageSelective is explicit cold selection for the serial native R9
// two/four-GPU topology. Unknown components reject before epoch admission.
// No hardware or LIBRA policy setting is changed by this selection.
func (p *Platform) EnablePageSelective() error {
	m := p.MigrationEpochs
	if _, ok := p.Engine.(*sim.SerialEngine); !ok || m == nil || (len(p.GPUs) != 2 && len(p.GPUs) != 4) || m.Active() != nil || m.EarlyRestartEnabled() || m.PageSelectiveEnabled() {
		return fmt.Errorf("page-selective requires cold serial two/four-GPU native topology")
	}
	var ats []*addresstranslator.AddressTranslator
	var phys []pagePhysical
	var caches []struct {
		c       pageCache
		virtual bool
	}
	var instructions []*writethrough.Cache
	seen := map[*addresstranslator.AddressTranslator]bool{}
	for _, g := range p.GPUs {
		if g.PMC.LegacyUnvalidatedPulls {
			return fmt.Errorf("unsafe PMC compatibility")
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
					phys = append(phys, c)
				}
			case *rob.ReorderBuffer: // virtual-only; no physical producer bypasses its AT
			default:
				return fmt.Errorf("unsupported physical producer %T", c)
			}
		}
		for _, group := range [][]TraceableComponent{g.L1VTLBs, g.L1STLBs, g.L1ITLBs, g.L2TLBs} {
			for _, c := range group {
				q, ok := c.(*tlb.TLB)
				if !ok || !q.MigrationIsolationCold(m) {
					return fmt.Errorf("TLB not cold/native")
				}
			}
		}
		for i, group := range [][]TraceableComponent{g.L1VCaches, g.L1SCaches, g.L2Caches, g.L1ICaches} {
			for _, c := range group {
				q, ok := c.(pageCache)
				if !ok {
					return fmt.Errorf("cache has no page isolation %T", c)
				}
				caches = append(caches, struct {
					c       pageCache
					virtual bool
				}{q, i == 3})
				if i == 3 {
					ic, ok := c.(*writethrough.Cache)
					if !ok {
						return fmt.Errorf("unsupported virtual instruction cache")
					}
					instructions = append(instructions, ic)
				} else {
					v, ok := c.(pagePhysical)
					if !ok {
						return fmt.Errorf("cache has no physical parent inspection")
					}
					phys = append(phys, v)
				}
			}
		}
		for _, c := range g.MemControllers {
			q, ok := c.(pagePhysical)
			if !ok {
				return fmt.Errorf("memory has no page inspection %T", c)
			}
			phys = append(phys, q)
		}
		phys = append(phys, g.RDMAEngine)
		if _, ok := g.CommandProcessor.DMAEngine.Component().(*cp.DMAEngine); !ok {
			return fmt.Errorf("unsupported DMA")
		}
	}
	if len(ats) == 0 || len(caches) == 0 {
		return fmt.Errorf("missing native paths")
	}
	if !m.LifecycleEnabled() {
		if e := p.EnableMigrationLifecycle(); e != nil {
			return e
		}
	}
	for _, a := range ats {
		if e := a.BindMigrationFence(m); e != nil {
			return e
		}
	}
	for _, item := range caches {
		var e error
		switch c := item.c.(type) {
		case *writearound.Cache:
			e = c.BindPageMigration(m)
		case *writeback.Cache:
			e = c.BindPageMigration(m)
		case *writethrough.Cache:
			e = c.BindPageMigration(m, item.virtual)
		default:
			return fmt.Errorf("unsupported cache binding")
		}
		if e != nil {
			return e
		}
	}
	idle := func(k vm.MigrationToken) bool {
		for _, g := range p.GPUs {
			if !g.CommandProcessor.HostMemoryIdle() || !g.CommandProcessor.DMAEngine.Component().(*cp.DMAEngine).PhysicalEndpointIdle() {
				return false
			}
		}
		for _, q := range phys {
			if !q.PagePhysicalIdle(k) {
				return false
			}
		}
		for _, q := range instructions {
			if !q.PageVirtualIdle(k) {
				return false
			}
		}
		return true
	}
	protected := func(k vm.MigrationToken) bool {
		for _, a := range ats {
			if !a.MigrationFenceBound(m) || !a.PagePhysicalIdle(k) {
				return false
			}
		}
		for _, q := range caches {
			pid, base := vm.PID(0), k.SourcePA
			if q.virtual {
				pid, base = k.PID, k.VAddr
			}
			if !q.c.PageFenceBound(m) || !q.c.MigrationSourceAbsent(pid, base, k.PageBytes, q.virtual) {
				return false
			}
		}
		for _, q := range instructions {
			if !q.PageVirtualIdle(k) {
				return false
			}
		}
		for _, g := range p.GPUs {
			if !g.RDMAEngine.PagePhysicalIdle(k) {
				return false
			}
		}
		return true
	}
	clean := func(k vm.MigrationToken) bool {
		// Check only participating GPUs when scoped participants are present,
		// so disjoint concurrent pairs do not block on each other's CP state.
		var checkGPUs []*GPU
		if snap := m.ActiveForToken(k); snap != nil && len(snap.Participants) > 0 {
			for _, id := range snap.Participants {
				if id >= 1 && id <= uint64(len(p.GPUs)) {
					checkGPUs = append(checkGPUs, p.GPUs[id-1])
				}
			}
		} else {
			checkGPUs = p.GPUs
		}
		for _, g := range checkGPUs {
			if !g.CommandProcessor.PageControlsComplete(k) || !g.PMC.SourcePhysicalIdle() {
				return false
			}
		}
		return protected(k)
	}
	if e := m.EnablePageSelective(idle, clean, protected); e != nil {
		return e
	}
	for _, g := range p.GPUs {
		g.RDMAEngine.PageEpochs = m
		g.RDMAEngine.PageIdle = idle
	}
	mm := p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component().(*mmu.MMU)
	mm.AcceptHook(&pageWake{p.Engine, ats, instructions})
	return nil
}

type pageWake struct {
	engine       sim.Engine
	ats          []*addresstranslator.AddressTranslator
	instructions []*writethrough.Cache
}

func (h *pageWake) Func(c sim.HookCtx) {
	var s *vm.MigrationSnapshot
	if c.Pos == vm.HookMigrationEpoch {
		v := c.Item.(vm.MigrationSnapshot)
		s = &v
	}
	if c.Pos == vm.HookMigrationComplete {
		s = c.Item.(vm.MigrationObservation).Epoch
	}
	if s == nil || s.Stage != "complete" && s.Stage != "failed" {
		return
	}
	for _, a := range h.ats {
		a.WakeMigration(s.Token, h.engine.CurrentTime())
	}
	for _, a := range h.instructions {
		a.WakePageMigration(s.Token, h.engine.CurrentTime())
	}
}
