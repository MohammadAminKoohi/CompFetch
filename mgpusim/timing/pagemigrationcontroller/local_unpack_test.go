package pagemigrationcontroller

import (
	"testing"

	"github.com/sarchlab/akita/v3/mem/idealmemcontroller"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
)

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

func TestPMCLocalHBMUnpackRealTimingAndZeroPCIe(t *testing.T) {
	engine := sim.NewSerialEngine()
	dram := idealmemcontroller.MakeBuilder().
		WithNewStorage(16 * mem.MB).
		WithEngine(engine).
		WithFreq(1 * sim.GHz).
		WithLatency(8).
		Build("LocalHBM")

	finder := &mem.SingleLowModuleFinder{LowModule: dram.GetPortByName("Top")}
	pmc := NewPageMigrationController("PMC.LocalUnpackTest", engine, finder, nil)
	pmc.CompressionEnabled = true
	pmc.CompressionLatency = 15e-9
	pmc.DecompressionLatency = 15e-9
	pmc.CompressionThroughputGBps = 32.0
	pmc.DecompressionThroughputGBps = 32.0

	conn := sim.NewDirectConnection("HBMConn", engine, 1*sim.GHz)
	conn.PlugIn(pmc.GetPortByName("LocalMem"), 16)
	conn.PlugIn(dram.GetPortByName("Top"), 16)

	// Enqueue 4 local HBM unpacks (2048 B compressed -> 32 read lines + 64 write lines each)
	// and 1 local compaction (4096 B read + 1024 B compressed write).
	for i := 0; i < 4; i++ {
		pmc.EnqueueLocalUnpack(uint64(0x10000+i*4096), uint64(0x80000+(i%2)*4096), 2048)
	}
	pmc.EnqueueLocalCompact(0x20000, 0x80000, 1024)
	pmc.TickLater(0)

	if err := engine.Run(); err != nil {
		t.Fatalf("engine run failed: %v", err)
	}

	if pmc.LocalUnpackPending() {
		t.Fatalf("expected all local unpack/compact jobs to complete")
	}
	if pmc.TotalLocalUnpacks != 4 {
		t.Fatalf("expected 4 local unpacks, got %d", pmc.TotalLocalUnpacks)
	}
	if pmc.TotalLocalCompactions != 1 {
		t.Fatalf("expected 1 local compaction, got %d", pmc.TotalLocalCompactions)
	}
	// Zero PCIe wire traffic!
	if pmc.TotalWireTrafficBytes != 0 || pmc.TotalWireFlitsSent != 0 {
		t.Fatalf("local HBM unpack must emit 0 PCIe bytes, got %d B / %d flits",
			pmc.TotalWireTrafficBytes, pmc.TotalWireFlitsSent)
	}
	// Real HBM bytes: 4 * (2048 + 4096) + (4096 + 1024) = 24576 + 5120 = 29696 B
	expectedHBMBytes := uint64(4*(2048+4096) + (4096 + 1024))
	if pmc.TotalLocalUnpackHBMBytes != expectedHBMBytes {
		t.Fatalf("expected %d local HBM bytes, got %d", expectedHBMBytes, pmc.TotalLocalUnpackHBMBytes)
	}
	// Real elapsed time must reflect finite 32 GB/s SDMA decompressor (>= 4 * 128ns = 512ns).
	elapsedNS := float64(engine.CurrentTime()) * 1e9
	if elapsedNS < 512.0 {
		t.Fatalf("expected >= 512 ns for 4 local unpacks at 32 GB/s, got %.1f ns", elapsedNS)
	}
}
