// Package ppc is LIBRA's standalone coordinator. Decisions are logical proposals,
// never simulator allocations, mappings, transfers, or completed prefetches.
package ppc

import (
	"encoding/json"
	"fmt"
	"math/big"
	"sort"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
)

// Duration and Costs require identical units and explicit evidence provenance.
type Duration struct {
	Value uint64
	Unit  string
}
type Costs struct {
	Remote, Migration Duration
	Evidence          string
}

// Tier1DiagnosticCosts is the bounded P2R fixture, not universal calibration.
func Tier1DiagnosticCosts() *Costs {
	return &Costs{Remote: Duration{370, "ns"}, Migration: Duration{4648, "ns"}, Evidence: "p2r_bounded_serial_fixture"}
}

// Equation2 uses raw remote latency and exact signed wide arithmetic.
func Equation2(c Costs, source, destination uint64) (string, bool, error) {
	if e := c.validate(); e != nil {
		return "", false, e
	}
	diff := new(big.Int).Sub(new(big.Int).SetUint64(destination), new(big.Int).SetUint64(source))
	benefit := new(big.Int).Mul(new(big.Int).SetUint64(c.Remote.Value), diff)
	return benefit.String(), benefit.Cmp(new(big.Int).SetUint64(c.Migration.Value)) > 0, nil
}
func (c Costs) validate() error {
	if c.Remote.Unit != c.Migration.Unit || (c.Remote.Unit != "ns" && c.Remote.Unit != "ps" && c.Remote.Unit != "s") || c.Remote.Value == 0 || c.Migration.Value == 0 || c.Evidence == "" {
		return fmt.Errorf("invalid same-unit cost evidence")
	}
	return nil
}

// 2-bit PTE/PDE Compressibility Hint encoding (locked across PMC, Estimator, and PPC):
//
//	0b00 (0): Untested         - no compressibility observation yet
//	0b01 (1): Incompressible   - bypass SDMA compressor (0 ns), prefer RDMA in LIBRA
//	0b10 (2): Moderate         - 20%-60% flit reduction (1.25x-2.5x)
//	0b11 (3): High             - >=60% flit reduction (>=2.5x)
const (
	HintUntested       uint8 = 0
	HintIncompressible uint8 = 1
	HintModerate       uint8 = 2
	HintHigh           uint8 = 3
)

// CompressibilityConfig enables closed-loop 2-bit PTE/PDE compressibility
// feedback in LIBRA's Equation 2 cost-benefit decision.
type CompressibilityConfig struct {
	Enabled                    bool
	ModerateScaleNum           uint64  // default 50 (0.50x C_mig for HintModerate 10)
	HighScaleNum               uint64  // default 25 (0.25x C_mig for HintHigh 11)
	IncompressibleScaleNum     uint64  // default 200 (2.00x C_mig for HintIncompressible 01 when bypassing)
	ScaleDen                   uint64  // default 100
	BypassIncompressibleToRDMA bool    // raise threshold on HintIncompressible (01) to prefer Direct RDMA
	CongestionGateEnabled      bool    // couple 89-FF Congestion Gate to 2-bit PTE C_mig lowering
	CongestionMinPages         uint64  // min distinct remote pages per requester GPU in sliding window (default 4)
	CongestionWindowS          float64 // sliding window in seconds (default 100e-6 = 100 us)
}

// CompressedPoolConfig configures the Unified CompFetch-SDMA Local HBM
// Compressed Victim Pool + Elastic Reclamation under strict Equal-Total-VRAM parity.
type CompressedPoolConfig struct {
	Enabled              bool
	ExtentBytes          uint64 // sub-page HBM extent granularity (default 512 B)
	ExtentsPerFrame      uint64 // extents per 4 KiB physical HBM frame (default 8)
	MinCompressedExtents uint64 // minimum extents for a compressed page (default 2 = 1 KiB = 0.25 frame)
	StagingFrames        uint64 // double-buffered unpack staging frames deducted when pool active (default 2)
	MetadataBytesPerPage uint64 // extent-directory metadata per compressed page (default 16 B)
}

// DefaultCompressedPoolConfig returns calibrated 512 B extent pool parameters.
func DefaultCompressedPoolConfig() CompressedPoolConfig {
	return CompressedPoolConfig{
		Enabled:              true,
		ExtentBytes:          512,
		ExtentsPerFrame:      8,
		MinCompressedExtents: 2,
		StagingFrames:        2,
		MetadataBytesPerPage: 16,
	}
}

