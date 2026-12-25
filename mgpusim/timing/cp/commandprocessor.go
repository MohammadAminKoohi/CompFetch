package cp

import (
	"github.com/sarchlab/akita/v3/mem/cache"
	"github.com/sarchlab/akita/v3/mem/idealmemcontroller"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/akita/v3/tracing"
	"github.com/sarchlab/mgpusim/v3/protocol"
	"github.com/sarchlab/mgpusim/v3/timing/cp/internal/dispatching"
	"github.com/sarchlab/mgpusim/v3/timing/cp/internal/resource"
	"github.com/sarchlab/mgpusim/v3/timing/pagemigrationcontroller"
	"github.com/sarchlab/mgpusim/v3/timing/rdma"
)

// CommandProcessor is an Akita component that is responsible for receiving
// requests from the driver and dispatch the requests to other parts of the
// GPU.
type CommandProcessor struct {
	MigrationEpochs       *vm.MigrationEpochs
	epochToken            *vm.MigrationToken
	epochParents          map[string]epochCommand
	epochExpected         map[string]expectedControl
	RejectedEpochControls uint64
	*sim.TickingComponent

	Dispatchers        []dispatching.Dispatcher
	DMAEngine          sim.Port
	Driver             sim.Port
	TLBs               []sim.Port
	CUs                []sim.Port
	AddressTranslators []sim.Port
	RDMA               sim.Port
	PMC                sim.Port
	L1VCaches          []sim.Port
	L1SCaches          []sim.Port
	L1ICaches          []sim.Port
	L2Caches           []sim.Port
	DRAMControllers    []*idealmemcontroller.Comp

	ToDriver                   sim.Port
	toDriverSender             sim.BufferedSender
	ToDMA                      sim.Port
	toDMASender                sim.BufferedSender
	ToCUs                      sim.Port
	toCUsSender                sim.BufferedSender
	ToTLBs                     sim.Port
	toTLBsSender               sim.BufferedSender
	ToAddressTranslators       sim.Port
	toAddressTranslatorsSender sim.BufferedSender
	ToCaches                   sim.Port
	toCachesSender             sim.BufferedSender
	ToRDMA                     sim.Port
	toRDMASender               sim.BufferedSender
	ToPMC                      sim.Port
	toPMCSender                sim.BufferedSender

	currShootdownRequest  *protocol.ShootDownCommand
	currFlushRequest      *protocol.FlushReq
	currLocalPoolFlushReq *protocol.LocalPoolFlushReq

	localPoolFlushExpected map[string]string
	localPoolTLBAck        uint64
	localPoolCacheAck      uint64
	localPoolPhase         int // 0=none, 1=TLB, 2=AT drain, 3=L1V/L1S page-inv, 4=L2 writeback+inv

	numTLBs                      uint64
	numCUAck                     uint64
	numAddrTranslationFlushAck   uint64
	numAddrTranslationRestartAck uint64
	numTLBAck                    uint64
	numCacheACK                  uint64

	shootDownInProcess bool
	producerClosed     bool

	bottomKernelLaunchReqIDToTopReqMap map[string]*protocol.LaunchKernelReq
	bottomMemCopyH2DReqIDToTopReqMap   map[string]*protocol.MemCopyH2DReq
	bottomMemCopyD2HReqIDToTopReqMap   map[string]*protocol.MemCopyD2HReq
}

// CUInterfaceForCP defines the interface that a CP requires from CU.
type CUInterfaceForCP interface {
	resource.DispatchableCU

	// ControlPort returns a port on the CU that the CP can send controlling
	// messages to.
	ControlPort() sim.Port
}

// RegisterCU allows the Command Processor to control the CU.
func (p *CommandProcessor) RegisterCU(cu CUInterfaceForCP) {
	p.CUs = append(p.CUs, cu.ControlPort())
	for _, d := range p.Dispatchers {
		d.RegisterCU(cu)
	}
}

// Tick ticks
func (p *CommandProcessor) Tick(now sim.VTimeInSec) bool {
	madeProgress := false

	madeProgress = p.sendMsgsOut(now) || madeProgress
	madeProgress = p.tickDispatchers(now) || madeProgress
	madeProgress = p.processReqFromDriver(now) || madeProgress
	madeProgress = p.processRspFromInternal(now) || madeProgress
	madeProgress = p.tickLocalPoolDrain(now) || madeProgress

	return madeProgress
}

func (p *CommandProcessor) sendMsgsOut(now sim.VTimeInSec) bool {
	madeProgress := false

	madeProgress = p.sendMsgsOutFromPort(now, p.toDriverSender) || madeProgress
	madeProgress = p.sendMsgsOutFromPort(now, p.toDMASender) || madeProgress
	madeProgress = p.sendMsgsOutFromPort(now, p.toCUsSender) || madeProgress
	madeProgress = p.sendMsgsOutFromPort(now, p.toTLBsSender) || madeProgress
	madeProgress = p.sendMsgsOutFromPort(
		now, p.toAddressTranslatorsSender) || madeProgress
	madeProgress = p.sendMsgsOutFromPort(now, p.toCachesSender) || madeProgress
	madeProgress = p.sendMsgsOutFromPort(now, p.toRDMASender) || madeProgress
	madeProgress = p.sendMsgsOutFromPort(now, p.toPMCSender) || madeProgress

	return madeProgress
}

