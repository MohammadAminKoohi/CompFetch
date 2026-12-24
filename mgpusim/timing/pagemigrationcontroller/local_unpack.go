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
	"encoding/binary"
	"errors"
	"fmt"
	"strings"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/compression"
)

const (
	// LocalUnpackQueueCapacity is the hardware depth of the 2-priority local
	// unpack/compact queue.
	LocalUnpackQueueCapacity = 4
	// MaxConcurrentLocalUnpacks matches the 2-frame double-buffered HBM unpack
	// staging ring.
	MaxConcurrentLocalUnpacks = 2
	// MaxSpeculativeLocalUnpacks caps speculative MMP-predicted local unpack jobs
	// in flight (queued + active).
	MaxSpeculativeLocalUnpacks = 2

	// LocalExtentHeaderMagic identifies a canonical 16-byte compressed extent
	// header stored at byte offset 0 of a page's HBM compressed extents ("CFPH").
	LocalExtentHeaderMagic uint32 = 0x43465048
	// LocalExtentHeaderVersion is the current wire format version of the extent header.
	LocalExtentHeaderVersion uint8 = 1
	// LocalExtentHeaderBytes matches the 16-byte per-page header charged by
	// CompressedExtentCount in sdma_filter.go.
	LocalExtentHeaderBytes = 16
	// LocalExtentBytes is the HBM sub-extent allocation granularity.
	LocalExtentBytes = 512
	// LocalExtentLines is the number of 64 B cache lines in one 512 B sub-extent.
	LocalExtentLines = LocalExtentBytes / 64
	// LocalPageBytes is the native 4 KiB GPU page size.
	LocalPageBytes = 4096
	// LocalPageLines is the number of 64 B cache lines in a 4 KiB page.
	LocalPageLines = LocalPageBytes / 64

	localExtentFlagCompressed uint8 = 1 << 0
)

const (
	localCodecRaw uint8 = iota
	localCodecAdaptive
	localCodecStateless
	localCodecFPShuffle
	localCodecBDI
	localCodecZero
	localCodecZeroBlock
	localCodecLZ4
)

var (
	// ErrLocalUnpackQueueFull is returned when the 4-entry local unpack queue is
	// full and no lower-priority speculative entry can be preempted.
	ErrLocalUnpackQueueFull = errors.New("pmc local unpack queue full (4 entries)")
	// ErrLocalUnpackSpeculativeCap is returned when submitting a speculative job
	// while MaxSpeculativeLocalUnpacks (2) speculative jobs are already in flight.
	ErrLocalUnpackSpeculativeCap = errors.New("pmc local unpack speculative cap reached (2 in flight)")
	// ErrLocalUnpackPreempted is reported to a queued speculative job evicted to
	// make room for a higher-priority demand job.
	ErrLocalUnpackPreempted = errors.New("pmc speculative local unpack preempted by demand job")
	// ErrLocalUnpackCRCMismatch is returned when IEEE 802.3 CRC32 verification fails.
	ErrLocalUnpackCRCMismatch = errors.New("pmc local unpack CRC32 mismatch")
)

// LocalUnpackPriority selects scheduling priority in the 4-entry local queue.
type LocalUnpackPriority uint8

const (
	// LocalUnpackPrioritySpeculative is used for MMP stride-predicted local pool
	// promotions (capped at MaxSpeculativeLocalUnpacks = 2 in flight).
	LocalUnpackPrioritySpeculative LocalUnpackPriority = iota
	// LocalUnpackPriorityDemand is used for demand misses and required victim
	// compactions; it strictly preempts queued speculative jobs.
	LocalUnpackPriorityDemand
)

// LocalExtentHeader is the 16-byte self-describing header placed at offset 0
// of a page's compressed HBM sub-extents.
type LocalExtentHeader struct {
	Magic      uint32
	Version    uint8
	Flags      uint8
	CodecID    uint8
	Reserved   uint8
	PayloadLen uint16
	OrigSize   uint16
	CRC32      uint32
}

