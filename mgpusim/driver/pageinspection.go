package driver

import "github.com/sarchlab/akita/v3/mem/vm"

// InspectBinding/AvailablePages are serial-event/quiescent observations only.
func (d *Driver) InspectBinding(pid vm.PID, va uint64) (vm.Page, vm.MappingIdentity, bool) {
	return vm.LookupPageBinding(d.pageTable, pid, va)
}
func (d *Driver) AvailablePages(gpu int) (uint64, bool) {
	if a, ok := d.memAllocator.(interface{ AvailablePages(int) (uint64, bool) }); ok {
		return a.AvailablePages(gpu)
	}
	return 0, false
}
