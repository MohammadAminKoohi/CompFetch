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
	"reflect"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/compression"
)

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

	// Local HBM Compressed Victim Pool unpack/compaction engine & telemetry
	TotalLocalUnpacks        uint64
	TotalLocalCompactions    uint64
	TotalLocalUnpackHBMBytes uint64
	TotalLocalUnpackTime     sim.VTimeInSec
	localUnpackQueue         []*localUnpackJob
	localUnpackActive        []*localUnpackJob
	localUnpackReadMap       map[string]*localUnpackRead
	localUnpackWriteMap      map[string]*localUnpackWrite
	localUnpackReadReqs      []*mem.ReadReq
	localUnpackWriteReqs     []*mem.WriteReq
	localUnpackReadDone      []*mem.DataReadyRsp
	localUnpackWriteDone     []*mem.WriteDoneRsp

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
	madeProgress = e.sendReadReqLocalMemPort(now) || madeProgress
	madeProgress = e.sendMigrationCompleteRspToCtrlPort(now) || madeProgress
	madeProgress = e.sendDataReadyRspToRequestingPMC(now) || madeProgress
	madeProgress = e.sendWriteReqLocalMemPort(now) || madeProgress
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
	pageSize := e.currentMigrationRequest.PageSize

	//Break down each request into the data transfer size supported by PMC
	numDataTransfersForPage := pageSize / e.onDemandPagingDataTransferSize
	startingPhysicalAddress := e.currentMigrationRequest.ToReadFromPhysicalAddress

	// Each 64B DRAM write generates one WriteDoneRsp when super-blocks are enabled.
	if e.onDemandPagingDataTransferSize > 64 {
		e.numDataRspPendingForPageMigration = int(pageSize / 64)
	} else {
		e.numDataRspPendingForPageMigration = int(numDataTransfersForPage)
	}
	currentWriteAddress := e.currentMigrationRequest.ToWriteToPhysicalAddress
	e.pageCompBytesAccum = 0
	e.pageHadCompressedBlock = false
	e.recordMigrationTime(now)

	for i := 0; i < int(numDataTransfersForPage); i++ {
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
		startingPhysicalAddress = startingPhysicalAddress + e.onDemandPagingDataTransferSize
		e.toPullFromAnotherPMC = append(e.toPullFromAnotherPMC, req)
		e.reqIDToWriteAddressMap[req.ID] = currentWriteAddress
		currentWriteAddress = currentWriteAddress + e.onDemandPagingDataTransferSize
	}

	e.isHandlingPageMigration = true

	return true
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
		sendPacket.SendTime = now
		sendErr := e.remotePort.Send(sendPacket)
		if sendErr == nil {
			madeProgress = true
			if e.Epochs != nil {
				e.epochPullSent[sendPacket.ID] = true
			}
		} else {
			e.TotalRemotePortStalls++
			newInPullFromAnotherPMC = append(
				newInPullFromAnotherPMC, sendPacket)
		}
	}

	e.toPullFromAnotherPMC = newInPullFromAnotherPMC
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
		sendPacket.SendTime = now
		sendErr := e.remotePort.Send(sendPacket)
		if sendErr == nil {
			madeProgress = true
			if p := e.sourcePulls[sendPacket.ID]; p != nil {
				p.responded = true
			}
		} else {
			e.TotalRemotePortStalls++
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
			e.OnPageMigrationBytes(tok.PID, tok.VAddr, e.pageCompBytesAccum, e.pageHadCompressedBlock)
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
			if e.currentMigrationRequest == nil || e.epochBytes != e.currentMigrationRequest.PageSize || len(e.epochWrites) != 0 || len(e.reqIDToWriteAddressMap) != 0 || len(e.epochPullSent) != 0 {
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
		return true
	}

	return false
}

// SetTransferBlockBytes sets the PMC transfer/compression block granularity
// (64, 128, 256, 512, 1024, or 4096 bytes). Local DRAM reads/writes remain 64B.
func (e *PageMigrationController) SetTransferBlockBytes(n uint64) {
	if n < 64 || n > 4096 || n%64 != 0 || 4096%n != 0 {
		log.Panicf("invalid PMC transfer block bytes %d (must divide 4096 and be multiple of 64)", n)
	}
	e.onDemandPagingDataTransferSize = n
}

func (e *PageMigrationController) recordMigrationTime(now sim.VTimeInSec) {
	e.recentMigrationTimes = append(e.recentMigrationTimes, now)
}

func (e *PageMigrationController) recordSourceBlockTime(now sim.VTimeInSec) {
	// Track source transfer volume in 4KB-page equivalents by counting blocks.
	blocksPerPage := int(4096 / e.onDemandPagingDataTransferSize)
	if blocksPerPage <= 0 {
		blocksPerPage = 1
	}
	e.recentMigrationTimes = append(e.recentMigrationTimes, now)
	// Prune stale timestamps outside the sliding window.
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

func (e *PageMigrationController) isCongested(now sim.VTimeInSec) bool {
	minPages := e.CongestionMinPages
	if minPages <= 0 {
		minPages = 4
	}
	blocksPerPage := int(4096 / e.onDemandPagingDataTransferSize)
	if blocksPerPage <= 0 {
		blocksPerPage = 1
	}
	// Engage compression if remote port has active backpressure stalls OR
	// sustained migration burst reaches >= minPages within the sliding window.
	if e.TotalRemotePortStalls >= uint64(minPages) {
		return true
	}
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
	e.CongestionWindowNS = 100000
	e.CongestionMinPages = 4

	e.CompressionLatency = 15 * sim.GHz.Period()
	e.DecompressionLatency = 15 * sim.GHz.Period()

	return e
}
