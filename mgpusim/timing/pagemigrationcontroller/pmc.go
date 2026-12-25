// Literature Provenance (Track A Inline PMC / SDMA Compression Path):
//   - MAG-Aware (Lal et al., IEEE CAL '20): PCIe 64 B flit-aware bypass gate.
//     Ref: docs/references/2020_CAL_MAG-Aware-Compression_Lal.pdf
//   - FinePack (Muthukrishnan et al., HPCA '23): framing & packet-quantization accounting.
//     Ref: docs/references/2023_HPCA_FinePack_Muthukrishnan.pdf
//   - Adaptive Inter-GPU Comp. (Tavana et al., IPDPS '19): congestion-gated admission.
//     Ref: docs/references/2019_IPDPS_Adaptive-Data-Compression_Tavana.pdf
//   - Comp.-Prefetch Interactions (Alameldeen & Wood, HPCA '07): coordinating link compression & prefetch.
//     Ref: docs/references/2007_HPCA_CompressionPrefetchInteractions_Alameldeen.pdf
//   - LIBRA (Huang, Guo & Xu, ISCA '26): closed-loop 2-bit PTE compressibility feedback.
//     Ref: LIBRA.pdf
package pagemigrationcontroller

import (
	"log"
	"math"
	"reflect"
	"sort"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/compression"
)

// LinkBWTelemetry mirrors the 48-FF hardware link-BW estimator per PCIe link:
//   - 16-bit saturating flit counter (WindowFlits)
//   - 16-bit saturating stall counter (WindowStalls)
//   - 16-bit Q8.8 fixed-point EWMA effective BW register (EWMAQ88)
//
// Derived strictly from completed flit service time and remote-port stall cycles.
type LinkBWTelemetry struct {
	RemotePortName   string
	WindowFlits      uint16
	WindowStalls     uint16
	EWMAQ88          uint16
	TotalFlits       uint64
	TotalBytes       uint64
	TotalStalls      uint64
	TotalServiceTime sim.VTimeInSec
	Samples          uint64
	EffectiveBWGBps  float64
}

func satAddU16(cur uint16, delta uint64) uint16 {
	sum := uint64(cur) + delta
	if sum > math.MaxUint16 {
		return math.MaxUint16
	}
	return uint16(sum)
}

func (t *LinkBWTelemetry) recordFlitsAndBW(bytes, flits uint64, serviceTime sim.VTimeInSec) {
	t.WindowFlits = satAddU16(t.WindowFlits, flits)
	t.TotalFlits += flits
	t.TotalBytes += bytes
	if serviceTime <= 0 {
		return
	}
	t.TotalServiceTime += serviceTime
	instBW := float64(bytes) / (float64(serviceTime) * 1e9)
	if instBW < 0.1 {
		instBW = 0.1
	} else if instBW > 255.996 {
		instBW = 255.996
	}
	var ewma float64
	if t.Samples == 0 {
		ewma = instBW
	} else {
		// Hardware-friendly alpha = 1/4 shift-by-2 EWMA.
		ewma = (3.0*t.EffectiveBWGBps + instBW) * 0.25
	}
	if ewma < 0 {
		ewma = 0
	} else if ewma > 255.996 {
		ewma = 255.996
	}
	q := uint16(math.Round(ewma * 256.0))
	t.EWMAQ88 = q
	t.EffectiveBWGBps = float64(q) / 256.0
	t.Samples++
}

func (t *LinkBWTelemetry) recordStall(cycles uint64) {
	t.WindowStalls = satAddU16(t.WindowStalls, cycles)
	t.TotalStalls += cycles
}

type sourceBlockState struct {
	pullReqID       string
	totalSize       int
	wantCompression bool
	collected       []byte
	remainingLines  int
	dst             sim.Port
}

type subReadInfo struct {
	block  *sourceBlockState
	offset int
	memory sim.Port
}

// PageMigrationController control page migration
type PageMigrationController struct {
	// LegacyUnvalidatedPulls exists only to reproduce the retained-source legacy
	// diagnostics. Supported lifecycle setup rejects this compatibility option.
	LegacyUnvalidatedPulls bool
	sourcePulls            map[string]*sourcePull
	sourceToken            *vm.MigrationToken
	Epochs                 *vm.MigrationEpochs
	epochWrites            map[string]epochWrite
	epochPullSent          map[string]bool
	epochBytes             uint64
	RejectedEpochPackets   uint64
	*sim.TickingComponent

	remotePort   sim.Port
	ctrlPort     sim.Port
	localMemPort sim.Port

	RemotePMCAddressTable mem.LowModuleFinder

	currentMigrationRequest      *PageMigrationReqToPMC
	currentPullReqFromAnotherPMC []*DataPullReq

	toPullFromAnotherPMC         []*DataPullReq
	toSendLocalMemPort           []*mem.ReadReq
	dataReadyRspFromMemCtrl      []*mem.DataReadyRsp
	toRspToAnotherPMC            []*DataPullRsp
	receivedDataFromAnothePMC    []*DataPullRsp
	writeReqLocalMemPort         []*mem.WriteReq
	receivedWriteDoneFromMemCtrl *mem.WriteDoneRsp
	toSendToCtrlPort             *PageMigrationRspFromPMC

	onDemandPagingDataTransferSize uint64

	requestingPMCtrlPort sim.Port

	numDataRspPendingForPageMigration int
	reqIDToWriteAddressMap            map[string]uint64

	MemCtrlFinder mem.LowModuleFinder

	// CompFetch Compression Configuration and Telemetry
	CompressionEnabled          bool
	CompressionCodec            string // e.g., "adaptive", "stateless", "fpshuffle", "bdi", "zero", "lz4"
	CompressionLatency          sim.VTimeInSec
	DecompressionLatency        sim.VTimeInSec
	CompressionThroughputGBps   float64 // 0 = unlimited; >0 models finite pipelined initiation interval
	DecompressionThroughputGBps float64
	ChargeFallbackLatency       bool   // charge source compressor pipeline latency/throughput on raw fallback chunks
	FlitAwareGate               bool   // bypass compression unless compressed packet strictly saves >= 1 64B PCIe flit
	AdmissionPolicy             string // "always" (default) or "congestion-gated"
	CongestionWindowNS          float64
	CongestionMinPages          int
	PTEHintFeedbackEnabled      bool // closed-loop 2-bit PTE compressibility feedback with LIBRA
	LookupPTEHint               func(pid vm.PID, vaddr uint64) uint8
	OnPageCompressibility       func(pid vm.PID, vaddr uint64, hint uint8, rawFlits, compFlits uint64)
	OnPageMigrationBytes        func(pid vm.PID, vaddr uint64, compBytes int, compressed bool)
	TotalCompressedBytes        uint64
	TotalUncompressedBytes      uint64
	TotalCompressedChunks       uint64
	TotalUncompressedChunks     uint64
	TotalFPShuffleChunks        uint64
	TotalGatedBypassBlocks      uint64
	TotalFlitBypassBlocks       uint64
	TotalPTEHintBypassBlocks    uint64
	TotalRemotePortStalls       uint64
	TotalWireTrafficBytes       uint64
	TotalWireFlitsSent          uint64
	TotalCodecQueueWaitTime     sim.VTimeInSec
	TotalCodecServiceTime       sim.VTimeInSec
	pullReqCompressedMap        map[string]bool
	subReadMap                  map[string]subReadInfo
	recentMigrationTimes        []sim.VTimeInSec
	compressFreeUntil           sim.VTimeInSec
	decompressFreeUntil         sim.VTimeInSec
	pageCompBytesAccum          int
	pageHadCompressedBlock      bool

	// Multi-page fragment burst & W_max wire budget state/telemetry
	MaxWireBudgetBytes       uint64
	TotalWireBudgetThrottles uint64
	TotalMultiPageMigrations uint64
	TotalPagesMigrated       uint64
	PeakInFlightWireBytes    uint64
	burstWireBudget          uint64
	burstTotalBytes          uint64
	burstInFlightBytes       uint64
	burstEstBytesPerBlock    uint64
	burstWireBytes           uint64
	burstCompressedSamples   uint64
	burstReqReserve          map[string]uint64

	// Causal 48-FF per-link & aggregate link-BW telemetry (zero CLI oracle)
	linkTelemetry       map[string]*LinkBWTelemetry
	aggregateLinkTel    LinkBWTelemetry
	pullSendTime        map[string]sim.VTimeInSec
	pullRemoteName      map[string]string
	pullStallCycles     map[string]uint64
	rspFirstAttemptTime map[string]sim.VTimeInSec
	rspStallCycles      map[string]uint64
	lastLinkRecvTime    map[string]sim.VTimeInSec
	lastLinkSendTime    map[string]sim.VTimeInSec

	// Local HBM Compressed Victim Pool unpack/compaction engine & telemetry
	TotalLocalUnpacks           uint64
	TotalLocalCompactions       uint64
	TotalLocalUnpackHBMBytes    uint64
	TotalLocalUnpackTime        sim.VTimeInSec
	TotalLocalUnpackErrors      uint64
	TotalLocalUnpackCRCErrors   uint64
	TotalLocalUnpackPreemptions uint64
	TotalLocalUnpackRejected    uint64
	localUnpackNextSeq          uint64
	localMemArbPreferLocal      bool
	localUnpackQueue            []*localUnpackJob
	localUnpackActive           []*localUnpackJob
	localUnpackReadMap          map[string]*localUnpackRead
	localUnpackWriteMap         map[string]*localUnpackWrite
	localUnpackReadReqs         []*localUnpackReadReq
	localUnpackWriteReqs        []*localUnpackWriteReq
	localUnpackReadDone         []*mem.DataReadyRsp
	localUnpackWriteDone        []*mem.WriteDoneRsp

	DataTransferStartTime sim.VTimeInSec
	DataTransferEndTime   sim.VTimeInSec
	TotalDataTransferTime sim.VTimeInSec

	isHandlingPageMigration bool
}

