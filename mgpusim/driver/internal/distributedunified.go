package internal

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"math"
)

// DistributedUnifiedAllocator extends initial native allocation, not remapping.
// Existing MemoryAllocator callers/mocks and all old allocation semantics stay.
type DistributedUnifiedAllocator interface {
	AllocateUnifiedDistributed(vm.PID, uint64, []int) uint64
}

// AllocateUnifiedDistributed creates one consecutive logical range with balanced
// contiguous page partitions in the supplied GPU order. Earlier partitions get
// any remainder pages. Every page is born unified at mapping version1.
func (a *memoryAllocatorImpl) AllocateUnifiedDistributed(pid vm.PID, bytes uint64, gpus []int) uint64 {
	a.Lock()
	defer a.Unlock()
	if bytes == 0 || len(gpus) == 0 || len(gpus) > 4 {
		panic("invalid cold distributed allocation")
	}
	seen := map[int]bool{}
	for _, id := range gpus {
		d := a.devices[id]
		if id < 1 || d == nil || d.Type != DeviceTypeGPU || seen[id] {
			panic("cold placement requires distinct registered physical GPUs")
		}
		seen[id] = true
	}
	size := uint64(1) << a.log2PageSize
	n := (bytes-1)/size + 1
	if n > uint64(math.MaxInt) {
		panic("cold allocation page count overflows int")
	}
	for i, id := range gpus {
		count := n / uint64(len(gpus))
		if uint64(i) < n%uint64(len(gpus)) {
			count++
		}
		if count > a.devices[id].MemState.getStorageSize()/size {
			panic("cold allocation exceeds device capacity")
		}
	}
	first := size
	if state := a.processMemoryStates[pid]; state != nil {
		first = state.nextVAddr
	}
	if err := vm.CheckColdAllocation(a.pageTable, pid, first, n); err != nil {
		panic(err)
	}
	for i := uint64(0); i < n; i++ {
		if _, exists := a.vAddrToPageMapping[pageKey{pid, first + i*size}]; exists {
			panic("cold allocation overlaps allocator binding")
		}
	}
	var pages []vm.Page
	published := 0
	defer func() {
		if failure := recover(); failure != nil {
			for i := published - 1; i >= 0; i-- {
				p := pages[i]
				a.pageTable.Remove(pid, p.VAddr)
				delete(a.vAddrToPageMapping, pageKey{pid, p.VAddr})
			}
			// reservePages rolls back its own failing group. Return all earlier
			// groups as well, preserving regular FIFO order and buddy coalescing.
			for i := len(pages) - 1; i >= 0; i-- {
				p := pages[i]
				s := a.devices[int(p.DeviceID)].MemState
				if regular, ok := s.(*deviceMemoryStateImpl); ok {
					regular.availablePAddrs = append([]uint64{p.PAddr}, regular.availablePAddrs...)
				} else {
					s.addSinglePAddr(p.PAddr)
				}
			}
			panic(failure)
		}
	}()
	for i, id := range gpus {
		count := n / uint64(len(gpus))
		if uint64(i) < n%uint64(len(gpus)) {
			count++
		}
		if count == 0 {
			continue
		}
		for _, pa := range a.reservePages(int(count), id) {
			pages = append(pages, vm.Page{PID: pid, VAddr: first + uint64(len(pages))*size, PAddr: pa, PageSize: size, DeviceID: uint64(id), Unified: true, Valid: true})
		}
	}
	for _, p := range pages {
		if !isPAddrOnDevice(p.PAddr, a.devices[int(p.DeviceID)].MemState) {
			panic(fmt.Sprintf("cold frame outside GPU%d", p.DeviceID))
		}
		a.pageTable.Insert(p)
		a.vAddrToPageMapping[pageKey{pid, p.VAddr}] = p
		published++
	}
	a.processMemoryStates[pid] = &processMemoryState{pid: pid, nextVAddr: first + n*size}
	return first
}
