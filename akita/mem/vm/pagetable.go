package vm

import (
	"container/list"
	"math"
	"sync"
)

// PID stands for Process ID.
type PID uint32

// A Page is an entry in the page table, maintaining the information about how
// to translate a virtual address to a physical address.
type Page struct {
	PID         PID
	PAddr       uint64
	VAddr       uint64
	PageSize    uint64
	Valid       bool
	DeviceID    uint64
	Unified     bool
	IsMigrating bool
	IsPinned    bool
}

// A PageTable holds the a list of pages.
type PageTable interface {
	Insert(page Page)
	Remove(pid PID, vAddr uint64)
	Find(pid PID, Addr uint64) (Page, bool)
	Update(page Page)
}

// NewPageTable creates a new PageTable.
func NewPageTable(log2PageSize uint64) PageTable {
	return &pageTableImpl{
		log2PageSize: log2PageSize,
		tables:       make(map[PID]*processTable),
		bindings:     make(map[bindingKey]bindingIdentity),
	}
}

// pageTableImpl is the default implementation of a Page Table
type pageTableImpl struct {
	migrations  *MigrationEpochs
	visibility  *DemandVisibility // same optional grant authority, not another page table.
	bindings    map[bindingKey]bindingIdentity
	birthSerial uint64
	sync.Mutex
	log2PageSize  uint64
	tables        map[PID]*processTable
	mutationGuard func(PID, uint64) error // nil in the baseline; installed before use.
}

type bindingKey struct {
	pid PID
	va  uint64
}
type bindingIdentity struct{ allocation, version uint64 }

// Binding identity is host correctness metadata, not modeled counter hardware.
// Only live entries are retained; a monotone allocation serial prevents reuse.
func (pt *pageTableImpl) binding(pid PID, va uint64) bindingIdentity {
	pt.Lock()
	defer pt.Unlock()
	return pt.bindings[bindingKey{pid, pt.alignToPage(va)}]
}

// CheckPageMutation permits a narrow opt-in stationary-lifetime guard. Allocators
// preflight a complete range before reserving/releasing any frame.
func CheckPageMutation(pt PageTable, pid PID, va uint64) error {
	if p, ok := pt.(*pageTableImpl); ok && p.mutationGuard != nil {
		return p.mutationGuard(pid, p.alignToPage(va))
	}
	return nil
}

func (pt *pageTableImpl) getTable(pid PID) *processTable {
	pt.Lock()
	defer pt.Unlock()

	table, found := pt.tables[pid]
	if !found {
		table = &processTable{
			entries:      list.New(),
			entriesTable: make(map[uint64]*list.Element),
		}
		pt.tables[pid] = table
	}

	return table
}

func (pt *pageTableImpl) alignToPage(addr uint64) uint64 {
	return (addr >> pt.log2PageSize) << pt.log2PageSize
}

// Insert put a new page into the PageTable
func (pt *pageTableImpl) Insert(page Page) {
	if err := CheckPageMutation(pt, page.PID, page.VAddr); err != nil {
		panic(err)
	}
	table := pt.getTable(page.PID)
	pt.Lock()
	defer pt.Unlock()
	if pt.birthSerial == math.MaxUint64 {
		panic("allocation generation exhausted")
	}
	table.insert(page)
	pt.birthSerial++
	pt.bindings[bindingKey{page.PID, page.VAddr}] = bindingIdentity{pt.birthSerial, 1}
}

// Remove removes the entry in the page table that contains the target
// address.
func (pt *pageTableImpl) Remove(pid PID, vAddr uint64) {
	if err := CheckPageMutation(pt, pid, vAddr); err != nil {
		panic(err)
	}
	table := pt.getTable(pid)
	pt.Lock()
	defer pt.Unlock()
	table.remove(vAddr)
	delete(pt.bindings, bindingKey{pid, vAddr})
}

// Find returns the page that contains the given virtual address. The bool
// return value invicates if the page is found or not.
func (pt *pageTableImpl) Find(pid PID, vAddr uint64) (Page, bool) {
	table := pt.getTable(pid)
	vAddr = pt.alignToPage(vAddr)
	return table.find(vAddr)
}

// Update changes the field of an existing page. The PID and the VAddr field
// will be used to locate the page to update.
func (pt *pageTableImpl) Update(page Page) {
	if err := CheckPageMutation(pt, page.PID, page.VAddr); err != nil {
		panic(err)
	}
	table := pt.getTable(page.PID)
	pt.Lock()
	defer pt.Unlock()
	old, found := table.find(page.VAddr)
	key := bindingKey{page.PID, page.VAddr}
	identity := pt.bindings[key]
	changed := found && (old.PAddr != page.PAddr || old.DeviceID != page.DeviceID || old.PageSize != page.PageSize || old.Valid != page.Valid || old.Unified != page.Unified)
	if changed && identity.version == math.MaxUint64 {
		panic("mapping generation exhausted")
	}
	table.update(page)
	if changed {
		identity.version++
		pt.bindings[key] = identity
	}
}

type processTable struct {
	sync.Mutex
	entries      *list.List
	entriesTable map[uint64]*list.Element
}

func (t *processTable) insert(page Page) {
	t.Lock()
	defer t.Unlock()

	t.pageMustNotExist(page.VAddr)

	elem := t.entries.PushBack(page)
	t.entriesTable[page.VAddr] = elem
}

func (t *processTable) remove(vAddr uint64) {
	t.Lock()
	defer t.Unlock()

	t.pageMustExist(vAddr)

	elem := t.entriesTable[vAddr]
	t.entries.Remove(elem)
	delete(t.entriesTable, vAddr)
}

func (t *processTable) update(page Page) {
	t.Lock()
	defer t.Unlock()

	t.pageMustExist(page.VAddr)

	elem := t.entriesTable[page.VAddr]
	elem.Value = page
}

func (t *processTable) find(vAddr uint64) (Page, bool) {
	t.Lock()
	defer t.Unlock()

	elem, found := t.entriesTable[vAddr]
	if found {
		return elem.Value.(Page), true
	}

	return Page{}, false
}

func (t *processTable) pageMustExist(vAddr uint64) {
	_, found := t.entriesTable[vAddr]
	if !found {
		panic("page does not exist")
	}
}

func (t *processTable) pageMustNotExist(vAddr uint64) {
	_, found := t.entriesTable[vAddr]
	if found {
		panic("page exist")
	}
}
