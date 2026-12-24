package mmu

import (
	"fmt"
	"log"
	"reflect"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/akita/v3/tracing"
)

type transaction struct {
	binding   vm.MappingIdentity
	fault     string
	req       *vm.TranslationReq
	page      vm.Page
	cycleLeft int
	migration *vm.PageMigrationReqToDriver
}

// MMU is the default mmu implementation. It is also an akita Component.
type MMU struct {
	actionPort               sim.Port
	actionSender             sim.BufferedSender
	actionPID                vm.PID
	actionLimit              int
	actions                  map[string]*vm.PageActionReq
	actionTerminal           map[string]bool
	Epochs                   *vm.MigrationEpochs
	EpochGPUs                []uint64
	EpochError               error
	RejectedEpochCompletions uint64
	epochRequestPending      *vm.PageMigrationReqToDriver
	epochTranslationObserved bool
	activeMigrations         map[uint64]transaction
	sim.TickingComponent

	topPort       sim.Port
	migrationPort sim.Port

	MigrationServiceProvider sim.Port

	topSender sim.BufferedSender

	pageTable           vm.PageTable
	latency             int
	maxRequestsInFlight int

	walkingTranslations      []transaction
	migrationQueue           []transaction
	migrationQueueSize       int
	currentOnDemandMigration transaction
	isDoingMigration         bool

	toRemoveFromPTW        []int
	PageAccessedByDeviceID map[uint64][]uint64
	Visibility             *vm.DemandVisibility // nil means exactly the original MMU path.
}

// EnableDemandVisibility is setup-only on a cold serial platform. The platform
// also binds the same authority to its existing TLBs; no new TLB level exists.
func (mmu *MMU) EnableDemandVisibility(cfg vm.DemandVisibilityConfig) error {
	if mmu.Visibility != nil || len(mmu.walkingTranslations) > 0 || mmu.isDoingMigration {
		return fmt.Errorf("MMU is not cold")
	}
	v, err := vm.NewDemandVisibility(mmu.pageTable, cfg)
	if err != nil {
		return err
	}
	mmu.Visibility = v
	return nil
}

// Tick defines how the MMU update state each cycle
func (mmu *MMU) Tick(now sim.VTimeInSec) bool {
	madeProgress := false

	madeProgress = mmu.topSender.Tick(now) || madeProgress
	if mmu.actionPort != nil {
		madeProgress = mmu.actionSender.Tick(now) || madeProgress
	}
	if mmu.Visibility != nil {
		madeProgress = mmu.Visibility.Tick() || madeProgress
		if mmu.topSender.CanSend(1) && (mmu.actionSender == nil || mmu.actionSender.CanSend(1)) {
			if req, proof, first := mmu.Visibility.Next(); req != nil {
				page, _ := mmu.pageTable.Find(req.PID, req.VAddr)
				if req.PolicyAction != "" {
					fault := ""
					if proof.Status != "ready_grant" {
						if a := mmu.actions[req.PolicyAction]; a != nil && a.Kind == "migrate" && mmu.completedAction(a) != nil {
							mmu.EpochError = fmt.Errorf("fatal: requester grant failed after coordinated commit: %s", proof.Status)
							return false
						}
						fault = proof.Status
						page = vm.Page{}
					}
					mmu.replyAction(now, req.ID, page, proof.Token, fault)
					return true
				}
				if first && mmu.NumHooks() > 0 {
					mmu.InvokeHook(sim.HookCtx{Domain: mmu, Pos: vm.HookVisibilityGrant, Item: vm.VisibilityObservation{Req: req, Proof: proof}})
				}
				rsp := vm.TranslationRspBuilder{}.WithSendTime(now).WithSrc(mmu.topPort).WithDst(req.Src).WithRspTo(req.ID).WithPage(page).WithVisibility(proof.Token).Build()
				if proof.Status != "ready_grant" {
					rsp.Fault = proof.Status
					rsp.Page = vm.Page{PID: req.PID, VAddr: req.VAddr, PageSize: 4096}
				} else if page.Unified && mmu.Epochs != nil {
					_, b, _ := vm.LookupPageBinding(mmu.pageTable, req.PID, req.VAddr)
					rsp.Mapping = &b
				}
				mmu.topSender.Send(rsp)
				tracing.TraceReqComplete(req, mmu)
				madeProgress = true
			}
		}
	}
	if mmu.actionPort != nil {
		madeProgress = mmu.parsePageAction(now) || madeProgress
	}
	madeProgress = mmu.sendMigrationToDriver(now) || madeProgress
	madeProgress = mmu.walkPageTable(now) || madeProgress
	madeProgress = mmu.processMigrationReturn(now) || madeProgress
	madeProgress = mmu.parseFromTop(now) || madeProgress

	return madeProgress
}

