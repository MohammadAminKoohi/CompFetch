package driver

import "fmt"

// PhysicalAddress resolves a driver-owned buffer for DMA setup. Runtime memory
// accesses still use the GPU translator/cache hierarchy; this is not a data read.
func (d *Driver) PhysicalAddress(ctx *Context, ptr Ptr) (uint64, error) {
	p, ok := d.pageTable.Find(ctx.pid, uint64(ptr))
	if !ok || !p.Valid {
		return 0, fmt.Errorf("DMA setup references an unmapped address")
	}
	return p.PAddr + uint64(ptr) - p.VAddr, nil
}

// MarkExternalDeviceWrite gives external DMA the same readback coherence
// bookkeeping as a kernel launch. MemCopyD2H subsequently sends real flushes.
func (d *Driver) MarkExternalDeviceWrite(ctx *Context) {
	ctx.markAllBuffersDirty()
	ctx.l2Dirty = true
}
