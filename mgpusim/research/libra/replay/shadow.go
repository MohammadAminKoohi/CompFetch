package replay

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"sort"

	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/traceadapter"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
)

// ShadowConfig is the Phase 7 capture/replay contract. No active executor exists.
// Component parameters are explicit; unknown costs/capacity remain unavailable.
type ShadowConfig struct {
	Version         int
	Mode            string
	Trace           traceadapter.Config
	Proxy           bool
	MaxAudit        uint64
	MaxAuditBytes   uint64
	MaxAuxPerRecord int
	MMP             mmp.Config
	Estimator       estimator.Config
	PPC             ppc.Config
}

func DefaultShadowConfig(gpus []int) ShadowConfig {
	e, p := estimator.DefaultConfig(), ppc.DefaultConfig()
	e.GPUs = append([]int(nil), gpus...)
	p.GPUs = append([]int(nil), gpus...)
	return ShadowConfig{Version: 1, Mode: "native_observed", Trace: traceadapter.Config{Selection: traceadapter.Data, TriggerMode: traceadapter.StockTriggers, MaxRecords: 100000}, MaxAudit: 500000, MaxAuditBytes: 256 * 1024 * 1024, MaxAuxPerRecord: 64, MMP: mmp.DefaultConfig(), Estimator: e, PPC: p}
}

// ShadowFrame preserves every auxiliary operation in its actual causal stage.
// Operations are not architectural records. No future record is available here.
type ShadowFrame struct {
	Version       int         `json:"version"`
	Record        lt.Record   `json:"record"`
	Before        []Operation `json:"before"`
	AfterLearning []Operation `json:"after_learning"`
	After         []Operation `json:"after"`
}

// ShadowState is an independent deep-copy snapshot for exact same-stream parity.
type ShadowState struct {
	NativeBindings []pipeline.NativeBinding `json:",omitempty"`
	Trace          traceadapter.Summary
	Estimator      estimator.Stats
	PPC            ppc.Stats
	MMAT           []mmp.CUState
	Pages          []ppc.PageState
	Capacities     []ShadowCapacity
	Incarnations   map[uint64]uint64
	AuditRecords   uint64
	AuditSHA256    string
}
type ShadowCapacity struct {
	GPU      int
	Value    *ppc.Capacity
	Reserved uint64
	Known    bool
}

// ShadowSession owns ONE original predictor, estimator and PPC via Connection.
// It is serial, bounded, fail-stop and never calls any simulator action API.
type ShadowSession struct {
	connection   *pipeline.Connection
	stream       *traceadapter.Stream
	cfg          ShadowConfig
	ctx          context.Context
	emit         func(pipeline.Audit) error
	hash         hash.Hash
	audit        uint64
	auditBytes   uint64
	sources      map[mmp.Source]bool
	pages        map[ppc.PageKey]bool
	incarnations map[uint64]uint64
	frame        ShadowFrame
	provider     func(string, lt.Record) ([]Operation, error)
	err          error
	auxIDs       map[string]bool
	validator    *lt.Validator
}