// LocalUnpackJobRequest describes an authentic mem.Storage local HBM compact
// or unpack job executed through PMC.localMemPort with 0 PCIe bytes.
type LocalUnpackJobRequest struct {
	// SrcPAddr is the 4 KiB source frame PA for compact, or the base PA of the
	// contiguous compressed extents when ExtentPAddrs is empty for unpack.
	SrcPAddr uint64
	// DstPAddr is the base PA of the contiguous target extents when
	// ExtentPAddrs is empty for compact, or the active 4 KiB destination frame
	// PA for unpack.
	DstPAddr uint64
	// ExtentPAddrs optionally lists explicit 512 B sub-extent physical addresses
	// (framePA + slot*512) for non-contiguous pool packing (destination extents
	// for compact; source extents for unpack).
	ExtentPAddrs []uint64
	// CompressedBytes is the compressed payload byte count (excluding the 16 B
	// extent header). Use 4096 for raw uncompressed pages (Elastic Reclamation).
	CompressedBytes int
	// IsCompact selects local compaction (4 KiB active frame -> 512 B extents)
	// instead of local unpack (512 B extents -> 4 KiB active frame).
	IsCompact bool
	// IsRaw marks an unpack source as raw uncompressed 4096 B without a CFPH header.
	IsRaw bool
	// ExpectedChecksum optionally pins the expected IEEE 802.3 CRC32 for unpack
	// verification (checked in addition to the embedded header CRC32 when present).
	ExpectedChecksum uint32
	// Codec optionally overrides PMC.CompressionCodec for compaction.
	Codec string
	// Priority selects Demand (> Speculative) scheduling priority.
	Priority LocalUnpackPriority
	// OnComplete is invoked once the job retires, fails cleanly, or is preempted.
	OnComplete func(LocalUnpackResult)
}

// LocalUnpackResult reports the outcome of a completed, failed, or preempted
// local HBM compact/unpack job.
type LocalUnpackResult struct {
	SrcPAddr        uint64
	DstPAddr        uint64
	IsCompact       bool
	Priority        LocalUnpackPriority
	Compressed      bool
	CompressedBytes int
	ExtentCount     uint64
	Checksum        uint32
	HBMBytes        uint64
	Latency         sim.VTimeInSec
	Preempted       bool
	Err             error
}

type localUnpackJob struct {
	seq              uint64
	priority         LocalUnpackPriority
	srcPAddr         uint64
	dstPAddr         uint64
	extentPAddrs     []uint64
	compressedBytes  int
	isCompact        bool
	isRaw            bool
	expectedChecksum uint32
	codec            string
	onComplete       func(LocalUnpackResult)

	startTime       sim.VTimeInSec
	readLines       int
	writeLines      int
	remainingReads  int
	remainingWrites int
	hbmBytes        uint64
	readBuf         []byte
	writeBuf        []byte
	compressed      bool
	actualCompBytes int
	actualExtents   uint64
	checksum        uint32
}

func (j *localUnpackJob) extentLineAddr(lineIdx int) uint64 {
	if len(j.extentPAddrs) > 0 {
		extIdx := lineIdx / LocalExtentLines
		inExt := lineIdx % LocalExtentLines
		return j.extentPAddrs[extIdx] + uint64(inExt*64)
	}
	if j.isCompact {
		return j.dstPAddr + uint64(lineIdx*64)
	}
	return j.srcPAddr + uint64(lineIdx*64)
}

func (j *localUnpackJob) readLineAddr(lineIdx int) uint64 {
	if j.isCompact {
		return j.srcPAddr + uint64(lineIdx*64)
	}
	return j.extentLineAddr(lineIdx)
}

func (j *localUnpackJob) writeLineAddr(lineIdx int) uint64 {
	if j.isCompact {
		return j.extentLineAddr(lineIdx)
	}
	return j.dstPAddr + uint64(lineIdx*64)
}

type localUnpackRead struct {
	job     *localUnpackJob
	lineIdx int
}

type localUnpackWrite struct {
	job *localUnpackJob
}

type localUnpackReadReq struct {
	job     *localUnpackJob
	lineIdx int
	req     *mem.ReadReq
}

type localUnpackWriteReq struct {
	job     *localUnpackJob
	lineIdx int
	req     *mem.WriteReq
}

func localCodecIDFromName(name string) uint8 {
	switch name {
	case "raw":
		return localCodecRaw
	case "adaptive":
		return localCodecAdaptive
	case "stateless":
		return localCodecStateless
	case "fpshuffle", "fp32-shuffle", "bf16-shuffle", "fp16-shuffle":
		return localCodecFPShuffle
	case "bdi", "delta":
		return localCodecBDI
	case "zero", "zeromask":
		return localCodecZero
	case "zero-block":
		return localCodecZeroBlock
	case "lz4":
		return localCodecLZ4
	default:
		return localCodecAdaptive
	}
}