// DefaultCompressibilityConfig returns calibrated closed-loop 2-bit PTE feedback parameters.
func DefaultCompressibilityConfig() CompressibilityConfig {
	return CompressibilityConfig{
		Enabled:                    true,
		ModerateScaleNum:           50,
		HighScaleNum:               25,
		IncompressibleScaleNum:     200,
		ScaleDen:                   100,
		BypassIncompressibleToRDMA: true,
	}
}

// GRITConfig configures the reactive GRIT (HPCA '24) page placement baseline.
type GRITConfig struct {
	FaultThreshold         uint64 // remote fault count to trigger reactive decision (default 4, HPCA '24 Sec. V-B & Fig. 21)
	AccessCounterThreshold uint64 // write/access counter threshold for migration gating (default 256, HPCA '24 Table I)
	NeighborGroupPages     uint64 // neighboring-aware prediction group size in 4 KiB pages (default 8, HPCA '24 Sec. V-D)
	ThrashLimit            uint64 // deprecated legacy field retained for backwards compatibility; ignored by GRIT
	PACacheEntries         int    // bounded PA-Cache table size (default 64 entries, ~352 B; evictions write back to paTable)
	AllowDuplicateRO       bool   // legacy flag retained for backwards compatibility; single-owner MMU uses non-destructive MapRemotePTEOnly
}

// DefaultGRITConfig returns faithful GRIT (HPCA '24) PA-Cache parameters.
func DefaultGRITConfig() GRITConfig {
	return GRITConfig{
		FaultThreshold:         4,
		AccessCounterThreshold: 256,
		NeighborGroupPages:     8,
		PACacheEntries:         64,
		AllowDuplicateRO:       false,
	}
}

// Config scopes actual GPU IDs, bounded storage, and logical maintenance.
type Config struct {
	GPUs                              []int
	CUs                               int
	MaxVPN, CountMax                  uint64
	MaxPages, MaxRequests, MaxActions int
	DecayShift                        uint
	Costs                             *Costs
	Policy                            string // "" or "libra" (default), or "grit" (HPCA '24 baseline)
	Compressibility                   CompressibilityConfig
	CompressedPool                    CompressedPoolConfig
	GRIT                              GRITConfig
}

func DefaultConfig() Config {
	return Config{GPUs: []int{1, 2}, CUs: 64, MaxVPN: (1 << 36) - 1, CountMax: 255, MaxPages: 4096, MaxRequests: 100000, MaxActions: 100000, DecayShift: 1}
}
func (c Config) validate() error {
	if len(c.GPUs) == 0 || len(c.GPUs) > 8 || c.CUs < 1 || c.CountMax == 0 || c.MaxPages < 1 || c.MaxRequests < 1 || c.MaxActions < 1 || c.DecayShift > 63 {
		return fmt.Errorf("invalid coordinator bounds")
	}
	seen := map[int]bool{}
	for _, g := range c.GPUs {
		if g < 1 || seen[g] {
			return fmt.Errorf("invalid GPU set")
		}
		seen[g] = true
	}
	if c.Policy != "" && c.Policy != "libra" && c.Policy != "grit" {
		return fmt.Errorf("invalid coordinator policy %q", c.Policy)
	}
	if c.Costs != nil {
		return c.Costs.validate()
	}
	return nil
}

// PageKey is never VPN alone: two PIDs may use unrelated physical pages.
type PageKey struct{ PID, VPN uint64 }

// Ownership is an observed/explicitly supplied snapshot, not a migration proposal.
type Ownership struct {
	Page       PageKey
	Owner      *int
	Cause      mmp.Cause
	Evidence   string
	Reassigned bool
}

// Capacity is supplied evidence. Free pages exclude confirmed consumption but
// include pages reserved only by outstanding logical proposals.
type Capacity struct {
	GPU       int
	FreePages *uint64
	CanMap    *bool
	Cause     mmp.Cause
	Evidence  string
}
type capacityState struct {
	Capacity
	Reserved uint64
	pool     *poolState
}

// Estimate keeps unknown distinct from known zero and preserves its provenance.
type Estimate struct {
	Value    *uint64
	Evidence string
	Monitor  *mmp.MonitorEvidence
	Cause    mmp.Cause
	CU       int
}

// Request keeps the actual MMP event/source and the per-page role.
type Request struct {
	Event       mmp.Event
	Kind        mmp.TriggerKind
	Page        PageKey
	Speculative bool
	Reported    *uint64
	Invalidated string
}
type requestKey struct {
	mmp.Source
	Sequence uint64
	ID       string
	Kind     mmp.TriggerKind
}