func NewShadowSession(ctx context.Context, cfg ShadowConfig, emit func(pipeline.Audit) error) (*ShadowSession, error) {
	if ctx == nil || cfg.Version != 1 || cfg.MaxAudit < 1 || cfg.MaxAudit > 1000000 || cfg.MaxAuditBytes < 1 || cfg.MaxAuditBytes > 512*1024*1024 || cfg.Trace.MaxRecords < 1 || cfg.Trace.MaxRecords > 1000000 || cfg.MaxAuxPerRecord < 1 || cfg.MaxAuxPerRecord > 256 {
		return nil, fmt.Errorf("invalid shadow bounds/version/context")
	}
	if cfg.Mode != "native_observed" && cfg.Mode != "controlled_diagnostic" {
		return nil, fmt.Errorf("unsupported shadow mode")
	}
	if (cfg.Mode == "native_observed" && cfg.Trace.TriggerMode != traceadapter.StockTriggers && cfg.Trace.TriggerMode != traceadapter.VisibilityTriggers && cfg.Trace.TriggerMode != traceadapter.VisibilityAndStock) || (cfg.Mode == "controlled_diagnostic" && cfg.Trace.TriggerMode != traceadapter.SyntheticFirstMiss) {
		return nil, fmt.Errorf("shadow mode/trigger mismatch")
	}
	if cfg.Proxy && cfg.Estimator.Label != mmp.Tier1DemandProxy {
		return nil, fmt.Errorf("proxy requires existing explicitly labeled demand evidence")
	}
	if cfg.MMP.CUsPerGPU != cfg.Estimator.CUs || cfg.MMP.MaxVPN != cfg.Estimator.MaxVPN || cfg.MMP.AccessMax != cfg.PPC.CountMax {
		return nil, fmt.Errorf("MMP/estimator/PPC scope mismatch")
	}
	for _, gpu := range cfg.PPC.GPUs {
		if gpu > cfg.MMP.MaxGPUs {
			return nil, fmt.Errorf("MMP GPU scope mismatch")
		}
	}
	// Freeze caller-owned slices/pointers so a later mutation cannot change the
	// effective live configuration or costs after capture has begun.
	b, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(b, &cfg); err != nil {
		return nil, err
	}
	s := &ShadowSession{cfg: cfg, ctx: ctx, emit: emit, hash: sha256.New(), sources: map[mmp.Source]bool{}, pages: map[ppc.PageKey]bool{}, incarnations: map[uint64]uint64{}, auxIDs: map[string]bool{}, validator: lt.NewValidator()}
	p, err := mmp.New(cfg.MMP)
	if err != nil {
		return nil, err
	}
	s.connection, err = pipeline.New(p, pipeline.Config{Enabled: true, Monitoring: true, DemandProxy: cfg.Proxy}, cfg.Estimator, cfg.PPC, s.log)
	if err != nil {
		return nil, err
	}
	s.stream, err = s.connection.NewTraceStream(cfg.Trace, pipeline.TraceOptions{
		InvalidateOnMigrationTrigger: true,
		BeforeRecord: func(r lt.Record) error {
			if err := s.log(pipeline.Audit{Kind: "live_record", Cause: shadowCause(r, "record"), Data: r}); err != nil {
				return err
			}
			return s.stage("before")
		},
		AfterLearning: func(r lt.Record, l mmp.Learning) error { return s.stage("after_learning") },
		AfterRecord:   func(r lt.Record) error { return s.stage("after") },
	}, func(h pipeline.Handoff) error {
		if h.Prediction.Initiating != nil {
			s.pages[ppc.PageKey{PID: h.Prediction.PID, VPN: h.Prediction.Initiating.VPN}] = true
		}
		for _, v := range h.Prediction.Candidates {
			s.pages[ppc.PageKey{PID: h.Prediction.PID, VPN: v.VPN}] = true
		}
		return nil
	})
	return s, err
}

func shadowCause(r lt.Record, kind string) mmp.Cause {
	return mmp.Cause{ID: fmt.Sprintf("p7:%d:%s", r.EventID, kind), Sequence: r.EventID, TimeS: r.Time}
}

func (s *ShadowSession) log(a pipeline.Audit) error {
	if err := checkContext(s.ctx); err != nil {
		return err
	}
	if s.audit >= s.cfg.MaxAudit {
		return fmt.Errorf("shadow audit limit")
	}
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if uint64(len(b)) > s.cfg.MaxAuditBytes-s.auditBytes {
		return fmt.Errorf("shadow audit byte bound")
	}
	if s.emit != nil {
		if err = s.emit(a); err != nil {
			return err
		}
	}
	_, _ = s.hash.Write(b)
	s.audit++
	s.auditBytes += uint64(len(b))
	if h, ok := a.Data.(pipeline.Handoff); ok {
		if h.Prediction.Initiating != nil {
			s.pages[ppc.PageKey{PID: h.Prediction.PID, VPN: h.Prediction.Initiating.VPN}] = true
		}
		for _, v := range h.Prediction.Candidates {
			s.pages[ppc.PageKey{PID: h.Prediction.PID, VPN: v.VPN}] = true
		}
	}
	return nil
}

// Push consumes an already authentic live record immediately, with optional
// read-only evidence supplied at each causal boundary. Capture its returned frame.
func (s *ShadowSession) Push(r lt.Record, provider func(string, lt.Record) ([]Operation, error)) (ShadowFrame, error) {
	if s.err != nil {
		return ShadowFrame{}, s.err
	}
	if err := checkContext(s.ctx); err != nil {
		s.err = err
		return ShadowFrame{}, err
	}
	if err := s.validator.Process(r); err != nil {
		s.err = err
		return ShadowFrame{}, err
	}
	s.frame = ShadowFrame{Version: 1, Record: r}
	s.provider = provider
	s.sources[mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}] = true
	s.pages[ppc.PageKey{PID: uint64(r.PID), VPN: r.VPN}] = true
	if _, ok := s.incarnations[uint64(r.PID)]; !ok {
		s.incarnations[uint64(r.PID)] = 1
	}
	s.err = s.stream.Process(r)
	s.provider = nil
	return s.frame, s.err
}