func (mmu *MMU) walkPageTable(now sim.VTimeInSec) bool {
	madeProgress := false
	for i := 0; i < len(mmu.walkingTranslations); i++ {
		if mmu.walkingTranslations[i].cycleLeft > 0 {
			mmu.walkingTranslations[i].cycleLeft--
			madeProgress = true
			continue
		}

		madeProgress = mmu.finalizePageWalk(now, i) || madeProgress
	}

	tmp := mmu.walkingTranslations[:0]
	for i := 0; i < len(mmu.walkingTranslations); i++ {
		if !mmu.toRemove(i) {
			tmp = append(tmp, mmu.walkingTranslations[i])
		}
	}
	mmu.walkingTranslations = tmp
	mmu.toRemoveFromPTW = nil

	return madeProgress
}

func (mmu *MMU) finalizePageWalk(
	now sim.VTimeInSec,
	walkingIndex int,
) bool {
	req := mmu.walkingTranslations[walkingIndex].req
	if mmu.Visibility != nil {
		p, _, ok := vm.LookupPageBinding(mmu.pageTable, req.PID, req.VAddr)
		if mmu.Epochs == nil || !ok || !p.Unified || mmu.Visibility.HandlesUnified(req.PID, req.VAddr) || mmu.Visibility.IsPoolHeld(req.PID, req.VAddr) {
			return mmu.finalizeVisibility(now, walkingIndex, req)
		}
	}
	page, found := mmu.pageTable.Find(req.PID, req.VAddr)
	if mmu.Epochs != nil && (!found || !page.Valid) {
		if !mmu.sendEpochFault(now, mmu.walkingTranslations[walkingIndex], "global_unallocated") {
			return false
		}
		mmu.toRemoveFromPTW = append(mmu.toRemoveFromPTW, walkingIndex)
		return true
	}

	if !found {
		panic("page not found")
	}

	mmu.walkingTranslations[walkingIndex].page = page

	if page.IsMigrating || mmu.pageHasActiveMigration(page) {
		return mmu.addTransactionToMigrationQueue(walkingIndex)
	}

	if mmu.pageNeedMigrate(mmu.walkingTranslations[walkingIndex]) {
		return mmu.addTransactionToMigrationQueue(walkingIndex)
	}

	return mmu.doPageWalkHit(now, walkingIndex)
}

