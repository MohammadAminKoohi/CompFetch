package mmu

import (
	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

// A bounded sender makes capacity failures observable without changing time.
type repairSender struct {
	capacity int
	messages []sim.Msg
}

func (s *repairSender) CanSend(n int) bool { return len(s.messages)+n <= s.capacity }
func (s *repairSender) Send(m sim.Msg) {
	if !s.CanSend(1) {
		panic("response buffer overflow")
	}
	s.messages = append(s.messages, m)
}
func (s *repairSender) Clear()                   { s.messages = nil }
func (s *repairSender) Tick(sim.VTimeInSec) bool { return false }

func TestRepairR1(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	pt := vm.NewPageTable(12)
	m := MakeBuilder().WithEngine(sim.NewSerialEngine()).WithPageTable(pt).Build("Repair")
	sender := &repairSender{capacity: 1}
	m.topSender = sender
	old := vm.Page{PID: 1, VAddr: 4096, PAddr: 8192, PageSize: 4096, Valid: true, Unified: true, DeviceID: 1, IsMigrating: true}
	pt.Insert(old)
	req := func(pid vm.PID, va uint64) *vm.TranslationReq {
		return vm.TranslationReqBuilder{}.WithPID(pid).WithVAddr(va).WithDeviceID(2).Build()
	}
	first := req(1, 4096)
	m.currentOnDemandMigration = transaction{req: first, page: old}
	m.isDoingMigration = true
	// The actual driver replaces both the physical frame and owner before copy.
	dest := old
	dest.PAddr = 32768
	dest.DeviceID = 2
	pt.Update(dest)
	waiters := []*vm.TranslationReq{req(1, 4096), req(1, 4096), req(1, 4096)}
	for _, r := range waiters {
		m.walkingTranslations = append(m.walkingTranslations, transaction{req: r})
	}
	m.walkPageTable(1)
	if len(m.migrationQueue) != 3 || m.sendMigrationToDriver(2) || len(sender.messages) != 0 {
		t.Fatal("active page escaped copy barrier")
	}
	if got := m.markPageAsNotMigratingIfNotInTheMigrationQueue(dest); !got.IsMigrating {
		t.Fatal("active copy lost state")
	}
	// Same VA in another process must not be mistaken for the active page.
	other := old
	other.PID = 2
	other.DeviceID = 2
	other.IsMigrating = false
	pt.Insert(other)
	m.walkingTranslations = []transaction{{req: req(2, 4096)}}
	m.walkPageTable(3)
	if len(sender.messages) != 1 {
		t.Fatal("unrelated PID did not progress")
	}
	sender.Clear()
	other.VAddr = 8192
	pt.Insert(other)
	m.walkingTranslations = []transaction{{req: req(2, 8192)}}
	m.walkPageTable(4)
	if len(sender.messages) != 1 {
		t.Fatal("unrelated page did not progress")
	}
	port := NewMockPort(ctrl)
	m.migrationPort = port
	done := vm.NewPageMigrationRspFromDriver(5, nil, nil)
	port.EXPECT().Peek().Return(done).Times(2)
	// A full buffer must retain completion and active state for retry.
	if m.processMigrationReturn(5) || !m.isDoingMigration {
		t.Fatal("completion ignored capacity")
	}
	sender.Clear()
	port.EXPECT().Retrieve(sim.VTimeInSec(6)).Return(done)
	if !m.processMigrationReturn(6) {
		t.Fatal("completion not retried")
	}
	all := []sim.Msg{sender.messages[0]}
	sender.Clear()
	for range waiters {
		if !m.sendMigrationToDriver(7) {
			t.Fatal("waiter stranded")
		}
		if m.sendMigrationToDriver(7) {
			t.Fatal("full sender accepted second response")
		}
		all = append(all, sender.messages...)
		sender.Clear()
	}
	counts := map[string]int{}
	for _, message := range all {
		r := message.(*vm.TranslationRsp)
		counts[r.RespondTo]++
		if r.Page.PAddr != dest.PAddr || r.Page.IsMigrating || !r.Page.IsPinned {
			t.Fatalf("incorrect completed mapping: %+v", r.Page)
		}
	}
	for _, r := range append(waiters, first) {
		if counts[r.ID] != 1 {
			t.Fatalf("request %s completion count %d", r.ID, counts[r.ID])
		}
	}
	if len(m.migrationQueue) != 0 || m.isDoingMigration {
		t.Fatal("migration bookkeeping not drained")
	}
}