// Tick updates the status of a PageMigrationController.
//
//nolint:gocyclo
func (e *PageMigrationController) Tick(now sim.VTimeInSec) bool {
	madeProgress := false

	madeProgress = e.sendMigrationReqToAnotherPMC(now) || madeProgress
	madeProgress = e.arbitrateLocalMemPort(now) || madeProgress
	madeProgress = e.sendMigrationCompleteRspToCtrlPort(now) || madeProgress
	madeProgress = e.sendDataReadyRspToRequestingPMC(now) || madeProgress
	madeProgress = e.processFromOutside(now) || madeProgress
	madeProgress = e.processFromCtrlPort(now) || madeProgress
	madeProgress = e.processFromMemCtrl(now) || madeProgress
	madeProgress = e.processPageMigrationReqFromCtrlPort(now) || madeProgress
	madeProgress = e.processReadPageReqFromAnotherPMC(now) || madeProgress
	madeProgress = e.processDataReadyRspFromMemCtrl(now) || madeProgress
	madeProgress = e.processDataPullRsp(now) || madeProgress
	madeProgress = e.processWriteDoneRspFromMemCtrl(now) || madeProgress
	madeProgress = e.tickLocalUnpack(now) || madeProgress

	return madeProgress
}

func (e *PageMigrationController) processFromOutside(
	now sim.VTimeInSec,
) bool {
	req := e.remotePort.Peek()
	if req == nil {
		return false
	}

	switch req := req.(type) {
	case *DataPullReq:
		return e.handleDataPullReq(now, req)
	case *DataPullRsp:
		return e.handleDataPullRsp(now, req)
	default:
		log.Panicf("cannot process request of type %s", reflect.TypeOf(req))
		return false
	}
}

func (e *PageMigrationController) processFromCtrlPort(
	now sim.VTimeInSec,
) bool {
	//PMC handles only one page migration req at a time
	if e.isHandlingPageMigration {
		return false
	}

	req := e.ctrlPort.Retrieve(now)
	if req == nil {
		return false
	}

	e.DataTransferStartTime = now

	switch req := req.(type) {
	case *PageMigrationReqToPMC:
		return e.handleMigrationReqFromCtrlPort(now, req)
	default:
		log.Panicf("cannot process request of type %s", reflect.TypeOf(req))
		return false
	}
}

func (e *PageMigrationController) handleMigrationReqFromCtrlPort(
	now sim.VTimeInSec,
	req *PageMigrationReqToPMC,
) bool {
	e.currentMigrationRequest = req
	return true
}

func (e *PageMigrationController) processPageMigrationReqFromCtrlPort(
	now sim.VTimeInSec,
) bool {
	if e.currentMigrationRequest == nil {
		return false
	}

	if e.isHandlingPageMigration {
		return false
	}

	if e.Epochs != nil {
		if !e.validEpochCopy() {
			e.rejectEpochCopy(now)
			return true
		}
		e.epochWrites = map[string]epochWrite{}
		e.epochPullSent = map[string]bool{}
		e.epochBytes = 0
	}
	destination := e.currentMigrationRequest.PMCPortOfRemoteGPU
	srcAddrs, dstAddrs, perPageSize, totalBytes, errMsg := e.resolveBurstPages(e.currentMigrationRequest)
	if errMsg != "" {
		ack := PageMigrationRspFromPMCBuilder{}.WithSendTime(now).WithSrc(e.ctrlPort).WithDst(e.currentMigrationRequest.Src).Build()
		ack.Migration = e.currentMigrationRequest.Migration
		ack.RespondTo = e.currentMigrationRequest.ID
		ack.Failure = errMsg
		e.toSendToCtrlPort = ack
		e.isHandlingPageMigration = true
		return true
	}

	// Each 64B DRAM write generates one WriteDoneRsp when super-blocks are enabled.
	numDataTransfersForBurst := totalBytes / e.onDemandPagingDataTransferSize
	if e.onDemandPagingDataTransferSize > 64 {
		e.numDataRspPendingForPageMigration = int(totalBytes / 64)
	} else {
		e.numDataRspPendingForPageMigration = int(numDataTransfersForBurst)
	}

	// Reset multi-page burst W_max wire budget state.
	wMax := e.currentMigrationRequest.WireBudgetBytes
	if wMax == 0 {
		wMax = e.MaxWireBudgetBytes
	}
	e.burstWireBudget = wMax
	e.burstTotalBytes = totalBytes
	e.burstInFlightBytes = 0
	e.burstEstBytesPerBlock = e.onDemandPagingDataTransferSize
	e.burstWireBytes = 0
	e.burstCompressedSamples = 0
	e.burstReqReserve = make(map[string]uint64)

	e.pageCompBytesAccum = 0
	e.pageHadCompressedBlock = false
	if len(srcAddrs) > 1 {
		e.TotalMultiPageMigrations++
	}
	e.TotalPagesMigrated += uint64(len(srcAddrs))

	blocksPerPage := perPageSize / e.onDemandPagingDataTransferSize
	for p := 0; p < len(srcAddrs); p++ {
		e.recordMigrationTime(now)
		startingPhysicalAddress := srcAddrs[p]
		currentWriteAddress := dstAddrs[p]
		for i := 0; i < int(blocksPerPage); i++ {
			reqBuilder := DataPullReqBuilder{}.
				WithSendTime(now).
				WithSrc(e.remotePort).
				WithDst(destination).
				WithDataTransferSize(e.onDemandPagingDataTransferSize).
				WithReadFromPhyAddress(startingPhysicalAddress)
			if e.CompressionEnabled {
				reqBuilder = reqBuilder.WithCompressed(true)
			}
			req := reqBuilder.Build()
			if e.Epochs != nil {
				token := *e.currentMigrationRequest.Migration
				req.Migration = &token
			}
			startingPhysicalAddress += e.onDemandPagingDataTransferSize
			e.toPullFromAnotherPMC = append(e.toPullFromAnotherPMC, req)
			e.reqIDToWriteAddressMap[req.ID] = currentWriteAddress
			currentWriteAddress += e.onDemandPagingDataTransferSize
		}
	}

	e.isHandlingPageMigration = true

	return true
}

