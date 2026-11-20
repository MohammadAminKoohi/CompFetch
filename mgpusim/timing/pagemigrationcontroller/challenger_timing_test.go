package pagemigrationcontroller

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/noc/messaging"
	"github.com/sarchlab/akita/v3/noc/networking/pcie"
	"github.com/sarchlab/akita/v3/noc/networking/switching"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/compression"
)

// ============================================================================
// Empirical Test 1: Compression Latency Timing Scaling
// ============================================================================
func TestChallenger_PMCCompressionLatencyScaling(t *testing.T) {
	latencies := []sim.VTimeInSec{
		0,
		5 * sim.GHz.Period(),
		15 * sim.GHz.Period(),
		30 * sim.GHz.Period(),
		60 * sim.GHz.Period(),
		100 * sim.GHz.Period(),
	}

	for _, lat := range latencies {
		t.Run(fmt.Sprintf("CompressionLatency_%.0fns", lat*1e9), func(t *testing.T) {
			engine := sim.NewSerialEngine()
			finder := new(mem.SingleLowModuleFinder)

			pmc := NewPageMigrationController("SenderPMC", engine, finder, nil)
			pmc.CompressionEnabled = true
			pmc.CompressionLatency = lat

			remotePort := sim.NewLimitNumMsgPort(pmc, 4, "RemotePort")
			remoteDest := sim.NewLimitNumMsgPort(nil, 4, "RemoteDest")
			conn := sim.NewDirectConnection("TestConn", engine, sim.GHz)
			conn.PlugIn(remotePort, 4)
			conn.PlugIn(remoteDest, 4)
			pmc.remotePort = remotePort
			pmc.requestingPMCtrlPort = remoteDest

			// Create compressible 64-byte chunk
			compressibleData := make([]byte, 64)
			for i := range compressibleData {
				compressibleData[i] = byte(i % 4) // easily compressible
			}

			nowReady := sim.VTimeInSec(10e-9) // 10 ns
			dataReadyRsp := mem.DataReadyRspBuilder{}.
				WithSendTime(nowReady).
				WithData(compressibleData).
				Build()
			dataReadyRsp.RespondTo = "req-001"

			pmc.dataReadyRspFromMemCtrl = append(pmc.dataReadyRspFromMemCtrl, dataReadyRsp)
			pmc.pullReqCompressedMap["req-001"] = true

			// Process ready response from local memory controller
			pmc.processDataReadyRspFromMemCtrl(nowReady)

			if len(pmc.toRspToAnotherPMC) != 1 {
				t.Fatalf("expected 1 response queued in toRspToAnotherPMC, got %d", len(pmc.toRspToAnotherPMC))
			}

			rsp := pmc.toRspToAnotherPMC[0]
			if !rsp.Compressed {
				t.Fatalf("expected response to be marked compressed")
			}

			expectedSendTime := nowReady + lat
			if rsp.SendTime != expectedSendTime {
				t.Fatalf("expected rsp.SendTime to strictly scale to %v, got %v", expectedSendTime, rsp.SendTime)
			}

			// Step cycle-by-cycle before expectedSendTime: must NOT send
			step := sim.GHz.Period()
			for cur := nowReady; cur < expectedSendTime; cur += step {
				progress := pmc.sendDataReadyRspToRequestingPMC(cur)
				if progress {
					t.Fatalf("cycle %v: packet sent prematurely before CompressionLatency elapsed at %v", cur, expectedSendTime)
				}
				if len(pmc.toRspToAnotherPMC) != 1 {
					t.Fatalf("cycle %v: packet unexpectedly removed from send queue", cur)
				}
			}

			// At exactly expectedSendTime: must send successfully
			progress := pmc.sendDataReadyRspToRequestingPMC(expectedSendTime)
			if !progress {
				t.Fatalf("at completion cycle %v: expected sendDataReadyRspToRequestingPMC to succeed", expectedSendTime)
			}
			if len(pmc.toRspToAnotherPMC) != 0 {
				t.Fatalf("at completion cycle %v: expected packet to have departed send queue", expectedSendTime)
			}

			t.Logf("PASS: CompressionLatency %.0fns strictly deferred transmission to exactly %.0fns", lat*1e9, expectedSendTime*1e9)
		})
	}
}

