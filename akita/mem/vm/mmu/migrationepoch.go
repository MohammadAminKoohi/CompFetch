package mmu

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/akita/v3/tracing"
)

// EnableMigrationEpochs is cold setup on the existing shared MMU. Nil is the
// original path. Stationary registered visibility pages remain non-moving.
func (m *MMU) EnableMigrationEpochs(cfg vm.MigrationConfig) error {
	if m.Epochs != nil || m.isDoingMigration || len(m.walkingTranslations) > 0 || len(m.migrationQueue) > 0 || m.epochTranslationObserved {
		return fmt.Errorf("migration hierarchy not cold")
	}
	v, e := vm.NewMigrationEpochs(m.pageTable, cfg)
	if e != nil {
		return e
	}
	m.Epochs = v
	for i := 1; i <= cfg.GPUs; i++ {
		m.EpochGPUs = append(m.EpochGPUs, uint64(i))
	}
	return nil
}
func (m *MMU) sendEpochFault(now sim.VTimeInSec, t transaction, reason string) bool {
	if t.req.PolicyAction != "" {
		return m.replyAction(now, t.req.ID, vm.Page{}, nil, reason)
	}
	if !m.topSender.CanSend(1) {
		return false
	}
	q := t.req
	p := vm.Page{PID: q.PID, VAddr: q.VAddr, PageSize: 4096}
	m.topSender.Send(vm.TranslationRspBuilder{}.WithSendTime(now).WithSrc(m.topPort).WithDst(q.Src).WithRspTo(q.ID).WithPage(p).WithFault(reason).Build())
	if m.NumHooks() > 0 {
		m.InvokeHook(sim.HookCtx{Domain: m, Pos: vm.HookEpochTranslationFailure, Item: vm.EpochTranslationFailure{Req: q, Reason: reason}})
	}
	tracing.TraceReqComplete(q, m)
	return true
}
func (m *MMU) sendEpochMigration(now sim.VTimeInSec) bool {
	if m.epochRequestPending != nil {
		return m.tryEpochRequest(now)
	}
	index := -1
	for i, t := range m.migrationQueue {
		if t.fault != "" {
			index = i
			break
		}
		p, b, found := vm.LookupPageBinding(m.pageTable, t.req.PID, t.req.VAddr)
		if !found || b.Allocation != t.binding.Allocation {
			m.migrationQueue[i].fault = "stale_allocation"
			index = i
			break
		}
		if m.pageHasActiveMigration(p) {
			continue
		}
		if m.isDoingMigration && m.Epochs.MaxConcurrentEpochs() <= 1 && m.epochDestination(t.req) != p.DeviceID && !p.IsPinned {
			continue
		}
		if m.isDoingMigration && m.Epochs.MaxConcurrentEpochs() > 1 {
			vaddrs := m.epochVAddrs(t.req)
			participants := m.epochParticipants(t.req, p.DeviceID, m.epochDestination(t.req), vaddrs)
			if m.Epochs.CheckDisjoint(participants, t.req.PID, vaddrs) != nil {
				continue
			}
		}
		index = i
		break
	}
	if index < 0 {
		return false
	}
	t := m.migrationQueue[index]
	q := t.req
	if t.fault != "" {
		if !m.sendEpochFault(now, t, t.fault) {
			return false
		}
		m.migrationQueue = append(m.migrationQueue[:index], m.migrationQueue[index+1:]...)
		return true
	}
	p, _, _ := vm.LookupPageBinding(m.pageTable, q.PID, q.VAddr)
	t.page = p
	destination := m.epochDestination(q)
	if destination == p.DeviceID || p.IsPinned {
		if !m.sendTranlationRsp(now, t) {
			return false
		}
		m.migrationQueue = append(m.migrationQueue[:index], m.migrationQueue[index+1:]...)
		m.markPageAsNotMigratingIfNotInTheMigrationQueue(p)
		return true
	}
	vaddrs := m.epochVAddrs(q)
	participants := m.epochParticipants(q, p.DeviceID, destination, vaddrs)
	if m.isDoingMigration && m.Epochs.MaxConcurrentEpochs() <= 1 {
		return false
	}
	token, e := m.Epochs.BeginBatch(q.PID, vaddrs, destination, q.ID, participants, float64(now))
	if e != nil {
		if !m.sendEpochFault(now, t, "migration_admission: "+e.Error()) {
			return false
		}
		m.migrationQueue = append(m.migrationQueue[:index], m.migrationQueue[index+1:]...)
		m.markPageAsNotMigratingIfNotInTheMigrationQueue(p)
		return true
	}
	if q.PolicyAction != "" {
		if e := m.Epochs.BindAction(token, m.actions[q.PolicyAction].DecisionID); e != nil {
			m.EpochError = e
			return false
		}
	}
	r := vm.NewPageMigrationReqToDriver(now, m.migrationPort, m.MigrationServiceProvider)
	r.ID = sim.GetIDGenerator().Generate()
	if e := m.Epochs.BindProtocol(token, r.ID); e != nil {
		m.EpochError = e
		return false
	}
	r.Epoch = &token
	r.PID = p.PID
	r.PageSize = token.PageBytes
	r.PageMask = token.PageMask
	r.CurrPageHostGPU = p.DeviceID
	r.MigrationInfo = &vm.PageMigrationInfo{GPUReqToVAddrMap: map[uint64][]uint64{destination: token.BatchVAddrs()}}
	r.RespondToTop = true
	if len(vaddrs) > 1 {
		r.VAddrs = token.BatchVAddrs()
	}
	r.CurrAccessingGPUs = participants
	r.Participants = participants
	t.migration = r
	if m.activeMigrations == nil {
		m.activeMigrations = map[uint64]transaction{}
	}
	m.activeMigrations[token.Epoch] = t
	m.currentOnDemandMigration = t
	m.isDoingMigration = true
	m.epochRequestPending = r
	m.migrationQueue = append(m.migrationQueue[:index], m.migrationQueue[index+1:]...)
	if m.NumHooks() > 0 && q.PolicyAction != "" {
		if snap := m.Epochs.ActiveForToken(token); snap != nil {
			m.InvokeHook(sim.HookCtx{Domain: m, Pos: vm.HookMigrationEpoch, Item: *snap})
		}
	}
	m.tryEpochRequest(now)
	return true
}

