package pagemigrationcontroller

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"github.com/sarchlab/akita/v3/mem/idealmemcontroller"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/noc/networking/pcie"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/compression"
)

func TestPMCCompressionPipeline(t *testing.T) {
	engine := sim.NewSerialEngine()
	finder := new(mem.SingleLowModuleFinder)

	pmc := NewPageMigrationController("PMC", engine, finder, nil)
	pmc.CompressionEnabled = true
	pmc.CompressionCodec = "adaptive"

	remotePort := sim.NewLimitNumMsgPort(nil, 1, "RemotePort")
	pmc.requestingPMCtrlPort = remotePort

	// 1. Test compressible data (arithmetic progression)
	originalData := make([]byte, 64)
	for i := 0; i < 16; i++ {
		binary.LittleEndian.PutUint32(originalData[i*4:], uint32(100+i))
	}

	rspFromMem := mem.DataReadyRspBuilder{}.
		WithSendTime(10).
		WithSrc(nil).
		WithDst(pmc.localMemPort).
		WithRspTo("req-001").
		WithData(originalData).
		Build()

	pmc.dataReadyRspFromMemCtrl = append(pmc.dataReadyRspFromMemCtrl, rspFromMem)
	pmc.processDataReadyRspFromMemCtrl(11)

	if len(pmc.toRspToAnotherPMC) != 1 {
		t.Fatalf("expected 1 response packet, got %d", len(pmc.toRspToAnotherPMC))
	}

	sentRsp := pmc.toRspToAnotherPMC[0]
	if !sentRsp.Compressed {
		t.Fatalf("expected sent response to be marked Compressed")
	}
	if sentRsp.Codec != "bdi" {
		t.Fatalf("expected bdi codec, got %s", sentRsp.Codec)
	}
	if len(sentRsp.Data) >= 64 {
		t.Fatalf("expected compressed size < 64, got %d", len(sentRsp.Data))
	}
	if sentRsp.Checksum != compression.CRC32(originalData) {
		t.Fatalf("checksum mismatch: expected %x got %x", compression.CRC32(originalData), sentRsp.Checksum)
	}
	expectedTrafficBytes := len(sentRsp.Data) + 16 + 4
	if sentRsp.TrafficBytes != expectedTrafficBytes {
		t.Fatalf("expected TrafficBytes %d, got %d", expectedTrafficBytes, sentRsp.TrafficBytes)
	}
	expectedSendTime := sim.VTimeInSec(11) + pmc.CompressionLatency
	if sentRsp.SendTime != expectedSendTime {
		t.Fatalf("expected sent response SendTime %v, got %v", expectedSendTime, sentRsp.SendTime)
	}

	// Verify stats
	if pmc.TotalCompressedChunks != 1 {
		t.Fatalf("expected 1 TotalCompressedChunks, got %d", pmc.TotalCompressedChunks)
	}
	if pmc.TotalCompressedBytes != uint64(len(sentRsp.Data)) {
		t.Fatalf("expected %d TotalCompressedBytes, got %d", len(sentRsp.Data), pmc.TotalCompressedBytes)
	}

	// 2. Test receiving side (decompression)
	destPMC := NewPageMigrationController("DestPMC", engine, finder, nil)
	destPMC.CompressionEnabled = true
	destPMC.reqIDToWriteAddressMap["req-001"] = 0x8000

	destPMC.receivedDataFromAnothePMC = append(destPMC.receivedDataFromAnothePMC, sentRsp)
	destPMC.processDataPullRsp(12)

	if len(destPMC.writeReqLocalMemPort) != 1 {
		t.Fatalf("expected 1 write req, got %d", len(destPMC.writeReqLocalMemPort))
	}

	writeReq := destPMC.writeReqLocalMemPort[0]
	if writeReq.Address != 0x8000 {
		t.Fatalf("expected write address 0x8000, got 0x%x", writeReq.Address)
	}
	if len(writeReq.Data) != 64 {
		t.Fatalf("expected write size 64 bytes, got %d", len(writeReq.Data))
	}
	if !bytes.Equal(writeReq.Data, originalData) {
		t.Fatalf("decompressed data mismatch with original")
	}
	expectedWriteSendTime := sim.VTimeInSec(12) + destPMC.DecompressionLatency
	if writeReq.SendTime != expectedWriteSendTime {
		t.Fatalf("expected writeReq SendTime %v, got %v", expectedWriteSendTime, writeReq.SendTime)
	}

	// 3. Test incompressible data fallback
	incompressible := []byte{
		0x9a, 0x12, 0xfa, 0x43, 0x76, 0x11, 0x98, 0x44,
		0x82, 0x34, 0x56, 0x78, 0x90, 0xab, 0xcd, 0xef,
		0xfe, 0xdc, 0xba, 0x09, 0x87, 0x65, 0x43, 0x21,
		0x13, 0x57, 0x9b, 0xdf, 0x24, 0x68, 0xac, 0xe0,
		0x1f, 0x2e, 0x3d, 0x4c, 0x5b, 0x6a, 0x79, 0x88,
		0x97, 0xa6, 0xb5, 0xc4, 0xd3, 0xe2, 0xf1, 0x00,
		0x0f, 0x1e, 0x2d, 0x3c, 0x4b, 0x5a, 0x69, 0x78,
		0x87, 0x96, 0xa5, 0xb4, 0xc3, 0xd2, 0xe1, 0xf0,
	}

	pmc.toRspToAnotherPMC = nil
	rspIncomp := mem.DataReadyRspBuilder{}.
		WithSendTime(20).
		WithSrc(nil).
		WithDst(pmc.localMemPort).
		WithRspTo("req-002").
		WithData(incompressible).
		Build()

	pmc.dataReadyRspFromMemCtrl = append(pmc.dataReadyRspFromMemCtrl, rspIncomp)
	pmc.processDataReadyRspFromMemCtrl(21)

	if len(pmc.toRspToAnotherPMC) != 1 {
		t.Fatalf("expected 1 response packet, got %d", len(pmc.toRspToAnotherPMC))
	}
	rawRsp := pmc.toRspToAnotherPMC[0]
	if rawRsp.Compressed {
		t.Fatalf("expected uncompressed raw fallback")
	}
	if len(rawRsp.Data) != 64 || rawRsp.TrafficBytes != 80 {
		t.Fatalf("expected 64 data bytes and 80 traffic bytes, got %d and %d", len(rawRsp.Data), rawRsp.TrafficBytes)
	}
	if rawRsp.SendTime != 21 {
		t.Fatalf("expected uncompressed raw response SendTime 21, got %v", rawRsp.SendTime)
	}

	// Decompressing raw response
	destPMC.writeReqLocalMemPort = nil
	destPMC.reqIDToWriteAddressMap["req-002"] = 0x9000
	destPMC.receivedDataFromAnothePMC = append(destPMC.receivedDataFromAnothePMC, rawRsp)
	destPMC.processDataPullRsp(22)

	if len(destPMC.writeReqLocalMemPort) != 1 {
		t.Fatalf("expected 1 write req for raw, got %d", len(destPMC.writeReqLocalMemPort))
	}
	writeRaw := destPMC.writeReqLocalMemPort[0]
	if !bytes.Equal(writeRaw.Data, incompressible) {
		t.Fatalf("raw data mismatch")
	}
	if writeRaw.SendTime != 22 {
		t.Fatalf("expected uncompressed raw writeReq SendTime 22, got %v", writeRaw.SendTime)
	}
}

