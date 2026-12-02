package pagemigrationcontroller

import (
	"log"
	"reflect"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/compression"
)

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
	CompressionCodec            string // e.g., "adaptive", "bdi", "zero", "lz4"
	CompressionLatency          sim.VTimeInSec
	DecompressionLatency        sim.VTimeInSec
	CompressionThroughputGBps   float64 // 0 = unlimited; >0 models finite pipelined initiation interval
	DecompressionThroughputGBps float64
	ChargeFallbackLatency       bool // charge source compressor pipeline latency/throughput on raw fallback chunks
	TotalCompressedBytes        uint64
	TotalUncompressedBytes      uint64
	TotalCompressedChunks       uint64
	TotalUncompressedChunks     uint64
	TotalWireTrafficBytes       uint64
	TotalCodecQueueWaitTime     sim.VTimeInSec
	TotalCodecServiceTime       sim.VTimeInSec
	pullReqCompressedMap        map[string]bool
	compressFreeUntil           sim.VTimeInSec
	decompressFreeUntil         sim.VTimeInSec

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

	e.numDataRspPendingForPageMigration = int(numDataTransfersForPage)
	currentWriteAddress := e.currentMigrationRequest.ToWriteToPhysicalAddress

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
		req := mem.ReadReqBuilder{}.
			WithSendTime(now).
			WithSrc(e.localMemPort).
			WithDst(e.MemCtrlFinder.Find(address)).
			WithAddress(address).
			WithByteSize(dataTransferSize).
			Build()

		req.ID = pullReq.ID
		if e.pullReqCompressedMap != nil {
			e.pullReqCompressedMap[req.ID] = pullReq.Compressed || e.CompressionEnabled
		}
		e.toSendLocalMemPort = append(e.toSendLocalMemPort, req)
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
	if e.Epochs != nil && (!e.LegacyUnvalidatedPulls || e.Epochs.LifecycleEnabled()) {
		p := e.sourcePulls[rsp.RespondTo]
		if p == nil || !p.sent || p.readDone || rsp.Src != p.memory || uint64(len(rsp.Data)) != e.onDemandPagingDataTransferSize {
			e.RejectedEpochPackets++
			return true
		}
		p.readDone = true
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
		data := e.dataReadyRspFromMemCtrl[i].Data
		reqID := e.dataReadyRspFromMemCtrl[i].RespondTo

		wantCompression := e.CompressionEnabled
		if e.pullReqCompressedMap != nil && e.pullReqCompressedMap[reqID] {
			wantCompression = true
			delete(e.pullReqCompressedMap, reqID)
		}
		if p := e.sourcePulls[reqID]; p != nil && p.compressed {
			wantCompression = true
		}

		rspBuilder := DataPullRspBuilder{}.
			WithSendTime(now).
			WithSrc(e.remotePort).
			WithDst(e.requestingPMCtrlPort).
			WithData(data).
			WithOriginalSize(len(data))

		if wantCompression && len(data) == int(e.onDemandPagingDataTransferSize) {
			codecToUse := e.CompressionCodec
			if codecToUse == "" {
				codecToUse = "adaptive"
			}
			compressedData, usedCodec, isCompressed := compression.CompressDMAChunk(data, codecToUse)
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
			decompressed, err := compression.DecompressDMAChunk(data, packet.Codec, packet.OriginalSize)
			if err != nil {
				log.Panicf("failed to decompress DMA chunk: %v", err)
			}
			if packet.Checksum != 0 {
				actualCRC := compression.CRC32(decompressed)
				if actualCRC != packet.Checksum {
					log.Panicf("CRC mismatch on decompressed DMA chunk: expected %08x got %08x", packet.Checksum, actualCRC)
				}
			}
			data = decompressed
			writeSendTime = e.scheduleCodec(now, packet.OriginalSize, e.DecompressionLatency, e.DecompressionThroughputGBps, &e.decompressFreeUntil)
		}

		address, found := e.reqIDToWriteAddressMap[packet.ID]
		if !found {
			log.Panicf("We do not know where the mem controller should write")
		}
		req := mem.WriteReqBuilder{}.
			WithSendTime(writeSendTime).
			WithSrc(e.localMemPort).
			WithDst(e.MemCtrlFinder.Find(address)).
			WithData(data).
			WithAddress(address).
			Build()

		if e.Epochs != nil {
			e.epochWrites[req.ID] = epochWrite{uint64(len(req.Data)), req.Dst, false}
		}
		e.writeReqLocalMemPort = append(e.writeReqLocalMemPort, req)
		delete(e.reqIDToWriteAddressMap, packet.ID)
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

	e.CompressionLatency = 15 * sim.GHz.Period()
	e.DecompressionLatency = 15 * sim.GHz.Period()

	return e
}