// ValidateEnd refuses a successful capture ending inside an observed migration.
func (s *ShadowSession) ValidateEnd() error {
	if s.err != nil {
		return s.err
	}
	return s.validator.Finish()
}

func (s *ShadowSession) stage(stage string) error {
	var ops []Operation
	if s.provider != nil {
		var err error
		ops, err = s.provider(stage, s.frame.Record)
		if err != nil {
			return err
		}
	}
	if len(ops)+len(s.frame.Before)+len(s.frame.AfterLearning)+len(s.frame.After) > s.cfg.MaxAuxPerRecord {
		return fmt.Errorf("shadow auxiliary bound")
	}
	// Freeze evidence at this boundary, before a provider reuses mutable values
	// in a later callback. Bound serialized sidecars before allocating a copy.
	b, err := json.Marshal(ops)
	if err != nil {
		return err
	}
	if len(b) > 128*1024 {
		return fmt.Errorf("shadow auxiliary byte bound")
	}
	if err = json.Unmarshal(b, &ops); err != nil {
		return err
	}
	for _, op := range ops {
		if err := s.apply(stage, op); err != nil {
			return err
		}
	}
	switch stage {
	case "before":
		s.frame.Before = ops
	case "after_learning":
		s.frame.AfterLearning = ops
	case "after":
		s.frame.After = ops
	}
	return nil
}

func (s *ShadowSession) apply(stage string, o Operation) error {
	r := s.frame.Record
	if o.Stage != stage || o.Cause.Sequence != r.EventID || o.Cause.TimeS != r.Time || o.Cause.ID == "" {
		return fmt.Errorf("shadow operation causal mismatch")
	}
	if o.Kind != "maintenance" && o.Kind != "ppc_maintenance" && (o.ClearMonitors || o.ClearTriggers) {
		return fmt.Errorf("maintenance flags on unrelated operation")
	}
	if s.auxIDs[o.Cause.ID] {
		return fmt.Errorf("duplicate shadow auxiliary identity")
	}
	s.auxIDs[o.Cause.ID] = true
	controlled := s.cfg.Mode == "controlled_diagnostic" && o.Origin == "synthetic_fixture"
	life := o.Origin == "shadow_lifecycle"
	snapshot := o.Origin == "live_serial_snapshot"
	// Reject extraneous payloads as well as success/learning/checkpoint operations.
	payload := 0
	for _, b := range []bool{o.Event != nil, o.Trigger != nil, o.Observation != nil, o.Owner != nil, o.Capacity != nil, o.Outcome != nil, o.Page != nil, o.PID != 0, o.Epoch != 0} {
		if b {
			payload++
		}
	}
	if payload != 1 || o.Way != 0 || o.Write {
		return fmt.Errorf("ambiguous shadow operation payload")
	}
	if err := s.log(pipeline.Audit{Kind: "auxiliary", Cause: o.Cause, Data: o}); err != nil {
		return err
	}
	switch o.Kind {
	case "owner":
		if o.Owner == nil || (!snapshot && !controlled) || o.Owner.Cause != o.Cause {
			return fmt.Errorf("invalid shadow owner evidence")
		}
		if snapshot && o.Owner.Page != (ppc.PageKey{PID: uint64(r.PID), VPN: r.VPN}) {
			return fmt.Errorf("snapshot is unrelated to current authentic page")
		}
		s.pages[o.Owner.Page] = true
		return s.connection.Owner(*o.Owner)
	case "capacity":
		if o.Capacity == nil || (!snapshot && !controlled) || o.Capacity.Cause != o.Cause {
			return fmt.Errorf("invalid shadow capacity evidence")
		}
		return s.connection.Capacity(*o.Capacity)
	case "observe":
		if !controlled || o.Observation == nil || o.Observation.Cause != o.Cause || o.Observation.Label != mmp.SyntheticThreshold || o.Observation.Origin != (mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}) {
			return fmt.Errorf("synthetic observation requires controlled mode and label")
		}
		_, err := s.connection.Observe(*o.Observation)
		return err
	case "trigger":
		if !controlled || o.Trigger == nil || o.Trigger.Kind != mmp.Synthetic || o.Trigger.Sequence != r.EventID || o.Trigger.TimeS != r.Time || o.Trigger.PID != uint64(r.PID) || o.Trigger.GPU != r.GPU || o.Trigger.CU != r.CU || o.Trigger.RequestID != r.RequestID || o.Trigger.VPN != r.VPN {
			return fmt.Errorf("invalid synthetic logical trigger")
		}
		_, err := s.connection.Trigger(*o.Trigger, "")
		return err
	case "outcome":
		if !life || o.Outcome == nil || o.Outcome.Cause != o.Cause || (o.Outcome.Status != "cancel" && o.Outcome.Status != "timeout" && o.Outcome.Status != "failure") || o.Outcome.Evidence != "shadow_nonexecuted" {
			return fmt.Errorf("shadow cannot confirm physical execution")
		}
		_, err := s.connection.Outcome(*o.Outcome)
		return err
	case "resume":
		if !life || o.Page == nil {
			return fmt.Errorf("invalid shadow resume")
		}
		d, err := s.connection.PPC.Resume(*o.Page, o.Cause)
		if err != nil {
			return err
		}
		return s.log(pipeline.Audit{Kind: "resume", Cause: o.Cause, Data: d})
	case "maintenance":
		if !life || o.Epoch == 0 {
			return fmt.Errorf("invalid shadow maintenance")
		}
		return s.connection.Maintenance(o.Epoch, o.Cause, o.ClearMonitors, o.ClearTriggers)
	case "ppc_maintenance":
		if !life || o.Epoch == 0 || o.ClearMonitors {
			return fmt.Errorf("invalid PPC-only shadow maintenance")
		}
		return s.connection.PPCMaintenance(o.Epoch, o.Cause, o.ClearTriggers)
	case "reset_process":
		if !life || o.PID == 0 {
			return fmt.Errorf("invalid shadow process reset")
		}
		if err := s.connection.ResetProcess(o.PID, o.Cause); err != nil {
			return err
		}
		s.incarnations[o.PID]++
		return s.log(pipeline.Audit{Kind: "process_reset", Cause: o.Cause, Data: s.incarnations[o.PID]})
	case "reset":
		if !life || o.PID != uint64(r.PID) {
			return fmt.Errorf("invalid shadow workload reset")
		}
		if err := s.connection.Reset(o.Cause); err != nil {
			return err
		}
		for pid := range s.incarnations {
			s.incarnations[pid]++
		}
		return s.log(pipeline.Audit{Kind: "workload_reset", Cause: o.Cause, Data: s.incarnations})
	default:
		return fmt.Errorf("unsupported shadow auxiliary operation %q", o.Kind)
	}
}