func (p *CommandProcessor) sendMsgsOutFromPort(
	now sim.VTimeInSec,
	sender sim.BufferedSender,
) (madeProgress bool) {
	for {
		ok := sender.Tick(now)
		if ok {
			madeProgress = true
		} else {
			return madeProgress
		}
	}
}

func (p *CommandProcessor) tickDispatchers(
	now sim.VTimeInSec,
) (madeProgress bool) {
	for _, d := range p.Dispatchers {
		madeProgress = d.Tick(now) || madeProgress
	}

	return madeProgress
}

func (p *CommandProcessor) processReqFromDriver(now sim.VTimeInSec) bool {
	msg := p.ToDriver.Peek()
	if msg == nil {
		return false
	}

	switch req := msg.(type) {
	case *protocol.LaunchKernelReq:
		return p.processLaunchKernelReq(now, req)
	case *protocol.FlushReq:
		return p.processFlushReq(now, req)
	case *protocol.MemCopyD2HReq, *protocol.MemCopyH2DReq:
		return p.processMemCopyReq(now, req)
	case *protocol.RDMADrainCmdFromDriver:
		return p.processRDMADrainCmd(now, req)
	case *protocol.RDMARestartCmdFromDriver:
		return p.processRDMARestartCommand(now, req)
	case *protocol.ShootDownCommand:
		return p.processShootdownCommand(now, req)
	case *protocol.GPURestartReq:
		return p.processGPURestartReq(now, req)
	case *protocol.PageMigrationReqToCP:
		return p.processPageMigrationReq(now, req)
	case *protocol.LocalPoolFlushReq:
		return p.processLocalPoolFlushReq(now, req)
	}

	panic("never")
}

func (p *CommandProcessor) processRspFromInternal(now sim.VTimeInSec) bool {
	madeProgress := false

	madeProgress = p.processRspFromDMAs(now) || madeProgress
	madeProgress = p.processRspFromRDMAs(now) || madeProgress
	madeProgress = p.processRspFromCUs(now) || madeProgress
	madeProgress = p.processRspFromATs(now) || madeProgress
	madeProgress = p.processRspFromCaches(now) || madeProgress
	madeProgress = p.processRspFromTLBs(now) || madeProgress
	madeProgress = p.processRspFromPMC(now) || madeProgress

	return madeProgress
}

func (p *CommandProcessor) processRspFromDMAs(now sim.VTimeInSec) bool {
	msg := p.ToDMA.Peek()
	if msg == nil {
		return false
	}

	switch req := msg.(type) {
	case *sim.GeneralRsp:
		return p.processMemCopyRsp(now, req)
	}

	panic("never")
}

func (p *CommandProcessor) processRspFromRDMAs(now sim.VTimeInSec) bool {
	msg := p.ToRDMA.Peek()
	if msg == nil {
		return false
	}

	switch req := msg.(type) {
	case *rdma.DrainRsp:
		return p.processRDMADrainRsp(now, req)
	case *rdma.RestartRsp:
		return p.processRDMARestartRsp(now, req)
	}

	panic("never")
}

func (p *CommandProcessor) processRspFromCUs(now sim.VTimeInSec) bool {
	msg := p.ToCUs.Peek()
	if msg == nil {
		return false
	}

	switch req := msg.(type) {
	case *protocol.CUPipelineFlushRsp:
		return p.processCUPipelineFlushRsp(now, req)
	case *protocol.CUPipelineRestartRsp:
		return p.processCUPipelineRestartRsp(now, req)
	}

	return false
}

func (p *CommandProcessor) processRspFromCaches(now sim.VTimeInSec) bool {
	msg := p.ToCaches.Peek()
	if msg == nil {
		return false
	}

	switch req := msg.(type) {
	case *cache.FlushRsp:
		return p.processCacheFlushRsp(now, req)
	case *cache.RestartRsp:
		return p.processCacheRestartRsp(now, req)
	}

	panic("never")
}

func (p *CommandProcessor) processRspFromATs(now sim.VTimeInSec) bool {
	item := p.ToAddressTranslators.Peek()
	if item == nil {
		return false
	}

	msg := item.(*mem.ControlMsg)

	if p.numAddrTranslationFlushAck > 0 {
		return p.processAddressTranslatorFlushRsp(now, msg)
	} else if p.numAddrTranslationRestartAck > 0 {
		return p.processAddressTranslatorRestartRsp(now, msg)
	}

	if p.MigrationEpochs != nil {
		// A delayed/duplicate closure response cannot enter a later phase or panic.
		p.RejectedEpochControls++
		p.ToAddressTranslators.Retrieve(now)
		return true
	}
	panic("never")
}

