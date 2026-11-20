package driver

import (
	"fmt"
	"log"
	"math"
	"sync/atomic"

	// embed hsaco files
	_ "embed"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/driver/internal"
	"github.com/sarchlab/mgpusim/v3/kernels"
)

var nextPID uint64

func (d *Driver) defaultDeviceID() int {
	if len(d.devices) <= 1 {
		return 0
	}
	return 1
}

// Init creates a context to be used in the following API calls.
func (d *Driver) Init() *Context {
	atomic.AddUint64(&nextPID, 1)

	c := &Context{
		pid:          vm.PID(nextPID),
		currentGPUID: d.defaultDeviceID(),
	}

	d.contextMutex.Lock()
	d.contexts = append(d.contexts, c)
	d.contextMutex.Unlock()

	return c
}

// InitWithExistingPID creates a new context that shares the same process ID
// with the given context.
func (d *Driver) InitWithExistingPID(ctx *Context) *Context {
	c := &Context{
		pid:          ctx.pid,
		currentGPUID: d.defaultDeviceID(),
	}

	d.contextMutex.Lock()
	d.contexts = append(d.contexts, c)
	d.contextMutex.Unlock()

	return c
}

// GetNumGPUs return the number of GPUs in the platform
func (d *Driver) GetNumGPUs() int {
	return len(d.GPUs)
}

// SelectGPU requires the driver to perform the following APIs on a selected
// GPU
func (d *Driver) SelectGPU(c *Context, gpuID int) {
	if gpuID >= len(d.devices) {
		log.Panicf("GPU %d is not available", gpuID)
	}
	c.currentGPUID = gpuID
}

// CreateUnifiedGPU can create a virtual GPU that bundles multiple GPUs
// together. It returns the DeviceID of the created unified multi-GPU device.
func (d *Driver) CreateUnifiedGPU(c *Context, gpuIDs []int) int {
	d.mustNotBeAnEmptyList(gpuIDs)
	d.mustBeAllActualGPUs(gpuIDs)

	dev := &internal.Device{
		ID:            len(d.devices),
		Type:          internal.DeviceTypeUnifiedGPU,
		UnifiedGPUIDs: gpuIDs,
		MemState:      internal.NewDeviceMemoryState(d.Log2PageSize),
	}

	for _, gpuID := range gpuIDs {
		dev.ActualGPUs = append(dev.ActualGPUs, d.devices[gpuID])
	}

	d.devices = append(d.devices, dev)
	d.memAllocator.RegisterDevice(dev)

	return dev.ID
}

func (d *Driver) mustNotBeAnEmptyList(gpuIDs []int) {
	if len(gpuIDs) == 0 {
		panic("must unify at least 1 GPU")
	}
}

func (d *Driver) mustBeAllActualGPUs(gpuIDs []int) {
	for _, gpuID := range gpuIDs {
		dev := d.devices[gpuID]
		if dev.Type != internal.DeviceTypeGPU {
			panic("can only unify GPUs")
		}
	}
}

// CreateCommandQueue creates a command queue in the driver
func (d *Driver) CreateCommandQueue(c *Context) *CommandQueue {
	q := new(CommandQueue)
	q.GPUID = c.currentGPUID
	q.Context = c

	c.queueMutex.Lock()
	c.queues = append(c.queues, q)
	c.queueMutex.Unlock()

	return q
}

// DrainCommandQueue will return when there is no command to execute
func (d *Driver) DrainCommandQueue(q *CommandQueue) {
	if q.NumCommand() == 0 {
		return
	}

	listener := q.Subscribe()
	defer q.Unsubscribe(listener)

	select {
	case d.enqueueSignal <- true:
	default:
	}

	for {
		if q.NumCommand() == 0 {
			return
		}
		listener.Wait()
	}
}

