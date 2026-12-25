package trace

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/akita/v3/tracing"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"github.com/sarchlab/mgpusim/v3/timing/cu"
)

type Config struct {
	Enabled bool
	// DemandCompletions observes actual CU response retrieval. Opt-in P8Q
	// counters need a causal terminal event; default P3 streams are unchanged.
	DemandCompletions    bool
	PolicyEpochs         bool // actual proactive epoch observations; never demand faults.
	MaxRecords, MaxLinks uint64
	Writer               io.Writer
	// OnRecord is an optional synchronous read-only listener. It runs under
	// the collector lock on the serial event thread, after a successful write.
	// Never call collector methods or issue simulator work from this callback.
	// Errors make collection incomplete; they do not interrupt the simulator.
	OnRecord func(Record) error
}
type Summary struct {
	SupersededReceipts uint64            `json:"superseded_receipts"`
	Recorded           uint64            `json:"recorded"`
	Observed           map[string]uint64 `json:"observed_counts"`
	RecordedCounts     map[string]uint64 `json:"recorded_counts"`
	Truncated          bool              `json:"truncated"`
	Reason             string            `json:"reason"`
	Unattributed       uint64            `json:"unattributed"`
	Links              uint64            `json:"links"`
	Complete           bool              `json:"complete"`
	FarFaultsAvailable bool              `json:"far_faults_available"`
}

// origin is immutable after the native CU send; all descendants share it.
type origin struct {
	root           mem.AccessReq
	gpu, cu        int
	name, path, id string
	pid            uint32
	va             uint64
	write          bool
}
type node struct {
	replayedAs string // immediate retry, stored in this existing causal root link
	origin     *origin
	request    string
	va         uint64
}
type edge struct {
	parent, request string
	va              *uint64
}
type Collector struct {
	platform *runner.Platform
	edges    map[string]edge
	mu       sync.Mutex
	engine   sim.Engine
	cfg      Config
	enc      *json.Encoder
	links    map[string]node
	levels   map[string]string
	attached map[tracing.NamedHookable]bool
	stats    Summary
	err      error
	stopped  bool
	closed   bool
}
type hook struct{ fn func(sim.HookCtx) }
type boundTracer struct {
	c    *Collector
	name string
}

func (b *boundTracer) StartTask(t tracing.Task) { b.c.StartTask(t) }
func (b *boundTracer) StepTask(t tracing.Task)  { t.Where = b.name; b.c.StepTask(t) }
func (b *boundTracer) EndTask(t tracing.Task)   { b.c.EndTask(t) }

func (h *hook) Func(c sim.HookCtx) { h.fn(c) }