func (p *CommandProcessor) processRspFromTLBs(now sim.VTimeInSec) bool {
	msg := p.ToTLBs.Peek()
	if msg == nil {
		return false
	}

	switch req := msg.(type) {
	case *tlb.FlushRsp:
		return p.processTLBFlushRsp(now, req)
	case *tlb.RestartRsp:
		return p.processTLBRestartRsp(now, req)
	}

	panic("never")
}

func (p *CommandProcessor) processRspFromPMC(now sim.VTimeInSec) bool {
	msg := p.ToPMC.Peek()
	if msg == nil {
		return false
	}

	switch req := msg.(type) {
	case *pagemigrationcontroller.PageMigrationRspFromPMC:
		return p.processPageMigrationRsp(now, req)
	}

	panic("never")
}

func (p *CommandProcessor) processLaunchKernelReq(
	now sim.VTimeInSec,
	req *protocol.LaunchKernelReq,
) bool {
	d := p.findAvailableDispatcher()
	if d == nil {
		return false
	}
	d.StartDispatching(req)
	p.ToDriver.Retrieve(now)

	tracing.TraceReqReceive(req, p)
	// tracing.TraceReqInitiate(&reqToBottom, now, p,
	// 	tracing.MsgIDAtReceiver(req, p))

	return true
}

func (p *CommandProcessor) findAvailableDispatcher() dispatching.Dispatcher {
	for _, d := range p.Dispatchers {
		if !d.IsDispatching() {
			return d
		}
	}

	return nil
}
func (p *CommandProcessor) processRDMADrainCmd(
	now sim.VTimeInSec,
	cmd *protocol.RDMADrainCmdFromDriver,
) bool {
	if cmd.PageSelective {
		return p.processPageDrain(now, cmd)
	}
	if !p.beginEpochCommand(now, "drain", cmd) {
		return true
	}
	req := rdma.DrainReqBuilder{}.
		WithSendTime(now).
		WithSrc(p.ToRDMA).
		WithDst(p.RDMA).
		Build()

	if p.MigrationEpochs != nil && p.MigrationEpochs.PhysicalQuiescenceEnabled() {
		req.DrainAccepted = true
	}
	p.trackEpochControl(req)
	p.toRDMASender.Send(req)
	p.ToDriver.Retrieve(now)

	return true
}

func (p *CommandProcessor) processRDMADrainRsp(
	now sim.VTimeInSec,
	rsp *rdma.DrainRsp,
) bool {
	if p.MigrationEpochs != nil && p.MigrationEpochs.PageSelectiveEnabled() {
		return p.processPageDrainRsp(now, rsp)
	}
	if ok, blocked := p.acceptEpochACK(now, "drain", rsp, p.ToRDMA); !ok {
		return !blocked
	}
	req := protocol.NewRDMADrainRspToDriver(now, p.ToDriver, p.Driver)

	p.epochReply("drain", req)
	p.toDriverSender.Send(req)
	p.ToRDMA.Retrieve(now)

	return true
}

func (p *CommandProcessor) processShootdownCommand(
	now sim.VTimeInSec,
	cmd *protocol.ShootDownCommand,
) bool {
	if cmd.PageSelective {
		return p.processPageControl(now, cmd)
	}
	if p.shootDownInProcess == true {
		return false
	}

	stage := "shootdown"
	if cmd.ProducerClosure {
		stage = "closure"
	}
	if !p.beginEpochCommand(now, stage, cmd) {
		return true
	}
	p.currShootdownRequest = cmd
	p.shootDownInProcess = true
	if !cmd.ProducerClosure && p.producerClosed {
		p.startFinalCacheFlush(now)
		p.ToDriver.Retrieve(now)
		return true
	}

	for i := 0; i < len(p.CUs); i++ {
		p.numCUAck++
		req := protocol.CUPipelineFlushReqBuilder{}.
			WithSendTime(now).
			WithSrc(p.ToCUs).
			WithDst(p.CUs[i]).
			Build()
		p.trackEpochControl(req)
		p.toCUsSender.Send(req)
	}

	p.ToDriver.Retrieve(now)

	return true
}

func (p *CommandProcessor) processCUPipelineFlushRsp(
	now sim.VTimeInSec,
	rsp *protocol.CUPipelineFlushRsp,
) bool {
	if ok, blocked := p.acceptEpochACK(now, "cu_flush", rsp, p.ToCUs); !ok {
		return !blocked
	}
	p.numCUAck--

	if p.numCUAck == 0 {
		for i := 0; i < len(p.AddressTranslators); i++ {
			req := mem.ControlMsgBuilder{}.
				WithSendTime(now).
				WithSrc(p.ToAddressTranslators).
				WithDst(p.AddressTranslators[i]).
				ToDiscardTransactions().
				Build()
			req.DrainPhysical = p.currShootdownRequest != nil && p.currShootdownRequest.ProducerClosure
			p.trackEpochControl(req)
			p.toAddressTranslatorsSender.Send(req)
			p.numAddrTranslationFlushAck++
		}
	}

	p.ToCUs.Retrieve(now)

	return true
}