func (mmu *MMU) finalizeVisibility(now sim.VTimeInSec, index int, req *vm.TranslationReq) bool {
	// Retain the walker until there is space for a ready/negative response. Do
	// not admit a second time merely because the response buffer is full.
	if !mmu.topSender.CanSend(1) {
		return false
	}
	state, proof := mmu.Visibility.Admit(req)
	if state == "retry" {
		return false
	}
	if state == "pending" {
		if proof != nil && mmu.NumHooks() > 0 {
			mmu.InvokeHook(sim.HookCtx{Domain: mmu, Pos: vm.HookVisibilityFault, Item: vm.VisibilityObservation{Req: req, Proof: *proof}})
		}
	} else if state != "duplicate" {
		// A rejected unknown PID must not reach Find: the stock page table
		// lazily creates process tables even for failed lookups. Negative
		// identity comes from the request and carries no owner/frame mapping.
		page := vm.Page{PID: req.PID, VAddr: req.VAddr, PageSize: 4096}
		if state != "failure" {
			page, _ = mmu.pageTable.Find(req.PID, req.VAddr)
		}
		builder := vm.TranslationRspBuilder{}.WithSendTime(now).WithSrc(mmu.topPort).WithDst(req.Src).WithRspTo(req.ID).WithPage(page).WithVisibility(proof.Token)
		if state == "failure" {
			// Negative page identity is explicit, not a fabricated owner/frame.
			builder = builder.WithFault(proof.Status)
			if mmu.NumHooks() > 0 {
				mmu.InvokeHook(sim.HookCtx{Domain: mmu, Pos: vm.HookVisibilityFailure, Item: vm.VisibilityObservation{Req: req, Proof: *proof}})
			}
		}
		mmu.Visibility.CompleteReady(req, state == "failure")
		rsp := builder.Build()
		if state != "failure" && page.Unified && mmu.Epochs != nil {
			_, b, _ := vm.LookupPageBinding(mmu.pageTable, req.PID, req.VAddr)
			rsp.Mapping = &b
		}
		mmu.topSender.Send(rsp)
		tracing.TraceReqComplete(req, mmu)
	}
	mmu.toRemoveFromPTW = append(mmu.toRemoveFromPTW, index)
	return true
}

func (mmu *MMU) addTransactionToMigrationQueue(walkingIndex int) bool {
	if len(mmu.migrationQueue) >= mmu.migrationQueueSize {
		return false
	}

	mmu.toRemoveFromPTW = append(mmu.toRemoveFromPTW, walkingIndex)
	if mmu.Epochs != nil {
		_, b, _ := vm.LookupPageBinding(mmu.pageTable, mmu.walkingTranslations[walkingIndex].req.PID, mmu.walkingTranslations[walkingIndex].req.VAddr)
		mmu.walkingTranslations[walkingIndex].binding = b
	}
	mmu.migrationQueue = append(mmu.migrationQueue,
		mmu.walkingTranslations[walkingIndex])

	page := mmu.walkingTranslations[walkingIndex].page
	if mmu.Epochs == nil && mmu.NumHooks() > 0 && !page.IsMigrating && !mmu.pageHasActiveMigration(page) {
		mmu.InvokeHook(sim.HookCtx{Domain: mmu, Pos: vm.HookMigrationTrigger,
			Item: vm.MigrationObservation{Req: mmu.walkingTranslations[walkingIndex].req, Page: page}})
	}
	page.IsMigrating = true
	if mmu.Epochs == nil || !mmu.pageHasActiveMigration(page) {
		mmu.pageTable.Update(page)
	}

	return true
}

func (mmu *MMU) pageNeedMigrate(walking transaction) bool {
	if walking.req.DeviceID == walking.page.DeviceID {
		return false
	}

	if !walking.page.Unified {
		return false
	}

	if walking.page.IsPinned {
		return false
	}

	return true
}

func (mmu *MMU) doPageWalkHit(
	now sim.VTimeInSec,
	walkingIndex int,
) bool {
	if !mmu.topSender.CanSend(1) {
		return false
	}
	walking := mmu.walkingTranslations[walkingIndex]

	rsp := vm.TranslationRspBuilder{}.
		WithSendTime(now).
		WithSrc(mmu.topPort).
		WithDst(walking.req.Src).
		WithRspTo(walking.req.ID).
		WithPage(walking.page).
		Build()

	if mmu.Epochs != nil {
		_, b, _ := vm.LookupPageBinding(mmu.pageTable, walking.req.PID, walking.req.VAddr)
		rsp.Mapping = &b
	}
	mmu.topSender.Send(rsp)
	mmu.toRemoveFromPTW = append(mmu.toRemoveFromPTW, walkingIndex)

	tracing.TraceReqComplete(walking.req, mmu)

	return true
}

