package resource

import (
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/insts"
	"github.com/sarchlab/mgpusim/v3/kernels"
	"testing"
)

type physicalTestCU struct{ id byte }

func (*physicalTestCU) DispatchingPort() sim.Port       { return nil }
func (*physicalTestCU) WfPoolSizes() []int              { return []int{4, 4, 4, 4} }
func (*physicalTestCU) VRegCounts() []int               { return []int{16384, 16384, 16384, 16384} }
func (*physicalTestCU) SRegCount() int                  { return 3200 }
func (*physicalTestCU) LDSBytes() int                   { return 65536 }
func (*physicalTestCU) ForegroundDispatchAllowed() bool { return false }
func TestPhysicalHelperUsesMaskAndActualAllocations(t *testing.T) {
	p := NewCUResourcePool()
	a, b := &physicalTestCU{id: 0}, &physicalTestCU{id: 1}
	p.RegisterCU(a)
	p.RegisterCU(b)
	wg := kernels.NewWorkGroup()
	wg.CodeObject = insts.NewHsaCo()
	wg.CodeObject.WIVgprCount = 8
	wg.CodeObject.WFSgprCount = 16
	wg.CodeObject.WGGroupSegmentByteSize = 1024
	wg.Wavefronts = []*kernels.Wavefront{kernels.NewWavefront()}
	wg.CUMask = 2
	if _, ok := p.GetCU(1).ReserveResourceForWG(wg); ok {
		t.Fatal("foreground took a reserved CU")
	}
	wg.Helper = true
	if _, ok := p.GetCU(0).ReserveResourceForWG(wg); ok {
		t.Fatal("helper ignored its CU mask")
	}
	r := p.GetCU(1).(*CUResourceImpl)
	if _, ok := r.ReserveResourceForWG(wg); !ok {
		t.Fatal("helper could not allocate real resources")
	}
	if len(r.reservedWGs) != 1 || r.wfPoolFreeCount[0] != 3 {
		t.Fatal("helper bypassed wave/resource accounting")
	}
	r.FreeResourcesForWG(wg)
	if r.wfPoolFreeCount[0] != 4 || len(r.reservedWGs) != 0 {
		t.Fatal("helper did not release physical resources")
	}
}