func (e *PageMigrationController) resolveBurstPages(req *PageMigrationReqToPMC) (srcAddrs, dstAddrs []uint64, perPageSize, totalBytes uint64, errMsg string) {
	if len(req.SourcePAddrs) > 0 || len(req.DestPAddrs) > 0 {
		if len(req.SourcePAddrs) != len(req.DestPAddrs) {
			return nil, nil, 0, 0, "mismatched SourcePAddrs and DestPAddrs lengths"
		}
		count := len(req.SourcePAddrs)
		if count < 1 || count > MaxMigrationBurstPages {
			return nil, nil, 0, 0, "invalid multi-page burst count"
		}
		if req.PageCount > 0 && req.PageCount != count {
			return nil, nil, 0, 0, "PageCount does not match SourcePAddrs length"
		}
		switch {
		case req.PageSize == 0:
			perPageSize = LocalPageBytes
		case req.PageSize == uint64(count)*LocalPageBytes:
			perPageSize = LocalPageBytes
		case req.PageSize == LocalPageBytes:
			perPageSize = LocalPageBytes
		case req.PageSize%uint64(count) == 0:
			perPageSize = req.PageSize / uint64(count)
		default:
			perPageSize = req.PageSize
		}
		if perPageSize == 0 || perPageSize%e.onDemandPagingDataTransferSize != 0 {
			return nil, nil, 0, 0, "invalid per-page size for transfer granularity"
		}
		srcAddrs = make([]uint64, count)
		dstAddrs = make([]uint64, count)
		copy(srcAddrs, req.SourcePAddrs)
		copy(dstAddrs, req.DestPAddrs)
		return srcAddrs, dstAddrs, perPageSize, uint64(count) * perPageSize, ""
	}

	if req.PageCount > 1 {
		if req.PageCount > MaxMigrationBurstPages {
			return nil, nil, 0, 0, "burst PageCount exceeds MaxMigrationBurstPages (16)"
		}
		switch {
		case req.PageSize == 0:
			perPageSize = LocalPageBytes
		case req.PageSize > LocalPageBytes && req.PageSize%uint64(req.PageCount) == 0:
			perPageSize = req.PageSize / uint64(req.PageCount)
		default:
			perPageSize = req.PageSize
		}
		if perPageSize == 0 || perPageSize%e.onDemandPagingDataTransferSize != 0 {
			return nil, nil, 0, 0, "invalid per-page size for transfer granularity"
		}
		srcAddrs = make([]uint64, req.PageCount)
		dstAddrs = make([]uint64, req.PageCount)
		for i := 0; i < req.PageCount; i++ {
			off := uint64(i) * perPageSize
			srcAddrs[i] = req.ToReadFromPhysicalAddress + off
			dstAddrs[i] = req.ToWriteToPhysicalAddress + off
		}
		return srcAddrs, dstAddrs, perPageSize, uint64(req.PageCount) * perPageSize, ""
	}

	// Single-page backwards compatibility when PageCount == 0 or 1.
	perPageSize = req.PageSize
	if perPageSize == 0 || perPageSize%e.onDemandPagingDataTransferSize != 0 {
		return nil, nil, 0, 0, "invalid page size for transfer granularity"
	}
	return []uint64{req.ToReadFromPhysicalAddress}, []uint64{req.ToWriteToPhysicalAddress}, perPageSize, perPageSize, ""
}

func (e *PageMigrationController) sendMigrationReqToAnotherPMC(
	now sim.VTimeInSec,
) bool {
	if len(e.toPullFromAnotherPMC) == 0 {
		return false
	}

	madeProgress := false
	newInPullFromAnotherPMC := make([]*DataPullReq, 0)

	for i := 0; i < len(e.toPullFromAnotherPMC); i++ {
		sendPacket := e.toPullFromAnotherPMC[i]
		// Enforce W_max wire budget across outstanding pulls in this burst.
		if e.burstWireBudget > 0 && e.burstInFlightBytes > 0 {
			est := e.burstEstBytesPerBlock
			if est == 0 {
				est = e.onDemandPagingDataTransferSize
			}
			if e.burstInFlightBytes+est > e.burstWireBudget {
				e.TotalWireBudgetThrottles++
				newInPullFromAnotherPMC = append(newInPullFromAnotherPMC, sendPacket)
				continue
			}
		}

		dstName := portNameOrDefault(sendPacket.Dst)
		sendPacket.SendTime = now
		sendErr := e.remotePort.Send(sendPacket)
		if sendErr == nil {
			madeProgress = true
			if e.burstWireBudget > 0 {
				est := e.burstEstBytesPerBlock
				if est == 0 {
					est = e.onDemandPagingDataTransferSize
				}
				e.burstInFlightBytes += est
				if e.burstInFlightBytes > e.PeakInFlightWireBytes {
					e.PeakInFlightWireBytes = e.burstInFlightBytes
				}
				e.burstReqReserve[sendPacket.ID] = est
			}
			e.pullSendTime[sendPacket.ID] = now
			e.pullRemoteName[sendPacket.ID] = dstName
			if e.Epochs != nil {
				e.epochPullSent[sendPacket.ID] = true
			}
		} else {
			e.TotalRemotePortStalls++
			e.pullStallCycles[sendPacket.ID]++
			e.recordLinkStall(dstName, 1)
			newInPullFromAnotherPMC = append(
				newInPullFromAnotherPMC, sendPacket)
		}
	}

	e.toPullFromAnotherPMC = newInPullFromAnotherPMC
	if len(e.toPullFromAnotherPMC) > 0 {
		e.TickLater(now)
	}
	return madeProgress
}

func (e *PageMigrationController) handleDataPullReq(
	now sim.VTimeInSec,
	req *DataPullReq,
) bool {
	e.remotePort.Retrieve(now)
	if e.Epochs != nil && (!e.LegacyUnvalidatedPulls || e.Epochs.LifecycleEnabled()) && !e.admitSourcePull(req) {
		e.RejectedEpochPackets++
		return true
	}
	e.currentPullReqFromAnotherPMC = append(e.currentPullReqFromAnotherPMC, req)
	e.requestingPMCtrlPort = req.Src
	return true
}

