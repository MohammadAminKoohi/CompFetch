package driver

import (
	"fmt"
	"github.com/sarchlab/mgpusim/v3/insts"
	"github.com/sarchlab/mgpusim/v3/kernels"
)

// PreparedKernel owns uploaded code, arguments and AQL packet. Persistent
// kernels must not trigger whole-device host-copy flushes while another worker
// is polling; upload every worker's state before launching either device.
type PreparedKernel struct {
	code          *insts.HsaCo
	packet        *kernels.HsaKernelDispatchPacket
	packetAddress Ptr
	gpu           int
}

func (d *Driver) PrepareKernel(ctx *Context, co *insts.HsaCo, grid [3]uint32, wg [3]uint16, args interface{}) (*PreparedKernel, error) {
	if co == nil {
		return nil, fmt.Errorf("nil prepared kernel")
	}
	code, argument, packetAddr := d.allocateGPUMemory(ctx, co)
	packet := d.createAQLPacket(grid, wg, code, argument)
	packedArgs := d.prepareLocalMemory(co, args, packet)
	d.MemCopyH2D(ctx, code, co.Data)
	d.MemCopyH2D(ctx, argument, packedArgs)
	d.MemCopyH2D(ctx, packetAddr, packet)
	return &PreparedKernel{co, packet, packetAddr, ctx.currentGPUID}, nil
}
func (d *Driver) EnqueuePreparedKernel(q *CommandQueue, p *PreparedKernel) error {
	if p == nil || q.GPUID != p.gpu {
		return fmt.Errorf("prepared kernel belongs to a different GPU")
	}
	d.enqueueLaunchKernelCommand(q, p.code, p.packet, p.packetAddress)
	return nil
}
