package internal

// AvailablePages is a locked snapshot, not an allocation/reservation. Unknown
// memory-state implementations stay unknown instead of inventing capacity.
func (a *memoryAllocatorImpl) AvailablePages(gpu int) (uint64, bool) {
	a.Lock()
	defer a.Unlock()
	d := a.devices[gpu]
	if d == nil || d.Type != DeviceTypeGPU {
		return 0, false
	}
	switch s := d.MemState.(type) {
	case *deviceMemoryStateImpl:
		return uint64(len(s.availablePAddrs)), true
	case *deviceBuddyMemoryState:
		var pages uint64
		for i, free := range s.freeList {
			pages += uint64(free.Len()) * ((s.storageSize >> uint(i)) >> s.log2PageSize)
		}
		return pages, true
	}
	return 0, false
}
