package pagemigrationcontroller

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/sarchlab/akita/v3/mem/idealmemcontroller"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/noc/networking/pcie"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/compression"
)

func makeCompressibleTestPage(seed uint32) []byte {
	page := make([]byte, LocalPageBytes)
	for i := 0; i < LocalPageBytes/4; i++ {
		// Arithmetic progression across 32-bit words compresses well with BDI/adaptive.
		binary.LittleEndian.PutUint32(page[i*4:], seed+uint32(i%16))
	}
	return page
}

func makeIncompressibleTestPage(seed byte) []byte {
	page := make([]byte, LocalPageBytes)
	x := uint32(seed)*2654435761 + 0x9e3779b9
	for i := range page {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		page[i] = byte(x)
	}
	return page
}

func writeStorageBytes(t *testing.T, dram *idealmemcontroller.Comp, addr uint64, data []byte) {
	t.Helper()
	if err := dram.Storage.Write(addr, data); err != nil {
		t.Fatalf("storage write at 0x%x failed: %v", addr, err)
	}
}

func readStorageBytes(t *testing.T, dram *idealmemcontroller.Comp, addr uint64, size uint64) []byte {
	t.Helper()
	data, err := dram.Storage.Read(addr, size)
	if err != nil {
		t.Fatalf("storage read at 0x%x failed: %v", addr, err)
	}
	return data
}

func newLocalHBMFixture(t *testing.T, name string) (sim.Engine, *idealmemcontroller.Comp, *PageMigrationController) {
	t.Helper()
	engine := sim.NewSerialEngine()
	dram := idealmemcontroller.MakeBuilder().
		WithNewStorage(16 * mem.MB).
		WithEngine(engine).
		WithFreq(1 * sim.GHz).
		WithLatency(8).
		Build(name + ".HBM")

	finder := &mem.SingleLowModuleFinder{LowModule: dram.GetPortByName("Top")}
	pmc := NewPageMigrationController(name+".PMC", engine, finder, nil)
	pmc.CompressionEnabled = true
	pmc.CompressionCodec = "adaptive"
	pmc.CompressionLatency = 15e-9
	pmc.DecompressionLatency = 15e-9
	pmc.CompressionThroughputGBps = 32.0
	pmc.DecompressionThroughputGBps = 32.0

	conn := sim.NewDirectConnection(name+".Conn", engine, 1*sim.GHz)
	conn.PlugIn(pmc.GetPortByName("LocalMem"), 16)
	conn.PlugIn(dram.GetPortByName("Top"), 16)
	return engine, dram, pmc
}

func TestCompressedExtentCount(t *testing.T) {
	// Incompressible / raw -> full 8 extents (1.0 frame, Elastic Reclamation)
	if got := CompressedExtentCount(4096, 512, 2, 8); got != 8 {
		t.Fatalf("expected 8 extents for 4096B, got %d", got)
	}
	if got := CompressedExtentCount(0, 512, 2, 8); got != 8 {
		t.Fatalf("expected 8 extents for 0B, got %d", got)
	}
	// High compressibility (~270 B block-sparse -> 2 extents = 1 KiB = 0.25 frame)
	if got := CompressedExtentCount(270, 512, 2, 8); got != 2 {
		t.Fatalf("expected 2 extents for 270B, got %d", got)
	}
	// FP32-KV (~1920 B -> ceil((1920+16)/512) = 4 extents = 2 KiB = 0.50 frame)
	if got := CompressedExtentCount(1920, 512, 2, 8); got != 4 {
		t.Fatalf("expected 4 extents for 1920B, got %d", got)
	}
	// BF16-KV dense (~3000 B -> ceil((3000+16)/512) = 6 extents = 3 KiB = 0.75 frame)
	if got := CompressedExtentCount(3000, 512, 2, 8); got != 6 {
		t.Fatalf("expected 6 extents for 3000B, got %d", got)
	}
}

