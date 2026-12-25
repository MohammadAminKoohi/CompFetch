package tlb

import (
	"fmt"
	"log"
	"reflect"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/tlb/internal"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/akita/v3/tracing"
)

// A TLB is a cache that maintains some page information.
type TLB struct {
	Epochs        *vm.MigrationEpochs
	epochMappings map[string]*vm.MappingIdentity
	epochWayKeys  map[[2]int]string // At most one binding per resident modeled way.
	*sim.TickingComponent

	topPort     sim.Port
	bottomPort  sim.Port
	controlPort sim.Port

	LowModule sim.Port

	numSets        int
	numWays        int
	pageSize       uint64
	numReqPerCycle int

	Sets []internal.Set

	mshr                mshr
	respondingMSHREntry *mshrEntry

	isPaused            bool
	Visibility          *vm.DemandVisibility
	visibilityTokens    map[string]*vm.VisibilityToken
	translationObserved bool
	pageFlushToken      *vm.MigrationToken
	pageFlushTokens     map[string]vm.MigrationToken
}

// CanEnableVisibility forbids activation over pre-existing translations/MSHRs.
func (tlb *TLB) CanEnableEpochs() bool { return !tlb.translationObserved && tlb.Epochs == nil }

func (tlb *TLB) CanEnableVisibility() bool { return !tlb.translationObserved && tlb.Visibility == nil }

// Reset sets all the entries int he TLB to be invalid
func (tlb *TLB) reset() {
	tlb.epochMappings = nil
	tlb.epochWayKeys = nil
	tlb.Sets = make([]internal.Set, tlb.numSets)
	for i := 0; i < tlb.numSets; i++ {
		set := internal.NewSet(tlb.numWays)
		tlb.Sets[i] = set
	}
}

// Tick defines how TLB update states at each cycle
func (tlb *TLB) Tick(now sim.VTimeInSec) bool {
	madeProgress := false

	madeProgress = tlb.performCtrlReq(now) || madeProgress

	if !tlb.isPaused {
		for i := 0; i < tlb.numReqPerCycle; i++ {
			madeProgress = tlb.respondMSHREntry(now) || madeProgress
		}

		for i := 0; i < tlb.numReqPerCycle; i++ {
			madeProgress = tlb.lookup(now) || madeProgress
		}

		for i := 0; i < tlb.numReqPerCycle; i++ {
			madeProgress = tlb.parseBottom(now) || madeProgress
		}
	}

	return madeProgress
}

