package main

import (
	"math"
	"math/rand"
)

// DataProfileKind represents the data compressibility pattern.
type DataProfileKind string

const (
	ProfileDefault     DataProfileKind = "default"
	ProfileSparse      DataProfileKind = "sparse"
	ProfileBlockSparse DataProfileKind = "block-sparse"
	ProfileGradient    DataProfileKind = "gradient"
	ProfileStructured  DataProfileKind = "structured"
	ProfileAdversarial DataProfileKind = "adversarial"
	ProfileSensitivity DataProfileKind = "sensitivity"
)

// GenerateDataProfile fills an input float32 array according to the specified compressibility profile.
func GenerateDataProfile(kind DataProfileKind, size int, ratio float64, defaultFn func(i int) float32) []float32 {
	data := make([]float32, size)

	switch kind {
	case ProfileSparse:
		// ~85-90% zeros, representing ReLU activations or sparse image pixels
		for i := 0; i < size; i++ {
			if i%8 == 0 {
				data[i] = math.Float32frombits(uint32((i % 31) + 1))
			} else {
				data[i] = math.Float32frombits(0)
			}
		}

	case ProfileBlockSparse:
		// Block-granular sparsity: 7 of 8 contiguous 256-float (1 KiB) blocks are 0.0 (87.5% zero).
		// Preserves >80% zero chunks even after a 16-tap FIR producer filter.
		for i := 0; i < size; i++ {
			blockIdx := i / 256
			if blockIdx%8 == 0 {
				data[i] = math.Float32frombits(uint32((i % 31) + 1))
			} else {
				data[i] = 0.0
			}
		}

	case ProfileGradient:
		// Smooth spatial gradients with small deltas, highly compressible via BDI delta encoding
		for i := 0; i < size; i++ {
			chunkBase := float32((i / 16) * 10)
			delta := float32(i%16) * 0.125
			data[i] = chunkBase + delta
		}

	case ProfileStructured:
		// Repeated structured records (repeating 16-float = 64-byte pattern), highly compressible via LZ4
		pattern := []float32{1.5, 2.5, 3.5, 4.5, 0.0, 0.0, 10.0, 20.0, 1.5, 2.5, 3.5, 4.5, 0.0, 0.0, 10.0, 20.0}
		for i := 0; i < size; i++ {
			data[i] = pattern[i%len(pattern)]
		}

	case ProfileAdversarial:
		// High-entropy pseudo-random values (avoiding NaNs/Infs), 0% compressible, triggers raw fallback
		r := rand.New(rand.NewSource(123456789))
		for i := 0; i < size; i++ {
			// Generate bounded pseudo-random floats with high entropy mantissa
			val := (r.Float32() - 0.5) * 100.0 + float32(r.Int31n(10000))*0.001
			data[i] = val
		}

	case ProfileSensitivity:
		// Controlled block-granular compressibility sweep: 'ratio' fraction of 256-float (1 KiB)
		// blocks are 0.0, remainder are high-entropy pseudo-random floats (step 0.05 exact).
		// Survives multi-tap FIR kernels without smearing non-zeros into zero blocks.
		r := rand.New(rand.NewSource(987654321))
		for i := 0; i < size; i++ {
			blockIdx := i / 256
			if float64(blockIdx%20) < ratio*20.0 {
				data[i] = 0.0
			} else {
				val := (r.Float32() - 0.5) * 100.0 + float32(r.Int31n(10000))*0.001
				data[i] = val
			}
		}

	default: // ProfileDefault
		for i := 0; i < size; i++ {
			data[i] = defaultFn(i)
		}
	}

	return data
}