func TestPMCLocalHBMCompactUnpackRoundTripAndCRC32(t *testing.T) {
	engine, dram, pmc := newLocalHBMFixture(t, "RoundTrip")

	srcPA := uint64(0x10000)
	dstPA := uint64(0x90000)
	// Non-contiguous 512 B sub-extents (framePA + slot*512) scattered across pool frames.
	extents := []uint64{
		0x40000 + 2*512,
		0x42000 + 5*512,
		0x45000 + 0*512,
		0x47000 + 7*512,
		0x49000 + 1*512,
		0x4b000 + 3*512,
		0x4d000 + 6*512,
		0x4f000 + 4*512,
	}

	orig := makeCompressibleTestPage(0x123400)
	writeStorageBytes(t, dram, srcPA, orig)
	writeStorageBytes(t, dram, dstPA, bytes.Repeat([]byte{0xCC}, LocalPageBytes))

	var compactRes LocalUnpackResult
	err := pmc.SubmitLocalJob(LocalUnpackJobRequest{
		SrcPAddr:     srcPA,
		ExtentPAddrs: extents,
		IsCompact:    true,
		Priority:     LocalUnpackPriorityDemand,
		OnComplete:   func(r LocalUnpackResult) { compactRes = r },
	})
	if err != nil {
		t.Fatalf("SubmitLocalJob compact failed: %v", err)
	}
	pmc.TickLater(0)
	if err := engine.Run(); err != nil {
		t.Fatalf("compact run failed: %v", err)
	}
	if compactRes.Err != nil {
		t.Fatalf("compact result error: %v", compactRes.Err)
	}
	if !compactRes.Compressed || compactRes.CompressedBytes >= LocalPageBytes {
		t.Fatalf("expected compressed output < 4096 B, got compressed=%v bytes=%d",
			compactRes.Compressed, compactRes.CompressedBytes)
	}
	wantCRC := compression.CRC32(orig)
	if compactRes.Checksum != wantCRC {
		t.Fatalf("compact checksum mismatch: got %08x want %08x", compactRes.Checksum, wantCRC)
	}

	// Verify canonical 16 B CFPH header landed in the real mem.Storage first extent.
	hdrBytes := readStorageBytes(t, dram, extents[0], LocalExtentHeaderBytes)
	hdr, err := ParseLocalExtentHeader(hdrBytes)
	if err != nil {
		t.Fatalf("ParseLocalExtentHeader failed: %v", err)
	}
	if hdr.CRC32 != wantCRC || int(hdr.PayloadLen) != compactRes.CompressedBytes {
		t.Fatalf("header mismatch: %+v", hdr)
	}

	// Unpack from the non-contiguous 512 B sub-extents back to dstPA.
	var unpackRes LocalUnpackResult
	err = pmc.SubmitLocalJob(LocalUnpackJobRequest{
		DstPAddr:         dstPA,
		ExtentPAddrs:     extents,
		CompressedBytes:  compactRes.CompressedBytes,
		ExpectedChecksum: wantCRC,
		IsCompact:        false,
		Priority:         LocalUnpackPriorityDemand,
		OnComplete:       func(r LocalUnpackResult) { unpackRes = r },
	})
	if err != nil {
		t.Fatalf("SubmitLocalJob unpack failed: %v", err)
	}
	pmc.TickLater(engine.CurrentTime())
	if err := engine.Run(); err != nil {
		t.Fatalf("unpack run failed: %v", err)
	}
	if unpackRes.Err != nil {
		t.Fatalf("unpack result error: %v", unpackRes.Err)
	}
	got := readStorageBytes(t, dram, dstPA, LocalPageBytes)
	if !bytes.Equal(got, orig) {
		t.Fatalf("unpacked mem.Storage bytes do not match original page")
	}
	if pmc.TotalWireTrafficBytes != 0 || pmc.TotalWireFlitsSent != 0 {
		t.Fatalf("local compact/unpack must emit 0 PCIe traffic, got %d B", pmc.TotalWireTrafficBytes)
	}

	// Also verify raw incompressible page (Elastic Reclamation) round-trip.
	rawSrcPA := uint64(0x14000)
	rawDstPA := uint64(0x94000)
	rawPage := makeIncompressibleTestPage(0x5a)
	writeStorageBytes(t, dram, rawSrcPA, rawPage)
	var rawCompactRes, rawUnpackRes LocalUnpackResult
	if err := pmc.SubmitLocalJob(LocalUnpackJobRequest{
		SrcPAddr:     rawSrcPA,
		ExtentPAddrs: extents,
		IsCompact:    true,
		Priority:     LocalUnpackPriorityDemand,
		OnComplete:   func(r LocalUnpackResult) { rawCompactRes = r },
	}); err != nil {
		t.Fatalf("raw compact submit failed: %v", err)
	}
	pmc.TickLater(engine.CurrentTime())
	if err := engine.Run(); err != nil {
		t.Fatalf("raw compact run failed: %v", err)
	}
	if rawCompactRes.Err != nil || rawCompactRes.Compressed || rawCompactRes.CompressedBytes != LocalPageBytes || rawCompactRes.ExtentCount != 8 {
		t.Fatalf("expected raw 8-extent fallback, got %+v", rawCompactRes)
	}
	if err := pmc.SubmitLocalJob(LocalUnpackJobRequest{
		DstPAddr:         rawDstPA,
		ExtentPAddrs:     extents,
		CompressedBytes:  LocalPageBytes,
		IsRaw:            true,
		ExpectedChecksum: rawCompactRes.Checksum,
		Priority:         LocalUnpackPriorityDemand,
		OnComplete:       func(r LocalUnpackResult) { rawUnpackRes = r },
	}); err != nil {
		t.Fatalf("raw unpack submit failed: %v", err)
	}
	pmc.TickLater(engine.CurrentTime())
	if err := engine.Run(); err != nil {
		t.Fatalf("raw unpack run failed: %v", err)
	}
	if rawUnpackRes.Err != nil {
		t.Fatalf("raw unpack failed: %v", rawUnpackRes.Err)
	}
	if !bytes.Equal(readStorageBytes(t, dram, rawDstPA, LocalPageBytes), rawPage) {
		t.Fatalf("raw incompressible round-trip mismatch")
	}
}