// Action never implies actual movement or a completed PTE installation.
type Action string

const (
	Migrate          Action = "migrate"
	MapRemotePTEOnly Action = "map_remote_pte_only"
	NoOp             Action = "noop"
	Defer            Action = "defer"
	Reject           Action = "reject"
)

// Decision preserves original triggering identity plus processing cause.
type Decision struct {
	ID                    string
	Request               Request
	Cause                 mmp.Cause
	Action                Action
	Reason                string
	From                  *int
	To                    int
	Benefit               string
	CostUnit              string
	NeedsRequesterMapping bool
	RelatedPending        string
	UsedRequesterEstimate  *uint64
	UsedSourceEvidence     *Estimate `json:"used_source_evidence,omitempty"`
	CompressibilityHint    uint8     `json:"compressibility_hint,omitempty"`
	EffectiveMigrationCost uint64    `json:"effective_migration_cost,omitempty"`
	ReservedExtents        uint64    `json:"reserved_extents,omitempty"`
}

// Batch is the exact multi-page handoff result, with duplicate requests explicit.
type Batch struct {
	Source                mmp.Source
	Sequence              uint64
	RequestID             string
	Duplicate, Suppressed bool
	Entries               []Decision
}

// Outcome confirms only logical/offline state unless its external evidence
// establishes actual execution. This package never invokes a simulator.
type Outcome struct {
	DecisionID                      string
	Page                            PageKey
	Cause                           mmp.Cause
	Status                          string
	From, To                        int
	Evidence                        string
	SourceReleased, RequesterMapped bool
	CompressedBytes                 int // optional actual lossless compressed payload bytes from SDMA filter
}

// OutcomeResult distinguishes success from stale/duplicate acknowledgements.
type OutcomeResult struct {
	Status  string
	Owner   *int
	Waiting int
}

// PageState is returned only as a deep-copy inspection snapshot.
type PageState struct {
	Page                       PageKey
	Owner                      *int
	OwnerEvidence              string
	Revision                   uint64
	Demands                    map[int]Estimate
	RecentMigration, RecentUse bool
	Pending                    *Decision
	Waiting                    []Request
	Mappings                   map[int]uint64
	PhysicalRequest            string `json:",omitempty"` // native admission, not a new decision.
	CompressibilityHint        uint8  `json:"compressibility_hint,omitempty"`
	AwaitingHint               bool   `json:"awaiting_hint,omitempty"`
	AwaitingCapacity           bool   `json:"awaiting_capacity,omitempty"`
	AwaitingCapacityGPU        int    `json:"awaiting_capacity_gpu,omitempty"`
}

// Stats permits conservation checks without treating proposals as migrations.
type Stats struct{ Batches, SuppressedBatches, DuplicateBatches, RejectedBatches, InputPages, DuplicatePages, Evaluations, Proposals, MigrationProposals, MappingProposals, NoOps, Defers, Rejects, Confirmed, Failed, TimedOut, Cancelled, DuplicateOutcomes, StaleOutcomes, Resumed, Pending, Waiting, HintUnlockedMigrations, IncompressibleRDMABypass, PTECostGateBypassed, GRITReactiveMigrations, GRITDuplicateDecisions, GRITRemoteMapThrash, PoolVictimsCompacted, PoolElasticUncompFallbacks uint64 }
type record struct{ PageState }
type requestRecord struct {
	Fingerprint string
	Batch       Batch
}
type terminal struct{ Status, Fingerprint string }

func clone[T any](v T) T              { b, _ := json.Marshal(v); var out T; _ = json.Unmarshal(b, &out); return out }
func stringJSON(v interface{}) string { b, _ := json.Marshal(v); return string(b) }
func countCopy(v *uint64) *uint64 {
	if v == nil {
		return nil
	}
	n := *v
	return &n
}
func ownerCopy(v *int) *int {
	if v == nil {
		return nil
	}
	n := *v
	return &n
}
func keyOf(p mmp.Prediction) requestKey { return requestKey{p.Source, p.Sequence, p.RequestID, p.Kind} }
func batchCause(p mmp.Prediction) mmp.Cause {
	return mmp.Cause{Sequence: p.Sequence, TimeS: p.TimeS, ID: fmt.Sprintf("prediction:%d:%d:%d:%d:%s", p.PID, p.GPU, p.CU, p.Sequence, p.RequestID)}
}
func canonicalGPU(ids []int) []int { out := append([]int(nil), ids...); sort.Ints(out); return out }
