// Literature Provenance (Track A Local HBM Compressed Victim Unpack):
//   - SMC (Nihaal, ICPP '24): selective memory compression for GPU oversubscription.
//     Ref: docs/references/2024_ICPP_SMC_Nihaal.pdf
//   - Base-Victim (Gaur, Alameldeen & Subramoney, ISCA '16): compressed local victim retention.
//     Ref: docs/references/2016_ISCA_BaseVictimCompression_Gaur.pdf
//   - Buddy Compression (Choukse et al., ISCA '19): fixed-size extent packing in HBM.
//     Ref: docs/references/2019_ISCA_Buddy-Compression_Choukse.pdf
//   - LCP (Pekhimenko & Mutlu, MICRO '13): low-latency compressed page metadata & unpack.
//     Ref: docs/references/2013_MICRO_LCP_Pekhimenko.pdf
package pagemigrationcontroller

import (
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
)

const maxConcurrentLocalUnpacks = 2 // matches 2-frame double-buffered HBM unpack staging ring

type localUnpackJob struct {
	srcPAddr        uint64
	stagingPAddr    uint64
	compressedBytes int
	isCompact       bool

	startTime       sim.VTimeInSec
	readLines       int
	writeLines      int
	remainingReads  int
	remainingWrites int
	hbmBytes        uint64
}

type localUnpackRead struct {
	job *localUnpackJob
}

type localUnpackWrite struct {
	job *localUnpackJob
}

// EnqueueLocalUnpack schedules a real simulator-timed local HBM unpack of a
// compressed page (reads ceil(compressedBytes/64) 64B lines from local HBM via
// localMemPort -> inline 0-SRAM SDMA decompress via scheduleCodec -> writes
// 64 unpacked 64B lines to the GPU's double-buffered HBM staging frame, 0 PCIe bytes).
func (e *PageMigrationController) EnqueueLocalUnpack(srcPAddr, stagingPAddr uint64, compressedBytes int) {
	if compressedBytes <= 0 || compressedBytes > 4096 {
		compressedBytes = 4096
	}
	e.localUnpackQueue = append(e.localUnpackQueue, &localUnpackJob{
		srcPAddr:        srcPAddr,
		stagingPAddr:    stagingPAddr,
		compressedBytes: compressedBytes,
		isCompact:       false,
	})
}

// EnqueueLocalCompact schedules a real simulator-timed local HBM victim
// compaction (reads 64 uncompressed 64B lines from local HBM -> inline 0-SRAM
// SDMA compress via scheduleCodec -> writes ceil(compressedBytes/64) compressed
// lines to the GPU's HBM victim pool staging frame, 0 PCIe bytes).
func (e *PageMigrationController) EnqueueLocalCompact(srcPAddr, stagingPAddr uint64, compressedBytes int) {
	if compressedBytes <= 0 || compressedBytes > 4096 {
		compressedBytes = 4096
	}
	e.localUnpackQueue = append(e.localUnpackQueue, &localUnpackJob{
		srcPAddr:        srcPAddr,
		stagingPAddr:    stagingPAddr,
		compressedBytes: compressedBytes,
		isCompact:       true,
	})
}

// LocalUnpackPending returns true while any local HBM unpack/compaction job is
// queued or actively executing on the PMC's localMemPort.
func (e *PageMigrationController) LocalUnpackPending() bool {
	return len(e.localUnpackQueue) > 0 ||
		len(e.localUnpackActive) > 0 ||
		len(e.localUnpackReadReqs) > 0 ||
		len(e.localUnpackWriteReqs) > 0 ||
		len(e.localUnpackReadDone) > 0 ||
		len(e.localUnpackWriteDone) > 0
}

