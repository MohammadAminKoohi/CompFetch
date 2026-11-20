package compression

import (
	"fmt"
	"math"
)

const DefaultFrequencyHz uint64 = 1000000000

// Calibration specifies decimal GB/s of original bytes per CU. These initial
// target-derived rates can be replaced with measured kernel trace calibration.
// They are NOT Go wall-clock throughput or instruction-level simulation results.
type Calibration struct {
	CompGBps, DecompGBps float64
	LDSBytes             int
}

func CalibrationFor(id CodecID) (Calibration, error) {
	switch id {
	case CodecBypass:
		return Calibration{32, 32, 0}, nil
	case CodecZeroMask:
		return Calibration{11, 14, 0}, nil
	case CodecSIMTBDI:
		return Calibration{7.5, 11, 0}, nil
	case CodecWavefrontBPC:
		return Calibration{4, 5.5, 0}, nil
	case CodecWarpLZ4:
		return Calibration{2, 8, 4096}, nil
	case CodecGDeflate:
		return Calibration{.8, 3.5, 4096}, nil
	}
	return Calibration{}, fmt.Errorf("unknown codec %d", id)
}

type TimingEstimate struct {
	ComputeCycles, DecompCycles               uint64
	HBMBytesRead, HBMBytesWritten             uint64
	DecompHBMBytesRead, DecompHBMBytesWritten uint64
}

func (c codec) Estimate(originalSize, storedSize int, frequencyHz uint64) (TimingEstimate, error) {
	cal, err := CalibrationFor(c.id)
	if err != nil {
		return TimingEstimate{}, err
	}
	return cal.Estimate(originalSize, storedSize, frequencyHz)
}

func (c Calibration) Estimate(originalSize, storedSize int, frequencyHz uint64) (TimingEstimate, error) {
	if originalSize <= 0 || storedSize <= 0 || frequencyHz == 0 || c.CompGBps <= 0 || c.DecompGBps <= 0 || math.IsNaN(c.CompGBps) || math.IsNaN(c.DecompGBps) || math.IsInf(c.CompGBps, 0) || math.IsInf(c.DecompGBps, 0) {
		return TimingEstimate{}, fmt.Errorf("invalid calibration, sizes or frequency")
	}
	cycles := func(rate float64) float64 {
		return math.Ceil(float64(originalSize) * float64(frequencyHz) / (rate * 1e9))
	}
	comp, dec := cycles(c.CompGBps), cycles(c.DecompGBps)
	if comp >= math.Exp2(64) || dec >= math.Exp2(64) {
		return TimingEstimate{}, fmt.Errorf("cycle count overflow")
	}
	return TimingEstimate{uint64(comp), uint64(dec), uint64(originalSize), uint64(storedSize), uint64(storedSize), uint64(originalSize)}, nil
}

func CyclesToMicroseconds(cycles, frequencyHz uint64) float64 {
	return float64(cycles) * 1e6 / float64(frequencyHz)
}