// ============================================================================
// Empirical Test 2: Decompression Latency Timing Scaling
// ============================================================================
func TestChallenger_PMCDecompressionLatencyScaling(t *testing.T) {
	latencies := []sim.VTimeInSec{
		0,
		5 * sim.GHz.Period(),
		15 * sim.GHz.Period(),
		35 * sim.GHz.Period(),
		75 * sim.GHz.Period(),
		120 * sim.GHz.Period(),
	}

	for _, lat := range latencies {
		t.Run(fmt.Sprintf("DecompressionLatency_%.0fns", lat*1e9), func(t *testing.T) {
			engine := sim.NewSerialEngine()
			memCtrl := sim.NewLimitNumMsgPort(nil, 4, "MemCtrl")
			finder := new(mem.SingleLowModuleFinder)
			finder.LowModule = memCtrl

			destPMC := NewPageMigrationController("ReceiverPMC", engine, finder, nil)
			destPMC.DecompressionLatency = lat

			localMemPort := sim.NewLimitNumMsgPort(destPMC, 4, "LocalMemPort")
			memConn := sim.NewDirectConnection("MemConn", engine, sim.GHz)
			memConn.PlugIn(localMemPort, 4)
			memConn.PlugIn(memCtrl, 4)
			destPMC.localMemPort = localMemPort

			// Create compressed data
			originalData := make([]byte, 64)
			for i := range originalData {
				originalData[i] = byte(i % 4)
			}
			compData, codec, ok := compression.CompressDMAChunk(originalData, "adaptive")
			if !ok {
				t.Fatalf("compression failed")
			}

			nowRecv := sim.VTimeInSec(20e-9) // 20 ns
			rsp := DataPullRspBuilder{}.
				WithSendTime(nowRecv).
				WithCompressed(true).
				WithCodec(codec).
				WithOriginalSize(64).
				WithChecksum(compression.CRC32(originalData)).
				WithData(compData).
				Build()
			rsp.ID = "req-002"

			destPMC.reqIDToWriteAddressMap["req-002"] = 0x8000
			destPMC.receivedDataFromAnothePMC = append(destPMC.receivedDataFromAnothePMC, rsp)

			// Process received response
			destPMC.processDataPullRsp(nowRecv)

			if len(destPMC.writeReqLocalMemPort) != 1 {
				t.Fatalf("expected 1 write req queued, got %d", len(destPMC.writeReqLocalMemPort))
			}

			writeReq := destPMC.writeReqLocalMemPort[0]
			if !bytes.Equal(writeReq.Data, originalData) {
				t.Fatalf("decompressed data mismatch")
			}

			expectedWriteTime := nowRecv + lat
			if writeReq.SendTime != expectedWriteTime {
				t.Fatalf("expected writeReq.SendTime to strictly scale to %v, got %v", expectedWriteTime, writeReq.SendTime)
			}

			// Step cycle-by-cycle before expectedWriteTime
			step := sim.GHz.Period()
			for cur := nowRecv; cur < expectedWriteTime; cur += step {
				progress := destPMC.sendWriteReqLocalMemPort(cur)
				if progress {
					t.Fatalf("cycle %v: write issued prematurely before DecompressionLatency elapsed at %v", cur, expectedWriteTime)
				}
				if len(destPMC.writeReqLocalMemPort) != 1 {
					t.Fatalf("cycle %v: writeReq unexpectedly removed from queue", cur)
				}
			}

			// At exactly expectedWriteTime
			progress := destPMC.sendWriteReqLocalMemPort(expectedWriteTime)
			if !progress {
				t.Fatalf("at completion cycle %v: expected sendWriteReqLocalMemPort to succeed", expectedWriteTime)
			}
			if len(destPMC.writeReqLocalMemPort) != 0 {
				t.Fatalf("at completion cycle %v: expected writeReq to have departed queue", expectedWriteTime)
			}

			t.Logf("PASS: DecompressionLatency %.0fns strictly deferred DRAM write to exactly %.0fns", lat*1e9, expectedWriteTime*1e9)
		})
	}
}

