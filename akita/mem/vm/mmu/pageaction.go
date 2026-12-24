package mmu

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

// EnablePageActions binds one bounded endpoint on the existing MMU.
func (m *MMU) EnablePageActions(pid vm.PID, max int) error {
	if m.actionPort != nil || m.Epochs == nil || (m.Epochs.GPUCount() != 2 && m.Epochs.GPUCount() != 4) || pid == 0 || max < 1 || max > vm.MaxPageActionHistory || m.epochTranslationObserved {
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
		r.Epoch = m.completedAction(q)
		if r.Epoch == nil || r.Epoch.Committed != p {
			m.EpochError = fmt.Errorf("fatal: migration action lacks its completed native epoch")
			return false
		}
		if q.Destination != q.Requester && (m.Visibility == nil || !m.Visibility.Validate(&vm.TranslationReq{PID: q.PID, VAddr: q.VAddr, DeviceID: q.Requester}, token)) {
			m.EpochError = fmt.Errorf("fatal: committed coordinated action lacks requester mapping")
			return false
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
	newMappingService := false
	if q.Kind == "map" {
		if m.Visibility == nil || p.Unified && !m.Visibility.HandlesUnified(q.PID, q.VAddr) || q.Destination != p.DeviceID {
			return reject("stationary_mapping_required")
		}
		before := m.Visibility.ProactiveServices
		state, proof := m.Visibility.Admit(t)
		newMappingService = m.Visibility.ProactiveServices > before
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
		vaddrs := q.TargetVAddrs()
		if !p.Unified || p.IsPinned || q.Destination == p.DeviceID {
			return reject("unsupported_or_conflicting_migration")
		}
		if len(vaddrs) > 1 {
			if _, _, err := vm.FragmentPageMask(vaddrs); err != nil {
				return reject("invalid_fragment_batch")
			}
			for _, va := range vaddrs {
				bp, _, bfound := vm.LookupPageBinding(m.pageTable, q.PID, va)
				if !bfound || !bp.Valid || !bp.Unified || bp.IsPinned || bp.IsMigrating || bp.DeviceID != p.DeviceID || bp.PageSize != 4096 {
					return reject("stale_or_unsupported_batch_page")
				}
			}
		}
		participants := q.Participants
		if len(participants) == 0 {
			participants = m.Epochs.ScopedParticipants(p.DeviceID, q.Destination, q.PID, vaddrs)
		}
		if err := m.Epochs.CheckDisjoint(participants, q.PID, vaddrs); err != nil {
			return reject("unsupported_or_conflicting_migration")
		}
		if q.Destination != q.Requester && (m.Visibility == nil || !m.Visibility.HandlesUnified(q.PID, q.VAddr)) {
			return reject("coordinated_requester_visibility_required")
		}
		m.migrationQueue = append(m.migrationQueue, transaction{req: t, page: p, binding: b})
	} else {
		return reject("unsupported_action")
	}
	m.actionPort.Retrieve(now)
	if m.NumHooks() > 0 {
		m.InvokeHook(sim.HookCtx{Domain: m, Pos: vm.HookPageAction, Item: vm.PageActionObservation{Request: *q, Stage: "admitted", NewMappingService: newMappingService}})
	}
	return true
}

// completedAction searches the existing bounded native history. A timed remote
// requester grant can outlive another page's epoch; the last entry is not proof.
func (m *MMU) completedAction(q *vm.PageActionReq) *vm.MigrationSnapshot {
	for _, s := range m.Epochs.History() {
		if s.ActionID == q.DecisionID && s.Token.RequestID == q.ID && s.Stage == "complete" {
			copy := s
			return &copy
		}
	}
	return nil
}

// finishActionTranslation reuses the existing timed visibility queue when the
// original requester differs from the selected owner. False retains this same
// transaction in migrationQueue for bounded service/response backpressure.
func (m *MMU) finishActionTranslation(now sim.VTimeInSec, t transaction) bool {
	q := m.actions[t.req.PolicyAction]
	if !m.actionSender.CanSend(1) {
		return false
	}
	if q.Kind != "migrate" || q.Destination == q.Requester {
		return m.replyAction(now, q.ID, t.page, nil, "")
	}
	s := m.completedAction(q)
	p, b, found := vm.LookupPageBinding(m.pageTable, q.PID, q.VAddr)
	if s == nil || !found || p != s.Committed || b.Allocation != q.Expected.Allocation || b.Version != q.Expected.Version+1 || p.DeviceID != q.Destination || m.Visibility == nil {
		m.EpochError = fmt.Errorf("fatal: coordinated post-commit binding changed")
		return false
	}
	state, proof := m.Visibility.Admit(t.req)
	switch state {
	case "pending":
		return true // The existing visibility queue now owns exactly this request.
	case "retry":
		return false
	case "ready":
		m.Visibility.CompleteReady(t.req, false)
		return m.replyAction(now, q.ID, p, proof.Token, "")
	default:
		m.EpochError = fmt.Errorf("fatal: coordinated post-commit mapping rejected: %s", state)
		return false // No rollback, retry, or PPC failure/success after physical commit.
	}
}
