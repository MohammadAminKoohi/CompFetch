// Package internal provides support for the driver implementation.
package internal

import (
	"fmt"
	"math"
	"sync"

	"github.com/sarchlab/akita/v3/mem/vm"
)

// A MemoryAllocator can allocate memory on the CPU and GPUs
type MemoryAllocator interface {
	RegisterDevice(device *Device)
	GetDeviceIDByPAddr(pAddr uint64) int
	Allocate(pid vm.PID, byteSize uint64, deviceID int) uint64
	AllocateUnified(pid vm.PID, byteSize uint64) uint64
	AllocateUnifiedOnGPU(pid vm.PID, byteSize uint64, deviceID int) uint64
	Free(vAddr uint64)
	// FreeRangeForPID validates the complete page range before releasing any frame.
	FreeRangeForPID(pid vm.PID, vAddr, byteSize uint64) error
	Remap(pid vm.PID, pageVAddr, byteSize uint64, deviceID int)
	RemovePage(vAddr uint64)
	AllocatePageWithGivenVAddr(
		pid vm.PID,
		deviceID int,
		vAddr uint64,
		unified bool,
	) vm.Page
}

// NewMemoryAllocator creates a new memory allocator.
func NewMemoryAllocator(
	pageTable vm.PageTable,
	log2PageSize uint64,
) MemoryAllocator {
	a := &memoryAllocatorImpl{
		pageTable:            pageTable,
		totalStorageByteSize: 1 << log2PageSize, // Starting with a page to avoid 0 address.
		log2PageSize:         log2PageSize,
		processMemoryStates:  make(map[vm.PID]*processMemoryState),
		vAddrToPageMapping:   make(map[pageKey]vm.Page),
		devices:              make(map[int]*Device),
	}
	return a
}

type processMemoryState struct {
	pid       vm.PID
	nextVAddr uint64
}

// pageKey is process identity plus an aligned byte address, not a VPN or frame.
type pageKey struct {
	PID   vm.PID
	VAddr uint64
}

// A memoryAllocatorImpl provides the default implementation for
// memoryAllocator
type memoryAllocatorImpl struct {
	reservations map[uint64]migrationReservation
	sync.Mutex
	pageTable            vm.PageTable
	log2PageSize         uint64
	vAddrToPageMapping   map[pageKey]vm.Page
	processMemoryStates  map[vm.PID]*processMemoryState
	devices              map[int]*Device
	totalStorageByteSize uint64
}

func (a *memoryAllocatorImpl) RegisterDevice(device *Device) {
	a.Lock()
	defer a.Unlock()

	state := device.MemState
	if device.AllocatableBytes != 0 {
		n := device.AllocatableBytes
		page := uint64(1) << a.log2PageSize
		if n > state.getStorageSize() || n < page || n%page != 0 || n&(n-1) != 0 {
			panic("invalid allocatable-capacity quota")
		}
		limited, ok := state.(interface{ setAllocatableSize(uint64) })
		if !ok {
			panic("memory state does not support capacity quota")
		}
		limited.setAllocatableSize(n)
	}
	state.setInitialAddress(a.totalStorageByteSize)

	a.totalStorageByteSize += state.getStorageSize()

	a.devices[device.ID] = device
}

func (a *memoryAllocatorImpl) GetDeviceIDByPAddr(pAddr uint64) int {
	a.Lock()
	defer a.Unlock()

	return a.deviceIDByPAddr(pAddr)
}

func (a *memoryAllocatorImpl) deviceIDByPAddr(pAddr uint64) int {
	for id, dev := range a.devices {
		state := dev.MemState
		if isPAddrOnDevice(pAddr, state) {
			return id
		}
	}

	panic("device not found")
}

func isPAddrOnDevice(
	pAddr uint64,
	state DeviceMemoryState,
) bool {
	return pAddr >= state.getInitialAddress() &&
		pAddr < state.getInitialAddress()+state.getStorageSize()
}

func (a *memoryAllocatorImpl) Allocate(
	pid vm.PID,
	byteSize uint64,
	deviceID int,
) uint64 {
	if byteSize == 0 {
		panic("Allocating 0 bytes.")
	}

	a.Lock()
	defer a.Unlock()

	pageSize := uint64(1 << a.log2PageSize)
	numPages := (byteSize-1)/pageSize + 1
	return a.allocatePages(int(numPages), pid, deviceID, false)
}

func (a *memoryAllocatorImpl) AllocateUnified(
	pid vm.PID,
	byteSize uint64,
) uint64 {
	// Preserve the legacy API, including its existing device-test fixtures.
	if byteSize == 0 {
		panic("Allocating 0 bytes.")
	}
	a.Lock()
	defer a.Unlock()
	pageSize := uint64(1 << a.log2PageSize)
	numPages := (byteSize-1)/pageSize + 1
	return a.allocatePages(int(numPages), pid, 1, true)
}