// AllocateMemory allocates a chunk of memory of size byteSize in storage.
// It returns the pointer pointing to the newly allocated memory in the GPU
// memory space.
func (d *Driver) AllocateMemory(
	ctx *Context,
	byteSize uint64,
) Ptr {
	ctx.buffersMutex.Lock()
	defer ctx.buffersMutex.Unlock()
	ptr := d.memAllocator.Allocate(ctx.pid, byteSize, ctx.currentGPUID)

	ctx.buffers = append(ctx.buffers, &buffer{
		vAddr:   Ptr(ptr),
		size:    byteSize,
		freed:   false,
		l2Dirty: false,
	})

	// log.Printf("Allocate %d\n", ptr)
	return Ptr(ptr)
}

// AllocateUnifiedMemory preserves the existing GPU1-resident initial placement.
func (d *Driver) AllocateUnifiedMemory(
	ctx *Context,
	byteSize uint64,
) Ptr {
	ctx.buffersMutex.Lock()
	defer ctx.buffersMutex.Unlock()
	ptr := Ptr(d.memAllocator.AllocateUnified(ctx.pid, byteSize))

	ctx.buffers = append(ctx.buffers, &buffer{
		vAddr:   ptr,
		size:    byteSize,
		freed:   false,
		l2Dirty: false,
	})

	return ptr
}

// AllocateUnifiedMemoryOnGPU allocates unified pages initially resident on a
// specified physical GPU. This cold-placement API reuses native allocation and
// bookkeeping; it is not migration, first-touch, or a mapping mutation.
func (d *Driver) AllocateUnifiedMemoryOnGPU(ctx *Context, byteSize uint64, gpu int) Ptr {
	ctx.buffersMutex.Lock()
	defer ctx.buffersMutex.Unlock()
	ptr := Ptr(d.memAllocator.AllocateUnifiedOnGPU(ctx.pid, byteSize, gpu))
	ctx.buffers = append(ctx.buffers, &buffer{vAddr: ptr, size: byteSize})
	return ptr
}

// Remap keeps the virtual address unchanged and moves the physical address to
// another GPU
func (d *Driver) Remap(ctx *Context, addr, size uint64, deviceID int) {
	d.memAllocator.Remap(ctx.pid, addr, size, deviceID)
}

// Distribute rearranges a consecutive virtual memory space and re-allocate the
// memory on designated GPUs. This function returns the number of bytes
// allocated to each GPU.
func (d *Driver) Distribute(
	ctx *Context,
	addr Ptr,
	byteSize uint64,
	gpuIDs []int,
) []uint64 {
	if len(gpuIDs) == 1 {
		return []uint64{byteSize}
	}

	return d.distributor.Distribute(ctx, uint64(addr), byteSize, gpuIDs)
}

func unique(in []int) []int {
	keys := make(map[int]bool)
	list := make([]int, 0)

	for _, entry := range in {
		if _, value := keys[entry]; !value {
			keys[entry] = true
			list = append(list, entry)
		}
	}

	return list
}