func (p *CommandProcessor) processAddressTranslatorFlushRsp(
	now sim.VTimeInSec,
	msg *mem.ControlMsg,
) bool {
	if ok, blocked := p.acceptEpochACK(now, "at_flush", msg, p.ToAddressTranslators); !ok {
		return !blocked
	}
	p.numAddrTranslationFlushAck--

	if p.numAddrTranslationFlushAck == 0 {
		if p.currShootdownRequest != nil && p.currShootdownRequest.ProducerClosure {
			p.producerClosed = true
			r := protocol.NewShootdownCompleteRsp(now, p.ToDriver, p.Driver)
			r.ProducerClosure = true
			p.epochReply("closure", r)
			p.toDriverSender.Send(r)
			p.shootDownInProcess = false
		} else {
			p.startFinalCacheFlush(now)
		}
	}

	p.ToAddressTranslators.Retrieve(now)

	return true
}

func (p *CommandProcessor) startFinalCacheFlush(now sim.VTimeInSec) {
	for _, port := range p.L1SCaches {
		p.flushAndResetL1Cache(now, port)
	}

	for _, port := range p.L1VCaches {
		p.flushAndResetL1Cache(now, port)
	}

	for _, port := range p.L1ICaches {
		p.flushAndResetL1Cache(now, port)
	}

	for _, port := range p.L2Caches {
		p.flushAndResetL2Cache(now, port)
	}
}

func (p *CommandProcessor) flushAndResetL1Cache(
	now sim.VTimeInSec,
	port sim.Port,
) {
	req := cache.FlushReqBuilder{}.
		WithSendTime(now).
		WithSrc(p.ToCaches).
		WithDst(port).
		PauseAfterFlushing().
		DiscardInflight().
		InvalidateAllCacheLines().
		Build()

	p.trackEpochControl(req)
	p.toCachesSender.Send(req)
	p.numCacheACK++
}

func (p *CommandProcessor) flushAndResetL2Cache(now sim.VTimeInSec, port sim.Port) {
	req := cache.FlushReqBuilder{}.
		WithSendTime(now).
		WithSrc(p.ToCaches).
		WithDst(port).
		PauseAfterFlushing().
		DiscardInflight().
		InvalidateAllCacheLines().
		Build()

	p.trackEpochControl(req)
	p.toCachesSender.Send(req)
	p.numCacheACK++
}

func (p *CommandProcessor) processCacheFlushRsp(
	now sim.VTimeInSec,
	rsp *cache.FlushRsp,
) bool {
	if p.localPoolFlushExpected != nil {
		if _, ok := p.localPoolFlushExpected[rsp.RspTo]; ok {
			return p.processLocalPoolCacheRsp(now, rsp)
		}
	}
	if p.MigrationEpochs != nil && p.MigrationEpochs.PageSelectiveEnabled() && p.shootDownInProcess {
		return p.processPageCacheRsp(now, rsp)
	}
	if ok, blocked := p.acceptEpochACK(now, "cache_flush", rsp, p.ToCaches); !ok {
		return !blocked
	}
	p.numCacheACK--
	p.ToCaches.Retrieve(now)

	if p.numCacheACK == 0 {
		if p.shootDownInProcess {
			return p.processCacheFlushCausedByTLBShootdown(now, rsp)
		}
		return p.processRegularCacheFlush(now, rsp)
	}

	return true
}

func (p *CommandProcessor) processRegularCacheFlush(
	now sim.VTimeInSec,
	flushRsp *cache.FlushRsp,
) bool {
	rsp := sim.GeneralRspBuilder{}.
		WithSendTime(now).
		WithSrc(p.ToDriver).
		WithDst(p.Driver).
		WithOriginalReq(p.currFlushRequest).
		Build()

	p.toDriverSender.Send(rsp)

	tracing.TraceReqComplete(p.currFlushRequest, p)
	p.currFlushRequest = nil

	return true
}

func (p *CommandProcessor) processCacheFlushCausedByTLBShootdown(
	now sim.VTimeInSec,
	flushRsp *cache.FlushRsp,
) bool {
	p.currFlushRequest = nil

	for i := 0; i < len(p.TLBs); i++ {
		shootDownCmd := p.currShootdownRequest
		req := tlb.FlushReqBuilder{}.
			WithSendTime(now).
			WithSrc(p.ToTLBs).
			WithDst(p.TLBs[i]).
			WithPID(shootDownCmd.PID).
			WithVAddrs(shootDownCmd.VAddr).
			Build()

		p.trackEpochControl(req)
		p.toTLBsSender.Send(req)
		p.numTLBAck++
	}

	return true
}

