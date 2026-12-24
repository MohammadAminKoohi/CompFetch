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
// BatchMigrationAllocator is an opt-in extension for 1..16 page 64 KiB-fragment
// super-migrations inside a single reservation/commit/abort epoch.
type BatchMigrationAllocator interface {
	ReserveBatchMigration(vm.MigrationToken, []uint64, float64) ([]vm.Page, error)
	CommitBatchMigration(vm.MigrationToken, float64) ([]vm.Page, error)
	AbortBatchMigration(vm.MigrationToken, string, float64) error
}

// LocalPoolAllocator is an opt-in extension for on-die fixed-pool frame swaps
// (LocalPoolDemote / LocalPoolPromote) without releasing outside the F-frame budget.
type LocalPoolAllocator interface {
	AllocateLocalPoolFrame(deviceID int) (uint64, error)
	ReleaseLocalPoolFrame(deviceID int, pAddr uint64) error
	CommitLocalPoolPromote(pid vm.PID, va uint64, dstPAddr uint64, now float64) (oldPAddr uint64, page vm.Page, err error)
}

type MigrationReservation struct {
	Token vm.MigrationToken
	Page  vm.Page
	Pages []vm.Page
}
type migrationReservation = MigrationReservation

func (a *memoryAllocatorImpl) ReserveMigration(t vm.MigrationToken, now float64) (page vm.Page, err error) {
	pages, err := a.ReserveBatchMigration(t, t.BatchVAddrs(), now)
	if err != nil {
		return vm.Page{}, err
	}
	return pages[0], nil
}

func (a *memoryAllocatorImpl) ReserveBatchMigration(t vm.MigrationToken, vaddrs []uint64, now float64) (pages []vm.Page, err error) {
	a.Lock()
	defer a.Unlock()
	m := vm.MigrationAuthority(a.pageTable)
	if m == nil || t.Validate() != nil {
		return nil, fmt.Errorf("missing/invalid migration authority")
	}
	if len(vaddrs) == 0 {
		vaddrs = t.BatchVAddrs()
	}
	if r, ok := a.reservations[t.Epoch]; ok {
		active := m.ActiveForToken(t)
		if r.Token == t && active != nil && active.Token == t {
			if len(r.Pages) > 0 {
				return append([]vm.Page(nil), r.Pages...), nil
			}
			return []vm.Page{r.Page}, nil
		}
		return nil, fmt.Errorf("reservation identity conflict")
	}
	if !m.CanReserve(t) {
		return nil, fmt.Errorf("stale or conflicting reservation")
	}
	d := a.devices[int(t.DestinationGPU)]
	if d == nil || d.Type != DeviceTypeGPU {
		return nil, fmt.Errorf("invalid destination GPU")
	}
	for _, va := range vaddrs {
		old, ok := a.vAddrToPageMapping[pageKey{t.PID, va}]
		if !ok || old.DeviceID != t.SourceGPU {
			return nil, fmt.Errorf("allocator source mismatch for %#x", va)
		}
		if len(vaddrs) == 1 && old.PAddr != t.SourcePA {
			return nil, fmt.Errorf("allocator source mismatch")
		}
	}
	var frames []uint64
	// reservePages already restores frames/cursors on allocator failure.
	func() {
		defer func() {
			if p := recover(); p != nil {
				err = fmt.Errorf("destination allocation failed: %v", p)
			}
		}()
		frames = a.reservePages(len(vaddrs), int(t.DestinationGPU))
	}()
	if err != nil {
		return nil, err
	}
	pages = make([]vm.Page, len(vaddrs))
	for i, va := range vaddrs {
		p := vm.Page{PID: t.PID, VAddr: va, PAddr: frames[i], PageSize: 4096, DeviceID: t.DestinationGPU, Valid: true, Unified: true}
		if !isPAddrOnDevice(p.PAddr, d.MemState) {
			for _, f := range frames {
				d.MemState.addSinglePAddr(f)
			}
			return nil, fmt.Errorf("reserved frame outside destination")
		}
		pages[i] = p
	}
	if e := m.ReserveBatch(t, pages, now); e != nil {
		for _, f := range frames {
			d.MemState.addSinglePAddr(f)
		}
		return nil, e
	}
	if a.reservations == nil {
		a.reservations = map[uint64]migrationReservation{}
	}
	res := migrationReservation{Token: t, Page: pages[0]}
	if len(pages) > 1 {
		res.Pages = append([]vm.Page(nil), pages...)
	}
	a.reservations[t.Epoch] = res
	return pages, nil
}
func (a *memoryAllocatorImpl) CommitMigration(t vm.MigrationToken, now float64) (vm.Page, error) {
	pages, err := a.CommitBatchMigration(t, now)
	if err != nil {
		return vm.Page{}, err
	}
	return pages[0], nil
}
func (a *memoryAllocatorImpl) CommitBatchMigration(t vm.MigrationToken, now float64) ([]vm.Page, error) {
	a.Lock()
	defer a.Unlock()
	m := vm.MigrationAuthority(a.pageTable)
	r, ok := a.reservations[t.Epoch]
	if m == nil || !ok || r.Token != t {
		return nil, fmt.Errorf("stale reservation commit")
	}
	vaddrs := t.BatchVAddrs()
	sourcePAs := make([]uint64, len(vaddrs))
	sourceSet := make(map[uint64]bool, len(vaddrs))
	for i, va := range vaddrs {
		old, exists := a.vAddrToPageMapping[pageKey{t.PID, va}]
		if !exists || old.DeviceID != t.SourceGPU || (len(vaddrs) == 1 && old.PAddr != t.SourcePA) {
			return nil, fmt.Errorf("source allocation mismatch")
		}
		sourcePAs[i] = old.PAddr
		sourceSet[old.PAddr] = true
	}
	if m.LifecycleEnabled() {
		for key, p := range a.vAddrToPageMapping {
			if sourceSet[p.PAddr] && (key.PID != t.PID || !t.ContainsVAddr(key.VAddr)) {
				return nil, fmt.Errorf("source frame has another logical binding")
			}
		}
		for _, pending := range a.reservations {
			for _, pp := range pending.allPages() {
				if sourceSet[pp.PAddr] {
					return nil, fmt.Errorf("source frame is reserved")
				}
			}
		}
	}
	committed, e := m.CommitBatch(t, now)
	if e != nil {
		return nil, e
	}
	for _, p := range committed {
		a.vAddrToPageMapping[pageKey{t.PID, p.VAddr}] = p
	}
	if m.LifecycleEnabled() {
		if e := m.ReleaseSources(t, now, func(pas []uint64) {
			for _, pa := range pas {
				a.devices[int(t.SourceGPU)].MemState.addSinglePAddr(pa)
			}
		}); e != nil {
			return nil, e
		}
	}
	delete(a.reservations, t.Epoch)
	return committed, nil
}
func (a *memoryAllocatorImpl) AbortMigration(t vm.MigrationToken, reason string, now float64) error {
	return a.AbortBatchMigration(t, reason, now)
}
func (a *memoryAllocatorImpl) AbortBatchMigration(t vm.MigrationToken, reason string, now float64) error {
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
		for _, p := range r.allPages() {
			a.devices[int(p.DeviceID)].MemState.addSinglePAddr(p.PAddr)
		}
		delete(a.reservations, t.Epoch)
	}
	return nil
}