func (mmu *MMU) sendMigrationToDriver(
	now sim.VTimeInSec,
) (madeProgress bool) {
	if mmu.Epochs != nil {
		return mmu.sendEpochMigration(now)
	}
	if len(mmu.migrationQueue) == 0 {
		return false
	}

	// An active copy is not in migrationQueue. Its identity must survive the
	// driver's early PAddr/owner publication. Skip its waiters so unrelated
	// queued translations can still progress.
	index := -1
	for i, candidate := range mmu.migrationQueue {
		page, found := mmu.pageTable.Find(candidate.req.PID, candidate.req.VAddr)
		if !found {
			panic("page not found")
		}
		if mmu.pageHasActiveMigration(page) {
			continue
		}
		if mmu.isDoingMigration && candidate.req.DeviceID != page.DeviceID && !page.IsPinned {
			continue
		}
		index = i
		break
	}
	if index < 0 {
		return false
	}
	trans := mmu.migrationQueue[index]
	req := trans.req
	page, found := mmu.pageTable.Find(req.PID, req.VAddr)
	if !found {
		panic("page not found")
	}
	trans.page = page

	if req.DeviceID == page.DeviceID || page.IsPinned {
		if !mmu.sendTranlationRsp(now, trans) {
			return false
		}
		mmu.migrationQueue = append(mmu.migrationQueue[:index], mmu.migrationQueue[index+1:]...)
		mmu.markPageAsNotMigratingIfNotInTheMigrationQueue(page)

		return true
	}

	if mmu.isDoingMigration {
		return false
	}

	migrationInfo := new(vm.PageMigrationInfo)
	migrationInfo.GPUReqToVAddrMap = make(map[uint64][]uint64)
	migrationInfo.GPUReqToVAddrMap[trans.req.DeviceID] =
		append(migrationInfo.GPUReqToVAddrMap[trans.req.DeviceID],
			trans.req.VAddr)

	mmu.PageAccessedByDeviceID[page.VAddr] =
		append(mmu.PageAccessedByDeviceID[page.VAddr], trans.req.DeviceID)

	migrationReq := vm.NewPageMigrationReqToDriver(
		now, mmu.migrationPort, mmu.MigrationServiceProvider)
	migrationReq.PID = page.PID
	migrationReq.PageSize = page.PageSize
	migrationReq.CurrPageHostGPU = page.DeviceID
	migrationReq.MigrationInfo = migrationInfo
	migrationReq.CurrAccessingGPUs = unique(mmu.PageAccessedByDeviceID[page.VAddr])
	migrationReq.RespondToTop = true

	err := mmu.migrationPort.Send(migrationReq)
	if err != nil {
		return false
	}

	trans.page.IsMigrating = true
	mmu.pageTable.Update(trans.page)
	trans.migration = migrationReq
	mmu.isDoingMigration = true
	mmu.currentOnDemandMigration = trans
	mmu.migrationQueue = append(mmu.migrationQueue[:index], mmu.migrationQueue[index+1:]...)
	if mmu.NumHooks() > 0 {
		mmu.InvokeHook(sim.HookCtx{Domain: mmu, Pos: vm.HookMigrationStart,
			Item: vm.MigrationObservation{Req: req, Page: page}})
	}

	return true
}

func (mmu *MMU) pageHasActiveMigration(page vm.Page) bool {
	active := mmu.currentOnDemandMigration.page
	return mmu.isDoingMigration && page.PID == active.PID && page.VAddr == active.VAddr
}