func (e *PageMigrationController) processReadPageReqFromAnotherPMC(
	now sim.VTimeInSec,
) bool {
	if e.currentPullReqFromAnotherPMC == nil {
		return false
	}

	for i := 0; i < len(e.currentPullReqFromAnotherPMC); i++ {
		pullReq := e.currentPullReqFromAnotherPMC[i]
		address := pullReq.ToReadFromPhyAddress
		dataTransferSize := pullReq.DataTransferSize
		wantComp := pullReq.Compressed || e.CompressionEnabled
		if e.onDemandPagingDataTransferSize <= 64 || dataTransferSize <= 64 {
			req := mem.ReadReqBuilder{}.
				WithSendTime(now).
				WithSrc(e.localMemPort).
				WithDst(e.MemCtrlFinder.Find(address)).
				WithAddress(address).
				WithByteSize(dataTransferSize).
				Build()

			req.ID = pullReq.ID
			if e.pullReqCompressedMap != nil {
				e.pullReqCompressedMap[req.ID] = wantComp
			}
			e.toSendLocalMemPort = append(e.toSendLocalMemPort, req)
			continue
		}

		// Multi-cache-line super-block: issue 64B DRAM reads and coalesce at source PMC.
		numLines := int(dataTransferSize / 64)
		blk := &sourceBlockState{
			pullReqID:       pullReq.ID,
			totalSize:       int(dataTransferSize),
			wantCompression: wantComp,
			collected:       make([]byte, dataTransferSize),
			remainingLines:  numLines,
			dst:             pullReq.Src,
		}
		if e.subReadMap == nil {
			e.subReadMap = make(map[string]subReadInfo)
		}
		for line := 0; line < numLines; line++ {
			lineAddr := address + uint64(line*64)
			memPort := e.MemCtrlFinder.Find(lineAddr)
			req := mem.ReadReqBuilder{}.
				WithSendTime(now).
				WithSrc(e.localMemPort).
				WithDst(memPort).
				WithAddress(lineAddr).
				WithByteSize(64).
				Build()
			e.subReadMap[req.ID] = subReadInfo{
				block:  blk,
				offset: line * 64,
				memory: memPort,
			}
			e.toSendLocalMemPort = append(e.toSendLocalMemPort, req)
		}
	}

	e.currentPullReqFromAnotherPMC = nil
	return true
}

func (e *PageMigrationController) sendReadReqLocalMemPort(
	now sim.VTimeInSec,
) bool {
	if len(e.toSendLocalMemPort) == 0 {
		return false
	}

	madeProgress := false
	newInToSendLocalMemPort := make([]*mem.ReadReq, 0)

	for i := 0; i < len(e.toSendLocalMemPort); i++ {
		sendPacket := e.toSendLocalMemPort[i]
		sendPacket.SendTime = now
		sendErr := e.localMemPort.Send(sendPacket)
		if sendErr == nil {
			madeProgress = true
			if p := e.sourcePulls[sendPacket.ID]; p != nil {
				p.sent = true
			} else if info, ok := e.subReadMap[sendPacket.ID]; ok {
				if p := e.sourcePulls[info.block.pullReqID]; p != nil {
					p.sent = true
				}
			}
		} else {
			newInToSendLocalMemPort = append(
				newInToSendLocalMemPort, sendPacket)
		}
	}

	e.toSendLocalMemPort = newInToSendLocalMemPort
	return madeProgress
}

func (e *PageMigrationController) processFromMemCtrl(
	now sim.VTimeInSec,
) bool {
	req := e.localMemPort.Retrieve(now)
	if req == nil {
		return false
	}

	switch req := req.(type) {
	case *mem.DataReadyRsp:
		return e.handleDataReadyRspFromMemCtrl(now, req)
	case *mem.WriteDoneRsp:
		return e.handleWriteDoneRspFromMemCtrl(now, req)
	default:
		log.Panicf("cannot process request of type %s", reflect.TypeOf(req))
		return false
	}
}

func (e *PageMigrationController) handleDataReadyRspFromMemCtrl(
	now sim.VTimeInSec,
	rsp *mem.DataReadyRsp,
) bool {
	if _, ok := e.localUnpackReadMap[rsp.RespondTo]; ok {
		e.localUnpackReadDone = append(e.localUnpackReadDone, rsp)
		return true
	}
	if e.Epochs != nil && (!e.LegacyUnvalidatedPulls || e.Epochs.LifecycleEnabled()) {
		if info, ok := e.subReadMap[rsp.RespondTo]; ok {
			p := e.sourcePulls[info.block.pullReqID]
			if p == nil || !p.sent || p.readDone || rsp.Src != info.memory || len(rsp.Data) != 64 {
				e.RejectedEpochPackets++
				return true
			}
		} else {
			p := e.sourcePulls[rsp.RespondTo]
			if p == nil || !p.sent || p.readDone || rsp.Src != p.memory || uint64(len(rsp.Data)) != e.onDemandPagingDataTransferSize {
				e.RejectedEpochPackets++
				return true
			}
			p.readDone = true
		}
	}
	e.dataReadyRspFromMemCtrl = append(e.dataReadyRspFromMemCtrl, rsp)
	return true
}