func localCodecNameFromID(id uint8) string {
	switch id {
	case localCodecRaw:
		return "raw"
	case localCodecAdaptive:
		return "adaptive"
	case localCodecStateless:
		return "stateless"
	case localCodecFPShuffle:
		return "fpshuffle"
	case localCodecBDI:
		return "bdi"
	case localCodecZero:
		return "zero"
	case localCodecZeroBlock:
		return "zero-block"
	case localCodecLZ4:
		return "lz4"
	default:
		return "adaptive"
	}
}

// EncodeLocalExtentHeader serializes a 16-byte CFPH header.
func EncodeLocalExtentHeader(hdr LocalExtentHeader) [LocalExtentHeaderBytes]byte {
	var buf [LocalExtentHeaderBytes]byte
	binary.LittleEndian.PutUint32(buf[0:4], LocalExtentHeaderMagic)
	buf[4] = LocalExtentHeaderVersion
	buf[5] = hdr.Flags
	buf[6] = hdr.CodecID
	buf[7] = hdr.Reserved
	binary.LittleEndian.PutUint16(buf[8:10], hdr.PayloadLen)
	binary.LittleEndian.PutUint16(buf[10:12], hdr.OrigSize)
	binary.LittleEndian.PutUint32(buf[12:16], hdr.CRC32)
	return buf
}

// ParseLocalExtentHeader parses and validates a 16-byte CFPH header.
func ParseLocalExtentHeader(raw []byte) (LocalExtentHeader, error) {
	if len(raw) < LocalExtentHeaderBytes {
		return LocalExtentHeader{}, fmt.Errorf("extent header truncated: %d bytes", len(raw))
	}
	hdr := LocalExtentHeader{
		Magic:      binary.LittleEndian.Uint32(raw[0:4]),
		Version:    raw[4],
		Flags:      raw[5],
		CodecID:    raw[6],
		Reserved:   raw[7],
		PayloadLen: binary.LittleEndian.Uint16(raw[8:10]),
		OrigSize:   binary.LittleEndian.Uint16(raw[10:12]),
		CRC32:      binary.LittleEndian.Uint32(raw[12:16]),
	}
	if hdr.Magic != LocalExtentHeaderMagic {
		return LocalExtentHeader{}, fmt.Errorf("invalid extent header magic 0x%08x", hdr.Magic)
	}
	if hdr.Version != LocalExtentHeaderVersion {
		return LocalExtentHeader{}, fmt.Errorf("unsupported extent header version %d", hdr.Version)
	}
	if hdr.OrigSize != LocalPageBytes {
		return LocalExtentHeader{}, fmt.Errorf("unexpected extent original size %d (want %d)", hdr.OrigSize, LocalPageBytes)
	}
	if hdr.PayloadLen == 0 || int(hdr.PayloadLen) > LocalPageBytes {
		return LocalExtentHeader{}, fmt.Errorf("invalid extent payload length %d", hdr.PayloadLen)
	}
	return hdr, nil
}

// EncodeLocalExtentBlock compresses a 4 KiB page using CompressSDMAFilterBlock
// and formats either a self-describing 16 B CFPH header + compressed payload
// (when strictly smaller than 4 KiB) or a raw 4 KiB fallback (Elastic Reclamation).
func EncodeLocalExtentBlock(page4K []byte, codec string) (packed []byte, usedCodec string, compBytes int, checksum uint32, compressed bool) {
	if len(page4K) != LocalPageBytes {
		panic(fmt.Sprintf("EncodeLocalExtentBlock requires %d bytes, got %d", LocalPageBytes, len(page4K)))
	}
	if codec == "" {
		codec = "adaptive"
	}
	crc := compression.CRC32(page4K)
	compData, codecName, isComp := CompressSDMAFilterBlock(page4K, codec)
	if isComp && len(compData) > 0 && len(compData)+LocalExtentHeaderBytes <= LocalPageBytes {
		hdr := EncodeLocalExtentHeader(LocalExtentHeader{
			Flags:      localExtentFlagCompressed,
			CodecID:    localCodecIDFromName(codecName),
			PayloadLen: uint16(len(compData)),
			OrigSize:   LocalPageBytes,
			CRC32:      crc,
		})
		out := make([]byte, LocalExtentHeaderBytes+len(compData))
		copy(out[:LocalExtentHeaderBytes], hdr[:])
		copy(out[LocalExtentHeaderBytes:], compData)
		return out, codecName, len(compData), crc, true
	}
	raw := make([]byte, LocalPageBytes)
	copy(raw, page4K)
	return raw, "raw", LocalPageBytes, crc, false
}

