package mmu

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

// EnablePageActions binds one bounded endpoint on the existing MMU.
func (m *MMU) EnablePageActions(pid vm.PID, max int) error {
	if m.actionPort != nil || m.Epochs == nil || (m.Epochs.GPUCount() != 2 && m.Epochs.GPUCount() != 4) || pid == 0 || max < 1 || max > 256 || m.epochTranslationObserved {
		return fmt.Errorf("invalid page-action setup")
	}
	m.actionPID = pid
	m.actionLimit = max
	m.actions = map[string]*vm.PageActionReq{}
	m.actionTerminal = map[string]bool{}
	m.actionPort = sim.NewLimitNumMsgPort(m, 16, m.Name()+".PageActions")
	m.AddPort("PageActions", m.actionPort)
	m.actionSender = sim.NewBufferedSender(m.actionPort, sim.NewBuffer(m.Name()+".PageActionResponses", 16))
	return nil
}

func (m *MMU) replyAction(now sim.VTimeInSec, id string, p vm.Page, token *vm.VisibilityToken, fault string) bool {
	q := m.actions[id]
	if q == nil || m.actionTerminal[id] || !m.actionSender.CanSend(1) {
		return false
	}
	r := &vm.PageActionRsp{MsgMeta: sim.MsgMeta{ID: sim.GetIDGenerator().Generate(), Src: m.actionPort, Dst: q.Src, SendTime: now}, RespondTo: q.ID, DecisionID: q.DecisionID, Page: p, Failure: fault, Visibility: token}
	if p.Valid {
		_, r.Binding, _ = vm.LookupPageBinding(m.pageTable, p.PID, p.VAddr)
	}
	if q.Kind == "migrate" && fault == "" {
		history := m.Epochs.History()
		if len(history) > 0 && history[len(history)-1].ActionID == q.DecisionID {
			s := history[len(history)-1]
			r.Epoch = &s
		}
	}
	m.actionTerminal[id] = true
	m.actionSender.Send(r)
	if m.NumHooks() > 0 {
		m.InvokeHook(sim.HookCtx{Domain: m, Pos: vm.HookPageAction, Item: vm.PageActionObservation{Request: *q, Stage: "completed", Response: r}})
	}
	return true
}

func (m *MMU) parsePageAction(now sim.VTimeInSec) bool {
	item := m.actionPort.Peek()
	if item == nil || !m.actionSender.CanSend(1) {
		return false
	}
	q, ok := item.(*vm.PageActionReq)
	if !ok {
		panic("invalid page-action message type")
	}
	if _, seen := m.actions[q.ID]; seen {
		m.actionPort.Retrieve(now)
		return true
	}
	if len(m.actions) >= m.actionLimit {
		panic("fatal: native page-action ledger exhausted")
	}
	m.actions[q.ID] = q
	reject := func(why string) bool {
		m.replyAction(now, q.ID, vm.Page{}, nil, why)
		m.actionPort.Retrieve(now)
		return true
	}
	p, b, found := vm.LookupPageBinding(m.pageTable, q.PID, q.VAddr)
	participants := uint64(m.Epochs.GPUCount())
	if q.ID == "" || q.DecisionID == "" || q.PredictionRequestID == "" || q.EventID == 0 || q.PID != m.actionPID || q.VAddr%4096 != 0 || q.CU >= 64 || q.Requester < 1 || q.Requester > participants || q.Destination < 1 || q.Destination > participants || q.Owner < 1 || q.Owner > participants || !found || !p.Valid || p.PageSize != 4096 || p.IsMigrating || b != q.Expected || p.DeviceID != q.Owner {
		return reject("stale_or_unsupported_action")
	}
	t := vm.TranslationReqBuilder{}.WithSrc(q.Src).WithDst(m.actionPort).WithPID(q.PID).WithVAddr(q.VAddr).WithDeviceID(q.Requester).Build()
	t.ID = q.ID
	t.PolicyAction = q.ID
	if q.Kind == "map" {
		if m.Visibility == nil || p.Unified && !m.Visibility.HandlesUnified(q.PID, q.VAddr) || q.Destination != p.DeviceID {
			return reject("stationary_mapping_required")
		}
		state, proof := m.Visibility.Admit(t)
		if state == "failure" {
			return reject(proof.Status)
		}
		if state == "retry" {
			return reject("mapping_service_capacity")
		}
		if state == "ready" {
			if m.NumHooks() > 0 {
				m.InvokeHook(sim.HookCtx{Domain: m, Pos: vm.HookPageAction, Item: vm.PageActionObservation{Request: *q, Stage: "admitted"}})
			}
			m.Visibility.CompleteReady(t, false)
			m.replyAction(now, q.ID, p, proof.Token, "")
			m.actionPort.Retrieve(now)
			return true
		}
	} else if q.Kind == "migrate" {
		if !p.Unified || p.IsPinned || q.Destination != q.Requester || q.Destination == p.DeviceID || m.Epochs.Active() != nil {
			return reject("unsupported_or_conflicting_migration")
		}
		m.migrationQueue = append(m.migrationQueue, transaction{req: t, page: p, binding: b})
	} else {
		return reject("unsupported_action")
	}
	m.actionPort.Retrieve(now)
	if m.NumHooks() > 0 {
		m.InvokeHook(sim.HookCtx{Domain: m, Pos: vm.HookPageAction, Item: vm.PageActionObservation{Request: *q, Stage: "admitted"}})
	}
	return true
}