func (tlb *TLB) respondMSHREntry(now sim.VTimeInSec) bool {
	if tlb.respondingMSHREntry == nil {
		return false
	}

	mshrEntry := tlb.respondingMSHREntry
	page := mshrEntry.page
	req := mshrEntry.Requests[0]
	if tlb.scopedPage(req.PID, req.VAddr) && mshrEntry.fault == "" && !tlb.Epochs.ValidateMapping(req, page, mshrEntry.mapping) {
		// Complete only the translation attempt. The bound AT retains the
		// original logical operation; no stale PTE/grant is returned.
		mshrEntry.fault = "migration_pending"
		mshrEntry.mapping, mshrEntry.visibility = nil, nil
	}
	rspToTop := vm.TranslationRspBuilder{}.
		WithSendTime(now).
		WithSrc(tlb.topPort).
		WithDst(req.Src).
		WithRspTo(req.ID).
		WithPage(page).
		WithFault(mshrEntry.fault).
		WithVisibility(mshrEntry.visibility).
		Build()
	rspToTop.Mapping = mshrEntry.mapping
	if tlb.Epochs != nil && (tlb.Visibility == nil || page.Unified) && mshrEntry.fault == "" && !tlb.Epochs.ValidateMapping(req, page, mshrEntry.mapping) {
		a := tlb.Epochs.ActiveForPage(req.PID, req.VAddr)
		if a != nil && a.Token.PID == req.PID && a.Token.ContainsVAddr(req.VAddr) {
			return false
		}
		rspToTop.Fault = "stale_epoch_mapping"
		rspToTop.Mapping = nil
	}
	if tlb.Visibility != nil && (!(tlb.Epochs != nil && page.Unified) || tlb.Visibility.HandlesUnified(page.PID, page.VAddr)) && mshrEntry.fault == "" && !tlb.Visibility.Validate(req, mshrEntry.visibility) {
		isWritePerm := req.Write && mshrEntry.visibility != nil && !mshrEntry.visibility.Writable
		if !isWritePerm && !tlb.isPaused && tlb.Visibility.IsPoolTransitioned(page.PID, page.VAddr) && mshrEntry.reqToBottom != nil {
			if tlb.mshr.IsEntryPresent(req.PID, req.VAddr) {
				existing := tlb.mshr.GetEntry(req.PID, req.VAddr)
				existing.Requests = append(existing.Requests, mshrEntry.Requests...)
				tlb.respondingMSHREntry = nil
				return true
			}
			if tlb.mshr.IsFull() {
				return false
			}
			orig := mshrEntry.reqToBottom
			reFetch := vm.TranslationReqBuilder{}.
				WithSendTime(now).
				WithSrc(tlb.bottomPort).
				WithDst(tlb.LowModule).
				WithPID(orig.PID).
				WithVAddr(orig.VAddr).
				WithDeviceID(orig.DeviceID).
				Build()
			reFetch.Write = orig.Write
			if err := tlb.bottomPort.Send(reFetch); err != nil {
				return false
			}
			next := tlb.mshr.Add(req.PID, req.VAddr)
			next.Requests = append([]*vm.TranslationReq(nil), mshrEntry.Requests...)
			next.reqToBottom = reFetch
			tlb.respondingMSHREntry = nil
			tracing.TraceReqInitiate(reFetch, tlb, orig.ID+"_req_out")
			if tlb.NumHooks() > 0 && len(next.Requests) > 0 {
				tlb.InvokeHook(sim.HookCtx{Domain: tlb, Pos: vm.HookTLBMiss, Item: vm.TLBObservation{Req: next.Requests[0], BottomReq: reFetch, Rewalk: true}})
			}
			return true
		}
		rspToTop.Fault = "stale_or_permission"
		if isWritePerm {
			rspToTop.Fault = "write_permission"
		}
		rspToTop.Visibility = nil
	}
	err := tlb.topPort.Send(rspToTop)
	if err != nil {
		return false
	}
	if tlb.Visibility != nil && mshrEntry.fault == "" && rspToTop.Fault == "write_permission" && tlb.NumHooks() > 0 {
		tlb.InvokeHook(sim.HookCtx{Domain: tlb, Pos: vm.HookTranslationPermissionFailure, Item: vm.VisibilityObservation{Req: req, Proof: vm.VisibilityProof{Token: mshrEntry.visibility, Requester: req.DeviceID, RequestID: req.ID, Status: "write_permission"}}})
	}

	mshrEntry.Requests = mshrEntry.Requests[1:]
	if len(mshrEntry.Requests) == 0 {
		tlb.respondingMSHREntry = nil
	}

	tracing.TraceReqComplete(req, tlb)
	return true
}

func (tlb *TLB) lookup(now sim.VTimeInSec) bool {
	msg := tlb.topPort.Peek()
	if msg == nil {
		return false
	}

	req := msg.(*vm.TranslationReq)
	tlb.translationObserved = true

	mshrEntry := tlb.mshr.Query(req.PID, req.VAddr)
	if mshrEntry != nil {
		return tlb.processTLBMSHRHit(now, mshrEntry, req)
	}

	setID := tlb.vAddrToSetID(req.VAddr)
	set := tlb.Sets[setID]
	wayID, page, found := set.Lookup(req.PID, req.VAddr)
	if found && page.Valid {
		if tlb.Epochs != nil && (tlb.Visibility == nil || page.Unified) && !tlb.Epochs.ValidateMapping(req, page, tlb.epochMappings[fmt.Sprintf("%d:%d", req.PID, req.VAddr)]) {
			return tlb.handleTranslationMiss(now, req)
		}
		if tlb.Visibility != nil && (!(tlb.Epochs != nil && page.Unified) || tlb.Visibility.HandlesUnified(page.PID, page.VAddr)) {
			key := fmt.Sprintf("%d:%d", req.PID, req.VAddr)
			readCheck := *req
			readCheck.Write = false
			token := tlb.visibilityTokens[key]
			if !tlb.Visibility.Validate(&readCheck, token) {
				// Revalidate through the real lower path; no stale/unauthorized
				// cached PTE is usable merely because PID/VA match.
				return tlb.handleTranslationMiss(now, req)
			}
			if req.Write && !token.Writable {
				rsp := vm.TranslationRspBuilder{}.WithSendTime(now).WithSrc(tlb.topPort).WithDst(req.Src).WithRspTo(req.ID).WithPage(page).WithFault("write_permission").Build()
				if err := tlb.topPort.Send(rsp); err != nil {
					return false
				}
				tlb.topPort.Retrieve(now)
				tracing.TraceReqReceive(req, tlb)
				tracing.TraceReqComplete(req, tlb)
				if tlb.NumHooks() > 0 {
					tlb.InvokeHook(sim.HookCtx{Domain: tlb, Pos: vm.HookTranslationPermissionFailure, Item: vm.VisibilityObservation{Req: req, Proof: vm.VisibilityProof{Token: token, Requester: req.DeviceID, RequestID: req.ID, Status: "write_permission"}}})
				}
				return true // a permission fault is NOT a new TLB learning miss.
			}
		}
		return tlb.handleTranslationHit(now, req, setID, wayID, page)
	}

	return tlb.handleTranslationMiss(now, req)
}

