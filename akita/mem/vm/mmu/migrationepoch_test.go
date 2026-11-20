package mmu

import (
	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

// Unit isolation of the MMU boundary and bounded response sender. Integration
// tests independently exercise the real driver/CP/PMC acknowledgement barriers.
func TestP7CEpochMMUWaitersAndBackpressure(t *testing.T) {
	c := gomock.NewController(t)
	defer c.Finish()
	pt := vm.NewPageTable(12)
	old := vm.Page{PID: 1, VAddr: 4096, PAddr: 8192, PageSize: 4096, Valid: true, Unified: true, DeviceID: 1}
	pt.Insert(old)
	other := old
	other.PID = 2
	other.Unified = false
	other.DeviceID = 2
	other.PAddr = 16384
	pt.Insert(other)
	m := MakeBuilder().WithEngine(sim.NewSerialEngine()).WithPageTable(pt).Build("EpochMMU")
	if e := m.EnableMigrationEpochs(vm.DefaultMigrationConfig(2)); e != nil {
		t.Fatal(e)
	}
	s := &repairSender{capacity: 1}
	m.topSender = s
	port, provider, wrong := NewMockPort(c), NewMockPort(c), NewMockPort(c)
	m.migrationPort = port
	m.MigrationServiceProvider = provider
	request := func(pid vm.PID) *vm.TranslationReq {
		return vm.TranslationReqBuilder{}.WithPID(pid).WithVAddr(4096).WithDeviceID(2).Build()
	}
	first := request(1)
	m.walkingTranslations = []transaction{{req: first}}
	m.walkPageTable(0)
	var root *vm.PageMigrationReqToDriver
	port.EXPECT().Send(gomock.Any()).DoAndReturn(func(msg sim.Msg) *sim.SendError { root = msg.(*vm.PageMigrationReqToDriver); return sim.NewSendError() })
	if !m.sendEpochMigration(1) || root == nil {
		t.Fatal("epoch not admitted")
	}
	k := *root.Epoch
	port.EXPECT().Send(root).Return(nil)
	if !m.sendEpochMigration(2) || m.Epochs.Active().Token != k {
		t.Fatal("backpressure regenerated epoch")
	}
	var waiters []*vm.TranslationReq
	for i := 0; i < 3; i++ {
		r := request(1)
		waiters = append(waiters, r)
		m.walkingTranslations = append(m.walkingTranslations, transaction{req: r})
	}
	m.walkPageTable(3)
	if len(m.migrationQueue) != 3 || m.sendEpochMigration(3) || len(s.messages) != 0 {
		t.Fatal("active migration leaked translation")
	}
	m.walkingTranslations = []transaction{{req: request(2)}}
	m.walkPageTable(3)
	if len(s.messages) != 1 {
		t.Fatal("unrelated process blocked")
	}
	pending := old
	pending.DeviceID = 2
	pending.PAddr = 32768
	if e := m.Epochs.Reserve(k, pending, 4); e != nil {
		t.Fatal(e)
	}
	for i, stage := range []string{"drained", "invalidated", "copy_started", "copy_complete", "gpu_restarted", "rdma_restarted"} {
		bytes := uint64(0)
		if stage == "copy_complete" {
			bytes = 4096
		}
		if e := m.Epochs.Advance(k, stage, float64(i+5), bytes); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := m.Epochs.Commit(k, 11); e != nil {
		t.Fatal(e)
	}
	// Correct token and RespondTo still cannot authorize a different responder.
	bad := vm.NewPageMigrationRspFromDriver(12, wrong, port)
	bad.Epoch = &k
	bad.RespondTo = root.ID
	port.EXPECT().Peek().Return(bad)
	port.EXPECT().Retrieve(sim.VTimeInSec(12)).Return(bad)
	if !m.processEpochReturn(12) || !m.isDoingMigration || m.RejectedEpochCompletions != 1 {
		t.Fatal("wrong responder accepted")
	}
	rsp := vm.NewPageMigrationRspFromDriver(13, provider, port)
	rsp.Epoch = &k
	rsp.RespondTo = root.ID
	port.EXPECT().Peek().Return(rsp)
	if m.processEpochReturn(13) || !m.isDoingMigration {
		t.Fatal("full response buffer consumed terminal")
	}
	s.Clear()
	port.EXPECT().Peek().Return(rsp)
	port.EXPECT().Retrieve(sim.VTimeInSec(14)).Return(rsp)
	if !m.processEpochReturn(14) {
		t.Fatal("terminal not retried")
	}
	all := append([]sim.Msg{}, s.messages...)
	s.Clear()
	for range waiters {
		if !m.sendEpochMigration(15) {
			t.Fatal("waiter lost")
		}
		if m.sendEpochMigration(15) {
			t.Fatal("response buffer overrun")
		}
		all = append(all, s.messages...)
		s.Clear()
	}
	counts := map[string]int{}
	for _, msg := range all {
		r := msg.(*vm.TranslationRsp)
		counts[r.RespondTo]++
		if r.Page.PAddr != pending.PAddr || r.Page.IsMigrating || !r.Page.IsPinned || r.Mapping == nil || r.Mapping.Version != 2 {
			t.Fatal("incorrect committed mapping", r)
		}
	}
	for _, r := range append(waiters, first) {
		if counts[r.ID] != 1 {
			t.Fatal("completion count", r.ID, counts[r.ID])
		}
	}
	if m.Epochs.Active() != nil || len(m.migrationQueue) != 0 {
		t.Fatal("temporary state remains")
	}
}

// Isolate the pre-command negative terminal boundary, including a translation
// arriving after the real authority has entered aborted but before MMU finish.
func TestP7CEpochMMUAbortWaiters(t *testing.T) {
	c := gomock.NewController(t)
	defer c.Finish()
	pt := vm.NewPageTable(12)
	old := vm.Page{PID: 1, VAddr: 4096, PAddr: 8192, PageSize: 4096, Valid: true, Unified: true, DeviceID: 1}
	pt.Insert(old)
	m := MakeBuilder().WithEngine(sim.NewSerialEngine()).WithPageTable(pt).Build("AbortMMU")
	if e := m.EnableMigrationEpochs(vm.DefaultMigrationConfig(2)); e != nil {
		t.Fatal(e)
	}
	port, provider := NewMockPort(c), NewMockPort(c)
	m.migrationPort = port
	m.MigrationServiceProvider = provider
	sender := &repairSender{capacity: 1}
	m.topSender = sender
	req := func() *vm.TranslationReq {
		return vm.TranslationReqBuilder{}.WithPID(1).WithVAddr(4096).WithDeviceID(2).Build()
	}
	first := req()
	k, e := m.Epochs.Begin(1, 4096, 2, first.ID, 0)
	if e != nil {
		t.Fatal(e)
	}
	root := vm.NewPageMigrationReqToDriver(0, port, provider)
	root.ID = "actual-abort-parent"
	root.Epoch = &k
	if e = m.Epochs.BindProtocol(k, root.ID); e != nil {
		t.Fatal(e)
	}
	m.isDoingMigration = true
	m.currentOnDemandMigration = transaction{req: first, page: old, migration: root}
	before := req()
	m.walkingTranslations = []transaction{{req: before}}
	m.walkPageTable(1)
	if e = m.Epochs.Abort(k, "pre-command OOM", 2); e != nil {
		t.Fatal(e)
	}
	during := req()
	m.walkingTranslations = []transaction{{req: during}}
	m.walkPageTable(3)
	rsp := vm.NewPageMigrationRspFromDriver(4, provider, port)
	rsp.Epoch = &k
	rsp.RespondTo = root.ID
	rsp.Fault = "pre-command OOM"
	port.EXPECT().Peek().Return(rsp)
	port.EXPECT().Retrieve(sim.VTimeInSec(4)).Return(rsp)
	if !m.processEpochReturn(4) {
		t.Fatal("negative terminal not accepted")
	}
	all := append([]sim.Msg{}, sender.messages...)
	sender.Clear()
	for i := 0; i < 2; i++ {
		if !m.sendEpochMigration(5) {
			t.Fatal("aborted waiter lost")
		}
		all = append(all, sender.messages...)
		sender.Clear()
	}
	counts := map[string]int{}
	for _, msg := range all {
		r := msg.(*vm.TranslationRsp)
		if r.Fault != "pre-command OOM" || r.Page.Valid {
			t.Fatal("abort became successful translation")
		}
		counts[r.RespondTo]++
	}
	for _, r := range []*vm.TranslationReq{first, before, during} {
		if counts[r.ID] != 1 {
			t.Fatal("negative completion count", r.ID, counts[r.ID])
		}
	}
	p, _, _ := vm.LookupPageBinding(pt, 1, 4096)
	if p != old || m.Epochs.Active() != nil || len(m.migrationQueue) != 0 {
		t.Fatal("abort damaged source or retained waiters", p)
	}
}