// DecodeLocalExtentBlock decodes and IEEE 802.3 CRC32-verifies a local HBM
// extent block back into its exact 4 KiB page payload.
func DecodeLocalExtentBlock(raw []byte, hasHeader bool, expectedChecksum uint32) (page4K []byte, compressed bool, checksum uint32, err error) {
	if !hasHeader {
		if len(raw) < LocalPageBytes {
			return nil, false, 0, fmt.Errorf("raw extent block truncated: %d bytes", len(raw))
		}
		out := make([]byte, LocalPageBytes)
		copy(out, raw[:LocalPageBytes])
		actualCRC := compression.CRC32(out)
		if expectedChecksum != 0 && actualCRC != expectedChecksum {
			return nil, false, actualCRC, fmt.Errorf("%w: expected %08x got %08x", ErrLocalUnpackCRCMismatch, expectedChecksum, actualCRC)
		}
		return out, false, actualCRC, nil
	}

	hdr, err := ParseLocalExtentHeader(raw)
	if err != nil {
		return nil, false, 0, err
	}
	end := LocalExtentHeaderBytes + int(hdr.PayloadLen)
	if end > len(raw) {
		return nil, false, 0, fmt.Errorf("extent payload truncated: need %d bytes, have %d", end, len(raw))
	}
	payload := raw[LocalExtentHeaderBytes:end]

	var out []byte
	isComp := (hdr.Flags & localExtentFlagCompressed) != 0
	if isComp {
		out, err = DecompressSDMAFilterBlock(payload, localCodecNameFromID(hdr.CodecID), int(hdr.OrigSize))
		if err != nil {
			return nil, true, 0, fmt.Errorf("local extent decompress failed: %w", err)
		}
		if len(out) != LocalPageBytes {
			return nil, true, 0, fmt.Errorf("local extent decompressed size %d != %d", len(out), LocalPageBytes)
		}
	} else {
		if len(payload) != LocalPageBytes {
			return nil, false, 0, fmt.Errorf("raw extent payload size %d != %d", len(payload), LocalPageBytes)
		}
		out = make([]byte, LocalPageBytes)
		copy(out, payload)
	}

	actualCRC := compression.CRC32(out)
	if actualCRC != hdr.CRC32 {
		return nil, isComp, actualCRC, fmt.Errorf("%w: header %08x got %08x", ErrLocalUnpackCRCMismatch, hdr.CRC32, actualCRC)
	}
	if expectedChecksum != 0 && actualCRC != expectedChecksum {
		return nil, isComp, actualCRC, fmt.Errorf("%w: expected %08x got %08x", ErrLocalUnpackCRCMismatch, expectedChecksum, actualCRC)
	}
	return out, isComp, actualCRC, nil
}

// LocalUnpackQueueLen returns the number of queued local compact/unpack jobs.
func (e *PageMigrationController) LocalUnpackQueueLen() int {
	return len(e.localUnpackQueue)
}

// LocalUnpackActiveLen returns the number of active local compact/unpack jobs.
func (e *PageMigrationController) LocalUnpackActiveLen() int {
	return len(e.localUnpackActive)
}

// SpeculativeLocalUnpacksInFlight returns the count of speculative jobs across
// both the pending queue and active staging slots (capped at 2).
func (e *PageMigrationController) SpeculativeLocalUnpacksInFlight() int {
	n := 0
	for _, j := range e.localUnpackQueue {
		if j.priority == LocalUnpackPrioritySpeculative {
			n++
		}
	}
	for _, j := range e.localUnpackActive {
		if j.priority == LocalUnpackPrioritySpeculative {
			n++
		}
	}
	return n
}