func TestPMCDeferredCodecLatencyTiming(t *testing.T) {
	engine := sim.NewSerialEngine()
	finder := new(mem.SingleLowModuleFinder)

	pmc := NewPageMigrationController("SenderPMC", engine, finder, nil)
	pmc.CompressionEnabled = true
	pmc.CompressionLatency = 15e-9
	pmc.DecompressionLatency = 15e-9

	remotePort := sim.NewLimitNumMsgPort(nil, 4, "RemotePort")
	remoteDest := sim.NewLimitNumMsgPort(nil, 4, "RemoteDest")
	conn := sim.NewDirectConnection("TestConn", engine, sim.GHz)
	conn.PlugIn(remotePort, 4)
	conn.PlugIn(remoteDest, 4)
	pmc.remotePort = remotePort

	// Add compressed response with SendTime = 15ns
	compressedRsp := DataPullRspBuilder{}.
		WithSendTime(15e-9).
		WithSrc(remotePort).
		WithDst(remoteDest).
		WithData([]byte{1, 2, 3}).
		WithCompressed(true).
		Build()
	pmc.toRspToAnotherPMC = append(pmc.toRspToAnotherPMC, compressedRsp)

	// Attempt to send at cycle now = 5ns (< 15ns)
	madeProgress := pmc.sendDataReadyRspToRequestingPMC(5e-9)
	if madeProgress {
		t.Fatalf("expected no progress before CompressionLatency completes")
	}
	if len(pmc.toRspToAnotherPMC) != 1 {
		t.Fatalf("expected packet to remain in send queue")
	}

	// Advance to cycle now = 15ns (>= 15ns)
	madeProgress = pmc.sendDataReadyRspToRequestingPMC(15e-9)
	if !madeProgress {
		t.Fatalf("expected progress when CompressionLatency completes")
	}
	if len(pmc.toRspToAnotherPMC) != 0 {
		t.Fatalf("expected packet to be sent")
	}

	// Test receiver side decompression latency
	destPMC := NewPageMigrationController("ReceiverPMC", engine, finder, nil)
	destPMC.DecompressionLatency = 15e-9
	localMemPort := sim.NewLimitNumMsgPort(nil, 4, "LocalMemPort")
	memDest := sim.NewLimitNumMsgPort(nil, 4, "MemDest")
	memConn := sim.NewDirectConnection("MemConn", engine, sim.GHz)
	memConn.PlugIn(localMemPort, 4)
	memConn.PlugIn(memDest, 4)
	destPMC.localMemPort = localMemPort

	writeReq := mem.WriteReqBuilder{}.
		WithSendTime(25e-9).
		WithSrc(localMemPort).
		WithDst(memDest).
		WithData([]byte{1, 2, 3, 4}).
		WithAddress(0x1000).
		Build()
	destPMC.writeReqLocalMemPort = append(destPMC.writeReqLocalMemPort, writeReq)

	// Attempt to send write at now = 20ns (< 25ns)
	madeProgress = destPMC.sendWriteReqLocalMemPort(20e-9)
	if madeProgress {
		t.Fatalf("expected no progress before DecompressionLatency completes")
	}
	if len(destPMC.writeReqLocalMemPort) != 1 {
		t.Fatalf("expected writeReq to remain in queue")
	}

	// Advance to now = 25ns
	madeProgress = destPMC.sendWriteReqLocalMemPort(25e-9)
	if !madeProgress {
		t.Fatalf("expected writeReq to be sent when DecompressionLatency completes")
	}
	if len(destPMC.writeReqLocalMemPort) != 0 {
		t.Fatalf("expected writeReq to be cleared after sending")
	}
}