func (m *MMU) epochVAddrs(q *vm.TranslationReq) []uint64 {
	if a := m.actions[q.PolicyAction]; a != nil && a.Kind == "migrate" && len(a.VAddrs) > 0 {
		return a.TargetVAddrs()
	}
	return []uint64{q.VAddr}
}

func (m *MMU) epochParticipants(q *vm.TranslationReq, srcGPU, dstGPU uint64, vaddrs []uint64) []uint64 {
	if a := m.actions[q.PolicyAction]; a != nil && a.Kind == "migrate" && len(a.Participants) > 0 {
		return append([]uint64(nil), a.Participants...)
	}
	if m.Visibility != nil && m.Epochs.PageSelectiveEnabled() {
		return m.Epochs.ScopedParticipants(srcGPU, dstGPU, q.PID, vaddrs)
	}
	// Every GPU participates on non-selective legacy epochs: VA-only prior-owner
	// history is not a holder list.
	all := make([]uint64, 0, len(m.EpochGPUs))
	for g := uint64(1); g <= uint64(len(m.EpochGPUs)); g++ {
		all = append(all, g)
	}
	return all
}

// The demand origin remains unchanged; only an admitted original policy action
// can name a distinct physical destination. Ordinary demands retain old behavior.
func (m *MMU) epochDestination(q *vm.TranslationReq) uint64 {
	if a := m.actions[q.PolicyAction]; a != nil && a.Kind == "migrate" {
		return a.Destination
	}
	return q.DeviceID
}
func (m *MMU) tryEpochRequest(now sim.VTimeInSec) bool {
	r := m.epochRequestPending
	if r == nil {
		return false
	}
	r.SendTime = now
	if m.migrationPort.Send(r) != nil {
		return false
	}
	m.epochRequestPending = nil
	if m.NumHooks() > 0 && m.currentOnDemandMigration.req.PolicyAction == "" {
		s := m.Epochs.Active()
		o := vm.MigrationObservation{Req: m.currentOnDemandMigration.req, Page: m.currentOnDemandMigration.page, Epoch: s}
		m.InvokeHook(sim.HookCtx{Domain: m, Pos: vm.HookMigrationTrigger, Item: o})
		m.InvokeHook(sim.HookCtx{Domain: m, Pos: vm.HookMigrationStart, Item: o})
	}
	return true
}
func (m *MMU) processEpochReturn(now sim.VTimeInSec) bool {
	item := m.migrationPort.Peek()
	if item == nil {
		return false
	}
	r, ok := item.(*vm.PageMigrationRspFromDriver)
	if !ok || !m.isDoingMigration || r.Epoch == nil {
		m.migrationPort.Retrieve(now)
		m.RejectedEpochCompletions++
		return true
	}
	t := m.currentOnDemandMigration
	matchedKey := uint64(0)
	if m.activeMigrations != nil {
		if cand, exists := m.activeMigrations[r.Epoch.Epoch]; exists {
			t = cand
			matchedKey = r.Epoch.Epoch
		}
	}
	if t.migration == nil || r.Src != m.MigrationServiceProvider || r.Dst != m.migrationPort || t.migration.Epoch == nil || *r.Epoch != *t.migration.Epoch || r.RespondTo != t.migration.ID {
		m.migrationPort.Retrieve(now)
		m.RejectedEpochCompletions++
		return true
	}
	a := m.Epochs.ActiveForToken(*r.Epoch)
	if a == nil || a.Token != *r.Epoch || (a.Stage != "committed" && a.Stage != "aborted") || (a.Stage == "aborted" && r.Fault != a.Failure) || (a.Stage == "committed" && r.Fault != "") {
		m.migrationPort.Retrieve(now)
		m.RejectedEpochCompletions++
		return true
	}
	if t.req.PolicyAction != "" && !m.actionSender.CanSend(1) {
		return false
	}
	if !m.topSender.CanSend(1) {
		return false
	}
	s, e := m.Epochs.Finish(*r.Epoch, float64(now))
	if e != nil {
		m.EpochError = e
		return false
	}
	t.page = s.Committed
	if m.NumHooks() > 0 && t.req.PolicyAction != "" {
		m.InvokeHook(sim.HookCtx{Domain: m, Pos: vm.HookMigrationEpoch, Item: s})
	}
	if r.Fault != "" {
		if m.NumHooks() > 0 && t.req.PolicyAction == "" {
			m.InvokeHook(sim.HookCtx{Domain: m, Pos: vm.HookMigrationEpoch, Item: s})
		}
		for i, x := range m.migrationQueue {
			if x.req.PID == r.Epoch.PID && r.Epoch.ContainsVAddr(x.req.VAddr) && x.binding.Allocation == r.Epoch.Allocation {
				m.migrationQueue[i].fault = r.Fault
			}
		}
		m.sendEpochFault(now, t, r.Fault)
	} else {
		if m.NumHooks() > 0 && t.req.PolicyAction == "" {
			m.InvokeHook(sim.HookCtx{Domain: m, Pos: vm.HookMigrationComplete, Item: vm.MigrationObservation{Req: t.req, Page: s.Committed, Epoch: &s}})
		}
		if !m.sendTranlationRsp(now, t) {
			// Native Finish cannot be repeated. Retain the completed transaction
			// for the existing visibility service to become admissible.
			m.migrationQueue = append(m.migrationQueue, t)
		}
	}
	if matchedKey != 0 {
		delete(m.activeMigrations, matchedKey)
	}
	if len(m.activeMigrations) == 0 {
		m.isDoingMigration = false
		m.currentOnDemandMigration = transaction{}
	} else {
		var minEpoch uint64
		for k := range m.activeMigrations {
			if minEpoch == 0 || k < minEpoch {
				minEpoch = k
			}
		}
		m.currentOnDemandMigration = m.activeMigrations[minEpoch]
		m.isDoingMigration = true
	}
	m.migrationPort.Retrieve(now)
	return true
}