// AllocateUnifiedOnGPU uses the same atomic native allocation with an explicit
// initial GPU owner. It creates mapping version1; it neither remaps nor copies.
func (a *memoryAllocatorImpl) AllocateUnifiedOnGPU(pid vm.PID, byteSize uint64, deviceID int) uint64 {
	if byteSize == 0 {
		panic("Allocating 0 bytes.")
	}

	a.Lock()
	defer a.Unlock()
	device, ok := a.devices[deviceID]
	if !ok || deviceID < 1 || device.Type != DeviceTypeGPU {
		panic("unified allocation requires a registered physical GPU")
	}

	pageSize := uint64(1 << a.log2PageSize)
	numPages := (byteSize-1)/pageSize + 1
	return a.allocatePages(int(numPages), pid, deviceID, true)
}

func (a *memoryAllocatorImpl) allocatePages(
	numPages int,
	pid vm.PID,
	deviceID int,
	unified bool,
) (firstPageVAddr uint64) {
	pState, found := a.processMemoryStates[pid]
	if !found {
		pState = &processMemoryState{
			pid:       pid,
			nextVAddr: uint64(1 << a.log2PageSize),
		}
	}
	// Reserve the complete allocation under the allocator lock before publishing
	// any mapping. Both regular and buddy states support returning single pages.
	pAddrs := a.reservePages(numPages, deviceID)

	pageSize := uint64(1 << a.log2PageSize)
	nextVAddr := pState.nextVAddr

	for i := 0; i < numPages; i++ {
		pAddr := pAddrs[i]
		vAddr := nextVAddr + uint64(i)*pageSize

		page := vm.Page{
			PID:      pid,
			VAddr:    vAddr,
			PAddr:    pAddr,
			PageSize: pageSize,
			Valid:    true,
			Unified:  unified,
			DeviceID: uint64(a.deviceIDByPAddr(pAddr)),
		}

		// fmt.Printf("page.addr is %x piage Device ID is %d \n", page.PAddr, page.DeviceID)
		// debug.PrintStack()
		a.pageTable.Insert(page)
		a.vAddrToPageMapping[pageKey{pid, page.VAddr}] = page
	}

	pState.nextVAddr += pageSize * uint64(numPages)
	a.processMemoryStates[pid] = pState

	return nextVAddr
}

// reservePages rolls back physical reservations, including unified-device
// selection cursors, if any page allocation panics. No page-table state has
// been published at that point. The caller holds a.Lock for the whole operation.
func (a *memoryAllocatorImpl) reservePages(numPages, deviceID int) (addrs []uint64) {
	cursors := make(map[*Device]int)
	for _, d := range a.devices {
		cursors[d] = d.nextActualGPUIndex
	}
	defer func() {
		if failure := recover(); failure != nil {
			for i := len(addrs) - 1; i >= 0; i-- {
				s := a.devices[a.deviceIDByPAddr(addrs[i])].MemState
				if regular, ok := s.(*deviceMemoryStateImpl); ok {
					regular.availablePAddrs = append([]uint64{addrs[i]}, regular.availablePAddrs...)
				} else {
					s.addSinglePAddr(addrs[i])
				}
			}
			for d, cursor := range cursors {
				d.nextActualGPUIndex = cursor
			}
			panic(failure)
		}
	}()
	for i := 0; i < numPages; i++ {
		addrs = append(addrs, a.devices[deviceID].allocatePage())
	}
	return addrs
}

func (a *memoryAllocatorImpl) Remap(
	pid vm.PID,
	pageVAddr, byteSize uint64,
	deviceID int,
) {
	a.Lock()
	defer a.Unlock()

	pageSize := uint64(1 << a.log2PageSize)
	if byteSize == 0 || pageVAddr%pageSize != 0 || pageVAddr > math.MaxUint64-(byteSize-1) {
		panic("invalid remap range")
	}
	n := (byteSize-1)/pageSize + 1
	if n > uint64(len(a.vAddrToPageMapping)) {
		panic("remap range not allocated")
	}
	vAddrs := make([]uint64, 0, n)
	for i := uint64(0); i < n; i++ {
		vAddrs = append(vAddrs, pageVAddr+i*pageSize)
	}
	for _, va := range vAddrs {
		if err := vm.CheckPageMutation(a.pageTable, pid, va); err != nil {
			panic(err)
		}
		if _, ok := a.vAddrToPageMapping[pageKey{pid, va}]; !ok {
			panic("page not found for PID")
		}
	}

	a.allocateMultiplePagesWithGivenVAddrs(pid, deviceID, vAddrs, false)
}

func (a *memoryAllocatorImpl) RemovePage(vAddr uint64) {
	a.Lock()
	defer a.Unlock()

	a.removePage(vAddr)
}