func (p *CommandProcessor) processTLBFlushRsp(
	now sim.VTimeInSec,
	rsp *tlb.FlushRsp,
) bool {
	if p.localPoolFlushExpected != nil {
		if _, ok := p.localPoolFlushExpected[rsp.RespondTo]; ok {
			return p.processLocalPoolTLBRsp(now, rsp)
		}
	}
	if p.MigrationEpochs != nil && p.MigrationEpochs.PageSelectiveEnabled() {
		return p.processPageTLBRsp(now, rsp)
	}
	if ok, blocked := p.acceptEpochACK(now, "tlb_flush", rsp, p.ToTLBs); !ok {
		return !blocked
	}
	p.numTLBAck--

	if p.numTLBAck == 0 {
		req := protocol.NewShootdownCompleteRsp(now, p.ToDriver, p.Driver)
		p.epochReply("shootdown", req)
		p.toDriverSender.Send(req)

		p.shootDownInProcess = false
	}

	p.ToTLBs.Retrieve(now)

	return true
}

func (p *CommandProcessor) processRDMARestartCommand(
	now sim.VTimeInSec,
	cmd *protocol.RDMARestartCmdFromDriver,
) bool {
	stage := "rdma_restart"
	if cmd.BeforeCopy {
		stage = "early_rdma_restart"
	}
	if !p.beginEpochCommand(now, stage, cmd) {
		return true
	}
	req := rdma.RestartReqBuilder{}.
		WithSrc(p.ToRDMA).
		WithDst(p.RDMA).
		WithSendTime(now).
		Build()

	p.trackEpochControl(req)
	p.toRDMASender.Send(req)

	p.ToDriver.Retrieve(now)

	return true
}

func (p *CommandProcessor) processRDMARestartRsp(now sim.VTimeInSec, rsp *rdma.RestartRsp) bool {
	if ok, blocked := p.acceptEpochACK(now, "rdma_restart", rsp, p.ToRDMA); !ok {
		return !blocked
	}
	req := protocol.NewRDMARestartRspToDriver(now, p.ToDriver, p.Driver)
	stage := "rdma_restart"
	if p.epochParents["early_rdma_restart"] != nil {
		stage = "early_rdma_restart"
	}
	p.epochReply(stage, req)
	p.toDriverSender.Send(req)
	p.ToRDMA.Retrieve(now)

	return true
}

func (p *CommandProcessor) processGPURestartReq(
	now sim.VTimeInSec,
	cmd *protocol.GPURestartReq,
) bool {
	stage := "gpu_restart"
	if cmd.BeforeCopy {
		switch cmd.RestartPart {
		case "receivers":
			stage = "early_receivers"
		case "compute":
			stage = "early_gpu_restart"
		default:
			p.RejectedEpochControls++
			p.ToDriver.Retrieve(now)
			return true
		}
	}
	if !p.beginEpochCommand(now, stage, cmd) {
		return true
	}
	if cmd.BeforeCopy && cmd.RestartPart == "compute" {
		p.restartComputeUnits(now)
		p.ToDriver.Retrieve(now)
		return true
	}
	for _, port := range p.L2Caches {
		p.restartCache(now, port)
	}
	for _, port := range p.L1ICaches {
		p.restartCache(now, port)
	}
	for _, port := range p.L1SCaches {
		p.restartCache(now, port)
	}

	for _, port := range p.L1VCaches {
		p.restartCache(now, port)
	}

	p.ToDriver.Retrieve(now)

	return true
}

func (p *CommandProcessor) restartCache(now sim.VTimeInSec, port sim.Port) {
	req := cache.RestartReqBuilder{}.
		WithSendTime(now).
		WithSrc(p.ToCaches).
		WithDst(port).
		Build()

	p.trackEpochControl(req)
	p.toCachesSender.Send(req)

	p.numCacheACK++
}

func (p *CommandProcessor) processCacheRestartRsp(
	now sim.VTimeInSec,
	rsp *cache.RestartRsp,
) bool {
	if ok, blocked := p.acceptEpochACK(now, "cache_restart", rsp, p.ToCaches); !ok {
		return !blocked
	}
	p.numCacheACK--
	if p.numCacheACK == 0 {
		for i := 0; i < len(p.TLBs); i++ {
			p.numTLBAck++

			req := tlb.RestartReqBuilder{}.
				WithSendTime(now).
				WithSrc(p.ToTLBs).
				WithDst(p.TLBs[i]).
				Build()
			p.trackEpochControl(req)
			p.toTLBsSender.Send(req)
		}
	}

	p.ToCaches.Retrieve(now)

	return true
}

func (p *CommandProcessor) processTLBRestartRsp(
	now sim.VTimeInSec,
	rsp *tlb.RestartRsp,
) bool {
	if ok, blocked := p.acceptEpochACK(now, "tlb_restart", rsp, p.ToTLBs); !ok {
		return !blocked
	}
	p.numTLBAck--

	if p.numTLBAck == 0 {
		for i := 0; i < len(p.AddressTranslators); i++ {
			req := mem.ControlMsgBuilder{}.
				WithSendTime(now).
				WithSrc(p.ToAddressTranslators).
				WithDst(p.AddressTranslators[i]).
				ToRestart().
				Build()
			p.trackEpochControl(req)
			p.toAddressTranslatorsSender.Send(req)

			// fmt.Printf("Restarting %s\n", p.AddressTranslators[i].Name())

			p.numAddrTranslationRestartAck++
		}
	}

	p.ToTLBs.Retrieve(now)

	return true
}

