package compression

import (
	"bytes"
	"fmt"

	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/driver"
)

// SIMTCoRun launches a four-page foreground copy and optional background
// Zero-Mask compression on separate queues. It uses the existing CP dispatchers
// and verifies both outputs. The observer must establish actual CU overlap;
// enqueueing two kernels alone does not establish concurrent execution.
func SIMTCoRun(d *driver.Driver, ctx *driver.Context, engine sim.Engine, foreground, background []byte, backgroundPages int, backgroundFirst bool) (float64, error) {
	if len(foreground) != PageSize || len(background) != PageSize || backgroundPages < 0 || backgroundPages > 32 {
		return 0, fmt.Errorf("invalid co-run pages")
	}
	var allocated []driver.Ptr
	alloc := func(n int) driver.Ptr {
		p := d.AllocateMemory(ctx, uint64(n))
		allocated = append(allocated, p)
		return p
	}
	defer func() {
		for _, p := range allocated {
			_ = d.FreeMemory(ctx, p)
		}
	}()
	type job struct {
		id     CodecID
		pages  int
		args   SIMTCompressArgs
		queue  *driver.CommandQueue
		source []byte
	}
	makeJob := func(id CodecID, pages int, page []byte) job {
		j := job{id: id, pages: pages, source: bytes.Repeat(page, pages)}
		j.args = SIMTCompressArgs{Input: alloc(pages * PageSize), Output: alloc(pages * 4 * SIMTEncodedStride), Sizes: alloc(pages * 16), Metrics: alloc(pages * 48)}
		d.MemCopyH2D(ctx, j.args.Input, j.source)
		j.queue = d.CreateCommandQueue(ctx)
		return j
	}
	var fg job
	var jobs []job
	// Driver arbitration follows context queue creation order. Create the queues
	// in the requested order as well as enqueueing their commands in that order.
	if backgroundFirst && backgroundPages > 0 {
		bg := makeJob(CodecZeroMask, backgroundPages, background)
		fg = makeJob(CodecBypass, 4, foreground)
		jobs = []job{bg, fg}
	} else {
		fg = makeJob(CodecBypass, 4, foreground)
		jobs = []job{fg}
		if backgroundPages > 0 {
			jobs = append(jobs, makeJob(CodecZeroMask, backgroundPages, background))
		}
	}

	for _, j := range jobs {
		k, e := SIMTKernelVariant(j.id, false, SIMTOptimized)
		if e != nil {
			return 0, e
		}
		a := j.args
		d.EnqueueLaunchKernel(j.queue, k, [3]uint32{uint32(j.pages * 256), 1, 1}, [3]uint16{256, 1, 1}, &a)
	}
	start := engine.CurrentTime()
	d.DrainCommandQueue(fg.queue)
	for _, j := range jobs {
		d.DrainCommandQueue(j.queue)
	}
	for _, j := range jobs {
		ns := make([]uint32, j.pages*4)
		data := make([]byte, j.pages*4*SIMTEncodedStride)
		d.MemCopyD2H(ctx, ns, j.args.Sizes)
		d.MemCopyD2H(ctx, data, j.args.Output)
		for wave, n := range ns {
			if n == 0 || n > SIMTEncodedStride {
				return 0, fmt.Errorf("bad co-run length")
			}
			got, e := DecompressSIMTVariant(j.id, SIMTOptimized, data[wave*SIMTEncodedStride:wave*SIMTEncodedStride+int(n)])
			if e != nil || !bytes.Equal(got, j.source[wave*SubChunkSize:(wave+1)*SubChunkSize]) {
				return 0, fmt.Errorf("co-run codec%d wave%d mismatch: %v", j.id, wave, e)
			}
		}
	}
	return float64(start), nil
}

// SIMTHasCoRunOverlap proves that wavefronts from both kernels resided on the
// same CU for a positive interval. It does not infer overlap from enqueue times.
func SIMTHasCoRunOverlap(stats []SIMTWaveStats, a, b string) bool {
	for _, x := range stats {
		if x.Kernel != a {
			continue
		}
		for _, y := range stats {
			if y.Kernel != b || x.CU != y.CU {
				continue
			}
			lo, hi := x.ResidentStart, x.ResidentEnd
			if y.ResidentStart > lo {
				lo = y.ResidentStart
			}
			if y.ResidentEnd < hi {
				hi = y.ResidentEnd
			}
			if hi > lo {
				return true
			}
		}
	}
	return false
}