func (r migrationReservation) allPages() []vm.Page {
	if len(r.Pages) > 0 {
		return r.Pages
	}
	return []vm.Page{r.Page}
}

func (a *memoryAllocatorImpl) AllocateLocalPoolFrame(deviceID int) (uint64, error) {
	a.Lock()
	defer a.Unlock()
	d := a.devices[deviceID]
	if d == nil || d.Type != DeviceTypeGPU {
		return 0, fmt.Errorf("invalid GPU device %d", deviceID)
	}
	var pa uint64
	var err error
	func() {
		defer func() {
			if p := recover(); p != nil {
				err = fmt.Errorf("local pool frame unavailable: %v", p)
			}
		}()
		pa = a.reservePages(1, deviceID)[0]
	}()
	return pa, err
}

func (a *memoryAllocatorImpl) ReleaseLocalPoolFrame(deviceID int, pAddr uint64) error {
	a.Lock()
	defer a.Unlock()
	d := a.devices[deviceID]
	if d == nil || d.Type != DeviceTypeGPU || pAddr == 0 || pAddr%4096 != 0 || !isPAddrOnDevice(pAddr, d.MemState) {
		return fmt.Errorf("invalid local pool frame release")
	}
	d.MemState.addSinglePAddr(pAddr)
	return nil
}

func (a *memoryAllocatorImpl) CommitLocalPoolPromote(pid vm.PID, va uint64, dstPAddr uint64, now float64) (uint64, vm.Page, error) {
	a.Lock()
	defer a.Unlock()
	m := vm.MigrationAuthority(a.pageTable)
	if m == nil {
		return 0, vm.Page{}, fmt.Errorf("missing migration authority")
	}
	old, ok := a.vAddrToPageMapping[pageKey{pid, va}]
	if !ok {
		return 0, vm.Page{}, fmt.Errorf("local pool promote page not found")
	}
	page, err := m.LocalPoolPromoteCommit(pid, va, dstPAddr, now)
	if err != nil {
		return 0, vm.Page{}, err
	}
	a.vAddrToPageMapping[pageKey{pid, va}] = page
	return old.PAddr, page, nil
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
