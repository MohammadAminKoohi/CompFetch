package libra

import (
	"fmt"
	"testing"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/timing/cu"
)

func TestP10GNativeEarlyRestartMovement(t *testing.T) {
	for _, dirty := range []bool{false, true} {
		t.Run(fmt.Sprintf("dirty=%v", dirty), func(t *testing.T) { p9jMoves(t, dirty, false, true, true, true) })
	}
}

func TestP10GNativeEarlyRestartFrameReuse(t *testing.T) { p9jMoves(t, true, true, true, true, true) }

// Controlled coalesced request at an existing CU port, complementing p3Issue's
// read path. Full ISA progress is verified separately by the real FIR workload.
func p10gIssueWrite(f *fixture, gpu, unit int, address driver.Ptr, offset uint64, data []byte, at float64) *operation {
	c := f.p.GPUs[gpu-1].CUs[unit].(*cu.ComputeUnit)
	f.watch(c.ToVectorMem)
	op := &operation{Name: fmt.Sprintf("op-%d", len(f.r.Operations)), GPU: gpu, Offset: offset, Write: true, Expected: append([]byte(nil), data...)}
	q := mem.WriteReqBuilder{}.WithSrc(c.ToVectorMem).WithDst(c.VectorMemModules.Find(uint64(address) + offset)).WithPID(f.pid).WithAddress(uint64(address) + offset).WithData(data).CanWaitForCoalesce().Build()
	op.req = q
	f.ops[q] = op
	f.r.Operations = append(f.r.Operations, op)
	f.schedule(at, func() {
		q.SendTime = f.p.Engine.CurrentTime()
		if err := q.Src.Send(q); err != nil {
			f.t.Fatal("controlled write admission", err)
		}
		c.InFlightVectorMemAccess = append(c.InFlightVectorMemAccess, cu.VectorMemAccessInfo{ID: op.Name, Write: q})
	})
	return op
}