// Attach returns nil with no hooks or allocations when Enabled is false.
// It must be called before the engine starts. Observation supports serial mode.
func Attach(p *runner.Platform, cfg Config) (*Collector, error) {
	if !cfg.Enabled {
		return nil, nil
	}
	if cfg.Writer == nil || cfg.MaxRecords == 0 || cfg.MaxLinks == 0 {
		return nil, fmt.Errorf("tracing requires writer and positive record/link bounds")
	}
	if _, ok := p.Engine.(*sim.SerialEngine); !ok {
		return nil, fmt.Errorf("Phase 3 collector requires serial engine")
	}
	if p.Driver.Log2PageSize != 12 {
		return nil, fmt.Errorf("Phase 3 schema requires actual 4096-byte pages")
	}
	c := &Collector{platform: p, engine: p.Engine, cfg: cfg, enc: json.NewEncoder(cfg.Writer), links: map[string]node{}, levels: map[string]string{}, attached: map[tracing.NamedHookable]bool{}, stats: Summary{Observed: map[string]uint64{}, RecordedCounts: map[string]uint64{}}}
	for gi, g := range p.GPUs {
		for ci, component := range g.CUs {
			unit := component.(*cu.ComputeUnit)
			for path, port := range map[string]sim.Port{"vector": unit.ToVectorMem, "scalar": unit.ToScalarMem, "instruction": unit.ToInstMem} {
				source := origin{gpu: gi + 1, cu: ci, name: unit.Name(), path: path}
				originPort := port // Go 1.20 range variables are shared by closures.
				port.AcceptHook(&hook{func(h sim.HookCtx) {
					if cfg.DemandCompletions && h.Pos == sim.HookPosPortMsgRetrieve {
						if rsp, ok := h.Item.(mem.AccessRsp); ok {
							c.mu.Lock()
							defer c.mu.Unlock()
							if c.stopped {
								return
							}
							n, found := c.resolve(rsp.GetRspTo() + "_req_out")
							if !found {
								c.missing()
								return
							}
							root := c.links[n.origin.id+"_req_out"]
							if !CUAcceptsResponse(unit, source.path, rsp) || root.replayedAs != "" || n.origin.root != nil && n.origin.root.Meta().ID != rsp.GetRspTo() {
								// Native CU shadow replay supersedes this attempt. Its
								// handler cannot accept the old response as a completed demand.
								c.stats.SupersededReceipts++
								return
							}
							n.request, n.va = rsp.GetRspTo(), n.origin.va
							if fault, failed := rsp.(*mem.AccessFaultRsp); failed {
								c.emit(n, "demand_complete", "cu_memory_fault_retrieved", nil, nil, nil, nil, nil, originPort.Name(), fault.Fault)
							} else {
								c.emit(n, "demand_complete", "cu_memory_response_retrieved", nil, nil, nil, nil, nil, originPort.Name())
							}
						}
						return
					}
					if h.Pos != sim.HookPosPortMsgSend {
						return
					}
					req, ok := h.Item.(mem.AccessReq)
					if !ok {
						return
					}
					switch req.(type) {
					case *mem.ReadReq, *mem.WriteReq:
					default:
						return
					}
					c.mu.Lock()
					defer c.mu.Unlock()
					if c.stopped {
						return
					}
					o := source
					o.id = req.Meta().ID
					o.pid = uint32(req.GetPID())
					o.va = req.GetAddress()
					_, o.write = req.(*mem.WriteReq)
					o.root = req
					n := node{origin: &o, request: o.id, va: o.va}
					if oldID := mem.RetryOf(req); oldID != "" {
						key := oldID + "_req_out"
						if old, ok := c.links[key]; ok {
							old.replayedAs = o.id
							c.links[key] = old
						}
					}
					c.link(o.id+"_req_out", n)
					c.emit(n, "demand_access", "coalesced_cu_request", nil, nil, nil, nil, nil, originPort.Name())
				}})
			}
		}
		for _, group := range [][]runner.TraceableComponent{g.L1VCaches, g.L1SCaches, g.L1ICaches, g.L2Caches, g.L1VTLBs, g.L1STLBs, g.L1ITLBs, g.L2TLBs} {
			for _, component := range group {
				c.attach(component)
				if _, ok := component.(*tlb.TLB); ok {
					level := "L1"
					if strings.Contains(component.Name(), ".L2TLB") {
						level = "L2"
					}
					c.levels[component.Name()] = level
					name := component.Name()
					component.AcceptHook(&hook{func(h sim.HookCtx) {
						if h.Pos != vm.HookTranslationPermissionFailure {
							return
						}
						c.mu.Lock()
						defer c.mu.Unlock()
						if c.stopped {
							return
						}
						o := h.Item.(vm.VisibilityObservation)
						n, ok := c.resolve(o.Req.ID + "_req_out")
						if !ok {
							c.missing()
							return
						}
						n.request = o.Req.ID
						n.va = o.Req.VAddr
						owner, pa := o.Proof.Token.Owner, o.Proof.Token.PAddr
						class := "tier1_stationary_demand_visibility_not_paper_far_fault"
						if o.Proof.Token.Unified {
							class = "tier1_epoch_demand_visibility_not_paper_far_fault"
						}
						c.emit(n, "visibility_failure", class, &level, &owner, nil, nil, &pa, name, o.Proof)
					}})
					component.AcceptHook(&hook{func(h sim.HookCtx) {
						kind, class := "", ""
						switch h.Pos {
						case vm.HookTLBMiss:
							kind, class = "tlb_miss", "miss"
						case vm.HookTLBMerge:
							kind, class = "tlb_merge", "mshr-hit"
						default:
							return
						}
						c.mu.Lock()
						defer c.mu.Unlock()
						if c.stopped {
							return
						}
						o := h.Item.(vm.TLBObservation)
						if o.Rewalk {
							class = "pool-rewalk"
						}
						n, ok := c.resolve(o.Req.ID + "_req_out")
						if !ok {
							c.missing()
							return
						}
						n.request = o.Req.ID
						n.va = o.Req.VAddr
						var related *string
						if o.BottomReq != nil {
							related = &o.BottomReq.ID
						}
						c.emit(n, kind, class, &level, nil, nil, related, nil, name)
					}})

				}
			}
		}
		for _, port := range g.CommandProcessor.AddressTranslators {
			c.attach(port.Component().(tracing.NamedHookable))
		}
		c.attach(g.RDMAEngine)
	}
	mmu := p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component()
	c.attach(mmu.(tracing.NamedHookable))
	mmu.GetPortByName("Top").AcceptHook(&hook{func(h sim.HookCtx) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.stopped {
			return
		}
		if h.Pos == sim.HookPosPortMsgRetrieve {
			if req, ok := h.Item.(*vm.TranslationReq); ok {
				n, ok := c.resolve(req.ID + "_req_out")
				if !ok {
					c.missing()
					return
				}
				n.va = req.VAddr
				n.request = req.ID
				c.emit(n, "page_walk", "shared_mmu_walk_admitted", nil, nil, nil, nil, nil, mmu.Name())
			}
		}
		if h.Pos == sim.HookPosPortMsgSend {
			if rsp, ok := h.Item.(*vm.TranslationRsp); ok {
				if rsp.Fault != "" {
					return
				}
				n, ok := c.resolve(rsp.RespondTo + "_req_out")
				if !ok {
					c.missing()
					return
				}
				n.va = rsp.Page.VAddr
				n.request = rsp.RespondTo
				class := "local_demand_mapping"
				if rsp.Page.DeviceID != uint64(n.origin.gpu) {
					class = "remote_demand_mapping"
				}
				owner := rsp.Page.DeviceID
				physical := rsp.Page.PAddr
				c.emit(n, "pte_map", class, nil, nil, &owner, nil, &physical, mmu.Name())
			}
		}
	}})
	mmu.AcceptHook(&hook{func(h sim.HookCtx) {
		kind := ""
		switch h.Pos {
		case vm.HookMigrationTrigger:
			kind = "migration_trigger"
		case vm.HookMigrationStart:
			kind = "migration_start"
		case vm.HookMigrationComplete:
			kind = "migration_complete"
		default:
			return
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.stopped {
			return
		}
		o := h.Item.(vm.MigrationObservation)
		n, ok := c.resolve(o.Req.ID + "_req_out")
		if !ok {
			c.missing()
			return
		}
		n.va = o.Page.VAddr
		n.request = o.Req.ID
		owner := o.Page.DeviceID
		physical := o.Page.PAddr
		var before, after *uint64
		if kind == "migration_complete" {
			after = &owner
		} else {
			before = &owner
		}
		// Stock PageMigrationReqToDriver has no generated ID. The initiating
		// translation's real ID is the stable start/completion correlation token.
		related := &o.Req.ID
		if o.Epoch != nil {
			c.emit(n, kind, "stock_unified_on_demand_not_paper_far_fault", nil, before, after, related, &physical, mmu.Name(), *o.Epoch)
		} else {
			c.emit(n, kind, "stock_unified_on_demand_not_paper_far_fault", nil, before, after, related, &physical, mmu.Name())
		}
	}})
	mmu.AcceptHook(&hook{func(h sim.HookCtx) {
		kind := ""
		switch h.Pos {
		case vm.HookVisibilityFault:
			kind = "visibility_fault"
		case vm.HookVisibilityGrant:
			kind = "visibility_grant"
		case vm.HookVisibilityFailure:
			kind = "visibility_failure"
		default:
			return
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.stopped {
			return
		}
		o := h.Item.(vm.VisibilityObservation)
		n, ok := c.resolve(o.Req.ID + "_req_out")
		if !ok {
			c.missing()
			return
		}
		n.va = o.Req.VAddr
		n.request = o.Req.ID
		var before, after, pa *uint64
		if t := o.Proof.Token; t != nil {
			owner, physical := t.Owner, t.PAddr
			pa = &physical
			if kind == "visibility_grant" {
				after = &owner
			} else {
				before = &owner
			}
		}
		var related *string
		if o.Proof.ServiceID != "" {
			id := o.Proof.ServiceID
			related = &id
		}
		classification := "tier1_stationary_demand_visibility_not_paper_far_fault"
		if o.Proof.Token != nil && o.Proof.Token.Unified {
			classification = "tier1_epoch_demand_visibility_not_paper_far_fault"
		}
		c.emit(n, kind, classification, nil, before, after, related, pa, mmu.Name(), o.Proof)
	}})
	if cfg.PolicyEpochs {
		mmu.AcceptHook(&hook{func(h sim.HookCtx) { c.observePageAction(h) }})
	}
	mmu.AcceptHook(&hook{func(h sim.HookCtx) { c.observeEpoch(h, mmu.Name()) }})
	p.Driver.AcceptHook(&hook{func(h sim.HookCtx) { c.observeEpoch(h, p.Driver.Name()) }})
	return c, nil
}
func (c *Collector) observePageAction(h sim.HookCtx) {
	if h.Pos != vm.HookPageAction {
		return
	}
	o := h.Item.(vm.PageActionObservation)
	if o.Stage != "admitted" || o.Request.Kind != "migrate" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	n, ok := c.resolve(o.Request.PredictionRequestID + "_req_out")
	if !ok {
		c.missing()
		return
	}
	// A victim eviction back to its HomeOwner (active/executor.go) carries
	// Requester=Destination=home so MMU omits a spurious requester grant,
	// while remaining causally anchored to the triggering demand's
	// PredictionRequestID, CU, and PID.
	isEvict := strings.HasSuffix(o.Request.DecisionID, ":evict") && o.Request.Requester == o.Request.Destination
	if (!isEvict && uint64(n.origin.gpu) != o.Request.Requester) || uint64(n.origin.cu) != o.Request.CU || vm.PID(n.origin.pid) != o.Request.PID {
		c.missing()
		return
	}
	n.va = o.Request.VAddr
	n.request = o.Request.ID
	c.link(o.Request.ID+"_req_out", n)
}

func (c *Collector) attach(component tracing.NamedHookable) {
	if c.attached[component] {
		return
	}
	c.attached[component] = true
	tracing.CollectTrace(component, &boundTracer{c: c, name: component.Name()})
}
func (c *Collector) link(id string, n node) {
	if c.stopped {
		return
	}
	if _, ok := c.links[id]; !ok && uint64(len(c.links)+len(c.edges)) >= c.cfg.MaxLinks {
		c.stats.Truncated = true
		c.stats.Reason = "ancestry link limit"
		c.stopped = true
		return
	}
	c.links[id] = n
}
func (c *Collector) missing() {
	if c.closed {
		return
	}
	c.stats.Unattributed++
	c.stats.Truncated = true
	if c.stats.Reason == "" {
		c.stats.Reason = "missing request ancestry"
	}
}
func (c *Collector) emit(n node, kind, class string, level *string, before, after *uint64, related *string, physical *uint64, component string, proof ...interface{}) {
	if c.stopped {
		return
	}
	c.stats.Observed[kind]++
	if c.stats.Recorded >= c.cfg.MaxRecords {
		c.stats.Truncated = true
		if c.stats.Reason == "" {
			c.stats.Reason = "record limit"
		}
		return
	}
	va := n.va
	if kind != "demand_access" && kind != "remote_access" {
		va = va / 4096 * 4096
	}
	r := Record{SchemaVersion: Version, EventID: c.stats.Recorded + 1, Time: float64(c.engine.CurrentTime()), GPU: n.origin.gpu, CU: n.origin.cu, CUName: n.origin.name, PID: n.origin.pid, RequestID: n.request, RootID: n.origin.id, RelatedID: related, VA: va, VPN: va / 4096, PageBytes: 4096, Type: kind, Level: level, OwnerBefore: before, OwnerAfter: after, Write: &n.origin.write, Class: class, PhysicalAddress: physical, Path: n.origin.path, Component: component}
	if kind == "demand_access" {
		if parent := mem.RetryOf(n.origin.root); parent != "" {
			r.RetryOf = &parent
		}
	}
	if len(proof) > 0 {
		switch p := proof[0].(type) {
		case vm.VisibilityProof:
			r.SchemaVersion = 2
			r.Visibility = &p
		case vm.MigrationSnapshot:
			r.SchemaVersion = 3
			r.Migration = &p
		case string:
			r.SchemaVersion = 3
			r.Fault = &p
		default:
			panic("unknown observation proof")
		}
	}
	if c.platform != nil && c.platform.MigrationEpochs != nil && r.Visibility == nil {
		if _, b, found := c.platform.MigrationEpochs.Lookup(vm.PID(r.PID), r.VA/4096*4096); found {
			r.Mapping = &b
			r.SchemaVersion = 3
		}
	}
	if err := r.Validate(); err != nil {
		c.err = err
		c.stats.Truncated = true
		c.stats.Reason = "invalid observation"
		c.stopped = true
		return
	}
	if err := c.enc.Encode(r); err != nil {
		c.err = err
		c.stats.Truncated = true
		c.stats.Reason = "writer error"
		c.stopped = true
		return
	}
	c.stats.Recorded++
	c.stats.RecordedCounts[kind]++
	if c.cfg.OnRecord != nil {
		if err := c.cfg.OnRecord(r); err != nil {
			c.err = err
			c.stats.Truncated = true
			c.stats.Reason = "observation listener error"
			c.stopped = true
		}
	}
}
func (c *Collector) StartTask(t tracing.Task) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopped {
		return
	}
	if _, root := c.links[t.ID]; root {
		return
	}
	n, ok := c.resolve(t.ParentID)
	if !ok {
		if t.Kind != "req_out" && t.Kind != "req_in" && t.Kind != "cache_transaction" {
			return
		}
		if uint64(len(c.edges)+len(c.links)) >= c.cfg.MaxLinks {
			c.stats.Truncated = true
			c.stats.Reason = "ancestry link limit"
			c.stopped = true
			return
		}
		if c.edges == nil {
			c.edges = map[string]edge{}
		}
		e := edge{parent: t.ParentID}
		if r, ok := t.Detail.(*vm.TranslationReq); ok {
			e.request = r.ID
			va := r.VAddr
			e.va = &va
		}
		if r, ok := t.Detail.(mem.AccessReq); ok {
			e.request = r.Meta().ID
		}
		c.edges[t.ID] = e
		return
	}
	if req, ok := t.Detail.(*vm.TranslationReq); ok {
		n.request = req.ID
		n.va = req.VAddr
	}
	if req, ok := t.Detail.(mem.AccessReq); ok {
		n.request = req.Meta().ID
	}
	c.link(t.ID, n)
	if t.Kind == "req_out" && strings.HasSuffix(t.Where, ".InsideOut") {
		if req, ok := t.Detail.(mem.AccessReq); ok {
			pa := req.GetAddress()
			c.emit(n, "remote_access", "demand_rdma_transaction_representative", nil, nil, nil, nil, &pa, t.Where)
		}
	}
}
func (c *Collector) StepTask(t tracing.Task) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopped {
		return
	}
	level, ok := c.levels[t.Where]
	if !ok {
		return
	}
	for _, step := range t.Steps {
		kind := ""
		switch step.What {
		case "hit":
			kind = "tlb_hit"
		case "miss":
			continue
		case "mshr-hit":
			continue
		default:
			continue
		}
		n, ok := c.resolve(t.ID)
		if !ok {
			c.missing()
			continue
		}
		c.emit(n, kind, step.What, &level, nil, nil, nil, nil, t.Where)
	}
}
func (c *Collector) EndTask(tracing.Task) {} // Links persist only up to MaxLinks; no unbounded graph.
func (c *Collector) Finish() (Summary, error) {
	if c == nil {
		return Summary{Complete: true}, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		c.stats.Links = uint64(len(c.links) + len(c.edges))
	}
	c.stats.Complete = !c.stats.Truncated && c.err == nil
	b, _ := json.Marshal(c.stats)
	var copy Summary
	_ = json.Unmarshal(b, &copy)
	return copy, c.err
}