// ============================================================================
// Empirical Test 3: Back-to-Back Queuing and Deadlock/Livelock Resistance
// ============================================================================
type dummyDrainReceiver struct {
	*sim.TickingComponent
	port     sim.Port
	received []sim.Msg
}

func (r *dummyDrainReceiver) Tick(now sim.VTimeInSec) bool {
	progress := false
	for {
		msg := r.port.Retrieve(now)
		if msg == nil {
			break
		}
		r.received = append(r.received, msg)
		progress = true
	}
	return progress
}

func newDummyDrainReceiver(name string, engine sim.Engine, freq sim.Freq) *dummyDrainReceiver {
	r := &dummyDrainReceiver{}
	r.TickingComponent = sim.NewTickingComponent(name, engine, freq, r)
	r.port = sim.NewLimitNumMsgPort(r, 1, name+".Port")
	r.received = make([]sim.Msg, 0)
	return r
}

func TestChallenger_PMCBackToBackPacketsDeadlockResistance(t *testing.T) {
	t.Run("Sender_64_BackToBack_Packets_Burst", func(t *testing.T) {
		engine := sim.NewSerialEngine()
		finder := new(mem.SingleLowModuleFinder)

		senderPMC := NewPageMigrationController("SenderPMC", engine, finder, nil)
		senderPMC.CompressionEnabled = true
		senderPMC.CompressionLatency = 15e-9

		drainReceiver := newDummyDrainReceiver("DrainReceiver", engine, sim.GHz)

		conn := sim.NewDirectConnection("TestConn", engine, sim.GHz)
		conn.PlugIn(senderPMC.remotePort, 1) // Buffer size 1 to maximize backpressure!
		conn.PlugIn(drainReceiver.port, 1)
		senderPMC.requestingPMCtrlPort = drainReceiver.port

		nowReady := sim.VTimeInSec(10e-9) // 10 ns

		// Queue 64 chunks (full 4KB page) simultaneously
		// First 32 chunks are compressible, last 32 chunks are incompressible
		totalChunks := 64
		for i := 0; i < totalChunks; i++ {
			var data []byte
			reqID := fmt.Sprintf("req-%03d", i)
			if i < 32 {
				// compressible: repeating patterns
				data = bytes.Repeat([]byte{byte(i)}, 64)
				senderPMC.pullReqCompressedMap[reqID] = true
			} else {
				// incompressible: pseudo-random noise
				data = make([]byte, 64)
				for j := range data {
					data[j] = byte((i*17 + j*31 + 7) % 256)
				}
				senderPMC.pullReqCompressedMap[reqID] = true
			}

			rsp := mem.DataReadyRspBuilder{}.
				WithSendTime(nowReady).
				WithData(data).
				Build()
			rsp.RespondTo = reqID

			senderPMC.dataReadyRspFromMemCtrl = append(senderPMC.dataReadyRspFromMemCtrl, rsp)
		}

		// Process all 64 memory ready responses at now = 10ns
		senderPMC.processDataReadyRspFromMemCtrl(nowReady)

		if len(senderPMC.toRspToAnotherPMC) != totalChunks {
			t.Fatalf("expected %d packets in toRspToAnotherPMC, got %d", totalChunks, len(senderPMC.toRspToAnotherPMC))
		}

		// Verify count of compressed vs uncompressed
		compCount := 0
		uncompCount := 0
		for _, p := range senderPMC.toRspToAnotherPMC {
			if p.Compressed {
				compCount++
				if p.SendTime != nowReady+senderPMC.CompressionLatency {
					t.Fatalf("compressed packet SendTime expected %v, got %v", nowReady+senderPMC.CompressionLatency, p.SendTime)
				}
			} else {
				uncompCount++
				if p.SendTime != nowReady {
					t.Fatalf("uncompressed packet SendTime expected %v, got %v", nowReady, p.SendTime)
				}
			}
		}

		if compCount != 32 || uncompCount != 32 {
			t.Fatalf("expected 32 compressed and 32 uncompressed chunks, got %d and %d", compCount, uncompCount)
		}

		// Start ticking and run engine to completion
		senderPMC.TickLater(nowReady)
		drainReceiver.TickLater(nowReady)

		err := engine.Run()
		if err != nil {
			t.Fatalf("engine.Run() returned error: %v", err)
		}

		// Verify that all 64 packets reached the drain receiver with zero drops
		if len(drainReceiver.received) != totalChunks {
			t.Fatalf("expected all %d packets received, but got %d", totalChunks, len(drainReceiver.received))
		}

		if len(senderPMC.toRspToAnotherPMC) != 0 {
			t.Fatalf("expected senderPMC queue to be empty, but has %d packets remaining", len(senderPMC.toRspToAnotherPMC))
		}

		t.Logf("PASS: Sender PMC drained all 64 back-to-back packets with 1-buffer backpressure without deadlock or packet loss")
	})

	t.Run("Receiver_64_BackToBack_Packets_Burst", func(t *testing.T) {
		engine := sim.NewSerialEngine()
		drainMem := newDummyDrainReceiver("MemCtrlDrain", engine, sim.GHz)
		finder := new(mem.SingleLowModuleFinder)
		finder.LowModule = drainMem.port

		receiverPMC := NewPageMigrationController("ReceiverPMC", engine, finder, nil)
		receiverPMC.DecompressionLatency = 15e-9

		memConn := sim.NewDirectConnection("MemConn", engine, sim.GHz)
		memConn.PlugIn(receiverPMC.localMemPort, 1) // Buffer size 1 to maximize backpressure!
		memConn.PlugIn(drainMem.port, 1)

		nowRecv := sim.VTimeInSec(20e-9) // 20 ns

		// Feed 64 incoming packets back-to-back
		totalChunks := 64
		for i := 0; i < totalChunks; i++ {
			reqID := fmt.Sprintf("req-%03d", i)
			receiverPMC.reqIDToWriteAddressMap[reqID] = uint64(0x1000 + i*64)

			var packet *DataPullRsp
			if i < 32 {
				// compressed
				original := bytes.Repeat([]byte{byte(i)}, 64)
				comp, codec, _ := compression.CompressDMAChunk(original, "bdi")
				packet = DataPullRspBuilder{}.
					WithSendTime(nowRecv).
					WithCompressed(true).
					WithCodec(codec).
					WithOriginalSize(64).
					WithChecksum(compression.CRC32(original)).
					WithData(comp).
					Build()
			} else {
				// raw uncompressed
				raw := make([]byte, 64)
				for j := range raw {
					raw[j] = byte((i*13 + j*7) % 256)
				}
				packet = DataPullRspBuilder{}.
					WithSendTime(nowRecv).
					WithCompressed(false).
					WithOriginalSize(64).
					WithData(raw).
					Build()
			}
			packet.ID = reqID
			receiverPMC.receivedDataFromAnothePMC = append(receiverPMC.receivedDataFromAnothePMC, packet)
		}

		// Process all 64 packets
		receiverPMC.processDataPullRsp(nowRecv)

		if len(receiverPMC.writeReqLocalMemPort) != totalChunks {
			t.Fatalf("expected %d writeReqs queued, got %d", totalChunks, len(receiverPMC.writeReqLocalMemPort))
		}

		// Start ticking and run engine
		receiverPMC.TickLater(nowRecv)
		drainMem.TickLater(nowRecv)

		err := engine.Run()
		if err != nil {
			t.Fatalf("engine.Run() returned error: %v", err)
		}

		if len(drainMem.received) != totalChunks {
			t.Fatalf("expected %d memory write requests received, got %d", totalChunks, len(drainMem.received))
		}

		if len(receiverPMC.writeReqLocalMemPort) != 0 {
			t.Fatalf("expected receiverPMC write queue to be completely drained, got %d remaining", len(receiverPMC.writeReqLocalMemPort))
		}

		t.Logf("PASS: Receiver PMC drained all 64 back-to-back writes to memory controller under backpressure without deadlock")
	})
}

