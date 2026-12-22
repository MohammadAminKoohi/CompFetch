package pagemigrationcontroller

import (
	"bytes"
	"encoding/binary"
	"math"
	"math/rand"
	"testing"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

func TestSDMAFilter_BF16_FP16_FP32_BitExactRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewSource(42))

	// 1. Dense BF16 LLM KV-cache (clustered exponents +/-1, mixed signs, random 7-bit mantissas)
	bf16Page := make([]byte, 4096)
	for i := 0; i < 2048; i++ {
		sign := uint16(rng.Intn(2)) << 15
		exp := uint16(126+rng.Intn(3)) << 7 // exponents 126..128 (clustered around 0.5..2.0)
		mant := uint16(rng.Intn(128))
		binary.LittleEndian.PutUint16(bf16Page[i*2:], sign|exp|mant)
	}
	compBF16, codecBF16, ok := CompressSDMAFilterBlock(bf16Page, "stateless")
	if !ok {
		t.Fatalf("expected stateless filter to compress dense BF16 KV-cache")
	}
	decBF16, err := DecompressSDMAFilterBlock(compBF16, codecBF16, 4096)
	if err != nil || !bytes.Equal(decBF16, bf16Page) {
		t.Fatalf("BF16 round-trip mismatch (err=%v)", err)
	}
	bf16Ratio := float64(4096) / float64(len(compBF16))
	if bf16Ratio < 1.35 {
		t.Fatalf("expected BF16 compression ratio >= 1.35x, got %.2fx (%d B)", bf16Ratio, len(compBF16))
	}
	t.Logf("BF16 KV-cache 4096B -> %dB (%.2fx, codec=%s)", len(compBF16), bf16Ratio, codecBF16)

	// 2. BF16-in-FP32 / quantized FP32 KV-cache (clustered exponents, mixed signs, low 16 mantissa bits 0)
	fp32KVPage := make([]byte, 4096)
	for i := 0; i < 1024; i++ {
		sign := uint32(rng.Intn(2)) << 31
		exp := uint32(125+rng.Intn(4)) << 23
		m2 := uint32(rng.Intn(256)) << 15
		binary.LittleEndian.PutUint32(fp32KVPage[i*4:], sign|exp|m2)
	}
	compFP32KV, codecFP32KV, ok := CompressSDMAFilterBlock(fp32KVPage, "stateless")
	if !ok {
		t.Fatalf("expected stateless filter to compress FP32 KV-cache")
	}
	decFP32KV, err := DecompressSDMAFilterBlock(compFP32KV, codecFP32KV, 4096)
	if err != nil || !bytes.Equal(decFP32KV, fp32KVPage) {
		t.Fatalf("FP32 KV round-trip mismatch (err=%v)", err)
	}
	fp32KVRatio := float64(4096) / float64(len(compFP32KV))
	if fp32KVRatio < 2.0 {
		t.Fatalf("expected FP32 KV compression ratio >= 2.0x, got %.2fx (%d B)", fp32KVRatio, len(compFP32KV))
	}
	t.Logf("FP32 KV-cache 4096B -> %dB (%.2fx, codec=%s)", len(compFP32KV), fp32KVRatio, codecFP32KV)

	// 3. Dense FP16 (clustered 5-bit exponents +/-1, mixed signs, full 10-bit random mantissas)
	fp16Page := make([]byte, 4096)
	for i := 0; i < 2048; i++ {
		sign := uint16(rng.Intn(2)) << 15
		exp := uint16(14+rng.Intn(3)) << 10
		mant := uint16(rng.Intn(1024))
		binary.LittleEndian.PutUint16(fp16Page[i*2:], sign|exp|mant)
	}
	compFP16, codecFP16, ok := CompressSDMAFilterBlock(fp16Page, "fpshuffle")
	if !ok {
		t.Fatalf("expected fpshuffle to compress dense FP16")
	}
	decFP16, err := DecompressSDMAFilterBlock(compFP16, codecFP16, 4096)
	if err != nil || !bytes.Equal(decFP16, fp16Page) {
		t.Fatalf("FP16 round-trip mismatch (err=%v)", err)
	}
	t.Logf("FP16 dense 4096B -> %dB (%.2fx, codec=%s)", len(compFP16), float64(4096)/float64(len(compFP16)), codecFP16)

	// 4. Special IEEE-754 edge cases: -0.0, +Inf, -Inf, NaN, subnormals
	edgeLine := make([]byte, 64)
	specials := []uint32{
		0x00000000, 0x80000000, 0x7f800000, 0xff800000,
		0x7fc00001, 0xffc01234, 0x00000001, 0x007fffff,
		math.Float32bits(1.0), math.Float32bits(-1.0), math.Float32bits(0.5), math.Float32bits(-0.5),
		math.Float32bits(2.0), math.Float32bits(-2.0), 0x3f800001, 0xbf800001,
	}
	for i, w := range specials {
		binary.LittleEndian.PutUint32(edgeLine[i*4:], w)
	}
	for _, fn := range []struct {
		name string
		enc  func([]byte) []byte
		dec  func([]byte) ([]byte, error)
	}{
		{"fp32", compressFP32Shuffle64, decompressFP32Shuffle64},
		{"bf16", compressBF16Shuffle64, decompressBF16Shuffle64},
		{"fp16", compressFP16Shuffle64, decompressFP16Shuffle64},
	} {
		c := fn.enc(edgeLine)
		if len(c) < 64 {
			d, err := fn.dec(c)
			if err != nil || !bytes.Equal(d, edgeLine) {
				t.Fatalf("%s edge-case round-trip failed: err=%v", fn.name, err)
			}
		}
	}

	// 5. High-entropy incompressible random noise -> must NOT expand (returns raw, ok=false)
	noise := make([]byte, 4096)
	rng.Read(noise)
	_, codecNoise, okNoise := CompressSDMAFilterBlock(noise, "stateless")
	if okNoise {
		t.Fatalf("expected incompressible noise to fall back to raw, got codec=%s", codecNoise)
	}
	if hint := ProbeLineCompressibility(noise[:64], "stateless"); hint != HintIncompressible {
		t.Fatalf("expected HintIncompressible (1) for noise line, got %d", hint)
	}
	if hint := ProbeLineCompressibility(fp32KVPage[:64], "stateless"); hint != HintModerate && hint != HintHigh {
		t.Fatalf("expected Moderate/High hint for FP32 KV line, got %d", hint)
	}
}