func (e *PageMigrationController) processDataReadyRspFromMemCtrl(
	now sim.VTimeInSec,
) bool {
	if e.dataReadyRspFromMemCtrl == nil {
		return false
	}

	for i := 0; i < len(e.dataReadyRspFromMemCtrl); i++ {
		rspItem := e.dataReadyRspFromMemCtrl[i]
		data := rspItem.Data
		reqID := rspItem.RespondTo
		dstPort := e.requestingPMCtrlPort

		wantCompression := e.CompressionEnabled
		if info, ok := e.subReadMap[reqID]; ok {
			copy(info.block.collected[info.offset:info.offset+len(data)], data)
			info.block.remainingLines--
			delete(e.subReadMap, reqID)
			if info.block.remainingLines > 0 {
				continue
			}
			data = info.block.collected
			reqID = info.block.pullReqID
			dstPort = info.block.dst
			wantCompression = info.block.wantCompression
			if p := e.sourcePulls[reqID]; p != nil {
				p.readDone = true
				if p.compressed {
					wantCompression = true
				}
			}
		} else {
			if e.pullReqCompressedMap != nil && e.pullReqCompressedMap[reqID] {
				wantCompression = true
				delete(e.pullReqCompressedMap, reqID)
			}
			if p := e.sourcePulls[reqID]; p != nil && p.compressed {
				wantCompression = true
			}
		}

		// Identify logical page from native migration token when present.
		var pagePID vm.PID
		var pageVAddr uint64
		hasPageToken := false
		if p := e.sourcePulls[reqID]; p != nil && p.token.PID != 0 {
			pagePID = p.token.PID
			pageVAddr = p.token.VAddr
			hasPageToken = true
		}

		// Record source pull activity for congestion window tracking.
		if uint64(len(data)) == e.onDemandPagingDataTransferSize {
			e.recordSourceBlockTime(now)
		}

		// Closed-loop 2-bit PTE compressibility hint bypass: if PTE/PDE already
		// classified this page as Incompressible (01), bypass the SDMA compressor
		// with 0 ns pipeline delay and zero wire expansion.
		pteBypassed := false
		if wantCompression && e.PTEHintFeedbackEnabled && e.LookupPTEHint != nil && hasPageToken {
			if e.LookupPTEHint(pagePID, pageVAddr) == HintIncompressible {
				wantCompression = false
				pteBypassed = true
				e.TotalPTEHintBypassBlocks++
				e.TotalUncompressedChunks++
				e.TotalUncompressedBytes += uint64(len(data))
			}
		}

		// Congestion-aware admission gate: bypass compression on light/uncongested workloads.
		if wantCompression && e.AdmissionPolicy == "congestion-gated" && !e.isCongested(now) {
			wantCompression = false
			e.TotalGatedBypassBlocks++
		}

		rspBuilder := DataPullRspBuilder{}.
			WithSendTime(now).
			WithSrc(e.remotePort).
			WithDst(dstPort).
			WithData(data).
			WithOriginalSize(len(data))

		testedCompression := false
		if wantCompression && uint64(len(data)) == e.onDemandPagingDataTransferSize {
			testedCompression = true
			codecToUse := e.CompressionCodec
			if codecToUse == "" {
				codecToUse = "adaptive"
			}
			compressedData, usedCodec, isCompressed := CompressSDMAFilterBlock(data, codecToUse)
			if isCompressed && e.FlitAwareGate {
				rawFlits := (len(data) + 16 + 63) / 64
				compFlits := (len(compressedData) + 20 + 63) / 64
				if compFlits >= rawFlits {
					isCompressed = false
					e.TotalFlitBypassBlocks++
				}
			}
			if isCompressed {
				sendTime := e.scheduleCodec(now, len(data), e.CompressionLatency, e.CompressionThroughputGBps, &e.compressFreeUntil)
				rspBuilder = rspBuilder.
					WithData(compressedData).
					WithCompressed(true).
					WithCodec(usedCodec).
					WithOriginalSize(len(data)).
					WithChecksum(compression.CRC32(data)).
					WithSendTime(sendTime)

				e.TotalCompressedChunks++
				if usedCodec == "fp32-shuffle" || usedCodec == "bf16-shuffle" || usedCodec == "fp16-shuffle" || usedCodec == "fpshuffle" {
					e.TotalFPShuffleChunks++
				}
				e.TotalCompressedBytes += uint64(len(compressedData))
				e.TotalUncompressedBytes += uint64(len(data))
			} else {
				if e.ChargeFallbackLatency {
					sendTime := e.scheduleCodec(now, len(data), e.CompressionLatency, e.CompressionThroughputGBps, &e.compressFreeUntil)
					rspBuilder = rspBuilder.WithSendTime(sendTime)
				}
				e.TotalUncompressedChunks++
				e.TotalUncompressedBytes += uint64(len(data))
			}
		}

		rsp := rspBuilder.Build()
		e.TotalWireTrafficBytes += uint64(rsp.TrafficBytes)
		e.TotalWireFlitsSent += uint64((rsp.TrafficBytes + 63) / 64)
		if testedCompression && !pteBypassed && e.PTEHintFeedbackEnabled && e.OnPageCompressibility != nil && hasPageToken {
			rawFlits := uint64((len(data) + 16 + 63) / 64)
			compFlits := uint64((rsp.TrafficBytes + 63) / 64)
			e.OnPageCompressibility(pagePID, pageVAddr, ClassifyCompressibilityHint(rawFlits, compFlits), rawFlits, compFlits)
		}
		rsp.ID = reqID
		if p := e.sourcePulls[rsp.ID]; p != nil {
			token := p.token
			rsp.Migration = &token
			rsp.Dst = p.requester
		}

		e.toRspToAnotherPMC = append(e.toRspToAnotherPMC, rsp)
	}

	e.dataReadyRspFromMemCtrl = nil
	return true
}

func (e *PageMigrationController) sendDataReadyRspToRequestingPMC(
	now sim.VTimeInSec,
) bool {
	if len(e.toRspToAnotherPMC) == 0 {
		return false
	}

	madeProgress := false
	newInToSendRspToAnotherPMC := make([]*DataPullRsp, 0)

	for i := 0; i < len(e.toRspToAnotherPMC); i++ {
		sendPacket := e.toRspToAnotherPMC[i]
		if sendPacket.SendTime > now {
			newInToSendRspToAnotherPMC = append(newInToSendRspToAnotherPMC, sendPacket)
			continue
		}
		if _, seen := e.rspFirstAttemptTime[sendPacket.ID]; !seen {
			e.rspFirstAttemptTime[sendPacket.ID] = now
		}
		dstName := portNameOrDefault(sendPacket.Dst)
		sendPacket.SendTime = now
		sendErr := e.remotePort.Send(sendPacket)
		if sendErr == nil {
			madeProgress = true
			firstAttempt := e.rspFirstAttemptTime[sendPacket.ID]
			stalls := e.rspStallCycles[sendPacket.ID]
			delete(e.rspFirstAttemptTime, sendPacket.ID)
			delete(e.rspStallCycles, sendPacket.ID)
			flits := uint64((sendPacket.TrafficBytes + 63) / 64)
			if stalls > 0 {
				var dt sim.VTimeInSec
				if prev, ok := e.lastLinkSendTime[dstName]; ok && now > prev && firstAttempt <= prev {
					dt = now - prev
				} else if now > firstAttempt {
					dt = now - firstAttempt
				}
				e.recordLinkFlitsAndBW(dstName, uint64(sendPacket.TrafficBytes), flits, dt)
			} else {
				e.recordLinkFlitsAndBW(dstName, uint64(sendPacket.TrafficBytes), flits, 0)
			}
			e.lastLinkSendTime[dstName] = now
			if p := e.sourcePulls[sendPacket.ID]; p != nil {
				p.responded = true
			}
		} else {
			e.TotalRemotePortStalls++
			e.rspStallCycles[sendPacket.ID]++
			e.recordLinkStall(dstName, 1)
			newInToSendRspToAnotherPMC = append(newInToSendRspToAnotherPMC, sendPacket)
		}
	}

	e.toRspToAnotherPMC = newInToSendRspToAnotherPMC
	if len(e.toRspToAnotherPMC) > 0 {
		e.TickLater(now)
	}
	return madeProgress
}

func (e *PageMigrationController) handleDataPullRsp(
	now sim.VTimeInSec,
	req *DataPullRsp,
) bool {
	e.receivedDataFromAnothePMC = append(e.receivedDataFromAnothePMC, req)
	e.remotePort.Retrieve(now)
	return true
}

