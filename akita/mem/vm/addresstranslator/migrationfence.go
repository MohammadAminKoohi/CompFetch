package addresstranslator

import (
	"fmt"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/akita/v3/tracing"
)

// BindMigrationFence is cold immutable setup. It does not enable early restart.
// Serial native execution makes mapping validation and the immediate physical
// Send one admission boundary. Already accepted sends still require P9J drain.
func (t *AddressTranslator) BindMigrationFence(m *vm.MigrationEpochs) error {
	if !t.CanBindMigrationFence(m) {
		return fmt.Errorf("AT migration fence requires a cold native binding")
	}
	t.migrationFence = m
	return nil
}

func (t *AddressTranslator) CanBindMigrationFence(m *vm.MigrationEpochs) bool {
	return m != nil && t.migrationFence == nil && !t.fenceObserved && !t.isFlushing && len(t.transactions) == 0 && len(t.inflightReqToBottom) == 0 && t.deviceID > 0 && t.deviceID <= uint64(m.GPUCount())
}

func (t *AddressTranslator) WakeMigration(k vm.MigrationToken, now sim.VTimeInSec) {
	for _, tr := range t.transactions {
		if tr.waitingForEpoch && len(tr.incomingReqs) > 0 && tr.fenceBirth == k.Allocation && tr.incomingReqs[0].GetPID() == k.PID && t.addrToPageID(tr.incomingReqs[0].GetAddress()) == k.VAddr {
			t.TickLater(now)
			return
		}
	}
}

// MigrationFenceBound is a read-only part of the native isolation proof. A
// caller cannot replace this binding after GPU request admission has started.
func (t *AddressTranslator) MigrationFenceBound(m *vm.MigrationEpochs) bool {
	return m != nil && t.migrationFence == m
}

func (t *AddressTranslator) MigrationProducerClosed(m *vm.MigrationEpochs) bool {
	return t.MigrationFenceBound(m) && t.isFlushing && t.drainPhysical && t.PhysicalIdle()
}

func (t *AddressTranslator) MigrationSourceAbsent(m *vm.MigrationEpochs, k vm.MigrationToken) bool {
	if !t.MigrationFenceBound(m) {
		return false
	}
	for _, p := range t.inflightReqToBottom {
		a, n := p.reqToBottom.GetAddress(), p.reqToBottom.GetByteSize()
		if a >= k.SourcePA && a-k.SourcePA < k.PageBytes || a < k.SourcePA && k.SourcePA-a < n {
			return false
		}
	}
	return true
}

// Complete the translation attempt, never the logical memory operation. The
// same native birth and incoming request survive until a real fresh lookup.
func (t *AddressTranslator) holdTranslationAttempt(now sim.VTimeInSec, tr *transaction) {
	tracing.TraceReqFinalize(tr.translationReq, t)
	tr.translationReq = nil
	tr.translationRsp = nil
	tr.translationDone = false
	tr.waitingForEpoch = true
	t.translationPort.Retrieve(now)
}

// Retry only after native completion reopens A, or immediately for a stale
// response to an already changed version. The existing transaction retains the
// original logical request and allocation birth; no new demand/prediction is
// fabricated. The platform wakes this component on native terminal events.
func (t *AddressTranslator) retryFencedTranslations(now sim.VTimeInSec) (bool, int) {
	madeProgress, issued := false, 0
	for _, tr := range t.transactions {
		if !tr.waitingForEpoch || issued >= t.numReqPerCycle {
			continue
		}
		req := tr.incomingReqs[0]
		va := t.addrToPageID(req.GetAddress())
		if a := t.migrationFence.Active(); a != nil && a.Token.PID == req.GetPID() && a.Token.VAddr == va {
			continue
		}
		_, b, ok := t.migrationFence.Lookup(req.GetPID(), va)
		if !ok || tr.fenceBirth == 0 || b.Allocation != tr.fenceBirth {
			rsp := mem.NewAccessFaultRsp(now, t.topPort, req.Meta().Src, req.Meta().ID, "stale_allocation")
			if t.topPort.Send(rsp) != nil {
				continue
			}
			t.removeExistingTranslation(tr)
			tracing.TraceReqComplete(req, t)
			return true, issued
		}
		_, write := req.(*mem.WriteReq)
		q := vm.TranslationReqBuilder{}.WithSendTime(now).WithSrc(t.translationPort).
			WithDst(t.translationProvider).WithPID(req.GetPID()).WithVAddr(va).
			WithDeviceID(t.deviceID).WithWrite(write).Build()
		if t.translationPort.Send(q) != nil {
			continue
		}
		tr.translationReq = q
		tr.waitingForEpoch = false
		tracing.TraceReqInitiate(q, t, tracing.MsgIDAtReceiver(req, t))
		issued++
		madeProgress = true
	}
	return madeProgress, issued
}
