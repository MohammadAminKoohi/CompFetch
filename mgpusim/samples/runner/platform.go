package runner

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/mmu"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/akita/v3/tracing"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/timing/compression/physical"
	"github.com/sarchlab/mgpusim/v3/timing/cp"
	"github.com/sarchlab/mgpusim/v3/timing/cu"
	"github.com/sarchlab/mgpusim/v3/timing/pagemigrationcontroller"
	"github.com/sarchlab/mgpusim/v3/timing/rdma"
)

// TraceableComponent is a component that can accept traces
type TraceableComponent interface {
	//sim.Component
	tracing.NamedHookable
}

// A Platform is a collection of the hardware under simulation.
type Platform struct {
	MigrationEpochs  *vm.MigrationEpochs
	Engine           sim.Engine
	Driver           *driver.Driver
	GPUs             []*GPU
	DemandVisibility *vm.DemandVisibility
}

// EnableDemandVisibility is opt-in, serial, quiescent setup on a cold translation
// hierarchy. Register each supported page explicitly before CU admission.
func (p *Platform) EnableDemandVisibility(cfg vm.DemandVisibilityConfig) error {
	if _, ok := p.Engine.(*sim.SerialEngine); !ok {
		return fmt.Errorf("visibility requires serial engine")
	}
	if p.DemandVisibility != nil || cfg.GPUs != len(p.GPUs) || p.Driver.Log2PageSize != 12 {
		return fmt.Errorf("visibility platform/config mismatch")
	}
	var tlbs []*tlb.TLB
	for _, g := range p.GPUs {
		for _, group := range [][]TraceableComponent{g.L1VTLBs, g.L1STLBs, g.L1ITLBs, g.L2TLBs} {
			for _, c := range group {
				t := c.(*tlb.TLB)
				if !t.CanEnableVisibility() {
					return fmt.Errorf("translation hierarchy is not cold")
				}
				tlbs = append(tlbs, t)
			}
		}
	}
	m := p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component().(*mmu.MMU)
	if err := m.EnableDemandVisibility(cfg); err != nil {
		return err
	}
	p.DemandVisibility = m.Visibility
	p.Driver.SetMemoryFailureCheck(func() error {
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
	for _, t := range tlbs {
		t.Visibility = m.Visibility
	}
	for _, g := range p.GPUs {
		for _, c := range g.CUs {
			u := c.(*cu.ComputeUnit)
			for _, port := range []sim.Port{u.ToVectorMem, u.ToScalarMem, u.ToInstMem} {
				port.AcceptHook(&visibilityAdmissionHook{p.DemandVisibility})
			}
		}
	}
	return nil
}

// EnablePMCCompression enables CompFetch compression on all PMC components on the platform.
func (p *Platform) EnablePMCCompression(codec string) {
	p.EnablePMCCompressionWithConfig(codec, 15, 15, 0, false)
}

// EnablePMCCompressionWithConfig enables CompFetch compression with explicit
// hardware codec latency (ns), sustained throughput (GB/s), and fallback delay charging.
func (p *Platform) EnablePMCCompressionWithConfig(codec string, compLatNS, decompLatNS, throughputGBps float64, chargeFallback bool) {
	for _, g := range p.GPUs {
		if g.PMC != nil {
			g.PMC.CompressionEnabled = true
			if codec != "" {
				g.PMC.CompressionCodec = codec
			} else {
				g.PMC.CompressionCodec = "adaptive"
			}
			g.PMC.CompressionLatency = sim.VTimeInSec(compLatNS * 1e-9)
			g.PMC.DecompressionLatency = sim.VTimeInSec(decompLatNS * 1e-9)
			g.PMC.CompressionThroughputGBps = throughputGBps
			g.PMC.DecompressionThroughputGBps = throughputGBps
			g.PMC.ChargeFallbackLatency = chargeFallback
		}
	}
}

// ConfigurePMCAdvanced configures transfer block granularity (64..4096 B),
// flit-aware bypass gate, and congestion-aware admission policy on all PMCs.
func (p *Platform) ConfigurePMCAdvanced(transferBlockBytes uint64, flitAwareGate bool, admissionPolicy string, congestionMinPages int) {
	for _, g := range p.GPUs {
		if g.PMC != nil {
			if transferBlockBytes > 0 {
				g.PMC.SetTransferBlockBytes(transferBlockBytes)
			}
			g.PMC.FlitAwareGate = flitAwareGate
			g.PMC.AdmissionPolicy = admissionPolicy
			if congestionMinPages > 0 {
				g.PMC.CongestionMinPages = congestionMinPages
			}
		}
	}
}

// ConfigurePMCPTEHintFeedback wires closed-loop 2-bit PTE compressibility hint
// lookup and causal observation callbacks into all GPU PMCs.
func (p *Platform) ConfigurePMCPTEHintFeedback(
	enabled bool,
	lookup func(pid vm.PID, vaddr uint64) uint8,
	onObserve func(pid vm.PID, vaddr uint64, hint uint8, rawFlits, compFlits uint64),
) {
	for _, g := range p.GPUs {
		if g.PMC != nil {
			g.PMC.PTEHintFeedbackEnabled = enabled
			g.PMC.LookupPTEHint = lookup
			g.PMC.OnPageCompressibility = onObserve
		}
	}
}

// ConfigurePMCPageBytesCallback registers a callback invoked by destination PMCs
// with the actual lossless compressed byte count of each migrated page.
func (p *Platform) ConfigurePMCPageBytesCallback(
	onPageBytes func(pid vm.PID, vaddr uint64, compBytes int, compressed bool),
) {
	for _, g := range p.GPUs {
		if g.PMC != nil {
			g.PMC.OnPageMigrationBytes = onPageBytes
		}
	}
}

// RunChecked is the manual serial execution boundary for enabled visibility.
// Driver.Run uses the identical bound check after its real Engine.Run call.
func (p *Platform) RunChecked() error {
	if e := p.Engine.Run(); e != nil {
		return e
	}
	return p.Driver.CheckMemoryFailures()
}

type visibilityAdmissionHook struct{ v *vm.DemandVisibility }

func (h *visibilityAdmissionHook) Func(ctx sim.HookCtx) {
	if ctx.Pos == sim.HookPosPortMsgSend {
		if r, ok := ctx.Item.(mem.AccessReq); ok {
			h.v.SealProcess(r.GetPID())
		}
	}
}

// A GPU is a collection of GPU internal Components
type GPU struct {
	Domain           *sim.Domain
	CommandProcessor *cp.CommandProcessor
	RDMAEngine       *rdma.Comp
	PMC              *pagemigrationcontroller.PageMigrationController
	PhysicalDMA      *physical.Controller
	CUs              []TraceableComponent
	SIMDs            []TraceableComponent
	L1VCaches        []TraceableComponent
	L1SCaches        []TraceableComponent
	L1ICaches        []TraceableComponent
	L2Caches         []TraceableComponent
	L1VTLBs          []TraceableComponent
	L1STLBs          []TraceableComponent
	L1ITLBs          []TraceableComponent
	L2TLBs           []TraceableComponent
	MemControllers   []TraceableComponent
}