func TestPMCLocalUnpackCorruptionFailsCleanly(t *testing.T) {
	cases := []struct {
		name      string
		raw       bool
		corruptAt uint64
		wantCRC   bool
	}{
		{name: "CorruptHeaderMagic", corruptAt: 0, wantCRC: false},
		{name: "CorruptHeaderCRC", corruptAt: 12, wantCRC: true},
		{name: "CorruptCompressedPayload", corruptAt: LocalExtentHeaderBytes + 2, wantCRC: false},
		{name: "CorruptRawPageByte", raw: true, corruptAt: 100, wantCRC: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine, dram, pmc := newLocalHBMFixture(t, tc.name)
			srcPA := uint64(0x10000)
			poolPA := uint64(0x50000)
			dstPA := uint64(0xa0000)
			sentinel := bytes.Repeat([]byte{0xAA}, LocalPageBytes)
			writeStorageBytes(t, dram, dstPA, sentinel)

			var orig []byte
			if tc.raw {
				orig = makeIncompressibleTestPage(0x33)
			} else {
				orig = makeCompressibleTestPage(0x9900)
			}
			writeStorageBytes(t, dram, srcPA, orig)

			var compactRes LocalUnpackResult
			if err := pmc.SubmitLocalJob(LocalUnpackJobRequest{
				SrcPAddr:   srcPA,
				DstPAddr:   poolPA,
				IsCompact:  true,
				Priority:   LocalUnpackPriorityDemand,
				OnComplete: func(r LocalUnpackResult) { compactRes = r },
			}); err != nil {
				t.Fatalf("compact submit failed: %v", err)
			}
			pmc.TickLater(0)
			if err := engine.Run(); err != nil {
				t.Fatalf("compact run failed: %v", err)
			}
			if compactRes.Err != nil {
				t.Fatalf("compact failed: %v", compactRes.Err)
			}

			// Flip one bit in real mem.Storage before unpack.
			b := readStorageBytes(t, dram, poolPA+tc.corruptAt, 1)
			b[0] ^= 0x01
			writeStorageBytes(t, dram, poolPA+tc.corruptAt, b)

			var unpackRes LocalUnpackResult
			if err := pmc.SubmitLocalJob(LocalUnpackJobRequest{
				SrcPAddr:         poolPA,
				DstPAddr:         dstPA,
				CompressedBytes:  compactRes.CompressedBytes,
				IsRaw:            tc.raw,
				ExpectedChecksum: compactRes.Checksum,
				Priority:         LocalUnpackPriorityDemand,
				OnComplete:       func(r LocalUnpackResult) { unpackRes = r },
			}); err != nil {
				t.Fatalf("unpack submit failed: %v", err)
			}
			pmc.TickLater(engine.CurrentTime())
			if err := engine.Run(); err != nil {
				t.Fatalf("unpack run failed: %v", err)
			}
			if unpackRes.Err == nil {
				t.Fatalf("expected error on corrupted byte, got nil")
			}
			if pmc.TotalLocalUnpackErrors != 1 {
				t.Fatalf("expected TotalLocalUnpackErrors=1, got %d", pmc.TotalLocalUnpackErrors)
			}
			if tc.wantCRC && pmc.TotalLocalUnpackCRCErrors != 1 {
				t.Fatalf("expected TotalLocalUnpackCRCErrors=1, got %d", pmc.TotalLocalUnpackCRCErrors)
			}
			// Corrupt unpack must NEVER write corrupt data to destination frame.
			if !bytes.Equal(readStorageBytes(t, dram, dstPA, LocalPageBytes), sentinel) {
				t.Fatalf("corrupted unpack modified destination active frame!")
			}
		})
	}
}