// CanAcceptLocalJob reports whether SubmitLocalJob can currently admit a job
// of the given priority (accounting for Demand preempting queued Speculative jobs).
func (e *PageMigrationController) CanAcceptLocalJob(priority LocalUnpackPriority) bool {
	if priority == LocalUnpackPrioritySpeculative && e.SpeculativeLocalUnpacksInFlight() >= MaxSpeculativeLocalUnpacks {
		return false
	}
	if len(e.localUnpackQueue) < LocalUnpackQueueCapacity {
		return true
	}
	if priority == LocalUnpackPriorityDemand {
		for _, j := range e.localUnpackQueue {
			if j.priority == LocalUnpackPrioritySpeculative {
				return true
			}
		}
	}
	return false
}

// SubmitLocalJob enqueues an authentic mem.Storage local HBM compact/unpack job
// into the 4-entry, 2-priority queue (Demand > Speculative, cap <= 2 speculative
// in flight, FIFO sequence tie-breaking within each priority).
func (e *PageMigrationController) SubmitLocalJob(req LocalUnpackJobRequest) error {
	compBytes := req.CompressedBytes
	if compBytes <= 0 || compBytes > LocalPageBytes {
		compBytes = LocalPageBytes
	}

	if req.Priority == LocalUnpackPrioritySpeculative &&
		e.SpeculativeLocalUnpacksInFlight() >= MaxSpeculativeLocalUnpacks {
		e.TotalLocalUnpackRejected++
		return ErrLocalUnpackSpeculativeCap
	}

	if len(e.localUnpackQueue) >= LocalUnpackQueueCapacity {
		if req.Priority != LocalUnpackPriorityDemand {
			e.TotalLocalUnpackRejected++
			return ErrLocalUnpackQueueFull
		}
		// Demand preempts the newest queued Speculative entry (highest seq).
		evictIdx := -1
		for i := len(e.localUnpackQueue) - 1; i >= 0; i-- {
			if e.localUnpackQueue[i].priority == LocalUnpackPrioritySpeculative {
				evictIdx = i
				break
			}
		}
		if evictIdx < 0 {
			e.TotalLocalUnpackRejected++
			return ErrLocalUnpackQueueFull
		}
		evicted := e.localUnpackQueue[evictIdx]
		e.localUnpackQueue = append(e.localUnpackQueue[:evictIdx], e.localUnpackQueue[evictIdx+1:]...)
		e.TotalLocalUnpackPreemptions++
		if evicted.onComplete != nil {
			evicted.onComplete(LocalUnpackResult{
				SrcPAddr:  evicted.srcPAddr,
				DstPAddr:  evicted.dstPAddr,
				IsCompact: evicted.isCompact,
				Priority:  evicted.priority,
				Preempted: true,
				Err:       ErrLocalUnpackPreempted,
			})
		}
	}

	var extCopy []uint64
	if len(req.ExtentPAddrs) > 0 {
		extCopy = make([]uint64, len(req.ExtentPAddrs))
		copy(extCopy, req.ExtentPAddrs)
	}

	e.localUnpackNextSeq++
	job := &localUnpackJob{
		seq:              e.localUnpackNextSeq,
		priority:         req.Priority,
		srcPAddr:         req.SrcPAddr,
		dstPAddr:         req.DstPAddr,
		extentPAddrs:     extCopy,
		compressedBytes:  compBytes,
		isCompact:        req.IsCompact,
		isRaw:            req.IsRaw,
		expectedChecksum: req.ExpectedChecksum,
		codec:            req.Codec,
		onComplete:       req.OnComplete,
	}

	// Maintain deterministic order: Demand before Speculative, FIFO seq within priority.
	insertIdx := len(e.localUnpackQueue)
	if job.priority == LocalUnpackPriorityDemand {
		for i, existing := range e.localUnpackQueue {
			if existing.priority == LocalUnpackPrioritySpeculative {
				insertIdx = i
				break
			}
		}
	}
	e.localUnpackQueue = append(e.localUnpackQueue, nil)
	copy(e.localUnpackQueue[insertIdx+1:], e.localUnpackQueue[insertIdx:])
	e.localUnpackQueue[insertIdx] = job
	return nil
}