// FreeMemory frees the memory pointed by ptr. The pointer must be allocated
// with the function AllocateMemory earlier. Error will be returned if the ptr
// provided is invalid.
func (d *Driver) FreeMemory(ctx *Context, ptr Ptr) error {
	// Never release backing frames while the driver's engine is executing.
	// This host API must not be invoked from simulator callbacks.
	if !d.engineMutex.TryLock() {
		return fmt.Errorf("cannot free while engine is active")
	}
	defer d.engineMutex.Unlock()
	d.contextMutex.Lock()
	defer d.contextMutex.Unlock()
	registered := false
	for _, c := range d.contexts {
		if c == ctx {
			registered = true
		}
	}
	if !registered || ctx == nil {
		return fmt.Errorf("invalid allocation context")
	}
	// The engine lock excludes queue execution; registry order fixes the order
	// for multiple contexts sharing a PID. Retain locks through physical release
	// and the freed flag, so no metadata reader observes a partial transaction.
	var locked []*Context
	for _, c := range d.contexts {
		if c.pid == ctx.pid {
			c.buffersMutex.Lock()
			locked = append(locked, c)
		}
	}
	defer func() {
		for i := len(locked) - 1; i >= 0; i-- {
			locked[i].buffersMutex.Unlock()
		}
	}()
	var target *buffer
	for _, c := range d.contexts {
		if c.pid != ctx.pid {
			continue
		}
		c.queueMutex.Lock()
		busy := false
		for _, q := range c.queues {
			busy = busy || q.NumCommand() != 0
		}
		c.queueMutex.Unlock()
		if busy {
			return fmt.Errorf("cannot free while process commands are pending")
		}
		for _, b := range c.buffers {
			if b.vAddr == ptr && !b.freed {
				target = b
			}
		}
	}
	if target == nil {
		return fmt.Errorf("pointer is not a live allocation base for PID %d", ctx.pid)
	}
	if target.l2Dirty || !d.dmaCachesClean() || d.isCurrentlyHandlingMigrationReq {
		return fmt.Errorf("cannot free a dirty or migrating GPU buffer without quiescence")
	}
	if err := d.memAllocator.FreeRangeForPID(ctx.pid, uint64(ptr), target.size); err != nil {
		return err
	}
	target.freed = true
	return nil
}

// EnqueueMemCopyH2D registers a MemCopyH2DCommand in the queue.
func (d *Driver) EnqueueMemCopyH2D(
	queue *CommandQueue,
	dst Ptr,
	src interface{},
) {
	cmd := &MemCopyH2DCommand{
		ID:  sim.GetIDGenerator().Generate(),
		Dst: dst,
		Src: src,
	}

	d.Enqueue(queue, cmd)
}

// EnqueueMemCopyD2H registers a MemCopyD2HCommand in the queue.
func (d *Driver) EnqueueMemCopyD2H(
	queue *CommandQueue,
	dst interface{},
	src Ptr,
) {
	cmd := &MemCopyD2HCommand{
		ID:  sim.GetIDGenerator().Generate(),
		Dst: dst,
		Src: src,
	}
	d.Enqueue(queue, cmd)
}

//go:embed memcopy.hsaco
var kernelBytes []byte

// EnqueueMemCopyD2D registers a MemCopyD2DCommand (LaunchKernelCommand) in the
// queue.
func (d *Driver) EnqueueMemCopyD2D(
	queue *CommandQueue,
	dst Ptr,
	src Ptr,
	num int,
) {
	co := kernels.LoadProgramFromMemory(
		kernelBytes, "copyKernel")
	if co == nil {
		panic("fail to load copyKernel kernel")
	}
	gridSize := [3]uint32{uint32(math.Ceil(float64(num) / float64(4))), 1, 1}
	//total_bytes / (wgSize * 4). Each thread copies 4 bytes.

	wgSize := [3]uint16{64, 1, 1}
	kernelArgs := KernelMemCopyArgs{src, dst, int64(num)}

	d.EnqueueLaunchKernel(queue, co, gridSize, wgSize, &kernelArgs)
}

// MemCopyH2D copies a memory from the host to a GPU device.
func (d *Driver) MemCopyH2D(ctx *Context, dst Ptr, src interface{}) {
	queue := d.CreateCommandQueue(ctx)
	d.EnqueueMemCopyH2D(queue, dst, src)
	d.DrainCommandQueue(queue)
}

// MemCopyD2H copies a memory from a GPU device to the host
func (d *Driver) MemCopyD2H(ctx *Context, dst interface{}, src Ptr) {
	queue := d.CreateCommandQueue(ctx)
	d.EnqueueMemCopyD2H(queue, dst, src)
	d.DrainCommandQueue(queue)
}

// MemCopyD2D copies a memory from a GPU device to another GPU device. num is
// the total number of bytes.
func (d *Driver) MemCopyD2D(ctx *Context, dst Ptr, src Ptr, num int) {
	queue := d.CreateCommandQueue(ctx)
	d.EnqueueMemCopyD2D(queue, dst, src, num)
	d.DrainCommandQueue(queue)
}