func (tlb *TLB) handleTranslationHit(
	now sim.VTimeInSec,
	req *vm.TranslationReq,
	setID, wayID int,
	page vm.Page,
) bool {
	ok := tlb.sendRspToTop(now, req, page)
	if !ok {
		return false
	}

	tlb.visit(setID, wayID)
	tlb.topPort.Retrieve(now)

	tracing.TraceReqReceive(req, tlb)
	tracing.AddTaskStep(tracing.MsgIDAtReceiver(req, tlb), tlb, "hit")
	tracing.TraceReqComplete(req, tlb)

	return true
}

func (tlb *TLB) handleTranslationMiss(
	now sim.VTimeInSec,
	req *vm.TranslationReq,
) bool {
	if tlb.mshr.IsFull() {
		return false
	}

	fetched := tlb.fetchBottom(now, req)
	if fetched {
		tlb.topPort.Retrieve(now)
		tracing.TraceReqReceive(req, tlb)
		if tlb.NumHooks() > 0 {
			tlb.InvokeHook(sim.HookCtx{Domain: tlb, Pos: vm.HookTLBMiss,
				Item: vm.TLBObservation{Req: req, BottomReq: tlb.mshr.Query(req.PID, req.VAddr).reqToBottom}})
		}
		tracing.AddTaskStep(tracing.MsgIDAtReceiver(req, tlb), tlb, "miss")
		return true
	}

	return false
}

func (tlb *TLB) vAddrToSetID(vAddr uint64) (setID int) {
	return int(vAddr / tlb.pageSize % uint64(tlb.numSets))
}

func (tlb *TLB) sendRspToTop(
	now sim.VTimeInSec,
	req *vm.TranslationReq,
	page vm.Page,
) bool {
	rsp := vm.TranslationRspBuilder{}.
		WithSendTime(now).
		WithSrc(tlb.topPort).
		WithDst(req.Src).
		WithRspTo(req.ID).
		WithPage(page).
		Build()
	if tlb.Epochs != nil {
		rsp.Mapping = tlb.epochMappings[fmt.Sprintf("%d:%d", req.PID, req.VAddr)]
	}
	if tlb.Visibility != nil {
		rsp.Visibility = tlb.visibilityTokens[fmt.Sprintf("%d:%d", req.PID, req.VAddr)]
	}

	err := tlb.topPort.Send(rsp)

	return err == nil
}

func (tlb *TLB) processTLBMSHRHit(
	now sim.VTimeInSec,
	mshrEntry *mshrEntry,
	req *vm.TranslationReq,
) bool {
	mshrEntry.Requests = append(mshrEntry.Requests, req)

	tlb.topPort.Retrieve(now)
	tracing.TraceReqReceive(req, tlb)
	if tlb.NumHooks() > 0 {
		tlb.InvokeHook(sim.HookCtx{Domain: tlb, Pos: vm.HookTLBMerge,
			Item: vm.TLBObservation{Req: req, BottomReq: mshrEntry.reqToBottom}})
	}
	tracing.AddTaskStep(tracing.MsgIDAtReceiver(req, tlb), tlb, "mshr-hit")

	return true
}