func TestPMCCongestionGateSlidingWindowDecay(t *testing.T) {
	engine := sim.NewSerialEngine()
	finder := new(mem.SingleLowModuleFinder)
	pmc := NewPageMigrationController("CongestionPMC", engine, finder, nil)
	pmc.SetTransferBlockBytes(4096)
	pmc.CongestionWindowNS = 100000 // 100 us
	pmc.CongestionMinPages = 4

	// Historical remote port stalls must not permanently latch the gate open.
	pmc.TotalRemotePortStalls = 100
	if pmc.isCongested(1e-6) {
		t.Fatalf("expected congestion gate closed without in-window page burst")
	}

	// Four page arrivals within the 100 us window open the gate.
	for i := 0; i < 4; i++ {
		pmc.recordMigrationTime(sim.VTimeInSec(float64(i) * 1e-6))
	}
	if !pmc.isCongested(10e-6) {
		t.Fatalf("expected congestion gate open after reaching minPages in window")
	}

	// Once traffic stops beyond CongestionWindowNS, timestamps prune and gate closes.
	if pmc.isCongested(110e-6) {
		t.Fatalf("expected congestion gate to close after sliding window decay")
	}
	if len(pmc.recentMigrationTimes) != 0 {
		t.Fatalf("expected stale timestamps pruned, got %d", len(pmc.recentMigrationTimes))
	}

	// recordMigrationTime must also prune stale timestamps.
	pmc.recordMigrationTime(200e-6)
	pmc.recordMigrationTime(400e-6)
	if len(pmc.recentMigrationTimes) != 1 {
		t.Fatalf("expected recordMigrationTime to prune stale entry, got %d", len(pmc.recentMigrationTimes))
	}
}

type burstHarness struct {
	engine    sim.Engine
	srcDRAM   *idealmemcontroller.Comp
	dstDRAM   *idealmemcontroller.Comp
	srcPMC    *PageMigrationController
	dstPMC    *PageMigrationController
	ctrlDrain *dummyDrainReceiver
}