func (e *PageMigrationController) processDataPullRsp(
	now sim.VTimeInSec,
) bool {
	if e.receivedDataFromAnothePMC == nil {
		return false
	}

	for i := 0; i < len(e.receivedDataFromAnothePMC); i++ {
		packet := e.receivedDataFromAnothePMC[i]
		if e.Epochs != nil {
			_, found := e.reqIDToWriteAddressMap[packet.ID]
			expectedSize := e.onDemandPagingDataTransferSize
			receivedMatch := uint64(len(packet.Data)) == expectedSize
			if packet.Compressed {
				receivedMatch = uint64(packet.OriginalSize) == expectedSize
			}
			if e.currentMigrationRequest == nil || !found || !e.epochPullSent[packet.ID] || packet.Migration == nil || *packet.Migration != *e.currentMigrationRequest.Migration || !receivedMatch || packet.Src != e.currentMigrationRequest.PMCPortOfRemoteGPU {
				e.RejectedEpochPackets++
				continue
			}
			delete(e.epochPullSent, packet.ID)
		}
		data := packet.Data
		writeSendTime := now

		// Release W_max in-flight credit and causally refine block wire estimate.
		if res, ok := e.burstReqReserve[packet.ID]; ok {
			if e.burstInFlightBytes >= res {
				e.burstInFlightBytes -= res
			} else {
				e.burstInFlightBytes = 0
			}
			delete(e.burstReqReserve, packet.ID)
		}
		if packet.TrafficBytes > 0 {
			e.burstWireBytes += uint64(packet.TrafficBytes)
		}
		if e.burstWireBudget > 0 && len(packet.Data) > 0 {
			obs := uint64(len(packet.Data))
			if obs < 64 {
				obs = 64
			}
			if obs > e.onDemandPagingDataTransferSize {
				obs = e.onDemandPagingDataTransferSize
			}
			if e.burstCompressedSamples == 0 {
				e.burstEstBytesPerBlock = obs
			} else {
				e.burstEstBytesPerBlock = (3*e.burstEstBytesPerBlock + obs + 3) / 4
			}
			e.burstCompressedSamples++
		}

		// Record causal 48-FF link-BW sample from completed flit service time.
		remoteName := e.pullRemoteName[packet.ID]
		if remoteName == "" {
			remoteName = portNameOrDefault(packet.Src)
		}
		pullSent, hasPullSent := e.pullSendTime[packet.ID]
		pullStalls := e.pullStallCycles[packet.ID]
		delete(e.pullSendTime, packet.ID)
		delete(e.pullRemoteName, packet.ID)
		delete(e.pullStallCycles, packet.ID)
		trafficBytes := uint64(packet.TrafficBytes)
		if trafficBytes == 0 {
			trafficBytes = uint64(len(packet.Data))
		}
		flits := (trafficBytes + 63) / 64
		recvTime := now
		if packet.RecvTime > packet.SendTime {
			recvTime = packet.RecvTime
		}
		var serviceTime sim.VTimeInSec
		if prevRecv, ok := e.lastLinkRecvTime[remoteName]; ok && hasPullSent && pullSent <= prevRecv && recvTime > prevRecv {
			serviceTime = recvTime - prevRecv
		} else if recvTime > packet.SendTime && (packet.SendTime > 0 || hasPullSent) {
			serviceTime = recvTime - packet.SendTime
			if pullStalls > 0 {
				serviceTime += sim.VTimeInSec(pullStalls) * sim.GHz.Period()
			}
		} else if hasPullSent && recvTime > pullSent {
			serviceTime = recvTime - pullSent
			if pullStalls > 0 {
				serviceTime += sim.VTimeInSec(pullStalls) * sim.GHz.Period()
			}
		}
		e.lastLinkRecvTime[remoteName] = recvTime
		e.recordLinkFlitsAndBW(remoteName, trafficBytes, flits, serviceTime)

		if packet.Compressed {
			e.pageCompBytesAccum += len(packet.Data)
			e.pageHadCompressedBlock = true
			decompressed, err := DecompressSDMAFilterBlock(data, packet.Codec, packet.OriginalSize)
			if err != nil {
				log.Panicf("failed to decompress DMA block: %v", err)
			}
			if packet.Checksum != 0 {
				actualCRC := compression.CRC32(decompressed)
				if actualCRC != packet.Checksum {
					log.Panicf("CRC mismatch on decompressed DMA block: expected %08x got %08x", packet.Checksum, actualCRC)
				}
			}
			data = decompressed
			writeSendTime = e.scheduleCodec(now, packet.OriginalSize, e.DecompressionLatency, e.DecompressionThroughputGBps, &e.decompressFreeUntil)
		} else {
			e.pageCompBytesAccum += len(packet.Data)
		}

		address, found := e.reqIDToWriteAddressMap[packet.ID]
		if !found {
			log.Panicf("We do not know where the mem controller should write")
		}
		for off := 0; off < len(data); off += 64 {
			end := off + 64
			if end > len(data) {
				end = len(data)
			}
			lineAddr := address + uint64(off)
			lineData := make([]byte, end-off)
			copy(lineData, data[off:end])
			req := mem.WriteReqBuilder{}.
				WithSendTime(writeSendTime).
				WithSrc(e.localMemPort).
				WithDst(e.MemCtrlFinder.Find(lineAddr)).
				WithData(lineData).
				WithAddress(lineAddr).
				Build()

			if e.Epochs != nil {
				e.epochWrites[req.ID] = epochWrite{uint64(len(req.Data)), req.Dst, false}
			}
			e.writeReqLocalMemPort = append(e.writeReqLocalMemPort, req)
		}
		delete(e.reqIDToWriteAddressMap, packet.ID)
		if len(e.reqIDToWriteAddressMap) == 0 && e.OnPageMigrationBytes != nil &&
			e.currentMigrationRequest != nil && e.currentMigrationRequest.Migration != nil {
			tok := e.currentMigrationRequest.Migration
			if tok.IsBatch() {
				vaddrs := tok.BatchVAddrs()
				perPage := e.pageCompBytesAccum / len(vaddrs)
				for _, va := range vaddrs {
					e.OnPageMigrationBytes(tok.PID, va, perPage, e.pageHadCompressedBlock)
				}
			} else {
				e.OnPageMigrationBytes(tok.PID, tok.VAddr, e.pageCompBytesAccum, e.pageHadCompressedBlock)
			}
		}
	}

	e.receivedDataFromAnothePMC = nil
	return true
}

func (e *PageMigrationController) sendWriteReqLocalMemPort(
	now sim.VTimeInSec,
) bool {
	if e.writeReqLocalMemPort == nil {
		return false
	}

	madeProgress := false
	newInWriteReqLocalMemPort := make([]*mem.WriteReq, 0)

	for i := 0; i < len(e.writeReqLocalMemPort); i++ {
		req := e.writeReqLocalMemPort[i]
		if req.SendTime > now {
			newInWriteReqLocalMemPort = append(newInWriteReqLocalMemPort, req)
			continue
		}
		req.SendTime = now
		err := e.localMemPort.Send(req)
		if err == nil {
			if e.Epochs != nil {
				w := e.epochWrites[req.ID]
				w.sent = true
				e.epochWrites[req.ID] = w
			}
			//log.Printf("Sending write req to mem ctrl with ID %d", e.writeReqLocalMemPort[i].ID)
			madeProgress = true
		} else {
			newInWriteReqLocalMemPort = append(newInWriteReqLocalMemPort, req)
		}
	}

	e.writeReqLocalMemPort = newInWriteReqLocalMemPort
	if len(e.writeReqLocalMemPort) > 0 {
		e.TickLater(now)
	}
	return madeProgress
}

func (e *PageMigrationController) handleWriteDoneRspFromMemCtrl(
	now sim.VTimeInSec,
	rsp *mem.WriteDoneRsp,
) bool {
	if _, ok := e.localUnpackWriteMap[rsp.RespondTo]; ok {
		e.localUnpackWriteDone = append(e.localUnpackWriteDone, rsp)
		return true
	}
	e.receivedWriteDoneFromMemCtrl = rsp
	return true
}

