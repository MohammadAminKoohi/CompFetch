package internal

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"sort"
)

// MigrationAllocator is the opt-in single-page capability. Ordinary allocation
// APIs and mocks retain their interfaces. Lifecycle mode releases a source
// frame only through the epoch authority's checked retirement barrier.
type MigrationAllocator interface {
	ReserveMigration(vm.MigrationToken, float64) (vm.Page, error)
	CommitMigration(vm.MigrationToken, float64) (vm.Page, error)
	AbortMigration(vm.MigrationToken, string, float64) error
	MigrationReservations() []MigrationReservation
}
type MigrationReservation struct {
	Token vm.MigrationToken
	Page  vm.Page
}
type migrationReservation = MigrationReservation

func (a *memoryAllocatorImpl) ReserveMigration(t vm.MigrationToken, now float64) (page vm.Page, err error) {
	a.Lock()
	defer a.Unlock()
	m := vm.MigrationAuthority(a.pageTable)
	if m == nil || t.Validate() != nil {
		return page, fmt.Errorf("missing/invalid migration authority")
	}
	if r, ok := a.reservations[t.Epoch]; ok {
		active := m.Active()
		if r.Token == t && active != nil && active.Token == t {
			return r.Page, nil
		}
		return page, fmt.Errorf("reservation identity conflict")
	}
	if !m.CanReserve(t) {
		return page, fmt.Errorf("stale or conflicting reservation")
	}
	d := a.devices[int(t.DestinationGPU)]
	if d == nil || d.Type != DeviceTypeGPU {
		return page, fmt.Errorf("invalid destination GPU")
	}
	old, ok := a.vAddrToPageMapping[pageKey{t.PID, t.VAddr}]
	if !ok || old.PAddr != t.SourcePA || old.DeviceID != t.SourceGPU {
		return page, fmt.Errorf("allocator source mismatch")
	}
	var frames []uint64
	// reservePages already restores frames/cursors on allocator failure. Report
	// explicit rejection without publishing a partial mapping or cursor change.
	func() {
		defer func() {
			if p := recover(); p != nil {
				err = fmt.Errorf("destination allocation failed: %v", p)
			}
		}()
		frames = a.reservePages(1, int(t.DestinationGPU))
	}()
	if err != nil {
		return page, err
	}
	page = vm.Page{PID: t.PID, VAddr: t.VAddr, PAddr: frames[0], PageSize: t.PageBytes, DeviceID: t.DestinationGPU, Valid: true, Unified: true}
	if !isPAddrOnDevice(page.PAddr, d.MemState) {
		d.MemState.addSinglePAddr(page.PAddr)
		return vm.Page{}, fmt.Errorf("reserved frame outside destination")
	}
	if e := m.Reserve(t, page, now); e != nil {
		d.MemState.addSinglePAddr(page.PAddr)
		return vm.Page{}, e
	}
	if a.reservations == nil {
		a.reservations = map[uint64]migrationReservation{}
	}
	a.reservations[t.Epoch] = migrationReservation{t, page}
	return page, nil
}
func (a *memoryAllocatorImpl) CommitMigration(t vm.MigrationToken, now float64) (vm.Page, error) {
	a.Lock()
	defer a.Unlock()
	m := vm.MigrationAuthority(a.pageTable)
	r, ok := a.reservations[t.Epoch]
	if m == nil || !ok || r.Token != t {
		return vm.Page{}, fmt.Errorf("stale reservation commit")
	}
	if m.LifecycleEnabled() {
		old, exists := a.vAddrToPageMapping[pageKey{t.PID, t.VAddr}]
		if !exists || old.PAddr != t.SourcePA || old.DeviceID != t.SourceGPU {
			return vm.Page{}, fmt.Errorf("source allocation mismatch")
		}
		for key, p := range a.vAddrToPageMapping {
			if p.PAddr == t.SourcePA && key != (pageKey{t.PID, t.VAddr}) {
				return vm.Page{}, fmt.Errorf("source frame has another logical binding")
			}
		}
		for _, pending := range a.reservations {
			if pending.Page.PAddr == t.SourcePA {
				return vm.Page{}, fmt.Errorf("source frame is reserved")
			}
		}
	}
	p, e := m.Commit(t, now)
	if e != nil {
		return vm.Page{}, e
	}
	a.vAddrToPageMapping[pageKey{t.PID, t.VAddr}] = p
	if m.LifecycleEnabled() {
		if e := m.ReleaseSource(t, now, func() { a.devices[int(t.SourceGPU)].MemState.addSinglePAddr(t.SourcePA) }); e != nil {
			return vm.Page{}, e
		}
	}
	delete(a.reservations, t.Epoch)
	return p, nil
}
func (a *memoryAllocatorImpl) AbortMigration(t vm.MigrationToken, reason string, now float64) error {
	a.Lock()
	defer a.Unlock()
	m := vm.MigrationAuthority(a.pageTable)
	if m == nil || !m.CanAbort(t) {
		return fmt.Errorf("no safe pre-copy abort")
	}
	r, ok := a.reservations[t.Epoch]
	if ok && r.Token != t {
		return fmt.Errorf("stale reservation abort")
	}
	if e := m.Abort(t, reason, now); e != nil {
		return e
	}
	if ok {
		a.devices[int(r.Page.DeviceID)].MemState.addSinglePAddr(r.Page.PAddr)
		delete(a.reservations, t.Epoch)
	}
	return nil
}
func (a *memoryAllocatorImpl) MigrationReservations() []MigrationReservation {
	a.Lock()
	defer a.Unlock()
	r := make([]MigrationReservation, 0, len(a.reservations))
	for _, p := range a.reservations {
		r = append(r, p)
	}
	sort.Slice(r, func(i, j int) bool { return r[i].Token.Epoch < r[j].Token.Epoch })
	return r
}