func newBurstHarness(cyclesPerFlit int, compressed bool) *burstHarness {
	engine := sim.NewSerialEngine()
	srcDRAM := idealmemcontroller.MakeBuilder().WithNewStorage(16 * mem.MB).WithEngine(engine).WithFreq(1 * sim.GHz).WithLatency(8).Build("BurstSrcHBM")
	dstDRAM := idealmemcontroller.MakeBuilder().WithNewStorage(16 * mem.MB).WithEngine(engine).WithFreq(1 * sim.GHz).WithLatency(8).Build("BurstDstHBM")
	srcFinder := &mem.SingleLowModuleFinder{LowModule: srcDRAM.GetPortByName("Top")}
	dstFinder := &mem.SingleLowModuleFinder{LowModule: dstDRAM.GetPortByName("Top")}

	srcPMC := NewPageMigrationController("BurstSrcPMC", engine, srcFinder, nil)
	dstPMC := NewPageMigrationController("BurstDstPMC", engine, dstFinder, nil)
	for _, p := range []*PageMigrationController{srcPMC, dstPMC} {
		p.SetTransferBlockBytes(4096)
		p.CompressionEnabled = compressed
		p.CompressionCodec = "adaptive"
		p.CompressionLatency = 15e-9
		p.DecompressionLatency = 15e-9
		p.CompressionThroughputGBps = 32.0
		p.DecompressionThroughputGBps = 32.0
	}

	srcMemConn := sim.NewDirectConnection("BurstSrcMemConn", engine, 1*sim.GHz)
	srcMemConn.PlugIn(srcPMC.GetPortByName("LocalMem"), 16)
	srcMemConn.PlugIn(srcDRAM.GetPortByName("Top"), 16)

	dstMemConn := sim.NewDirectConnection("BurstDstMemConn", engine, 1*sim.GHz)
	dstMemConn.PlugIn(dstPMC.GetPortByName("LocalMem"), 16)
	dstMemConn.PlugIn(dstDRAM.GetPortByName("Top"), 16)

	ctrlDrain := newDummyDrainReceiver("BurstCtrlDrain", engine, 1*sim.GHz)
	ctrlConn := sim.NewDirectConnection("BurstCtrlConn", engine, 1*sim.GHz)
	ctrlConn.PlugIn(dstPMC.GetPortByName("Control"), 8)
	ctrlConn.PlugIn(ctrlDrain.port, 8)

	pcieConn := pcie.NewConnector().
		WithEngine(engine).
		WithVersion(3, 16).
		WithSwitchLatency(0).
		WithRateLimitedLinks(cyclesPerFlit)
	pcieConn.CreateNetwork("BurstPCIe")
	root := pcieConn.AddRootComplex([]sim.Port{srcPMC.GetPortByName("Remote")})
	sw := pcieConn.AddSwitch(root)
	pcieConn.PlugInDevice(sw, []sim.Port{dstPMC.GetPortByName("Remote")})
	pcieConn.EstablishRoute()

	return &burstHarness{
		engine:    engine,
		srcDRAM:   srcDRAM,
		dstDRAM:   dstDRAM,
		srcPMC:    srcPMC,
		dstPMC:    dstPMC,
		ctrlDrain: ctrlDrain,
	}
}

func (h *burstHarness) runMigration(t *testing.T, req *PageMigrationReqToPMC) sim.VTimeInSec {
	t.Helper()
	if err := h.ctrlDrain.port.Send(req); err != nil {
		t.Fatalf("failed to send migration request: %v", err)
	}
	h.srcPMC.TickLater(0)
	h.dstPMC.TickLater(0)
	h.ctrlDrain.TickLater(0)
	if err := h.engine.Run(); err != nil {
		t.Fatalf("engine run failed: %v", err)
	}
	if len(h.ctrlDrain.received) != 1 {
		t.Fatalf("expected 1 completion rsp, got %d", len(h.ctrlDrain.received))
	}
	rsp := h.ctrlDrain.received[0].(*PageMigrationRspFromPMC)
	if rsp.Failure != "" {
		t.Fatalf("migration failed unexpectedly: %s", rsp.Failure)
	}
	return h.engine.CurrentTime()
}