func (e *PageMigrationController) tickLocalUnpack(now sim.VTimeInSec) bool {
	if !e.LocalUnpackPending() {
		return false
	}
	madeProgress := false

	// 1. Drain completed HBM reads and schedule inline SDMA codec + HBM writes.
	if len(e.localUnpackReadDone) > 0 {
		done := e.localUnpackReadDone
		e.localUnpackReadDone = nil
		for _, rsp := range done {
			info, ok := e.localUnpackReadMap[rsp.RespondTo]
			if !ok {
				continue
			}
			delete(e.localUnpackReadMap, rsp.RespondTo)
			job := info.job
			job.remainingReads--
			madeProgress = true
			if job.remainingReads == 0 {
				var writeSendTime sim.VTimeInSec
				if job.isCompact {
					writeSendTime = e.scheduleCodec(now, 4096, e.CompressionLatency, e.CompressionThroughputGBps, &e.compressFreeUntil)
				} else {
					writeSendTime = e.scheduleCodec(now, 4096, e.DecompressionLatency, e.DecompressionThroughputGBps, &e.decompressFreeUntil)
				}
				job.remainingWrites = job.writeLines
				for i := 0; i < job.writeLines; i++ {
					lineAddr := job.stagingPAddr + uint64(i*64)
					req := mem.WriteReqBuilder{}.
						WithSendTime(writeSendTime).
						WithSrc(e.localMemPort).
						WithDst(e.MemCtrlFinder.Find(lineAddr)).
						WithAddress(lineAddr).
						WithData(make([]byte, 64)).
						Build()
					e.localUnpackWriteMap[req.ID] = &localUnpackWrite{job: job}
					e.localUnpackWriteReqs = append(e.localUnpackWriteReqs, req)
				}
			}
		}
	}

	// 2. Drain completed HBM writes and retire finished local unpack/compact jobs.
	if len(e.localUnpackWriteDone) > 0 {
		done := e.localUnpackWriteDone
		e.localUnpackWriteDone = nil
		for _, rsp := range done {
			info, ok := e.localUnpackWriteMap[rsp.RespondTo]
			if !ok {
				continue
			}
			delete(e.localUnpackWriteMap, rsp.RespondTo)
			job := info.job
			job.remainingWrites--
			madeProgress = true
			if job.remainingWrites == 0 {
				if job.isCompact {
					e.TotalLocalCompactions++
				} else {
					e.TotalLocalUnpacks++
				}
				e.TotalLocalUnpackHBMBytes += job.hbmBytes
				e.TotalLocalUnpackTime += now - job.startTime
				e.removeActiveLocalUnpack(job)
			}
		}
	}

	// 3. Admit new local unpack/compaction jobs when remote migration is idle.
	remoteBusy := e.isHandlingPageMigration || e.currentMigrationRequest != nil || len(e.currentPullReqFromAnotherPMC) > 0
	if !remoteBusy && len(e.localUnpackQueue) > 0 && len(e.localUnpackActive) < maxConcurrentLocalUnpacks {
		for len(e.localUnpackQueue) > 0 && len(e.localUnpackActive) < maxConcurrentLocalUnpacks {
			job := e.localUnpackQueue[0]
			e.localUnpackQueue = e.localUnpackQueue[1:]
			compLines := (job.compressedBytes + 63) / 64
			if compLines < 1 {
				compLines = 1
			}
			if compLines > 64 {
				compLines = 64
			}
			if job.isCompact {
				job.readLines = 64
				job.writeLines = compLines
			} else {
				job.readLines = compLines
				job.writeLines = 64
			}
			job.remainingReads = job.readLines
			job.hbmBytes = uint64(job.readLines+job.writeLines) * 64
			job.startTime = now
			e.localUnpackActive = append(e.localUnpackActive, job)
			for i := 0; i < job.readLines; i++ {
				lineAddr := job.srcPAddr + uint64(i*64)
				req := mem.ReadReqBuilder{}.
					WithSendTime(now).
					WithSrc(e.localMemPort).
					WithDst(e.MemCtrlFinder.Find(lineAddr)).
					WithAddress(lineAddr).
					WithByteSize(64).
					Build()
				e.localUnpackReadMap[req.ID] = &localUnpackRead{job: job}
				e.localUnpackReadReqs = append(e.localUnpackReadReqs, req)
			}
			madeProgress = true
		}
	}

	// 4. Issue ready local HBM writes (prioritizing drain of active staging frames).
	if len(e.localUnpackWriteReqs) > 0 {
		remaining := e.localUnpackWriteReqs[:0]
		for _, req := range e.localUnpackWriteReqs {
			if req.SendTime > now {
				remaining = append(remaining, req)
				continue
			}
			req.SendTime = now
			if err := e.localMemPort.Send(req); err == nil {
				madeProgress = true
			} else {
				remaining = append(remaining, req)
			}
		}
		e.localUnpackWriteReqs = remaining
	}

	// 5. Issue local HBM reads.
	if len(e.localUnpackReadReqs) > 0 {
		remaining := e.localUnpackReadReqs[:0]
		for _, req := range e.localUnpackReadReqs {
			req.SendTime = now
			if err := e.localMemPort.Send(req); err == nil {
				madeProgress = true
			} else {
				remaining = append(remaining, req)
			}
		}
		e.localUnpackReadReqs = remaining
	}

	// Schedule next tick if codec-delayed writes or queued work remain.
	if len(e.localUnpackWriteReqs) > 0 || len(e.localUnpackReadReqs) > 0 {
		e.TickLater(now)
	}
	return madeProgress
}

func (e *PageMigrationController) removeActiveLocalUnpack(target *localUnpackJob) {
	for i, j := range e.localUnpackActive {
		if j == target {
			e.localUnpackActive = append(e.localUnpackActive[:i], e.localUnpackActive[i+1:]...)
			return
		}
	}
}