func (tlb *TLB) fetchBottom(now sim.VTimeInSec, req *vm.TranslationReq) bool {
	fetchBottom := vm.TranslationReqBuilder{}.
		WithSendTime(now).
		WithSrc(tlb.bottomPort).
		WithDst(tlb.LowModule).
		WithPID(req.PID).
		WithVAddr(req.VAddr).
		WithDeviceID(req.DeviceID).
		WithWrite(req.Write).
		Build()
	err := tlb.bottomPort.Send(fetchBottom)
	if err != nil {
		return false
	}

	mshrEntry := tlb.mshr.Add(req.PID, req.VAddr)
	mshrEntry.Requests = append(mshrEntry.Requests, req)
	mshrEntry.reqToBottom = fetchBottom

	tracing.TraceReqInitiate(fetchBottom, tlb,
		tracing.MsgIDAtReceiver(req, tlb))

	return true
}

func (tlb *TLB) parseBottom(now sim.VTimeInSec) bool {
	if tlb.respondingMSHREntry != nil {
		return false
	}

	item := tlb.bottomPort.Peek()
	if item == nil {
		return false
	}

	rsp := item.(*vm.TranslationRsp)
	page := rsp.Page

	mshrEntryPresent := tlb.mshr.IsEntryPresent(rsp.Page.PID, rsp.Page.VAddr)
	if !mshrEntryPresent {
		tlb.bottomPort.Retrieve(now)
		return true
	}
	mshrEntry := tlb.mshr.GetEntry(page.PID, page.VAddr)
	// PID/VA identifies the merged population, not the outstanding transaction.
	// Old replies can arrive after invalidation and a new miss for the same page.
	if mshrEntry.reqToBottom == nil || rsp.RespondTo != mshrEntry.reqToBottom.ID {
		tlb.bottomPort.Retrieve(now)
		return true
	}
	if tlb.Epochs != nil && (tlb.Visibility == nil || page.Unified) && rsp.Fault == "" && !tlb.Epochs.ValidateMapping(mshrEntry.reqToBottom, page, rsp.Mapping) {
		if tlb.scopedPage(page.PID, page.VAddr) {
			mshrEntry.page, mshrEntry.fault = page, "migration_pending"
			mshrEntry.mapping, mshrEntry.visibility = nil, nil
			tlb.respondingMSHREntry = mshrEntry
			tlb.mshr.Remove(page.PID, page.VAddr)
			tlb.bottomPort.Retrieve(now)
			tracing.TraceReqFinalize(mshrEntry.reqToBottom, tlb)
			return true
		}
		tlb.bottomPort.Retrieve(now)
		return true
	}
	if tlb.Visibility != nil && (!(tlb.Epochs != nil && page.Unified) || tlb.Visibility.HandlesUnified(page.PID, page.VAddr)) && rsp.Fault == "" && !tlb.Visibility.Validate(mshrEntry.reqToBottom, rsp.Visibility) {
		if tlb.isPaused || !tlb.Visibility.IsPoolTransitioned(page.PID, page.VAddr) {
			tlb.bottomPort.Retrieve(now)
			return true // stale token cannot consume the legitimate outstanding miss.
		}
		// Local pool demote/promote superseded an in-flight reply whose ID matched
		// mshrEntry.reqToBottom.ID; re-issue the translation walk cleanly so the
		// MSHR cannot remain stranded forever.
		orig := mshrEntry.reqToBottom
		reFetch := vm.TranslationReqBuilder{}.
			WithSendTime(now).
			WithSrc(tlb.bottomPort).
			WithDst(tlb.LowModule).
			WithPID(orig.PID).
			WithVAddr(orig.VAddr).
			WithDeviceID(orig.DeviceID).
			Build()
		reFetch.Write = orig.Write
		if err := tlb.bottomPort.Send(reFetch); err != nil {
			return false
		}
		mshrEntry.reqToBottom = reFetch
		tlb.bottomPort.Retrieve(now)
		tracing.TraceReqInitiate(reFetch, tlb, orig.ID+"_req_out")
		if tlb.NumHooks() > 0 && len(mshrEntry.Requests) > 0 {
			tlb.InvokeHook(sim.HookCtx{Domain: tlb, Pos: vm.HookTLBMiss, Item: vm.TLBObservation{Req: mshrEntry.Requests[0], BottomReq: reFetch, Rewalk: true}})
		}
		return true
	}
	if rsp.Fault != "" {
		tlb.respondingMSHREntry = mshrEntry
		mshrEntry.page = page
		mshrEntry.fault = rsp.Fault
		tlb.mshr.Remove(page.PID, page.VAddr)
		tlb.bottomPort.Retrieve(now)
		return true // never fill a negative translation.
	}

	setID := tlb.vAddrToSetID(page.VAddr)
	set := tlb.Sets[setID]
	wayID, ok := tlb.Sets[setID].Evict()
	if !ok {
		panic("failed to evict")
	}
	set.Update(wayID, page)
	set.Visit(wayID)

	tlb.respondingMSHREntry = mshrEntry
	mshrEntry.page = page
	mshrEntry.visibility = rsp.Visibility
	mshrEntry.mapping = rsp.Mapping
	if tlb.Epochs != nil {
		if tlb.epochMappings == nil {
			tlb.epochMappings = map[string]*vm.MappingIdentity{}
			tlb.epochWayKeys = map[[2]int]string{}
		}
		key := fmt.Sprintf("%d:%d", page.PID, page.VAddr)
		slot := [2]int{setID, wayID}
		delete(tlb.epochMappings, tlb.epochWayKeys[slot])
		// A stale duplicate modeled block can outlive its key after a refill.
		// It must not later evict the binding of the current resident block.
		for previous, k := range tlb.epochWayKeys {
			if k == key {
				delete(tlb.epochWayKeys, previous)
			}
		}
		tlb.epochWayKeys[slot] = key
		tlb.epochMappings[key] = rsp.Mapping
	}
	if tlb.Visibility != nil {
		if tlb.visibilityTokens == nil {
			tlb.visibilityTokens = map[string]*vm.VisibilityToken{}
		}
		tlb.visibilityTokens[fmt.Sprintf("%d:%d", page.PID, page.VAddr)] = rsp.Visibility
	}

	tlb.mshr.Remove(rsp.Page.PID, rsp.Page.VAddr)
	tlb.bottomPort.Retrieve(now)
	tracing.TraceReqFinalize(mshrEntry.reqToBottom, tlb)

	return true
}