func TestPMCLocalUnpackTwoPriorityQueueAndPreemption(t *testing.T) {
	engine, dram, pmc := newLocalHBMFixture(t, "PriorityQueue")

	// Prepare real compacted pages in mem.Storage for jobs that execute.
	orig := makeCompressibleTestPage(0x4200)
	packed, _, compBytes, crc, _ := EncodeLocalExtentBlock(orig, "adaptive")
	poolSlots := make([]uint64, 8)
	for i := range poolSlots {
		poolSlots[i] = uint64(0x30000 + i*4096)
		writeStorageBytes(t, dram, poolSlots[i], packed)
	}

	var order []string
	var preempted []string
	makeCB := func(label string) func(LocalUnpackResult) {
		return func(r LocalUnpackResult) {
			if r.Preempted {
				if !errors.Is(r.Err, ErrLocalUnpackPreempted) {
					t.Errorf("expected ErrLocalUnpackPreempted for %s, got %v", label, r.Err)
				}
				preempted = append(preempted, label)
				return
			}
			if r.Err != nil {
				t.Errorf("job %s failed unexpectedly: %v", label, r.Err)
				return
			}
			order = append(order, label)
		}
	}

	// 1. Enforce <= 2 speculative cap.
	if err := pmc.SubmitLocalJob(LocalUnpackJobRequest{SrcPAddr: poolSlots[0], DstPAddr: 0x80000, CompressedBytes: compBytes, ExpectedChecksum: crc, Priority: LocalUnpackPrioritySpeculative, OnComplete: makeCB("spec-1")}); err != nil {
		t.Fatalf("spec-1 failed: %v", err)
	}
	if err := pmc.SubmitLocalJob(LocalUnpackJobRequest{SrcPAddr: poolSlots[1], DstPAddr: 0x81000, CompressedBytes: compBytes, ExpectedChecksum: crc, Priority: LocalUnpackPrioritySpeculative, OnComplete: makeCB("spec-2")}); err != nil {
		t.Fatalf("spec-2 failed: %v", err)
	}
	if err := pmc.SubmitLocalJob(LocalUnpackJobRequest{SrcPAddr: poolSlots[2], DstPAddr: 0x82000, CompressedBytes: compBytes, ExpectedChecksum: crc, Priority: LocalUnpackPrioritySpeculative, OnComplete: makeCB("spec-3")}); !errors.Is(err, ErrLocalUnpackSpeculativeCap) {
		t.Fatalf("expected ErrLocalUnpackSpeculativeCap for 3rd speculative job, got %v", err)
	}
	if pmc.SpeculativeLocalUnpacksInFlight() != 2 {
		t.Fatalf("expected 2 speculative in flight, got %d", pmc.SpeculativeLocalUnpacksInFlight())
	}

	// 2. Fill remaining 2 entries of the 4-entry queue with Demand jobs (must sit ahead of spec-1, spec-2!).
	if err := pmc.SubmitLocalJob(LocalUnpackJobRequest{SrcPAddr: poolSlots[3], DstPAddr: 0x83000, CompressedBytes: compBytes, ExpectedChecksum: crc, Priority: LocalUnpackPriorityDemand, OnComplete: makeCB("dem-1")}); err != nil {
		t.Fatalf("dem-1 failed: %v", err)
	}
	if err := pmc.SubmitLocalJob(LocalUnpackJobRequest{SrcPAddr: poolSlots[4], DstPAddr: 0x84000, CompressedBytes: compBytes, ExpectedChecksum: crc, Priority: LocalUnpackPriorityDemand, OnComplete: makeCB("dem-2")}); err != nil {
		t.Fatalf("dem-2 failed: %v", err)
	}
	if pmc.LocalUnpackQueueLen() != LocalUnpackQueueCapacity {
		t.Fatalf("expected queue len %d, got %d", LocalUnpackQueueCapacity, pmc.LocalUnpackQueueLen())
	}

	// 3. A 3rd Demand job on a full queue preempts the newest queued Speculative job (spec-2).
	if err := pmc.SubmitLocalJob(LocalUnpackJobRequest{SrcPAddr: poolSlots[5], DstPAddr: 0x85000, CompressedBytes: compBytes, ExpectedChecksum: crc, Priority: LocalUnpackPriorityDemand, OnComplete: makeCB("dem-3")}); err != nil {
		t.Fatalf("dem-3 should preempt spec-2, got err: %v", err)
	}
	if pmc.TotalLocalUnpackPreemptions != 1 || len(preempted) != 1 || preempted[0] != "spec-2" {
		t.Fatalf("expected spec-2 preempted once, got count=%d list=%v", pmc.TotalLocalUnpackPreemptions, preempted)
	}

	// 4. A 4th Demand job preempts spec-1.
	if err := pmc.SubmitLocalJob(LocalUnpackJobRequest{SrcPAddr: poolSlots[6], DstPAddr: 0x86000, CompressedBytes: compBytes, ExpectedChecksum: crc, Priority: LocalUnpackPriorityDemand, OnComplete: makeCB("dem-4")}); err != nil {
		t.Fatalf("dem-4 should preempt spec-1, got err: %v", err)
	}
	if pmc.TotalLocalUnpackPreemptions != 2 || preempted[1] != "spec-1" {
		t.Fatalf("expected spec-1 preempted, got count=%d list=%v", pmc.TotalLocalUnpackPreemptions, preempted)
	}

	// 5. With all 4 slots filled by Demand, a 5th Demand returns ErrLocalUnpackQueueFull.
	if err := pmc.SubmitLocalJob(LocalUnpackJobRequest{SrcPAddr: poolSlots[7], DstPAddr: 0x87000, CompressedBytes: compBytes, ExpectedChecksum: crc, Priority: LocalUnpackPriorityDemand, OnComplete: makeCB("dem-5")}); !errors.Is(err, ErrLocalUnpackQueueFull) {
		t.Fatalf("expected ErrLocalUnpackQueueFull, got %v", err)
	}

	// Run queue to completion: verify deterministic FIFO completion of dem-1..dem-4.
	pmc.TickLater(0)
	if err := engine.Run(); err != nil {
		t.Fatalf("engine run failed: %v", err)
	}
	wantOrder := []string{"dem-1", "dem-2", "dem-3", "dem-4"}
	if len(order) != len(wantOrder) {
		t.Fatalf("expected %v, got %v", wantOrder, order)
	}
	for i := range wantOrder {
		if order[i] != wantOrder[i] {
			t.Fatalf("order[%d]: expected %s, got %s (full=%v)", i, wantOrder[i], order[i], order)
		}
	}

	// Also verify Demand precedes Speculative when both remain queued together.
	order = nil
	if err := pmc.SubmitLocalJob(LocalUnpackJobRequest{SrcPAddr: poolSlots[0], DstPAddr: 0x88000, CompressedBytes: compBytes, ExpectedChecksum: crc, Priority: LocalUnpackPrioritySpeculative, OnComplete: makeCB("spec-a")}); err != nil {
		t.Fatalf("spec-a failed: %v", err)
	}
	if err := pmc.SubmitLocalJob(LocalUnpackJobRequest{SrcPAddr: poolSlots[1], DstPAddr: 0x89000, CompressedBytes: compBytes, ExpectedChecksum: crc, Priority: LocalUnpackPriorityDemand, OnComplete: makeCB("dem-a")}); err != nil {
		t.Fatalf("dem-a failed: %v", err)
	}
	if pmc.localUnpackQueue[0].priority != LocalUnpackPriorityDemand {
		t.Fatalf("expected Demand job placed ahead of queued Speculative job")
	}
	pmc.TickLater(engine.CurrentTime())
	if err := engine.Run(); err != nil {
		t.Fatalf("engine run 2 failed: %v", err)
	}
	if len(order) != 2 || order[0] != "dem-a" || order[1] != "spec-a" {
		t.Fatalf("expected [dem-a spec-a], got %v", order)
	}
}

