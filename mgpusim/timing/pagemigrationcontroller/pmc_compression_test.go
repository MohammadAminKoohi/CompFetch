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
	if sentRsp.TrafficBytes != len(sentRsp.Data)+12 {
		t.Fatalf("expected TrafficBytes %d, got %d", len(sentRsp.Data)+12, sentRsp.TrafficBytes)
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
	if len(rawRsp.Data) != 64 || rawRsp.TrafficBytes != 76 {
		t.Fatalf("expected 64 data bytes and 76 traffic bytes, got %d and %d", len(rawRsp.Data), rawRsp.TrafficBytes)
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
}