func (p *CommandProcessor) processAddressTranslatorRestartRsp(
	now sim.VTimeInSec,
	rsp *mem.ControlMsg,
) bool {
	if ok, blocked := p.acceptEpochACK(now, "at_restart", rsp, p.ToAddressTranslators); !ok {
		return !blocked
	}
	p.numAddrTranslationRestartAck--

	if p.numAddrTranslationRestartAck == 0 {
		if p.MigrationEpochs != nil && p.MigrationEpochs.EarlyRestartEnabled() {
			rsp := protocol.NewGPURestartRsp(now, p.ToDriver, p.Driver)
			p.epochReply("early_receivers", rsp)
			p.toDriverSender.Send(rsp)
		} else {
			p.restartComputeUnits(now)
		}
	}

	p.ToAddressTranslators.Retrieve(now)

	return true
}

func (p *CommandProcessor) restartComputeUnits(now sim.VTimeInSec) {
	for _, port := range p.CUs {
		req := protocol.CUPipelineRestartReqBuilder{}.WithSendTime(now).WithSrc(p.ToCUs).WithDst(port).Build()
		p.trackEpochControl(req)
		p.toCUsSender.Send(req)
		p.numCUAck++
	}
}

func (p *CommandProcessor) processCUPipelineRestartRsp(
	now sim.VTimeInSec,
	rsp *protocol.CUPipelineRestartRsp,
) bool {
	if ok, blocked := p.acceptEpochACK(now, "cu_restart", rsp, p.ToCUs); !ok {
		return !blocked
	}
	p.numCUAck--

	if p.numCUAck == 0 {
		rsp := protocol.NewGPURestartRsp(now, p.ToDriver, p.Driver)
		stage := "gpu_restart"
		if p.epochParents["early_gpu_restart"] != nil {
			stage = "early_gpu_restart"
		}
		p.epochReply(stage, rsp)
		p.toDriverSender.Send(rsp)
	}

	p.ToCUs.Retrieve(now)

	return true
}

func (p *CommandProcessor) processPageMigrationReq(
	now sim.VTimeInSec,
	cmd *protocol.PageMigrationReqToCP,
) bool {
	if !p.beginEpochCommand(now, "copy", cmd) {
		return true
	}
	builder := pagemigrationcontroller.PageMigrationReqToPMCBuilder{}.
		WithSendTime(now).
		WithSrc(p.ToPMC).
		WithDst(p.PMC).
		WithPageSize(cmd.PageSize).
		WithPMCPortOfRemoteGPU(cmd.DestinationPMCPort).
		WithReadFrom(cmd.ToReadFromPhysicalAddress).
		WithWriteTo(cmd.ToWriteToPhysicalAddress)
	if n := len(cmd.BatchVAddrs); n > 1 {
		builder = builder.
			WithPageCount(n).
			WithSourcePAddrs(cmd.SourcePAddrs).
			WithDestPAddrs(cmd.DestPAddrs).
			WithWireBudgetBytes(cmd.WireBudgetBytes)
	}
	req := builder.Build()
	p.trackEpochControl(req)
	p.toPMCSender.Send(req)

	p.ToDriver.Retrieve(now)

	return true
}

func (p *CommandProcessor) processLocalPoolFlushReq(
	now sim.VTimeInSec,
	q *protocol.LocalPoolFlushReq,
) bool {
	if p.shootDownInProcess || p.currFlushRequest != nil || p.currLocalPoolFlushReq != nil || p.numCacheACK != 0 || p.numTLBAck != 0 {
		return false
	}
	if q == nil || len(q.VAddr) == 0 {
		if !p.FinishLocalPoolFlush(now, q, "empty_local_pool_flush") {
			return false
		}
		p.ToDriver.Retrieve(now)
		return true
	}
	if p.localPoolFlushExpected == nil {
		p.localPoolFlushExpected = map[string]string{}
	}
	p.currLocalPoolFlushReq = q
	p.localPoolTLBAck = 0
	p.localPoolCacheAck = 0
	p.localPoolPhase = 1
	for _, port := range p.TLBs {
		r := tlb.FlushReqBuilder{}.WithSrc(p.ToTLBs).WithDst(port).WithSendTime(now).WithPID(q.PID).WithVAddrs(q.VAddr).Build()
		r.Correlate = true
		r.LocalInvalidateOnly = true
		p.localPoolFlushExpected[r.ID] = "local_tlb"
		p.toTLBsSender.Send(r)
		p.localPoolTLBAck++
	}
	// Strict phased local demote isolation (zero mocked delays, zero hardResetCache):
	// Phase 1: invalidate VA in all TLBs first (no new translations can yield OldPAddr).
	// Phase 2: wait for every AT to drain all accepted physical references to OldPAddr.
	// Phase 3: invalidate OldPAddr lines in physically-tagged L1V/L1S caches.
	// Phase 4: flush dirty writeback L2 lines back to HBM before PMC compresses OldPAddr.
	if p.localPoolTLBAck == 0 {
		p.advanceLocalPoolFlush(now, "")
	}
	p.ToDriver.Retrieve(now)
	return true
}