func TestPMCLocalUnpackConcurrentWithRemotePull(t *testing.T) {
	engine := sim.NewSerialEngine()

	srcDRAM := idealmemcontroller.MakeBuilder().WithNewStorage(16 * mem.MB).WithEngine(engine).WithFreq(1 * sim.GHz).WithLatency(8).Build("SrcHBM")
	dstDRAM := idealmemcontroller.MakeBuilder().WithNewStorage(16 * mem.MB).WithEngine(engine).WithFreq(1 * sim.GHz).WithLatency(8).Build("DstHBM")
	srcFinder := &mem.SingleLowModuleFinder{LowModule: srcDRAM.GetPortByName("Top")}
	dstFinder := &mem.SingleLowModuleFinder{LowModule: dstDRAM.GetPortByName("Top")}

	srcPMC := NewPageMigrationController("SrcPMC", engine, srcFinder, nil)
	dstPMC := NewPageMigrationController("DstPMC", engine, dstFinder, nil)
	for _, p := range []*PageMigrationController{srcPMC, dstPMC} {
		p.SetTransferBlockBytes(4096)
		p.CompressionEnabled = true
		p.CompressionCodec = "adaptive"
		p.CompressionLatency = 15e-9
		p.DecompressionLatency = 15e-9
		p.CompressionThroughputGBps = 32.0
		p.DecompressionThroughputGBps = 32.0
	}

	srcMemConn := sim.NewDirectConnection("SrcMemConn", engine, 1*sim.GHz)
	srcMemConn.PlugIn(srcPMC.GetPortByName("LocalMem"), 16)
	srcMemConn.PlugIn(srcDRAM.GetPortByName("Top"), 16)

	dstMemConn := sim.NewDirectConnection("DstMemConn", engine, 1*sim.GHz)
	dstMemConn.PlugIn(dstPMC.GetPortByName("LocalMem"), 16)
	dstMemConn.PlugIn(dstDRAM.GetPortByName("Top"), 16)

	ctrlDrain := newDummyDrainReceiver("CtrlDrain", engine, 1*sim.GHz)
	ctrlConn := sim.NewDirectConnection("CtrlConn", engine, 1*sim.GHz)
	ctrlConn.PlugIn(dstPMC.GetPortByName("Control"), 8)
	ctrlConn.PlugIn(ctrlDrain.port, 8)

	pcieConn := pcie.NewConnector().
		WithEngine(engine).
		WithVersion(3, 16).
		WithSwitchLatency(0).
		WithRateLimitedLinks(4)
	pcieConn.CreateNetwork("PCIe")
	root := pcieConn.AddRootComplex([]sim.Port{srcPMC.GetPortByName("Remote")})
	sw := pcieConn.AddSwitch(root)
	pcieConn.PlugInDevice(sw, []sim.Port{dstPMC.GetPortByName("Remote")})
	pcieConn.EstablishRoute()

	remotePage := makeCompressibleTestPage(0x111100)
	localPage := makeCompressibleTestPage(0x222200)
	writeStorageBytes(t, srcDRAM, 0x10000, remotePage)
	writeStorageBytes(t, srcDRAM, 0x20000, localPage)

	// Start remote migration pull from srcPMC AND local compact on srcPMC simultaneously.
	migReq := PageMigrationReqToPMCBuilder{}.
		WithSendTime(0).
		WithSrc(ctrlDrain.port).
		WithDst(dstPMC.GetPortByName("Control")).
		WithReadFrom(0x10000).
		WithWriteTo(0x10000).
		WithPageSize(LocalPageBytes).
		WithPMCPortOfRemoteGPU(srcPMC.GetPortByName("Remote")).
		Build()
	if err := ctrlDrain.port.Send(migReq); err != nil {
		t.Fatalf("send migReq failed: %v", err)
	}

	var localRes LocalUnpackResult
	var localDoneAt sim.VTimeInSec
	if err := srcPMC.SubmitLocalJob(LocalUnpackJobRequest{
		SrcPAddr:  0x20000,
		DstPAddr:  0x60000,
		IsCompact: true,
		Priority:  LocalUnpackPriorityDemand,
		OnComplete: func(r LocalUnpackResult) {
			localRes = r
			localDoneAt = engine.CurrentTime()
		},
	}); err != nil {
		t.Fatalf("srcPMC SubmitLocalJob failed: %v", err)
	}

	// Also inject a remote pull directly on srcPMC while local compaction starts.
	srcPMC.TickLater(0)
	dstPMC.TickLater(0)
	ctrlDrain.TickLater(0)
	if err := engine.Run(); err != nil {
		t.Fatalf("engine run failed: %v", err)
	}

	if localRes.Err != nil || srcPMC.TotalLocalCompactions != 1 {
		t.Fatalf("expected concurrent local compaction to succeed, got %+v", localRes)
	}
	if len(ctrlDrain.received) != 1 {
		t.Fatalf("expected 1 remote migration completion, got %d", len(ctrlDrain.received))
	}
	if !bytes.Equal(readStorageBytes(t, dstDRAM, 0x10000, LocalPageBytes), remotePage) {
		t.Fatalf("remote migrated page bytes mismatch")
	}
	unpacked, _, _, err := DecodeLocalExtentBlock(readStorageBytes(t, srcDRAM, 0x60000, LocalPageBytes), true, localRes.Checksum)
	if err != nil || !bytes.Equal(unpacked, localPage) {
		t.Fatalf("concurrent local compaction bytes invalid: err=%v", err)
	}
	t.Logf("PASS: concurrent local compact finished at %.1fns alongside remote migration completing at %.1fns",
		localDoneAt*1e9, dstPMC.DataTransferEndTime*1e9)
}