// Close releases only the read-only ancestry ledger after Finish has verified
// a complete recording. Callers must have finished all native work and must not
// run the engine again. Finish remains nonterminal for existing callers. The
// captured events and sealed summary remain available for independent replay.
// No physical request, native queue or allocation lifetime is modified here.
func (c *Collector) Close() error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	if !c.stats.Complete || c.stats.Truncated || c.err != nil {
		return fmt.Errorf("cannot close unverified trace recording")
	}
	c.closed, c.stopped = true, true
	c.links, c.edges = nil, nil
	return nil
}

// Native TLB fetch announces a child before its incoming parent task. Resolve
// explicit request ancestry lazily without source guesses or event reordering.
func (c *Collector) resolve(id string) (node, bool) {
	var chain []edge
	seen := map[string]bool{}
	for depth := 0; depth < 256; depth++ {
		if n, ok := c.links[id]; ok {
			for i := len(chain) - 1; i >= 0; i-- {
				e := chain[i]
				if e.request != "" {
					n.request = e.request
				}
				if e.va != nil {
					n.va = *e.va
				}
			}
			return n, true
		}
		if seen[id] {
			return node{}, false
		}
		seen[id] = true
		e, ok := c.edges[id]
		if !ok {
			return node{}, false
		}
		chain = append(chain, e)
		id = e.parent
	}
	return node{}, false
}
