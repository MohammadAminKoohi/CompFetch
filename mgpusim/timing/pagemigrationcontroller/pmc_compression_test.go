package pagemigrationcontroller

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/sarchlab/akita/v3/mem/mem"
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