func TestPMCLocalHBMUnpackRealTimingAndZeroPCIe(t *testing.T) {
	engine, dram, pmc := newLocalHBMFixture(t, "RealTiming")

	// Pre-populate 4 authentic compacted pages in mem.Storage and 1 active page.
	origPages := make([][]byte, 4)
	compBytes := make([]int, 4)
	compCRCs := make([]uint32, 4)
	for i := 0; i < 4; i++ {
		origPages[i] = makeCompressibleTestPage(uint32(0x10000 + i*256))
		packed, _, cb, crc, isComp := EncodeLocalExtentBlock(origPages[i], "adaptive")
		if !isComp {
			t.Fatalf("expected test page %d to compress", i)
		}
		writeStorageBytes(t, dram, uint64(0x10000+i*4096), packed)
		compBytes[i] = cb
		compCRCs[i] = crc
	}
	compactOrig := makeCompressibleTestPage(0x555500)
	writeStorageBytes(t, dram, 0x20000, compactOrig)

	// Run 4 real local HBM unpacks + 1 local compaction (respecting 4-entry queue depth).
	for i := 0; i < 4; i++ {
		if err := pmc.SubmitLocalJob(LocalUnpackJobRequest{
			SrcPAddr:         uint64(0x10000 + i*4096),
			DstPAddr:         uint64(0x80000 + i*4096),
			CompressedBytes:  compBytes[i],
			ExpectedChecksum: compCRCs[i],
			IsCompact:        false,
			Priority:         LocalUnpackPriorityDemand,
		}); err != nil {
			t.Fatalf("submit unpack %d failed: %v", i, err)
		}
	}
	pmc.TickLater(0)
	if err := engine.Run(); err != nil {
		t.Fatalf("unpack run failed: %v", err)
	}
	if err := pmc.SubmitLocalJob(LocalUnpackJobRequest{
		SrcPAddr:  0x20000,
		DstPAddr:  0x90000,
		IsCompact: true,
		Priority:  LocalUnpackPriorityDemand,
	}); err != nil {
		t.Fatalf("submit compact failed: %v", err)
	}
	pmc.TickLater(engine.CurrentTime())
	if err := engine.Run(); err != nil {
		t.Fatalf("compact run failed: %v", err)
	}

	if pmc.LocalUnpackPending() {
		t.Fatalf("expected all local unpack/compact jobs to complete")
	}
	if pmc.TotalLocalUnpacks != 4 || pmc.TotalLocalCompactions != 1 {
		t.Fatalf("expected 4 unpacks + 1 compact, got %d + %d", pmc.TotalLocalUnpacks, pmc.TotalLocalCompactions)
	}
	if pmc.TotalLocalUnpackErrors != 0 {
		t.Fatalf("expected 0 errors, got %d", pmc.TotalLocalUnpackErrors)
	}
	// Verify every unpacked frame in real mem.Storage is bit-exact.
	for i := 0; i < 4; i++ {
		got := readStorageBytes(t, dram, uint64(0x80000+i*4096), LocalPageBytes)
		if !bytes.Equal(got, origPages[i]) {
			t.Fatalf("unpacked page %d mismatch", i)
		}
	}
	// Zero PCIe wire traffic!
	if pmc.TotalWireTrafficBytes != 0 || pmc.TotalWireFlitsSent != 0 {
		t.Fatalf("local HBM unpack must emit 0 PCIe bytes, got %d B / %d flits",
			pmc.TotalWireTrafficBytes, pmc.TotalWireFlitsSent)
	}
	// Real elapsed time must reflect finite 32 GB/s SDMA decompressor (>= 4 * 128ns = 512ns).
	elapsedNS := float64(engine.CurrentTime()) * 1e9
	if elapsedNS < 512.0 {
		t.Fatalf("expected >= 512 ns for 4 local unpacks at 32 GB/s, got %.1f ns", elapsedNS)
	}
}