func TestPMCMultiPageFragmentBurstAndWireBudget(t *testing.T) {
	t.Run("contiguous_4page_uncompressed_within_Wmax", func(t *testing.T) {
		h := newBurstHarness(4, false)
		pages := make([][]byte, 4)
		for i := range pages {
			pages[i] = makeIncompressibleTestPage(byte(10 + i))
			writeStorageBytes(t, h.srcDRAM, uint64(0x10000+i*4096), pages[i])
		}
		req := PageMigrationReqToPMCBuilder{}.
			WithSrc(h.ctrlDrain.port).
			WithDst(h.dstPMC.GetPortByName("Control")).
			WithReadFrom(0x10000).
			WithWriteTo(0x40000).
			WithPageSize(4 * LocalPageBytes).
			WithPageCount(4).
			WithPMCPortOfRemoteGPU(h.srcPMC.GetPortByName("Remote")).
			Build()
		h.runMigration(t, req)

		for i := range pages {
			got := readStorageBytes(t, h.dstDRAM, uint64(0x40000+i*4096), LocalPageBytes)
			if !bytes.Equal(got, pages[i]) {
				t.Fatalf("page %d bytes mismatch", i)
			}
		}
		if h.dstPMC.PeakInFlightWireBytes > DefaultMigrationWireBudgetBytes {
			t.Fatalf("PeakInFlightWireBytes %d exceeded W_max %d", h.dstPMC.PeakInFlightWireBytes, DefaultMigrationWireBudgetBytes)
		}
		if h.dstPMC.TotalMultiPageMigrations != 1 || h.dstPMC.TotalPagesMigrated != 4 {
			t.Fatalf("expected 1 multi-page migration / 4 pages, got %d / %d",
				h.dstPMC.TotalMultiPageMigrations, h.dstPMC.TotalPagesMigrated)
		}
	})

	t.Run("scattered_8page_uncompressed_throttled_and_deterministic", func(t *testing.T) {
		runOnce := func() (sim.VTimeInSec, uint64, uint64, uint64) {
			h := newBurstHarness(4, false)
			srcAddrs := make([]uint64, 8)
			dstAddrs := make([]uint64, 8)
			pages := make([][]byte, 8)
			for i := 0; i < 8; i++ {
				srcAddrs[i] = uint64(0x10000 + i*0x3000)
				dstAddrs[i] = uint64(0x80000 + (7-i)*0x2000)
				pages[i] = makeIncompressibleTestPage(byte(40 + i))
				writeStorageBytes(t, h.srcDRAM, srcAddrs[i], pages[i])
			}
			req := PageMigrationReqToPMCBuilder{}.
				WithSrc(h.ctrlDrain.port).
				WithDst(h.dstPMC.GetPortByName("Control")).
				WithReadFrom(srcAddrs[0]).
				WithWriteTo(dstAddrs[0]).
				WithPageSize(8 * LocalPageBytes).
				WithPageCount(8).
				WithSourcePAddrs(srcAddrs).
				WithDestPAddrs(dstAddrs).
				WithPMCPortOfRemoteGPU(h.srcPMC.GetPortByName("Remote")).
				Build()
			doneAt := h.runMigration(t, req)
			for i := 0; i < 8; i++ {
				if !bytes.Equal(readStorageBytes(t, h.dstDRAM, dstAddrs[i], LocalPageBytes), pages[i]) {
					t.Fatalf("scattered page %d mismatch", i)
				}
			}
			return doneAt, h.dstPMC.PeakInFlightWireBytes, h.dstPMC.TotalWireBudgetThrottles, h.srcPMC.TotalWireTrafficBytes
		}

		t1, p1, th1, w1 := runOnce()
		t2, p2, th2, w2 := runOnce()
		if p1 > DefaultMigrationWireBudgetBytes {
			t.Fatalf("PeakInFlightWireBytes %d exceeded W_max %d", p1, DefaultMigrationWireBudgetBytes)
		}
		if th1 == 0 {
			t.Fatalf("expected W_max=16 KiB wire budget to throttle 32 KiB uncompressed burst")
		}
		if t1 != t2 || p1 != p2 || th1 != th2 || w1 != w2 {
			t.Fatalf("non-deterministic multi-page burst: run1=(%v,%d,%d,%d) run2=(%v,%d,%d,%d)",
				t1, p1, th1, w1, t2, p2, th2, w2)
		}
	})

	t.Run("16page_compressed_fragment_burst", func(t *testing.T) {
		h := newBurstHarness(4, true)
		srcAddrs := make([]uint64, 16)
		dstAddrs := make([]uint64, 16)
		pages := make([][]byte, 16)
		for i := 0; i < 16; i++ {
			srcAddrs[i] = uint64(0x10000 + i*0x2000)
			dstAddrs[i] = uint64(0x90000 + i*0x2000)
			pages[i] = makeCompressibleTestPage(uint32(0x7000 + i*16))
			writeStorageBytes(t, h.srcDRAM, srcAddrs[i], pages[i])
		}
		req := PageMigrationReqToPMCBuilder{}.
			WithSrc(h.ctrlDrain.port).
			WithDst(h.dstPMC.GetPortByName("Control")).
			WithReadFrom(srcAddrs[0]).
			WithWriteTo(dstAddrs[0]).
			WithPageSize(16 * LocalPageBytes).
			WithPageCount(16).
			WithSourcePAddrs(srcAddrs).
			WithDestPAddrs(dstAddrs).
			WithPMCPortOfRemoteGPU(h.srcPMC.GetPortByName("Remote")).
			Build()
		h.runMigration(t, req)
		for i := 0; i < 16; i++ {
			if !bytes.Equal(readStorageBytes(t, h.dstDRAM, dstAddrs[i], LocalPageBytes), pages[i]) {
				t.Fatalf("compressed burst page %d mismatch", i)
			}
		}
		if h.dstPMC.PeakInFlightWireBytes > DefaultMigrationWireBudgetBytes {
			t.Fatalf("PeakInFlightWireBytes %d exceeded W_max %d", h.dstPMC.PeakInFlightWireBytes, DefaultMigrationWireBudgetBytes)
		}
		if h.srcPMC.TotalWireTrafficBytes >= 16*LocalPageBytes {
			t.Fatalf("expected compressed 16-page wire traffic < 64 KiB, got %d B", h.srcPMC.TotalWireTrafficBytes)
		}
		if h.dstPMC.TotalMultiPageMigrations != 1 || h.dstPMC.TotalPagesMigrated != 16 {
			t.Fatalf("expected 1 multi-page migration / 16 pages, got %d / %d",
				h.dstPMC.TotalMultiPageMigrations, h.dstPMC.TotalPagesMigrated)
		}
	})

	t.Run("single_page_backwards_compat", func(t *testing.T) {
		for _, pageCount := range []int{0, 1} {
			h := newBurstHarness(4, false)
			orig := makeIncompressibleTestPage(byte(90 + pageCount))
			writeStorageBytes(t, h.srcDRAM, 0x10000, orig)
			req := PageMigrationReqToPMCBuilder{}.
				WithSrc(h.ctrlDrain.port).
				WithDst(h.dstPMC.GetPortByName("Control")).
				WithReadFrom(0x10000).
				WithWriteTo(0x20000).
				WithPageSize(LocalPageBytes).
				WithPageCount(pageCount).
				WithPMCPortOfRemoteGPU(h.srcPMC.GetPortByName("Remote")).
				Build()
			h.runMigration(t, req)
			if !bytes.Equal(readStorageBytes(t, h.dstDRAM, 0x20000, LocalPageBytes), orig) {
				t.Fatalf("single-page compat mismatch for PageCount=%d", pageCount)
			}
			if h.dstPMC.TotalMultiPageMigrations != 0 || h.dstPMC.TotalPagesMigrated != 1 {
				t.Fatalf("unexpected counters for PageCount=%d: multi=%d pages=%d",
					pageCount, h.dstPMC.TotalMultiPageMigrations, h.dstPMC.TotalPagesMigrated)
			}
		}
	})
}