// EnqueueLocalUnpack schedules an authentic local HBM unpack at Demand priority.
// Callers needing explicit queue-full backpressure or non-contiguous extent
// lists should use SubmitLocalJob.
func (e *PageMigrationController) EnqueueLocalUnpack(srcPAddr, stagingPAddr uint64, compressedBytes int) {
	_ = e.SubmitLocalJob(LocalUnpackJobRequest{
		SrcPAddr:        srcPAddr,
		DstPAddr:        stagingPAddr,
		CompressedBytes: compressedBytes,
		IsCompact:       false,
		Priority:        LocalUnpackPriorityDemand,
	})
}

// EnqueueLocalCompact schedules an authentic local HBM victim compaction at
// Demand priority. Callers needing explicit queue-full backpressure or
// non-contiguous extent lists should use SubmitLocalJob.
func (e *PageMigrationController) EnqueueLocalCompact(srcPAddr, stagingPAddr uint64, compressedBytes int) {
	_ = e.SubmitLocalJob(LocalUnpackJobRequest{
		SrcPAddr:        srcPAddr,
		DstPAddr:        stagingPAddr,
		CompressedBytes: compressedBytes,
		IsCompact:       true,
		Priority:        LocalUnpackPriorityDemand,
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

func (e *PageMigrationController) hasReadyLocalUnpackBeat(now sim.VTimeInSec) bool {
	for _, entry := range e.localUnpackWriteReqs {
		if entry.req.SendTime <= now {
			return true
		}
	}
	return len(e.localUnpackReadReqs) > 0
}

// sendNextLocalUnpackBeat arbitrates and sends exactly 1 ready local unpack/compact
// beat on localMemPort: Demand > Speculative, writes before reads (to drain
// staging frames), and FIFO seq / lineIdx tie-breaking for 0 ns determinism.
func (e *PageMigrationController) sendNextLocalUnpackBeat(now sim.VTimeInSec) bool {
	bestWrite := -1
	for i, entry := range e.localUnpackWriteReqs {
		if entry.req.SendTime > now {
			continue
		}
		if bestWrite < 0 || localBeatPrecedes(entry.job, entry.lineIdx, e.localUnpackWriteReqs[bestWrite].job, e.localUnpackWriteReqs[bestWrite].lineIdx) {
			bestWrite = i
		}
	}

	bestRead := -1
	for i, entry := range e.localUnpackReadReqs {
		if bestRead < 0 || localBeatPrecedes(entry.job, entry.lineIdx, e.localUnpackReadReqs[bestRead].job, e.localUnpackReadReqs[bestRead].lineIdx) {
			bestRead = i
		}
	}

	if bestWrite < 0 && bestRead < 0 {
		return false
	}

	useWrite := false
	if bestWrite >= 0 && bestRead < 0 {
		useWrite = true
	} else if bestWrite >= 0 && bestRead >= 0 {
		wp := e.localUnpackWriteReqs[bestWrite].job.priority
		rp := e.localUnpackReadReqs[bestRead].job.priority
		// Demand beats Speculative; at equal priority, writes drain first.
		useWrite = wp >= rp
	}

	if useWrite {
		entry := e.localUnpackWriteReqs[bestWrite]
		entry.req.SendTime = now
		if err := e.localMemPort.Send(entry.req); err == nil {
			e.localUnpackWriteReqs = append(e.localUnpackWriteReqs[:bestWrite], e.localUnpackWriteReqs[bestWrite+1:]...)
			return true
		}
		return false
	}

	entry := e.localUnpackReadReqs[bestRead]
	entry.req.SendTime = now
	if err := e.localMemPort.Send(entry.req); err == nil {
		e.localUnpackReadReqs = append(e.localUnpackReadReqs[:bestRead], e.localUnpackReadReqs[bestRead+1:]...)
		return true
	}
	return false
}

func localBeatPrecedes(aJob *localUnpackJob, aLine int, bJob *localUnpackJob, bLine int) bool {
	if aJob.priority != bJob.priority {
		return aJob.priority > bJob.priority
	}
	if aJob.seq != bJob.seq {
		return aJob.seq < bJob.seq
	}
	return aLine < bLine
}

func (e *PageMigrationController) tickLocalUnpack(now sim.VTimeInSec) bool {
	if !e.LocalUnpackPending() {
		return false
	}
	madeProgress := false

	// 1. Drain completed HBM reads into each job's real byte buffer; when all
	//    reads complete, run real CompressSDMAFilterBlock / DecompressSDMAFilterBlock
	//    + IEEE 802.3 CRC32 verification and enqueue authentic 64 B write beats.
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
			off := info.lineIdx * 64
			if off+len(rsp.Data) <= len(job.readBuf) {
				copy(job.readBuf[off:off+len(rsp.Data)], rsp.Data)
			}
			job.remainingReads--
			madeProgress = true
			if job.remainingReads == 0 {
				e.finishLocalReadPhase(now, job)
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
				latency := now - job.startTime
				if job.isCompact {
					e.TotalLocalCompactions++
				} else {
					e.TotalLocalUnpacks++
				}
				e.TotalLocalUnpackHBMBytes += job.hbmBytes
				e.TotalLocalUnpackTime += latency
				e.removeActiveLocalUnpack(job)
				if job.onComplete != nil {
					job.onComplete(LocalUnpackResult{
						SrcPAddr:        job.srcPAddr,
						DstPAddr:        job.dstPAddr,
						IsCompact:       job.isCompact,
						Priority:        job.priority,
						Compressed:      job.compressed,
						CompressedBytes: job.actualCompBytes,
						ExtentCount:     job.actualExtents,
						Checksum:        job.checksum,
						HBMBytes:        job.hbmBytes,
						Latency:         latency,
					})
				}
			}
		}
	}

	// 3. Admit queued jobs concurrently with remote migration pulls (arbitrating
	//    localMemPort per beat instead of stalling behind isHandlingPageMigration).
	for len(e.localUnpackQueue) > 0 && len(e.localUnpackActive) < MaxConcurrentLocalUnpacks {
		job := e.localUnpackQueue[0]
		e.localUnpackQueue = e.localUnpackQueue[1:]
		if err := e.startLocalUnpackJob(now, job); err != nil {
			e.TotalLocalUnpackErrors++
			if job.onComplete != nil {
				job.onComplete(LocalUnpackResult{
					SrcPAddr:  job.srcPAddr,
					DstPAddr:  job.dstPAddr,
					IsCompact: job.isCompact,
					Priority:  job.priority,
					Err:       err,
				})
			}
		}
		madeProgress = true
	}

	// Schedule next tick if codec-delayed writes or pending requests remain.
	if len(e.localUnpackWriteReqs) > 0 || len(e.localUnpackReadReqs) > 0 ||
		(len(e.localUnpackQueue) > 0 && len(e.localUnpackActive) < MaxConcurrentLocalUnpacks) {
		e.TickLater(now)
	}
	return madeProgress
}

func (e *PageMigrationController) startLocalUnpackJob(now sim.VTimeInSec, job *localUnpackJob) error {
	if job.isCompact {
		job.readLines = LocalPageLines
	} else {
		if job.isRaw || job.compressedBytes >= LocalPageBytes {
			job.readLines = LocalPageLines
		} else {
			totalBytes := job.compressedBytes + LocalExtentHeaderBytes
			if totalBytes > LocalPageBytes {
				totalBytes = LocalPageBytes
			}
			job.readLines = (totalBytes + 63) / 64
			if job.readLines < 1 {
				job.readLines = 1
			}
		}
		if len(job.extentPAddrs) > 0 && len(job.extentPAddrs)*LocalExtentLines < job.readLines {
			return fmt.Errorf("insufficient source extent addresses: have %d lines, need %d",
				len(job.extentPAddrs)*LocalExtentLines, job.readLines)
		}
	}

	job.readBuf = make([]byte, job.readLines*64)
	job.remainingReads = job.readLines
	job.startTime = now
	e.localUnpackActive = append(e.localUnpackActive, job)

	for i := 0; i < job.readLines; i++ {
		lineAddr := job.readLineAddr(i)
		req := mem.ReadReqBuilder{}.
			WithSendTime(now).
			WithSrc(e.localMemPort).
			WithDst(e.MemCtrlFinder.Find(lineAddr)).
			WithAddress(lineAddr).
			WithByteSize(64).
			Build()
		e.localUnpackReadMap[req.ID] = &localUnpackRead{job: job, lineIdx: i}
		e.localUnpackReadReqs = append(e.localUnpackReadReqs, &localUnpackReadReq{
			job:     job,
			lineIdx: i,
			req:     req,
		})
	}
	return nil
}

func (e *PageMigrationController) finishLocalReadPhase(now sim.VTimeInSec, job *localUnpackJob) {
	var writeSendTime sim.VTimeInSec

	if job.isCompact {
		codec := job.codec
		if codec == "" {
			codec = e.CompressionCodec
		}
		if codec == "" {
			codec = "adaptive"
		}
		packed, _, compBytes, crc, isComp := EncodeLocalExtentBlock(job.readBuf, codec)
		writeLines := (len(packed) + 63) / 64
		if writeLines < 1 {
			writeLines = 1
		}
		if writeLines > LocalPageLines {
			writeLines = LocalPageLines
		}
		if len(job.extentPAddrs) > 0 && len(job.extentPAddrs)*LocalExtentLines < writeLines {
			e.failLocalUnpackJob(now, job, fmt.Errorf("insufficient destination extent addresses: have %d lines, need %d",
				len(job.extentPAddrs)*LocalExtentLines, writeLines))
			return
		}
		job.writeBuf = make([]byte, writeLines*64)
		copy(job.writeBuf, packed)
		job.writeLines = writeLines
		job.compressed = isComp
		job.actualCompBytes = compBytes
		job.actualExtents = CompressedExtentCount(compBytes, LocalExtentBytes, 1, LocalPageBytes/LocalExtentBytes)
		job.checksum = crc
		writeSendTime = e.scheduleCodec(now, LocalPageBytes, e.CompressionLatency, e.CompressionThroughputGBps, &e.compressFreeUntil)
	} else {
		hasHeader := !job.isRaw && job.compressedBytes < LocalPageBytes
		unpacked, isComp, crc, err := DecodeLocalExtentBlock(job.readBuf, hasHeader, job.expectedChecksum)
		if err != nil {
			if errors.Is(err, ErrLocalUnpackCRCMismatch) || strings.Contains(err.Error(), "CRC32") {
				e.TotalLocalUnpackCRCErrors++
			}
			e.failLocalUnpackJob(now, job, err)
			return
		}
		job.writeBuf = unpacked
		job.writeLines = LocalPageLines
		job.compressed = isComp
		job.actualCompBytes = job.compressedBytes
		job.actualExtents = CompressedExtentCount(job.compressedBytes, LocalExtentBytes, 1, LocalPageBytes/LocalExtentBytes)
		job.checksum = crc
		if isComp {
			writeSendTime = e.scheduleCodec(now, LocalPageBytes, e.DecompressionLatency, e.DecompressionThroughputGBps, &e.decompressFreeUntil)
		} else {
			writeSendTime = now
		}
	}

	job.hbmBytes = uint64(job.readLines+job.writeLines) * 64
	job.remainingWrites = job.writeLines
	for i := 0; i < job.writeLines; i++ {
		lineAddr := job.writeLineAddr(i)
		lineData := make([]byte, 64)
		copy(lineData, job.writeBuf[i*64:(i+1)*64])
		req := mem.WriteReqBuilder{}.
			WithSendTime(writeSendTime).
			WithSrc(e.localMemPort).
			WithDst(e.MemCtrlFinder.Find(lineAddr)).
			WithAddress(lineAddr).
			WithData(lineData).
			Build()
		e.localUnpackWriteMap[req.ID] = &localUnpackWrite{job: job}
		e.localUnpackWriteReqs = append(e.localUnpackWriteReqs, &localUnpackWriteReq{
			job:     job,
			lineIdx: i,
			req:     req,
		})
	}
}

func (e *PageMigrationController) failLocalUnpackJob(now sim.VTimeInSec, job *localUnpackJob, err error) {
	e.TotalLocalUnpackErrors++
	latency := now - job.startTime
	e.removeActiveLocalUnpack(job)
	if job.onComplete != nil {
		job.onComplete(LocalUnpackResult{
			SrcPAddr:  job.srcPAddr,
			DstPAddr:  job.dstPAddr,
			IsCompact: job.isCompact,
			Priority:  job.priority,
			Latency:   latency,
			Err:       err,
		})
	}
}

func (e *PageMigrationController) removeActiveLocalUnpack(target *localUnpackJob) {
	for i, j := range e.localUnpackActive {
		if j == target {
			e.localUnpackActive = append(e.localUnpackActive[:i], e.localUnpackActive[i+1:]...)
			return
		}
	}
}