// ============================================================================
// Empirical Test 4: Wire Sizing & Flit Serialization Boundaries with 4-Byte CRC
// ============================================================================
func TestChallenger_PMCFlitSerializationBoundariesWithCRC(t *testing.T) {
	// Helper function to measure flits generated for a message using EndPoint
	countFlitsForMsg := func(msg sim.Msg, flitByteSize int) int {
		e := sim.NewSerialEngine()
		drain := newDummyDrainReceiver("NetDrain", e, sim.GHz)
		endpoint := switching.MakeEndPointBuilder().
			WithEngine(e).
			WithFreq(1 * sim.GHz).
			WithFlitByteSize(flitByteSize).
			WithEncodingOverhead(0.0).
			WithNumInputChannels(1).
			WithNumOutputChannels(1).
			Build("EndPointTest")
		dev := sim.NewLimitNumMsgPort(nil, 64, "DevPort")
		endpoint.PlugIn(dev, 64)

		c := sim.NewDirectConnection("EpConn", e, sim.GHz)
		c.PlugIn(endpoint.NetworkPort, 64)
		c.PlugIn(drain.port, 64)
		endpoint.DefaultSwitchDst = drain.port

		msg.Meta().Src = dev
		msg.Meta().Dst = drain.port
		msg.Meta().SendTime = 0

		err := endpoint.Send(msg)
		if err != nil {
			t.Fatalf("ep.Send failed: %v", err)
		}

		if err := e.Run(); err != nil {
			t.Fatalf("e.Run failed: %v", err)
		}

		totalFlits := len(drain.received)
		if totalFlits > 0 {
			firstFlit := drain.received[0].(*messaging.Flit)
			if firstFlit.NumFlitInMsg != totalFlits {
				t.Fatalf("flit.NumFlitInMsg (%d) != totalFlits received (%d)", firstFlit.NumFlitInMsg, totalFlits)
			}
		}
		return totalFlits
	}

	// ------------------------------------------------------------------------
	// Boundary 1: Raw Uncompressed Chunk (64 bytes payload)
	// Wire size: 64 payload + 16 framing = 80 bytes.
	// Expected flits: ceil(80 / 64) = 2 flits.
	// ------------------------------------------------------------------------
	rawRsp := DataPullRspBuilder{}.
		WithCompressed(false).
		WithData(make([]byte, 64)).
		Build()

	if rawRsp.TrafficBytes != 80 {
		t.Fatalf("expected raw TrafficBytes 80, got %d", rawRsp.TrafficBytes)
	}
	flitsRaw := countFlitsForMsg(rawRsp, 64)
	if flitsRaw != 2 {
		t.Fatalf("expected raw chunk to require 2 flits, got %d", flitsRaw)
	}
	t.Logf("PASS: Raw 64B chunk has TrafficBytes=80 -> exactly 2 flits")

	// ------------------------------------------------------------------------
	// Boundary 2: Compressed Chunk at L = 44 bytes (Upper bound for 1 flit)
	// Wire size with CRC: 44 + 16 framing + 4 CRC = 64 bytes.
	// Expected flits: ceil(64 / 64) = 1 flit.
	// ------------------------------------------------------------------------
	comp44 := DataPullRspBuilder{}.
		WithCompressed(true).
		WithData(make([]byte, 44)).
		Build()

	if comp44.TrafficBytes != 64 {
		t.Fatalf("expected comp44 TrafficBytes 64, got %d", comp44.TrafficBytes)
	}
	flits44 := countFlitsForMsg(comp44, 64)
	if flits44 != 1 {
		t.Fatalf("expected comp44 to fit in 1 flit, got %d", flits44)
	}
	t.Logf("PASS: 44-byte compressed chunk with CRC32 has TrafficBytes=64 -> exactly 1 flit")

	// ------------------------------------------------------------------------
	// Boundary 3: Compressed Chunk at L = 45 bytes (CRITICAL BYPASS THRESHOLD!)
	// Without CRC32: 45 + 16 = 61 bytes -> would fit in 1 flit (BYPASS!).
	// WITH CRC32: 45 + 16 + 4 = 65 bytes -> MUST serialize into 2 flits!
	// ------------------------------------------------------------------------
	comp45 := DataPullRspBuilder{}.
		WithCompressed(true).
		WithData(make([]byte, 45)).
		Build()

	if comp45.TrafficBytes != 65 {
		t.Fatalf("expected comp45 TrafficBytes 65, got %d", comp45.TrafficBytes)
	}
	flits45 := countFlitsForMsg(comp45, 64)
	if flits45 != 2 {
		t.Fatalf("CRITICAL FAILURE: 45-byte compressed chunk bypassed 64B flit boundary! Got %d flits, expected 2", flits45)
	}
	t.Logf("PASS: 45-byte compressed chunk with CRC32 has TrafficBytes=65 -> strictly requires 2 flits (bypass prevented)")

	// ------------------------------------------------------------------------
	// Boundary 4: Compressed Chunk at L = 48 bytes (Without CRC was exactly 64)
	// Without CRC32: 48 + 16 = 64 bytes -> would fit in 1 flit (BYPASS!).
	// WITH CRC32: 48 + 16 + 4 = 68 bytes -> MUST serialize into 2 flits!
	// ------------------------------------------------------------------------
	comp48 := DataPullRspBuilder{}.
		WithCompressed(true).
		WithData(make([]byte, 48)).
		Build()

	if comp48.TrafficBytes != 68 {
		t.Fatalf("expected comp48 TrafficBytes 68, got %d", comp48.TrafficBytes)
	}
	flits48 := countFlitsForMsg(comp48, 64)
	if flits48 != 2 {
		t.Fatalf("CRITICAL FAILURE: 48-byte compressed chunk bypassed 64B flit boundary! Got %d flits, expected 2", flits48)
	}
	t.Logf("PASS: 48-byte compressed chunk with CRC32 has TrafficBytes=68 -> strictly requires 2 flits (bypass prevented)")

	// ------------------------------------------------------------------------
	// Boundary 5: DataPullReq wire sizing (16B 4DW header + 4B LCRC = 20B)
	// ------------------------------------------------------------------------
	pullReq := DataPullReqBuilder{}.Build()
	if pullReq.TrafficBytes != 20 {
		t.Fatalf("expected DataPullReq TrafficBytes 20, got %d", pullReq.TrafficBytes)
	}
	flitsReq := countFlitsForMsg(pullReq, 64)
	if flitsReq != 1 {
		t.Fatalf("expected DataPullReq to require 1 flit, got %d", flitsReq)
	}
	t.Logf("PASS: DataPullReq has TrafficBytes=20 -> exactly 1 flit")

	// ------------------------------------------------------------------------
	// Boundary 6: 32-Byte Flit Boundary (e.g. x8 link or 32B NoC)
	// L = 12B: 12 + 20 = 32B -> 1 flit
	// L = 13B: 13 + 20 = 33B -> 2 flits (Without CRC: 13+16=29B would bypass!)
	// ------------------------------------------------------------------------
	comp12 := DataPullRspBuilder{}.WithCompressed(true).WithData(make([]byte, 12)).Build()
	if flits := countFlitsForMsg(comp12, 32); flits != 1 {
		t.Fatalf("expected comp12 at 32B flit to require 1 flit, got %d", flits)
	}
	comp13 := DataPullRspBuilder{}.WithCompressed(true).WithData(make([]byte, 13)).Build()
	if flits := countFlitsForMsg(comp13, 32); flits != 2 {
		t.Fatalf("CRITICAL FAILURE: comp13 at 32B flit bypassed boundary! Got %d flits, expected 2", flits)
	}
	t.Logf("PASS: 32-byte flit boundary: 12B payload=1 flit, 13B payload=2 flits (bypass prevented)")
}