func TestPMCCausalLinkBWTelemetry(t *testing.T) {
	// Before any completed transfer, telemetry reports 0.0 (zero CLI link-flag oracle).
	engine := sim.NewSerialEngine()
	fresh := NewPageMigrationController("FreshPMC", engine, new(mem.SingleLowModuleFinder), nil)
	if got := fresh.ObservedEffectiveBWGBps(); got != 0.0 {
		t.Fatalf("expected 0.0 GB/s before any sample, got %.3f", got)
	}

	// Measure causal effective BW on two distinct PCIe link rates:
	//   fast: 4 cycles / 64 B flit (~16 GB/s)
	//   slow: 16 cycles / 64 B flit (~4 GB/s)
	measure := func(cyclesPerFlit int) (*PageMigrationController, float64) {
		h := newBurstHarness(cyclesPerFlit, false)
		for i := 0; i < 4; i++ {
			writeStorageBytes(t, h.srcDRAM, uint64(0x10000+i*4096), makeIncompressibleTestPage(byte(1+i)))
		}
		req := PageMigrationReqToPMCBuilder{}.
			WithSrc(h.ctrlDrain.port).
			WithDst(h.dstPMC.GetPortByName("Control")).
			WithReadFrom(0x10000).
			WithWriteTo(0x40000).
			WithPageSize(4 * LocalPageBytes).
			WithPageCount(4).
			WithPMCPortOfRemoteGPU(h.srcPMC.GetPortByName("Remote")).
			Build()
		h.runMigration(t, req)
		return h.dstPMC, h.dstPMC.ObservedEffectiveBWGBps()
	}

	fastPMC, fastBW := measure(4)
	slowPMC, slowBW := measure(16)
	t.Logf("Causal 48-FF BW telemetry: fast(4cyc/flit)=%.2f GB/s, slow(16cyc/flit)=%.2f GB/s", fastBW, slowBW)
	if fastBW <= 0 || slowBW <= 0 {
		t.Fatalf("expected positive observed BW, got fast=%.2f slow=%.2f", fastBW, slowBW)
	}
	if fastBW <= slowBW*2.0 {
		t.Fatalf("expected fast link BW (%.2f) > 2x slow link BW (%.2f)", fastBW, slowBW)
	}

	agg := fastPMC.AggregateLinkBWTelemetry()
	if agg.TotalFlits == 0 || agg.EWMAQ88 == 0 || agg.Samples == 0 {
		t.Fatalf("expected populated 48-FF telemetry registers, got %+v", agg)
	}
	snap := fastPMC.LinkBWTelemetrySnapshot()
	if len(snap) != 1 || fastPMC.ObservedLinkEffectiveBWGBps(snap[0].RemotePortName) != fastBW {
		t.Fatalf("unexpected per-link snapshot: %+v", snap)
	}

	// Verify stall injection causally lowers ObservedEffectiveBWGBps() and saturates uint16.
	stallPMC := NewPageMigrationController("StallPMC", engine, new(mem.SingleLowModuleFinder), nil)
	remotePort := sim.NewLimitNumMsgPort(nil, 1, "RemoteLink")
	stallPMC.recordLinkFlitsAndBW(remotePort.Name(), 4112, 65, 250e-9)
	bwNoStall := stallPMC.ObservedEffectiveBWGBps()
	stallPMC.recordLinkStall(remotePort.Name(), math.MaxUint16+500)
	if got := stallPMC.AggregateLinkBWTelemetry().WindowStalls; got != math.MaxUint16 {
		t.Fatalf("expected saturating 16-bit WindowStalls=%d, got %d", math.MaxUint16, got)
	}
	stallPMC.recordLinkFlitsAndBW(remotePort.Name(), 4112, 65, 1000e-9)
	bwWithStall := stallPMC.ObservedEffectiveBWGBps()
	if bwWithStall >= bwNoStall {
		t.Fatalf("expected stalled service time to lower EWMA BW: before=%.2f after=%.2f", bwNoStall, bwWithStall)
	}

	// ResetLinkBWWindow clears 16-bit window counters while preserving EWMA & totals.
	ewmaBefore := stallPMC.AggregateLinkBWTelemetry().EWMAQ88
	totalStallsBefore := stallPMC.AggregateLinkBWTelemetry().TotalStalls
	stallPMC.ResetLinkBWWindow()
	afterReset := stallPMC.AggregateLinkBWTelemetry()
	if afterReset.WindowFlits != 0 || afterReset.WindowStalls != 0 {
		t.Fatalf("expected reset window counters to be 0, got %+v", afterReset)
	}
	if afterReset.EWMAQ88 != ewmaBefore || afterReset.TotalStalls != totalStallsBefore {
		t.Fatalf("ResetLinkBWWindow must preserve EWMA and lifetime totals: %+v", afterReset)
	}

	// Suppress unused warning on slowPMC.
	if slowPMC.ObservedEffectiveBWGBps() != slowBW {
		t.Fatalf("inconsistent getter result")
	}
}

