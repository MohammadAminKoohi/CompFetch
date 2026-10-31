package mmu

import (
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

type visibilityLookupProbe struct {
	vm.PageTable
	lookups int
}

func (p *visibilityLookupProbe) Find(pid vm.PID, va uint64) (vm.Page, bool) {
	p.lookups++
	return p.PageTable.Find(pid, va)
}

func TestDemandVisibilityMMUNegativeDoesNotLookupGlobalPT(t *testing.T) {
	pt := vm.NewPageTable(12)
	m := MakeBuilder().WithEngine(sim.NewSerialEngine()).WithPageTable(pt).Build("NegativeVisibility")
	if err := m.EnableDemandVisibility(vm.DefaultDemandVisibilityConfig(2)); err != nil {
		t.Fatal(err)
	}
	// The real service already rejected this unknown PID without querying the
	// global table. Building its negative ACK must not create a lazy process
	// table either. The probe observes only the MMU's response-building lookup.
	probe := &visibilityLookupProbe{PageTable: pt}
	m.pageTable = probe
	sender := &repairSender{capacity: 1}
	m.topSender = sender
	req := vm.TranslationReqBuilder{}.WithPID(99).WithVAddr(4096).WithDeviceID(2).Build()
	m.walkingTranslations = []transaction{{req: req}}
	m.walkPageTable(0)
	if probe.lookups != 0 {
		t.Fatalf("negative response performed %d unnecessary global lookups; unknown PIDs grow lazy process tables", probe.lookups)
	}
	if len(sender.messages) != 1 || len(m.walkingTranslations) != 0 {
		t.Fatal("negative request did not complete exactly once")
	}
	rsp := sender.messages[0].(*vm.TranslationRsp)
	if rsp.RespondTo != req.ID || rsp.Fault != "unregistered_or_unsupported" || rsp.Visibility != nil {
		t.Fatal("negative identity/proof", rsp)
	}
	s := m.Visibility.Snapshot()
	if s.Pending != 0 || s.Waiters != 0 || s.Failures != 1 || s.Completed != 1 {
		t.Fatal("negative resources", s)
	}
}

func TestDemandVisibilityMMUBackpressure(t *testing.T) {
	pt := vm.NewPageTable(12)
	for i := uint64(1); i <= 3; i++ {
		pt.Insert(vm.Page{PID: 1, VAddr: i * 4096, PAddr: (i + 10) * 4096, PageSize: 4096, DeviceID: 1, Valid: true})
	}
	m := MakeBuilder().WithEngine(sim.NewSerialEngine()).WithPageTable(pt).Build("Visibility")
	c := vm.DefaultDemandVisibilityConfig(2)
	c.LatencyCycles = 3
	c.MaxServices = 1
	c.MaxWaiters = 2
	if e := m.EnableDemandVisibility(c); e != nil {
		t.Fatal(e)
	}
	for i := uint64(1); i <= 3; i++ {
		if _, e := m.Visibility.RegisterPage(1, i*4096, true); e != nil {
			t.Fatal(e)
		}
	}
	sender := &repairSender{capacity: 1}
	m.topSender = sender
	req := func(va, gpu uint64) *vm.TranslationReq {
		return vm.TranslationReqBuilder{}.WithPID(1).WithVAddr(va).WithDeviceID(gpu).Build()
	}
	a, b, other := req(4096, 2), req(8192, 2), req(12288, 1)
	m.walkingTranslations = []transaction{{req: a}, {req: b}, {req: other}}
	m.walkPageTable(0)
	if len(sender.messages) != 1 || sender.messages[0].(*vm.TranslationRsp).RespondTo != other.ID || len(m.walkingTranslations) != 1 {
		t.Fatal("unrelated ready page did not progress past full service queue")
	}
	for i := 1; i <= 3; i++ {
		m.Tick(sim.VTimeInSec(i))
	}
	s := m.Visibility.Snapshot()
	if s.Grants != 0 || s.Pending != 1 || s.Waiters != 1 {
		t.Fatal("full sender released service/holder", s)
	}
	sender.Clear()
	m.Tick(4)
	if len(sender.messages) != 1 || sender.messages[0].(*vm.TranslationRsp).RespondTo != a.ID {
		t.Fatal("blocked response not retried")
	}
	sender.Clear()
	m.Tick(5)
	for i := 6; i <= 8; i++ {
		m.Tick(sim.VTimeInSec(i))
	}
	if len(sender.messages) != 1 || sender.messages[0].(*vm.TranslationRsp).RespondTo != b.ID {
		t.Fatal("queue-full walker stranded")
	}
	sender.Clear()
	m.walkingTranslations = []transaction{{req: a}}
	m.walkPageTable(9)
	if len(sender.messages) != 0 || len(m.walkingTranslations) != 0 {
		t.Fatal("duplicate completed translation responded twice")
	}
	s = m.Visibility.Snapshot()
	if s.Pending != 0 || s.Waiters != 0 || s.Completed != 3 || s.Grants != 2 || s.Duplicates != 1 {
		t.Fatal("service accounting", s)
	}
}