func TestPMC_ClosedLoopPTEHintFeedbackAndZeroNSBypass(t *testing.T) {
	engine := sim.NewSerialEngine()
	finder := new(mem.SingleLowModuleFinder)
	remotePort := sim.NewLimitNumMsgPort(nil, 4, "RemoteDst")

	p := NewPageMigrationController("PMCFeedback", engine, finder, nil)
	p.CompressionEnabled = true
	p.CompressionCodec = "stateless"
	p.CompressionLatency = 15 * sim.GHz.Period()
	p.ChargeFallbackLatency = true
	p.FlitAwareGate = true
	p.PTEHintFeedbackEnabled = true
	p.requestingPMCtrlPort = remotePort

	hints := map[uint64]uint8{}
	p.LookupPTEHint = func(pid vm.PID, vaddr uint64) uint8 {
		return hints[vaddr]
	}
	var lastHint uint8
	var lastRawFlits, lastCompFlits uint64
	p.OnPageCompressibility = func(pid vm.PID, vaddr uint64, hint uint8, rawFlits, compFlits uint64) {
		hints[vaddr] = hint
		lastHint = hint
		lastRawFlits = rawFlits
		lastCompFlits = compFlits
	}

	// Register a sourcePull token so PMC knows PID/VAddr
	rng := rand.New(rand.NewSource(99))
	noise := make([]byte, 64)
	rng.Read(noise)

	// Pass 1: Untested (00) incompressible page -> probes, charges 15 ns fallback, writes HintIncompressible (01)
	p.sourcePulls = map[string]*sourcePull{
		"pull-1": {token: vm.MigrationToken{PID: 1, VAddr: 0x10000}, compressed: true, requester: remotePort},
	}
	p.dataReadyRspFromMemCtrl = append(p.dataReadyRspFromMemCtrl, mem.DataReadyRspBuilder{}.WithSendTime(10e-9).WithRspTo("pull-1").WithData(noise).Build())
	p.processDataReadyRspFromMemCtrl(10e-9)

	if lastHint != HintIncompressible {
		t.Fatalf("expected HintIncompressible (01), got %d (rawFlits=%d compFlits=%d)", lastHint, lastRawFlits, lastCompFlits)
	}
	if math.Abs(float64(p.toRspToAnotherPMC[0].SendTime-(10e-9+15e-9))) > 1e-18 {
		t.Fatalf("expected 15ns fallback delay on first probe, got %v", p.toRspToAnotherPMC[0].SendTime)
	}

	// Pass 2: Same page (now HintIncompressible = 01) -> MUST bypass with 0 ns delay!
	p.toRspToAnotherPMC = nil
	p.sourcePulls["pull-2"] = &sourcePull{token: vm.MigrationToken{PID: 1, VAddr: 0x10000}, compressed: true, requester: remotePort}
	p.dataReadyRspFromMemCtrl = append(p.dataReadyRspFromMemCtrl, mem.DataReadyRspBuilder{}.WithSendTime(50e-9).WithRspTo("pull-2").WithData(noise).Build())
	p.processDataReadyRspFromMemCtrl(50e-9)

	if p.TotalPTEHintBypassBlocks != 1 {
		t.Fatalf("expected 1 PTE hint bypass, got %d", p.TotalPTEHintBypassBlocks)
	}
	if p.toRspToAnotherPMC[0].SendTime != 50e-9 {
		t.Fatalf("expected 0ns bypass SendTime=50ns on HintIncompressible, got %v", p.toRspToAnotherPMC[0].SendTime)
	}

	// Pass 3: Compressible zero/sparse page -> classifies HintHigh (11)
	p.toRspToAnotherPMC = nil
	sparse := make([]byte, 64)
	p.sourcePulls["pull-3"] = &sourcePull{token: vm.MigrationToken{PID: 1, VAddr: 0x20000}, compressed: true, requester: remotePort}
	p.dataReadyRspFromMemCtrl = append(p.dataReadyRspFromMemCtrl, mem.DataReadyRspBuilder{}.WithSendTime(80e-9).WithRspTo("pull-3").WithData(sparse).Build())
	p.processDataReadyRspFromMemCtrl(80e-9)

	// 64B zero compresses to 1 flit vs 2 raw flits -> 50% flit ratio -> HintModerate (10) at 64B!
	if hints[0x20000] != HintModerate {
		t.Fatalf("expected HintModerate (10) for 1/2 flits at 64B, got %d", hints[0x20000])
	}
	// At 4096B, 1 flit vs 65 raw flits -> HintHigh (11)
	if h := ClassifyCompressibilityHint(65, 1); h != HintHigh {
		t.Fatalf("expected HintHigh (11) for 1/65 flits, got %d", h)
	}
}