func (e *PageMigrationController) processWriteDoneRspFromMemCtrl(
	now sim.VTimeInSec,
) bool {
	if e.receivedWriteDoneFromMemCtrl == nil {
		return false
	}

	if e.Epochs != nil {
		rsp := e.receivedWriteDoneFromMemCtrl
		w, ok := e.epochWrites[rsp.RespondTo]
		if !ok || !w.sent || w.source != rsp.Src {
			e.RejectedEpochPackets++
			e.receivedWriteDoneFromMemCtrl = nil
			return true
		}
		delete(e.epochWrites, rsp.RespondTo)
		e.epochBytes += w.bytes
	}
	e.numDataRspPendingForPageMigration--
	e.receivedWriteDoneFromMemCtrl = nil

	if e.numDataRspPendingForPageMigration < 0 {
		log.Panicf("Not possible")
	}
	if e.numDataRspPendingForPageMigration == 0 {
		//log.Printf("Sending migration complete rsp to CtrlPort \n")
		rsp := PageMigrationRspFromPMCBuilder{}.
			WithSendTime(now).
			WithSrc(e.ctrlPort).
			WithDst(e.currentMigrationRequest.Src).
			Build()

		if e.Epochs != nil {
			expectedBytes := e.currentMigrationRequest.PageSize
			if e.burstTotalBytes > 0 {
				expectedBytes = e.burstTotalBytes
			}
			if e.currentMigrationRequest == nil || e.epochBytes != expectedBytes || len(e.epochWrites) != 0 || len(e.reqIDToWriteAddressMap) != 0 || len(e.epochPullSent) != 0 {
				e.RejectedEpochPackets++
				return true
			}
			token := *e.currentMigrationRequest.Migration
			rsp.Migration = &token
			rsp.RespondTo = e.currentMigrationRequest.ID
			rsp.Bytes = e.epochBytes
		}
		e.toSendToCtrlPort = rsp
		e.currentMigrationRequest = nil
		e.numDataRspPendingForPageMigration = -1
	}

	return true
}

func (e *PageMigrationController) sendMigrationCompleteRspToCtrlPort(
	now sim.VTimeInSec,
) bool {
	if e.toSendToCtrlPort == nil {
		return false
	}

	e.toSendToCtrlPort.SendTime = now
	err := e.ctrlPort.Send(e.toSendToCtrlPort)

	if err == nil {
		e.DataTransferEndTime = now
		e.TotalDataTransferTime = e.TotalDataTransferTime + (e.DataTransferEndTime - e.DataTransferStartTime)
		e.isHandlingPageMigration = false
		e.currentMigrationRequest = nil
		e.toSendToCtrlPort = nil
		e.burstInFlightBytes = 0
		e.burstTotalBytes = 0
		return true
	}

	return false
}

func (e *PageMigrationController) hasReadyRemoteLocalMemBeat(now sim.VTimeInSec) bool {
	for _, req := range e.writeReqLocalMemPort {
		if req.SendTime <= now {
			return true
		}
	}
	return len(e.toSendLocalMemPort) > 0
}

func (e *PageMigrationController) sendSingleRemoteLocalMemBeat(now sim.VTimeInSec) bool {
	for i, req := range e.writeReqLocalMemPort {
		if req.SendTime > now {
			continue
		}
		req.SendTime = now
		if err := e.localMemPort.Send(req); err == nil {
			if e.Epochs != nil {
				w := e.epochWrites[req.ID]
				w.sent = true
				e.epochWrites[req.ID] = w
			}
			e.writeReqLocalMemPort = append(e.writeReqLocalMemPort[:i], e.writeReqLocalMemPort[i+1:]...)
			return true
		}
		return false
	}

	for i, sendPacket := range e.toSendLocalMemPort {
		sendPacket.SendTime = now
		if err := e.localMemPort.Send(sendPacket); err == nil {
			if p := e.sourcePulls[sendPacket.ID]; p != nil {
				p.sent = true
			} else if info, ok := e.subReadMap[sendPacket.ID]; ok {
				if p := e.sourcePulls[info.block.pullReqID]; p != nil {
					p.sent = true
				}
			}
			e.toSendLocalMemPort = append(e.toSendLocalMemPort[:i], e.toSendLocalMemPort[i+1:]...)
			return true
		}
		return false
	}
	return false
}

// arbitrateLocalMemPort shares localMemPort per beat between remote migration
// reads/writes and local HBM compact/unpack jobs (alternating when both ready;
// Demand strictly beats Speculative within local jobs).
func (e *PageMigrationController) arbitrateLocalMemPort(now sim.VTimeInSec) bool {
	remoteReady := e.hasReadyRemoteLocalMemBeat(now)
	localReady := e.hasReadyLocalUnpackBeat(now)

	madeProgress := false
	if remoteReady && localReady {
		if e.localMemArbPreferLocal {
			if e.sendNextLocalUnpackBeat(now) {
				madeProgress = true
				e.localMemArbPreferLocal = false
			} else if e.sendSingleRemoteLocalMemBeat(now) {
				madeProgress = true
				e.localMemArbPreferLocal = true
			}
		} else {
			if e.sendSingleRemoteLocalMemBeat(now) {
				madeProgress = true
				e.localMemArbPreferLocal = true
			} else if e.sendNextLocalUnpackBeat(now) {
				madeProgress = true
				e.localMemArbPreferLocal = false
			}
		}
	} else if localReady {
		madeProgress = e.sendNextLocalUnpackBeat(now)
		if madeProgress {
			e.localMemArbPreferLocal = false
		}
	} else if remoteReady {
		madeProgress = e.sendSingleRemoteLocalMemBeat(now)
		if madeProgress {
			e.localMemArbPreferLocal = true
		}
	}

	if len(e.writeReqLocalMemPort) > 0 || len(e.toSendLocalMemPort) > 0 ||
		len(e.localUnpackWriteReqs) > 0 || len(e.localUnpackReadReqs) > 0 {
		e.TickLater(now)
	}
	return madeProgress
}

func portNameOrDefault(p sim.Port) string {
	if p == nil {
		return "unknown"
	}
	name := p.Name()
	if name == "" {
		return "unknown"
	}
	return name
}

func (e *PageMigrationController) getOrCreateLinkTelemetry(remotePortName string) *LinkBWTelemetry {
	if e.linkTelemetry == nil {
		e.linkTelemetry = make(map[string]*LinkBWTelemetry)
	}
	tel, ok := e.linkTelemetry[remotePortName]
	if !ok {
		tel = &LinkBWTelemetry{RemotePortName: remotePortName}
		e.linkTelemetry[remotePortName] = tel
	}
	return tel
}

func (e *PageMigrationController) recordLinkFlitsAndBW(remotePortName string, bytes, flits uint64, serviceTime sim.VTimeInSec) {
	tel := e.getOrCreateLinkTelemetry(remotePortName)
	tel.recordFlitsAndBW(bytes, flits, serviceTime)
	e.aggregateLinkTel.recordFlitsAndBW(bytes, flits, serviceTime)
}

func (e *PageMigrationController) recordLinkStall(remotePortName string, cycles uint64) {
	tel := e.getOrCreateLinkTelemetry(remotePortName)
	tel.recordStall(cycles)
	e.aggregateLinkTel.recordStall(cycles)
}

