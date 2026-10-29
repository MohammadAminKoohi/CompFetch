// Package mmp implements LIBRA's standalone Multi-way Multi-stride Prefetcher.
// It generates candidates only: no simulator, migration, or prefetch operations.
package mmp

import (
	"fmt"
	"math"
)

// TiePolicy orders equally eligible physical slots, independent of Go maps.
type TiePolicy string

const (
	LowestSlot  TiePolicy = "lowest_slot"
	HighestSlot TiePolicy = "highest_slot"
)

// Config separates paper parameters from bounded functional-model assumptions.
// CounterPolicy currently supports saturate only; no implicit decay occurs.
type Config struct {
	Ways, Strides                  int
	WayDistance                    uint64
	DepthThresholdPercent          uint64
	MinStride, MaxStride           int64
	StrideCounterMax, AccessMax    uint64
	CounterPolicy                  string
	WayTie, StrideTie              TiePolicy
	MinVPN, MaxVPN                 uint64
	MaxGPUs, CUsPerGPU             int
	MaxContexts, MaxObservedMisses int
	TriggerCapacity                int    // Per GPU, shared across CUs and PID-tagged.
	TriggerClearInterval           uint64 // Caller-supplied epochs; 0 means explicit clearing.
}

// DefaultConfig uses IV-B's four ways/four strides and logical field widths.
// Signed stride encoding, tie rules, capacities and explicit-only clearing are
// documented assumptions; Section IV-F's differing widths are not area claims.
func DefaultConfig() Config {
	return Config{Ways: 4, Strides: 4, WayDistance: 512, DepthThresholdPercent: 25,
		MinStride: -32, MaxStride: 31, StrideCounterMax: 63, AccessMax: 255,
		CounterPolicy: "saturate", WayTie: LowestSlot, StrideTie: LowestSlot,
		MaxVPN: (1 << 36) - 1, MaxGPUs: 32, CUsPerGPU: 64,
		MaxContexts: 4096, MaxObservedMisses: 1000000, TriggerCapacity: 1024}
}

// Validate rejects unsafe arithmetic, unsupported policies and invalid bounds.
func (c Config) Validate() error {
	if c.Ways < 1 || c.Ways > 4 || c.Strides < 1 || c.Strides > 4 || c.WayDistance == 0 {
		return fmt.Errorf("require 1..4 ways/strides and positive way distance")
	}
	if c.DepthThresholdPercent < 1 || c.DepthThresholdPercent > 100 {
		return fmt.Errorf("depth threshold must be 1..100 percent")
	}
	if c.MinStride == math.MinInt64 || c.MinStride > c.MaxStride {
		return fmt.Errorf("invalid signed stride range")
	}
	// Products count*100 and total*threshold must remain exact in uint64.
	if c.StrideCounterMax == 0 || c.StrideCounterMax > math.MaxUint64/(uint64(c.Strides)*100) || c.AccessMax == 0 {
		return fmt.Errorf("unsafe counter bounds")
	}
	if c.CounterPolicy != "saturate" || !validTie(c.WayTie) || !validTie(c.StrideTie) {
		return fmt.Errorf("unsupported counter or tie policy")
	}
	if c.MinVPN > c.MaxVPN || c.MaxGPUs < 1 || c.MaxGPUs > 1024 || c.CUsPerGPU < 1 || c.CUsPerGPU > 4096 || c.MaxContexts < 1 || c.MaxObservedMisses < 1 || c.TriggerCapacity < 1 {
		return fmt.Errorf("invalid address, identity or capacity bounds")
	}
	return nil
}

func validTie(t TiePolicy) bool { return t == LowestSlot || t == HighestSlot }
func preferred(t TiePolicy, a, b int) bool {
	return b < 0 || (t == LowestSlot && a < b) || (t == HighestSlot && a > b)
}
