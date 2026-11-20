package compression

import (
	"fmt"

	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/driver"
)

// SIMTDecodeGDeflate executes externally produced 16-KiB raw pages through the
// compiled decoder. It does not substitute a host decode. Device status detects
// malformed input even when unwritten output would happen to equal zero data.
func SIMTDecodeGDeflate(d *driver.Driver, ctx *driver.Context, engine sim.Engine, chunks [][]byte, local uint16) ([][]byte, float64, error) {
	if len(chunks) == 0 || len(chunks) > 512 || (local != 64 && local != 256) || len(chunks)*64%int(local) != 0 {
		return nil, 0, fmt.Errorf("invalid GDeflate decode geometry")
	}
	k, err := SIMTKernel(CodecGDeflate, true)
	if err != nil {
		return nil, 0, err
	}
	var allocations []driver.Ptr
	alloc := func(n int) driver.Ptr {
		p := d.AllocateMemory(ctx, uint64(n))
		allocations = append(allocations, p)
		return p
	}
	defer func() {
		for _, p := range allocations {
			_ = d.FreeMemory(ctx, p)
		}
	}()
	n := len(chunks)
	input, output, sizes, scratch := alloc(n*SIMTEncodedStride), alloc(n*SubChunkSize), alloc(n*4), alloc(n*GDeflateScratchStride)
	data := make([]byte, n*SIMTEncodedStride)
	lengths := make([]uint32, n)
	state := make([]byte, n*GDeflateScratchStride)
	for i, b := range chunks {
		if len(b) > SIMTEncodedStride {
			return nil, 0, fmt.Errorf("raw page exceeds device slot")
		}
		copy(data[i*SIMTEncodedStride:], b)
		lengths[i] = uint32(len(b))
		le.PutUint32(state[i*GDeflateScratchStride+SubChunkSize:], 0xffffffff)
	}
	d.MemCopyH2D(ctx, input, data)
	d.MemCopyH2D(ctx, sizes, lengths)
	d.MemCopyH2D(ctx, scratch, state)
	a := SIMTGDeflateDecompressArgs{Input: input, Output: output, Sizes: sizes, Scratch: scratch}
	start := engine.CurrentTime()
	d.LaunchKernel(ctx, k, [3]uint32{uint32(n * 64), 1, 1}, [3]uint16{local, 1, 1}, &a)
	seconds := float64(engine.CurrentTime() - start)
	d.MemCopyD2H(ctx, state, scratch)
	decoded := make([]byte, n*SubChunkSize)
	d.MemCopyD2H(ctx, decoded, output)
	result := make([][]byte, n)
	for i := range chunks {
		status := le.Uint32(state[i*GDeflateScratchStride+SubChunkSize:])
		if status != 0 {
			return nil, seconds, fmt.Errorf("device GDeflate page %d status %d", i, status)
		}
		result[i] = append([]byte(nil), decoded[i*SubChunkSize:(i+1)*SubChunkSize]...)
	}
	return result, seconds, nil
}