func (a *memoryAllocatorImpl) removePage(vAddr uint64) {
	var key pageKey
	found := false
	for k := range a.vAddrToPageMapping {
		if k.VAddr == vAddr {
			if found {
				panic("ambiguous virtual address: PID required")
			}
			key, found = k, true
		}
	}
	if !found {
		panic("page not found")
	}
	if err := a.freeRangeForPID(key.PID, vAddr, 1); err != nil {
		panic(err)
	}
}

// FreeRangeForPID releases rounded-up whole pages. The driver enforces allocation
// base/size; allocator callers must own the full range and have quiesced its users.
func (a *memoryAllocatorImpl) FreeRangeForPID(pid vm.PID, vAddr, byteSize uint64) error {
	a.Lock()
	defer a.Unlock()
	return a.freeRangeForPID(pid, vAddr, byteSize)
}

func (a *memoryAllocatorImpl) freeRangeForPID(pid vm.PID, vAddr, byteSize uint64) error {
	size := uint64(1) << a.log2PageSize
	if pid == 0 || byteSize == 0 || vAddr%size != 0 || vAddr > math.MaxUint64-(byteSize-1) {
		return fmt.Errorf("invalid PID or page range")
	}
	n := (byteSize-1)/size + 1
	if n > uint64(len(a.vAddrToPageMapping)) {
		return fmt.Errorf("page range not allocated")
	}
	pages := make([]vm.Page, 0, n)
	for i := uint64(0); i < n; i++ {
		key := pageKey{pid, vAddr + i*size}
		if err := vm.CheckPageMutation(a.pageTable, pid, key.VAddr); err != nil {
			return err
		}
		page, ok := a.vAddrToPageMapping[key]
		if !ok {
			return fmt.Errorf("page not allocated for PID %d at %#x", pid, key.VAddr)
		}
		current, ok := a.pageTable.Find(pid, key.VAddr)
		if !ok || current.PAddr != page.PAddr || current.DeviceID != page.DeviceID || !current.Valid || current.IsMigrating {
			return fmt.Errorf("page mapping inconsistent or migrating")
		}
		pages = append(pages, page)
	}
	for _, page := range pages {
		a.pageTable.Remove(pid, page.VAddr)
		delete(a.vAddrToPageMapping, pageKey{pid, page.VAddr})
		a.devices[a.deviceIDByPAddr(page.PAddr)].MemState.addSinglePAddr(page.PAddr)
	}
	return nil
}

func (a *memoryAllocatorImpl) AllocatePageWithGivenVAddr(
	pid vm.PID,
	deviceID int,
	vAddr uint64,
	isUnified bool,
) vm.Page {
	a.Lock()
	defer a.Unlock()

	return a.allocatePageWithGivenVAddr(pid, deviceID, vAddr, isUnified)
}

func (a *memoryAllocatorImpl) allocatePageWithGivenVAddr(
	pid vm.PID,
	deviceID int,
	vAddr uint64,
	isUnified bool,
) vm.Page {
	pageSize := uint64(1 << a.log2PageSize)
	if vAddr%pageSize != 0 {
		panic("unaligned virtual address")
	}
	if err := vm.CheckPageMutation(a.pageTable, pid, vAddr); err != nil {
		panic(err)
	}
	if _, ok := a.vAddrToPageMapping[pageKey{pid, vAddr}]; !ok {
		panic("page not found for PID")
	}

	device := a.devices[deviceID]
	pAddr := device.allocatePage()

	page := vm.Page{
		PID:      pid,
		VAddr:    vAddr,
		PAddr:    pAddr,
		PageSize: pageSize,
		Valid:    true,
		DeviceID: uint64(deviceID),
		Unified:  isUnified,
	}
	a.vAddrToPageMapping[pageKey{pid, page.VAddr}] = page
	a.pageTable.Update(page)

	return page
}

func (a *memoryAllocatorImpl) allocateMultiplePagesWithGivenVAddrs(
	pid vm.PID,
	deviceID int,
	vAddrs []uint64,
	isUnified bool,
) (pages []vm.Page) {
	pageSize := uint64(1 << a.log2PageSize)

	device := a.devices[deviceID]
	pAddrs := device.allocateMultiplePages(len(vAddrs))

	for i, vAddr := range vAddrs {
		page := vm.Page{
			PID:      pid,
			VAddr:    vAddr,
			PAddr:    pAddrs[i],
			PageSize: pageSize,
			Valid:    true,
			DeviceID: uint64(deviceID),
			Unified:  isUnified,
		}
		a.vAddrToPageMapping[pageKey{pid, page.VAddr}] = page
		a.pageTable.Update(page)
		pages = append(pages, page)
	}

	return pages
}

func (a *memoryAllocatorImpl) Free(ptr uint64) {
	a.Lock()
	defer a.Unlock()

	a.removePage(ptr)
}