func (mmu *MMU) markPageAsNotMigratingIfNotInTheMigrationQueue(
	page vm.Page,
) vm.Page {
	inQueue := mmu.pageHasActiveMigration(page)
	for _, t := range mmu.migrationQueue {
		if page.PID == t.page.PID && page.VAddr == t.page.VAddr {
			inQueue = true
			break
		}
	}

	if !inQueue {
		page.IsMigrating = false
		mmu.pageTable.Update(page)
		return page
	}

	return page
}

func (mmu *MMU) sendTranlationRsp(
	now sim.VTimeInSec,
	trans transaction,
) (madeProgress bool) {
	req := trans.req
	page := trans.page
	if req.PolicyAction != "" {
		return mmu.finishActionTranslation(now, trans)
	}
	if !mmu.topSender.CanSend(1) {
		return false
	}

	rsp := vm.TranslationRspBuilder{}.
		WithSendTime(now).
		WithSrc(mmu.topPort).
		WithDst(req.Src).
		WithRspTo(req.ID).
		WithPage(page).
		Build()
	if mmu.Epochs != nil {
		_, b, _ := vm.LookupPageBinding(mmu.pageTable, req.PID, req.VAddr)
		rsp.Mapping = &b
	}
	mmu.topSender.Send(rsp)

	return true
}

func (mmu *MMU) processMigrationReturn(now sim.VTimeInSec) bool {
	if mmu.Epochs != nil {
		return mmu.processEpochReturn(now)
	}
	item := mmu.migrationPort.Peek()
	if item == nil {
		return false
	}

	if !mmu.topSender.CanSend(1) {
		return false
	}

	req := mmu.currentOnDemandMigration.req
	page, found := mmu.pageTable.Find(req.PID, req.VAddr)
	if !found {
		panic("page not found")
	}

	// The driver response is issued only after all PMC copy writes complete.
	// Publish final flags before building either the trigger or waiter replies.
	page.IsMigrating = false
	page.IsPinned = true
	mmu.pageTable.Update(page)
	if mmu.NumHooks() > 0 {
		mmu.InvokeHook(sim.HookCtx{Domain: mmu, Pos: vm.HookMigrationComplete,
			Item: vm.MigrationObservation{Req: req, Page: page}})
	}
	rsp := vm.TranslationRspBuilder{}.
		WithSendTime(now).
		WithSrc(mmu.topPort).
		WithDst(req.Src).
		WithRspTo(req.ID).
		WithPage(page).
		Build()
	mmu.topSender.Send(rsp)

	mmu.isDoingMigration = false
	mmu.currentOnDemandMigration = transaction{}

	mmu.migrationPort.Retrieve(now)

	return true
}

func (mmu *MMU) parseFromTop(now sim.VTimeInSec) bool {
	if len(mmu.walkingTranslations) >= mmu.maxRequestsInFlight {
		return false
	}

	req := mmu.topPort.Retrieve(now)
	if req == nil {
		return false
	}

	tracing.TraceReqReceive(req, mmu)

	switch req := req.(type) {
	case *vm.TranslationReq:
		mmu.epochTranslationObserved = true
		mmu.startWalking(req)
	default:
		log.Panicf("MMU canot handle request of type %s", reflect.TypeOf(req))
	}

	return true
}

func (mmu *MMU) startWalking(req *vm.TranslationReq) {
	translationInPipeline := transaction{
		req:       req,
		cycleLeft: mmu.latency,
	}

	mmu.walkingTranslations = append(mmu.walkingTranslations, translationInPipeline)
}

func (mmu *MMU) toRemove(index int) bool {
	for i := 0; i < len(mmu.toRemoveFromPTW); i++ {
		remove := mmu.toRemoveFromPTW[i]
		if remove == index {
			return true
		}
	}
	return false
}

func unique(intSlice []uint64) []uint64 {
	keys := make(map[int]bool)
	list := []uint64{}
	for _, entry := range intSlice {
		if _, value := keys[int(entry)]; !value {
			keys[int(entry)] = true
			list = append(list, entry)
		}
	}
	return list
}