func (tlb *TLB) performCtrlReq(now sim.VTimeInSec) bool {
	item := tlb.controlPort.Peek()
	if item == nil {
		return false
	}

	var done bool
	switch req := item.(type) {
	case *FlushReq:
		done = tlb.handleTLBFlush(now, req)
	case *RestartReq:
		done = tlb.handleTLBRestart(now, req)
	default:
		log.Panicf("cannot process request %s", reflect.TypeOf(req))
	}
	if done {
		tlb.controlPort.Retrieve(now)
	}
	return done
}

func (tlb *TLB) visit(setID, wayID int) {
	set := tlb.Sets[setID]
	set.Visit(wayID)
}

func (tlb *TLB) handleTLBFlush(now sim.VTimeInSec, req *FlushReq) bool {
	if req.PageScope != nil {
		return tlb.handlePageFlush(now, req)
	}
	rsp := FlushRspBuilder{}.
		WithSrc(tlb.controlPort).
		WithDst(req.Src).
		WithSendTime(now).
		Build()

	if req.Correlate {
		rsp.RespondTo = req.ID
	}

	err := tlb.controlPort.Send(rsp)
	if err != nil {
		return false
	}

	for _, vAddr := range req.VAddr {
		if tlb.Epochs != nil {
			delete(tlb.epochMappings, fmt.Sprintf("%d:%d", req.PID, vAddr))
		}
		setID := tlb.vAddrToSetID(vAddr)
		set := tlb.Sets[setID]
		wayID, page, found := set.Lookup(req.PID, vAddr)
		if !found {
			continue
		}

		page.Valid = false
		set.Update(wayID, page)
	}

	if req.LocalInvalidateOnly {
		return true
	}
	tlb.mshr.Reset()
	tlb.respondingMSHREntry = nil
	tlb.isPaused = true
	return true
}

func (tlb *TLB) handleTLBRestart(now sim.VTimeInSec, req *RestartReq) bool {
	rsp := RestartRspBuilder{}.
		WithSendTime(now).
		WithSrc(tlb.controlPort).
		WithDst(req.Src).
		Build()

	if req.Correlate {
		rsp.RespondTo = req.ID
	}

	err := tlb.controlPort.Send(rsp)
	if err != nil {
		return false
	}

	tlb.isPaused = false

	for tlb.topPort.Retrieve(now) != nil {
	}

	for tlb.bottomPort.Retrieve(now) != nil {
	}

	return true
}