type localPoolPagePhysicalIdler interface {
	PagePhysicalIdle(vm.MigrationToken) bool
}

func (p *CommandProcessor) localPoolATsIdle(oldPAddr uint64) bool {
	scope := vm.MigrationToken{SourcePA: oldPAddr, PageBytes: 4096}
	for _, port := range p.AddressTranslators {
		if port == nil {
			continue
		}
		if at, ok := port.Component().(localPoolPagePhysicalIdler); ok {
			if !at.PagePhysicalIdle(scope) {
				return false
			}
		}
	}
	return true
}

func (p *CommandProcessor) tickLocalPoolDrain(now sim.VTimeInSec) bool {
	if p.currLocalPoolFlushReq == nil || p.localPoolPhase != 2 {
		return false
	}
	q := p.currLocalPoolFlushReq
	if !p.localPoolATsIdle(q.OldPAddr) {
		p.TickLater(now)
		return false
	}
	p.startLocalPoolL1Phase(now, q)
	return true
}

func (p *CommandProcessor) startLocalPoolL1Phase(now sim.VTimeInSec, q *protocol.LocalPoolFlushReq) {
	p.localPoolPhase = 3
	for _, group := range [][]sim.Port{p.L1VCaches, p.L1SCaches} {
		for _, port := range group {
			r := cache.FlushReqBuilder{}.WithSrc(p.ToCaches).WithDst(port).WithSendTime(now).Build()
			r.LocalInvalidatePAddr = q.OldPAddr
			r.LocalInvalidatePageBytes = 4096
			p.localPoolFlushExpected[r.ID] = "local_cache"
			p.toCachesSender.Send(r)
			p.localPoolCacheAck++
		}
	}
	if p.localPoolCacheAck == 0 {
		p.startLocalPoolL2Phase(now, q)
	}
}

func (p *CommandProcessor) startLocalPoolL2Phase(now sim.VTimeInSec, q *protocol.LocalPoolFlushReq) {
	if len(p.L2Caches) == 0 {
		p.currLocalPoolFlushReq = nil
		p.localPoolPhase = 0
		p.FinishLocalPoolFlush(now, q, "")
		return
	}
	p.localPoolPhase = 4
	for _, port := range p.L2Caches {
		r := cache.FlushReqBuilder{}.WithSrc(p.ToCaches).WithDst(port).WithSendTime(now).Build()
		r.InvalidateAllCachelines = true
		p.localPoolFlushExpected[r.ID] = "local_cache"
		p.toCachesSender.Send(r)
		p.localPoolCacheAck++
	}
}

func (p *CommandProcessor) advanceLocalPoolFlush(now sim.VTimeInSec, failure string) {
	req := p.currLocalPoolFlushReq
	if req == nil {
		return
	}
	if failure != "" || req.Op != "demote" || req.OldPAddr == 0 {
		p.currLocalPoolFlushReq = nil
		p.localPoolPhase = 0
		p.FinishLocalPoolFlush(now, req, failure)
		return
	}
	switch p.localPoolPhase {
	case 1:
		p.localPoolPhase = 2
		if !p.localPoolATsIdle(req.OldPAddr) {
			p.TickLater(now)
			return
		}
		p.startLocalPoolL1Phase(now, req)
	case 3:
		p.startLocalPoolL2Phase(now, req)
	default:
		p.currLocalPoolFlushReq = nil
		p.localPoolPhase = 0
		p.FinishLocalPoolFlush(now, req, "")
	}
}

func (p *CommandProcessor) processLocalPoolTLBRsp(now sim.VTimeInSec, rsp *tlb.FlushRsp) bool {
	if p.localPoolTLBAck == 1 && p.localPoolCacheAck == 0 && !p.toDriverSender.CanSend(1) {
		return false
	}
	delete(p.localPoolFlushExpected, rsp.RespondTo)
	p.localPoolTLBAck--
	p.ToTLBs.Retrieve(now)
	if p.localPoolTLBAck == 0 && p.localPoolCacheAck == 0 && p.currLocalPoolFlushReq != nil {
		p.advanceLocalPoolFlush(now, rsp.Failure)
	}
	return true
}

func (p *CommandProcessor) processLocalPoolCacheRsp(now sim.VTimeInSec, rsp *cache.FlushRsp) bool {
	if p.localPoolCacheAck == 1 && p.localPoolTLBAck == 0 && !p.toDriverSender.CanSend(1) {
		return false
	}
	delete(p.localPoolFlushExpected, rsp.RspTo)
	p.localPoolCacheAck--
	p.ToCaches.Retrieve(now)
	if p.localPoolTLBAck == 0 && p.localPoolCacheAck == 0 && p.currLocalPoolFlushReq != nil {
		p.advanceLocalPoolFlush(now, rsp.Failure)
	}
	return true
}