// ObservedEffectiveBWGBps returns the causal 48-FF EWMA effective link bandwidth
// (in GB/s) derived strictly from completed flit service times and remote-port
// stall cycles. Returns 0.0 until at least one timed transfer sample completes.
func (e *PageMigrationController) ObservedEffectiveBWGBps() float64 {
	if e.aggregateLinkTel.Samples == 0 {
		return 0.0
	}
	return e.aggregateLinkTel.EffectiveBWGBps
}

// ObservedLinkEffectiveBWGBps returns the causal 48-FF EWMA effective bandwidth
// (in GB/s) for a specific remote PMC port name. Returns 0.0 if unsampled.
func (e *PageMigrationController) ObservedLinkEffectiveBWGBps(remotePortName string) float64 {
	tel, ok := e.linkTelemetry[remotePortName]
	if !ok || tel.Samples == 0 {
		return 0.0
	}
	return tel.EffectiveBWGBps
}

// AggregateLinkBWTelemetry returns a snapshot of the aggregate 48-FF telemetry
// register state.
func (e *PageMigrationController) AggregateLinkBWTelemetry() LinkBWTelemetry {
	return e.aggregateLinkTel
}

// LinkBWTelemetrySnapshot returns per-link 48-FF telemetry snapshots in
// deterministic sorted order by RemotePortName.
func (e *PageMigrationController) LinkBWTelemetrySnapshot() []LinkBWTelemetry {
	if len(e.linkTelemetry) == 0 {
		return nil
	}
	names := make([]string, 0, len(e.linkTelemetry))
	for name := range e.linkTelemetry {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]LinkBWTelemetry, len(names))
	for i, name := range names {
		out[i] = *e.linkTelemetry[name]
	}
	return out
}

// ResetLinkBWWindow clears the 16-bit saturating window counters while
// preserving the causal EWMA register and lifetime totals.
func (e *PageMigrationController) ResetLinkBWWindow() {
	e.aggregateLinkTel.WindowFlits = 0
	e.aggregateLinkTel.WindowStalls = 0
	for _, tel := range e.linkTelemetry {
		tel.WindowFlits = 0
		tel.WindowStalls = 0
	}
}

// SetTransferBlockBytes sets the PMC transfer/compression block granularity
// (64, 128, 256, 512, 1024, or 4096 bytes). Local DRAM reads/writes remain 64B.
func (e *PageMigrationController) SetTransferBlockBytes(n uint64) {
	if n < 64 || n > 4096 || n%64 != 0 || 4096%n != 0 {
		log.Panicf("invalid PMC transfer block bytes %d (must divide 4096 and be multiple of 64)", n)
	}
	e.onDemandPagingDataTransferSize = n
}

func (e *PageMigrationController) pruneRecentMigrationTimes(now sim.VTimeInSec) {
	winNS := e.CongestionWindowNS
	if winNS <= 0 {
		winNS = 100000 // 100 us default sliding window
	}
	cutoff := now - sim.VTimeInSec(winNS*1e-9)
	keep := 0
	for keep < len(e.recentMigrationTimes) && e.recentMigrationTimes[keep] < cutoff {
		keep++
	}
	if keep > 0 {
		e.recentMigrationTimes = e.recentMigrationTimes[keep:]
	}
}

func (e *PageMigrationController) recordMigrationTime(now sim.VTimeInSec) {
	e.recentMigrationTimes = append(e.recentMigrationTimes, now)
	e.pruneRecentMigrationTimes(now)
}

func (e *PageMigrationController) recordSourceBlockTime(now sim.VTimeInSec) {
	// Track source transfer volume in 4KB-page equivalents by counting blocks.
	e.recentMigrationTimes = append(e.recentMigrationTimes, now)
	e.pruneRecentMigrationTimes(now)
}

func (e *PageMigrationController) isCongested(now sim.VTimeInSec) bool {
	minPages := e.CongestionMinPages
	if minPages <= 0 {
		minPages = 4
	}
	blocksPerPage := int(4096 / e.onDemandPagingDataTransferSize)
	if blocksPerPage <= 0 {
		blocksPerPage = 1
	}
	// Pure sliding-window page-rate gate matching 0-SRAM RTL sdma_congestion_gate.v:
	// prune stale timestamps so the gate closes cleanly once traffic subsides.
	e.pruneRecentMigrationTimes(now)
	return len(e.recentMigrationTimes) >= minPages*blocksPerPage
}

func (e *PageMigrationController) scheduleCodec(
	now sim.VTimeInSec,
	chunkBytes int,
	latency sim.VTimeInSec,
	throughputGBps float64,
	freeUntil *sim.VTimeInSec,
) sim.VTimeInSec {
	start := now
	if throughputGBps > 0 && *freeUntil > start {
		start = *freeUntil
	}
	queueWait := start - now
	var ii sim.VTimeInSec
	if throughputGBps > 0 && chunkBytes > 0 {
		ii = sim.VTimeInSec(float64(chunkBytes) / (throughputGBps * 1e9))
		*freeUntil = start + ii
	}
	e.TotalCodecQueueWaitTime += queueWait
	e.TotalCodecServiceTime += ii
	return start + latency
}

// SetFreq sets freq
func (e *PageMigrationController) SetFreq(freq sim.Freq) {
	panic("not implemented")
}

// NewPageMigrationController returns a new controller
func NewPageMigrationController(
	name string,
	engine sim.Engine,
	memCtrlFinder mem.LowModuleFinder,
	remoteModules mem.LowModuleFinder,
) *PageMigrationController {
	e := new(PageMigrationController)
	e.TickingComponent = sim.NewTickingComponent(name, engine, 1*sim.GHz, e)
	e.MemCtrlFinder = memCtrlFinder

	e.remotePort = sim.NewLimitNumMsgPort(e, 1, name+".RemotePort")
	e.AddPort("Remote", e.remotePort)

	e.localMemPort = sim.NewLimitNumMsgPort(e, 1, name+"LocalMemPort")
	e.AddPort("LocalMem", e.localMemPort)

	e.ctrlPort = sim.NewLimitNumMsgPort(e, 1, name+"CtrlPort")
	e.AddPort("Control", e.ctrlPort)

	e.RemotePMCAddressTable = remoteModules

	e.onDemandPagingDataTransferSize = 64
	e.numDataRspPendingForPageMigration = -1

	e.reqIDToWriteAddressMap = make(map[string]uint64)
	e.pullReqCompressedMap = make(map[string]bool)
	e.subReadMap = make(map[string]subReadInfo)
	e.localUnpackReadMap = make(map[string]*localUnpackRead)
	e.localUnpackWriteMap = make(map[string]*localUnpackWrite)
	e.burstReqReserve = make(map[string]uint64)
	e.linkTelemetry = make(map[string]*LinkBWTelemetry)
	e.pullSendTime = make(map[string]sim.VTimeInSec)
	e.pullRemoteName = make(map[string]string)
	e.pullStallCycles = make(map[string]uint64)
	e.rspFirstAttemptTime = make(map[string]sim.VTimeInSec)
	e.rspStallCycles = make(map[string]uint64)
	e.lastLinkRecvTime = make(map[string]sim.VTimeInSec)
	e.lastLinkSendTime = make(map[string]sim.VTimeInSec)
	e.MaxWireBudgetBytes = DefaultMigrationWireBudgetBytes
	e.CongestionWindowNS = 100000
	e.CongestionMinPages = 4

	e.CompressionLatency = 15 * sim.GHz.Period()
	e.DecompressionLatency = 15 * sim.GHz.Period()

	return e
}
