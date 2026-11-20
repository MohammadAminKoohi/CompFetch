package compression

import (
	"bytes"
	"math"
	"testing"
)

func TestDMAChunkBDI(t *testing.T) {
	// 1. Constant words (allZero delta)
	src := make([]byte, 64)
	for i := 0; i < 16; i++ {
		le.PutUint32(src[i*4:], 42)
	}
	compressed, codec, ok := CompressDMAChunk(src, "bdi")
	if !ok || codec != "bdi" || len(compressed) != 5 {
		t.Fatalf("expected bdi zero delta, got len %d, ok %v, codec %s", len(compressed), ok, codec)
	}
	decompressed, err := DecompressDMAChunk(compressed, codec, 64)
	if err != nil || !bytes.Equal(src, decompressed) {
		t.Fatalf("BDI zero delta round-trip failed: %v", err)
	}

	// 2. Linear sequence (8-bit delta)
	for i := 0; i < 16; i++ {
		le.PutUint32(src[i*4:], uint32(1000+i))
	}
	compressed, codec, ok = CompressDMAChunk(src, "bdi")
	if !ok || codec != "bdi" || len(compressed) != 21 {
		t.Fatalf("expected bdi 8-bit delta, got len %d, ok %v, codec %s", len(compressed), ok, codec)
	}
	decompressed, err = DecompressDMAChunk(compressed, codec, 64)
	if err != nil || !bytes.Equal(src, decompressed) {
		t.Fatalf("BDI 8-bit delta round-trip failed: %v", err)
	}

	// 3. 16-bit delta
	for i := 0; i < 16; i++ {
		le.PutUint32(src[i*4:], uint32(1000+i*500))
	}
	compressed, codec, ok = CompressDMAChunk(src, "bdi")
	if !ok || codec != "bdi" || len(compressed) != 37 {
		t.Fatalf("expected bdi 16-bit delta, got len %d, ok %v, codec %s", len(compressed), ok, codec)
	}
	decompressed, err = DecompressDMAChunk(compressed, codec, 64)
	if err != nil || !bytes.Equal(src, decompressed) {
		t.Fatalf("BDI 16-bit delta round-trip failed: %v", err)
	}
}

func TestDMAChunkZeroMask(t *testing.T) {
	// 1. All zeros
	src := make([]byte, 64)
	compressed, codec, ok := CompressDMAChunk(src, "zero")
	if !ok || codec != "zero" || len(compressed) != 3 {
		t.Fatalf("expected zero-all, got len %d, ok %v", len(compressed), ok)
	}
	decompressed, err := DecompressDMAChunk(compressed, codec, 64)
	if err != nil || !bytes.Equal(src, decompressed) {
		t.Fatalf("zero-all round-trip failed: %v", err)
	}

	// 2. Sparse zeros (3 non-zero words)
	le.PutUint32(src[0:], math.Float32bits(1.0))
	le.PutUint32(src[16:], math.Float32bits(2.0))
	le.PutUint32(src[48:], math.Float32bits(3.0))
	compressed, codec, ok = CompressDMAChunk(src, "zero")
	if !ok || codec != "zero" || len(compressed) != 3+3*4 {
		t.Fatalf("expected zero-mask 15 bytes, got len %d, ok %v", len(compressed), ok)
	}
	decompressed, err = DecompressDMAChunk(compressed, codec, 64)
	if err != nil || !bytes.Equal(src, decompressed) {
		t.Fatalf("zero-mask round-trip failed: %v", err)
	}
}

func TestDMAChunkAdaptive(t *testing.T) {
	// Test adaptive picks BDI for transpose-like integer data
	src := make([]byte, 64)
	for i := 0; i < 16; i++ {
		le.PutUint32(src[i*4:], uint32(200+i))
	}
	compressed, codec, ok := CompressDMAChunk(src, "adaptive")
	if !ok || codec != "bdi" || len(compressed) != 21 {
		t.Fatalf("adaptive failed to pick BDI: codec %s, len %d, ok %v", codec, len(compressed), ok)
	}
	decompressed, err := DecompressDMAChunk(compressed, codec, 64)
	if err != nil || !bytes.Equal(src, decompressed) {
		t.Fatalf("adaptive roundtrip failed: %v", err)
	}

	// Incompressible noise
	noise := []byte{
		0x9a, 0x12, 0xfa, 0x43, 0x76, 0x11, 0x98, 0x44,
		0x82, 0x34, 0x56, 0x78, 0x90, 0xab, 0xcd, 0xef,
		0xfe, 0xdc, 0xba, 0x09, 0x87, 0x65, 0x43, 0x21,
		0x13, 0x57, 0x9b, 0xdf, 0x24, 0x68, 0xac, 0xe0,
		0x1f, 0x2e, 0x3d, 0x4c, 0x5b, 0x6a, 0x79, 0x88,
		0x97, 0xa6, 0xb5, 0xc4, 0xd3, 0xe2, 0xf1, 0x00,
		0x0f, 0x1e, 0x2d, 0x3c, 0x4b, 0x5a, 0x69, 0x78,
		0x87, 0x96, 0xa5, 0xb4, 0xc3, 0xd2, 0xe1, 0xf0,
	}
	compressed, codec, ok = CompressDMAChunk(noise, "adaptive")
	if ok || codec != "raw" {
		t.Fatalf("expected incompressible noise to remain raw, got codec %s, ok %v", codec, ok)
	}
}

func TestDMAChunkMalformedRejection(t *testing.T) {
	// Rejection of invalid lengths
	if _, err := DecompressDMAChunk([]byte{}, "bdi", 64); err == nil {
		t.Fatal("expected error on empty buffer")
	}
	if _, err := DecompressDMAChunk([]byte{DMAChunkTagBDI8, 1, 2}, "bdi", 64); err == nil {
		t.Fatal("expected error on truncated BDI8")
	}
	if _, err := DecompressDMAChunk([]byte{DMAChunkTagZeroMask, 0xff, 0xff}, "zero", 64); err == nil {
		t.Fatal("expected error on truncated ZeroMask")
	}
	if _, err := DecompressDMAChunk([]byte{0xff}, "unknown", 64); err == nil {
		t.Fatal("expected error on unknown tag")
	}
}