func (p *CommandProcessor) processPageMigrationRsp(
	now sim.VTimeInSec,
	rsp *pagemigrationcontroller.PageMigrationRspFromPMC,
) bool {
	if ok, blocked := p.acceptEpochACK(now, "copy", rsp, p.ToPMC); !ok {
		return !blocked
	}
	req := protocol.NewPageMigrationRspToDriver(now, p.ToDriver, p.Driver)

	if p.MigrationEpochs != nil {
		req.Bytes = rsp.Bytes
	}
	p.epochReply("copy", req)
	p.toDriverSender.Send(req)

	p.ToPMC.Retrieve(now)

	return true
}

func (p *CommandProcessor) processFlushReq(
	now sim.VTimeInSec,
	req *protocol.FlushReq,
) bool {
	if p.numCacheACK > 0 || p.currLocalPoolFlushReq != nil {
		return false
	}

	for _, port := range p.L1ICaches {
		p.flushCache(now, port)
	}

	for _, port := range p.L1SCaches {
		p.flushCache(now, port)
	}

	for _, port := range p.L1VCaches {
		p.flushCache(now, port)
	}

	for _, port := range p.L2Caches {
		p.flushCache(now, port)
	}

	p.currFlushRequest = req
	if p.numCacheACK == 0 {
		rsp := sim.GeneralRspBuilder{}.
			WithSendTime(now).
			WithSrc(p.ToDriver).
			WithDst(p.Driver).
			WithOriginalReq(req).
			Build()
		p.toDriverSender.Send(rsp)
	}

	p.ToDriver.Retrieve(now)

	tracing.TraceReqReceive(req, p)

	return true
}

func (p *CommandProcessor) flushCache(now sim.VTimeInSec, port sim.Port) {
	flushReq := cache.FlushReqBuilder{}.
		WithSendTime(now).
		WithSrc(p.ToCaches).
		WithDst(port).
		Build()
	p.trackEpochControl(flushReq)
	p.toCachesSender.Send(flushReq)
	p.numCacheACK++
}

func (p *CommandProcessor) cloneMemCopyH2DReq(
	req *protocol.MemCopyH2DReq,
) *protocol.MemCopyH2DReq {
	cloned := *req
	cloned.ID = sim.GetIDGenerator().Generate()
	p.bottomMemCopyH2DReqIDToTopReqMap[cloned.ID] = req
	return &cloned
}

func (p *CommandProcessor) cloneMemCopyD2HReq(
	req *protocol.MemCopyD2HReq,
) *protocol.MemCopyD2HReq {
	cloned := *req
	cloned.ID = sim.GetIDGenerator().Generate()
	p.bottomMemCopyD2HReqIDToTopReqMap[cloned.ID] = req
	return &cloned
}

func (p *CommandProcessor) processMemCopyReq(
	now sim.VTimeInSec,
	req sim.Msg,
) bool {
	if p.numCacheACK > 0 || p.currLocalPoolFlushReq != nil {
		return false
	}

	var cloned sim.Msg
	switch req := req.(type) {
	case *protocol.MemCopyH2DReq:
		cloned = p.cloneMemCopyH2DReq(req)
	case *protocol.MemCopyD2HReq:
		cloned = p.cloneMemCopyD2HReq(req)
	default:
		panic("unknown type")
	}

	cloned.Meta().Dst = p.DMAEngine
	cloned.Meta().Src = p.ToDMA
	cloned.Meta().SendTime = now

	p.toDMASender.Send(cloned)
	p.ToDriver.Retrieve(now)

	tracing.TraceReqReceive(req, p)
	tracing.TraceReqInitiate(cloned, p, tracing.MsgIDAtReceiver(req, p))

	return true
}

func (p *CommandProcessor) findAndRemoveOriginalMemCopyRequest(
	rsp sim.Rsp,
) sim.Msg {
	rspTo := rsp.GetRspTo()

	originalH2DReq, ok := p.bottomMemCopyH2DReqIDToTopReqMap[rspTo]
	if ok {
		delete(p.bottomMemCopyH2DReqIDToTopReqMap, rspTo)
		return originalH2DReq
	}

	originalD2HReq, ok := p.bottomMemCopyD2HReqIDToTopReqMap[rspTo]
	if ok {
		delete(p.bottomMemCopyD2HReqIDToTopReqMap, rspTo)
		return originalD2HReq
	}

	panic("never")
}

func (p *CommandProcessor) processMemCopyRsp(
	now sim.VTimeInSec,
	req sim.Rsp,
) bool {
	originalReq := p.findAndRemoveOriginalMemCopyRequest(req)

	rsp := sim.GeneralRspBuilder{}.
		WithDst(p.Driver).
		WithSrc(p.ToDriver).
		WithSendTime(now).
		WithOriginalReq(originalReq).
		Build()

	p.toDriverSender.Send(rsp)
	p.ToDMA.Retrieve(now)

	tracing.TraceReqComplete(originalReq, p)
	tracing.TraceReqFinalize(req, p)

	return true
}