// ============================================================================
// Empirical Test 5: End-to-End Rate-Limited PCIe Wire Serialization Penalty
// ============================================================================
func TestChallenger_EndToEndPcieWireTimingPenalty(t *testing.T) {
	// Compare delivery latency of 44B compressed chunk (1 flit) vs 45B compressed chunk (2 flits)
	// across a PCIe Gen 3 x16 link with rate-limited links (4 cycles per 64B flit).
	runPcieTransfer := func(msg sim.Msg) sim.VTimeInSec {
		e := sim.NewSerialEngine()

		srcProbe := newDummyDrainReceiver("SrcProbe", e, sim.GHz)
		dstProbe := newDummyDrainReceiver("DstProbe", e, sim.GHz)

		c := pcie.NewConnector().
			WithEngine(e).
			WithVersion(3, 16).
			WithSwitchLatency(0).
			WithRateLimitedLinks(4) // 4 cycles per 64B flit

		c.CreateNetwork("PCIeTest")
		root := c.AddRootComplex([]sim.Port{srcProbe.port})
		sw := c.AddSwitch(root)
		c.PlugInDevice(sw, []sim.Port{dstProbe.port})
		c.EstablishRoute()

		msg.Meta().Src = srcProbe.port
		msg.Meta().Dst = dstProbe.port
		msg.Meta().SendTime = 0

		err := srcProbe.port.Send(msg)
		if err != nil {
			t.Fatalf("src send failed: %v", err)
		}

		srcProbe.TickLater(0)
		dstProbe.TickLater(0)

		if err := e.Run(); err != nil {
			t.Fatalf("engine.Run() failed: %v", err)
		}

		if len(dstProbe.received) != 1 {
			t.Fatalf("expected 1 message delivered at dstProbe, got %d", len(dstProbe.received))
		}

		deliveredMsg := dstProbe.received[0]
		return deliveredMsg.Meta().RecvTime
	}

	msg44 := DataPullRspBuilder{}.
		WithCompressed(true).
		WithData(make([]byte, 44)). // 44 + 20 = 64B -> 1 flit
		Build()

	msg45 := DataPullRspBuilder{}.
		WithCompressed(true).
		WithData(make([]byte, 45)). // 45 + 20 = 65B -> 2 flits
		Build()

	msgRaw := DataPullRspBuilder{}.
		WithCompressed(false).
		WithData(make([]byte, 64)). // 64 + 16 = 80B -> 2 flits
		Build()

	time44 := runPcieTransfer(msg44)
	time45 := runPcieTransfer(msg45)
	timeRaw := runPcieTransfer(msgRaw)

	t.Logf("PCIe End-to-End Transfer Time: 44B(1 flit)=%v (%.1fns), 45B(2 flits)=%v (%.1fns), 64B raw(2 flits)=%v (%.1fns)",
		time44, time44*1e9, time45, time45*1e9, timeRaw, timeRaw*1e9)

	// Since msg45 requires 2 flits and msg44 requires 1 flit:
	// time45 MUST be strictly greater than time44!
	if time45 <= time44 {
		t.Fatalf("expected 45B chunk (2 flits) to take longer than 44B chunk (1 flit), got %v <= %v", time45, time44)
	}

	// In fact, time45 should equal timeRaw because both are 2-flit messages!
	if time45 != timeRaw {
		t.Fatalf("expected 45B chunk (2 flits) and 64B raw chunk (2 flits) to have identical wire transfer time, got %v vs %v", time45, timeRaw)
	}

	flitPenalty := time45 - time44
	t.Logf("PASS: 4-byte CRC32 forces 45B chunk into second flit with exact serialization penalty of %v (%.1fns)", flitPenalty, flitPenalty*1e9)
}