// State never exposes mutable component state. Hash covers the exact audit order.
func (s *ShadowSession) State() ShadowState {
	out := ShadowState{NativeBindings: s.connection.NativeBindings(), Trace: s.stream.Summary(), Estimator: s.connection.Estimator.Snapshot(), PPC: s.connection.PPC.SnapshotStats(), Incarnations: s.incarnations, AuditRecords: s.audit, AuditSHA256: hex.EncodeToString(s.hash.Sum(nil))}
	for source := range s.sources {
		if v, ok := s.connection.MMP.Snapshot(source); ok {
			out.MMAT = append(out.MMAT, v)
		}
	}
	sort.Slice(out.MMAT, func(i, j int) bool {
		a, b := out.MMAT[i].Source, out.MMAT[j].Source
		if a.PID != b.PID {
			return a.PID < b.PID
		}
		if a.GPU != b.GPU {
			return a.GPU < b.GPU
		}
		return a.CU < b.CU
	})
	for key := range s.pages {
		if v, ok := s.connection.PPC.Snapshot(key); ok {
			out.Pages = append(out.Pages, v)
		}
	}
	sort.Slice(out.Pages, func(i, j int) bool {
		a, b := out.Pages[i].Page, out.Pages[j].Page
		return a.PID < b.PID || a.PID == b.PID && a.VPN < b.VPN
	})
	for _, g := range s.cfg.PPC.GPUs {
		v, n, ok := s.connection.PPC.CapacitySnapshot(g)
		var value *ppc.Capacity
		if ok {
			value = &v
		}
		out.Capacities = append(out.Capacities, ShadowCapacity{g, value, n, ok})
	}
	b, _ := json.Marshal(out)
	var copy ShadowState
	_ = json.Unmarshal(b, &copy)
	return copy
}
