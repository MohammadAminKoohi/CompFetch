// Package libra contains Phase 2 validation fixtures, not a LIBRA policy.
package libra

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"github.com/sarchlab/mgpusim/v3/timing/cu"
	pmc "github.com/sarchlab/mgpusim/v3/timing/pagemigrationcontroller"
	"github.com/sarchlab/mgpusim/v3/timing/rob"
)

const pageBytes = 4096

type hook struct{ fn func(sim.HookCtx) }

func (h *hook) Func(c sim.HookCtx) { h.fn(c) }

type action struct {
	*sim.EventBase
	fn func()
}

func (a *action) Handle(sim.Event) error { a.fn(); return nil }

type event struct {
	Seq                                     int
	NS                                      float64
	Port, Action, Type, ID, RspTo, Src, Dst string
	Address, Bytes                          uint64
	DataSHA256                              string   `json:",omitempty"`
	Page                                    *vm.Page `json:",omitempty"`
}
type operation struct {
	Name                string
	GPU                 int
	Offset              uint64
	Write               bool
	AdmitNS, CompleteNS float64
	Completions         int
	SendIDs             []string
	Expected            []byte
	Received            []byte
	req                 mem.AccessReq
}
type state struct {
	NS     float64
	Memory driver.MemoryInspection
}
type result struct {
	Test, Status, Boundary string
	PageBytes              int
	Initial, Final         driver.MemoryInspection
	States                 []state
	Events                 []event
	Operations             []*operation
	Checks                 []string
	Failures               []string
	Metrics                map[string]interface{}
}
type fixture struct {
	t        *testing.T
	p        *runner.Platform
	ctx      *driver.Context
	addr     driver.Ptr
	pid      vm.PID
	r        result
	ops      map[mem.AccessReq]*operation
	ids      map[string]*operation
	ports    map[sim.Port]bool
	after    func(event)
	deadline sim.VTimeInSec
}

func pattern(seed int) []byte {
	b := make([]byte, pageBytes)
	for i := range b {
		b[i] = byte((i*37+(i/64)*19+seed*53)%251 + 1)
	}
	return b
}
func (f *fixture) now() float64 { return float64(f.p.Engine.CurrentTime()) * 1e9 }
func (f *fixture) check(ok bool, name string) {
	f.t.Helper()
	if ok {
		f.r.Checks = append(f.r.Checks, name)
		return
	}
	f.r.Failures = append(f.r.Failures, name)
	f.t.Error(name)
}
func newFixture(t *testing.T, unified bool) *fixture {
	return newFixtureGPUs(t, unified, 2)
}

// Parameterized admission preserves the original two-GPU fixture and assertions.
func newFixtureGPUs(t *testing.T, unified bool, numGPUs int, edits ...func(runner.R9NanoPlatformBuilder) runner.R9NanoPlatformBuilder) *fixture {
	return newFixtureConfigured(t, unified, numGPUs, nil, edits...)
}

func newFixtureConfigured(t *testing.T, unified bool, numGPUs int, setup func(*runner.Platform), edits ...func(runner.R9NanoPlatformBuilder) runner.R9NanoPlatformBuilder) *fixture {
	f := &fixture{t: t, ops: map[mem.AccessReq]*operation{}, ids: map[string]*operation{}, ports: map[sim.Port]bool{}}
	f.r = result{Test: t.Name(), Status: "PASS", PageBytes: pageBytes,
		Boundary: "synthetic coalesced requests at stock CU vector port; real ROB/AT/TLB/MMU/cache/RDMA/DRAM/driver/CP/PMC; no ISA retirement claim",
		Metrics:  map[string]interface{}{}}
	builder := runner.MakeR9NanoBuilder().WithNumGPU(numGPUs).WithLog2PageSize(12)
	for _, edit := range edits {
		builder = edit(builder)
	}
	f.p = builder.Build()
	if setup != nil {
		setup(f.p)
	}
	f.ctx = f.p.Driver.Init()
	if unified {
		f.addr = f.p.Driver.AllocateUnifiedMemory(f.ctx, pageBytes)
	} else {
		f.addr = f.p.Driver.AllocateMemory(f.ctx, pageBytes)
	}
	f.r.Initial = f.snapshot()
	f.pid = f.r.Initial.Page.PID
	f.r.States = append(f.r.States, state{f.now(), f.r.Initial})
	f.check(f.r.Initial.Found && f.r.Initial.Page.Valid && f.r.Initial.Page.DeviceID == 1 && f.r.Initial.Page.PageSize == pageBytes, "initial valid 4096-byte page is on GPU 1")
	f.check(uint64(f.addr) == f.r.Initial.Page.VAddr && uint64(f.addr)%pageBytes == 0, "virtual address and aligned virtual page match")
	t.Cleanup(func() {
		f.r.Final = f.snapshot()
		f.r.Metrics["final_simulated_ns"] = f.now()
		if t.Failed() {
			f.r.Status = "FAIL"
		}
		if out := os.Getenv("LIBRA_P2_OUT"); out != "" {
			if err := os.MkdirAll(out, 0755); err != nil {
				t.Error(err)
				return
			}
			b, err := json.MarshalIndent(f.r, "", "  ")
			if err != nil {
				t.Error(err)
				return
			}
			if err = os.WriteFile(filepath.Join(out, strings.ReplaceAll(t.Name(), "/", "_")+".json"), append(b, '\n'), 0644); err != nil {
				t.Error(err)
			}
		}
	})
	f.watchComponent(f.p.Driver)
	for _, g := range f.p.GPUs {
		f.watchComponent(g.CommandProcessor)
		// CP builder exposes these fields without registering them in Ports().
		cp := g.CommandProcessor
		for _, p := range []sim.Port{cp.ToDriver, cp.ToCUs, cp.ToTLBs, cp.ToRDMA, cp.ToPMC, cp.ToAddressTranslators, cp.ToCaches} {
			f.watch(p)
		}
		f.watchComponent(g.PMC)
		f.watchComponent(g.RDMAEngine)
		for _, d := range g.MemControllers {
			f.watchComponent(d.(sim.PortOwner))
		}
		c := g.CUs[0].(*cu.ComputeUnit)
		f.watch(c.ToVectorMem)
		r := c.VectorMemModules.Find(uint64(f.addr)).Component().(*rob.ReorderBuffer)
		f.watchComponent(r)
		f.watchComponent(r.BottomUnit.Component())
		for _, list := range [][]runner.TraceableComponent{g.L1VTLBs, g.L1STLBs, g.L1ITLBs, g.L2TLBs} {
			for _, v := range list {
				f.watchComponent(v.(sim.PortOwner))
			}
		}
	}
	f.watchComponent(f.p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component())
	f.p.Engine.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosBeforeEvent && h.Item.(sim.Event).Time() > f.deadline {
			panic("Phase 2 simulation deadline exceeded")
		}
		if h.Pos != sim.HookPosAfterEvent {
			return
		}
		s := f.snapshot()
		if s != f.r.States[len(f.r.States)-1].Memory {
			f.r.States = append(f.r.States, state{f.now(), s})
		}
	}})
	// Submit initialization before running the engine: no asynchronous host
	// driver or magic copies. This is a real DMA H2D copy into GPU-resident P.
	q := f.p.Driver.CreateCommandQueue(f.ctx)
	f.p.Driver.EnqueueMemCopyH2D(q, f.addr, pattern(1))
	f.p.Driver.TickLater(0)
	f.run()
	f.check(q.NumCommand() == 0, "initial H2D command completed")
	f.r.Metrics["initialization_end_ns"] = f.now()
	return f
}
func (f *fixture) snapshot() driver.MemoryInspection { return f.p.Driver.InspectMemory(f.ctx, f.addr) }
func (f *fixture) watchComponent(c sim.PortOwner) {
	for _, p := range c.Ports() {
		f.watch(p)
	}
}
func (f *fixture) watch(p sim.Port) {
	if f.ports[p] {
		return
	}
	f.ports[p] = true
	p.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != sim.HookPosPortMsgSend && h.Pos != sim.HookPosPortMsgRetrieve {
			return
		}
		m := h.Item.(sim.Msg)
		a := "send"
		if h.Pos == sim.HookPosPortMsgRetrieve {
			a = "retrieve"
		}
		e := event{Seq: len(f.r.Events), NS: f.now(), Port: p.Name(), Action: a, Type: fmt.Sprintf("%T", m), ID: m.Meta().ID}
		if m.Meta().Src != nil {
			e.Src = m.Meta().Src.Name()
		}
		if m.Meta().Dst != nil {
			e.Dst = m.Meta().Dst.Name()
		}
		if r, ok := m.(sim.Rsp); ok {
			e.RspTo = r.GetRspTo()
		}
		switch m := m.(type) {
		case mem.AccessReq:
			e.Address = m.GetAddress()
			e.Bytes = m.GetByteSize()
			op := f.ops[m]
			if op == nil && a == "send" && strings.Contains(p.Name(), "ToVectorMem") {
				// Native retries are immutable attempts, linked explicitly rather
				// than modifying an object which old physical queues still hold.
				op = f.ids[mem.RetryOf(m)]
				if op != nil {
					f.check(op.req.GetPID() == m.GetPID() && op.req.GetAddress() == m.GetAddress(), "retained retry identity")
					f.ops[m] = op
					op.req = m
				}
			}
			if op != nil && a == "send" {
				f.ids[m.Meta().ID] = op
				op.SendIDs = append(op.SendIDs, m.Meta().ID)
				if len(op.SendIDs) == 1 {
					op.AdmitNS = f.now()
				}
			}
		case *mem.DataReadyRsp:
			e.Bytes = uint64(len(m.Data))
			e.DataSHA256 = fmt.Sprintf("%x", sha256.Sum256(m.Data))
		case *pmc.DataPullReq:
			e.Address = m.ToReadFromPhyAddress
			e.Bytes = m.DataTransferSize
		case *pmc.DataPullRsp:
			e.Bytes = uint64(len(m.Data))
			e.DataSHA256 = fmt.Sprintf("%x", sha256.Sum256(m.Data))
		case *vm.TranslationReq:
			e.Address = m.VAddr
		case *vm.TranslationRsp:
			v := m.Page
			e.Page = &v
		}
		f.r.Events = append(f.r.Events, e)
		if a == "retrieve" && strings.Contains(p.Name(), "ToVectorMem") {
			if op := f.ids[e.RspTo]; op != nil && op.req.Meta().ID == e.RspTo {
				op.Completions++
				op.CompleteNS = f.now()
				if rsp, ok := m.(*mem.DataReadyRsp); ok {
					op.Received = append([]byte(nil), rsp.Data...)
				}
			}
		}
		if f.after != nil {
			f.after(e)
		}
	}})
}
func (f *fixture) run() {
	f.t.Helper()
	f.deadline = f.p.Engine.CurrentTime() + 100e-6
	var failure interface{}
	func() {
		defer func() { failure = recover() }()
		if err := f.p.Engine.Run(); err != nil {
			panic(err)
		}
	}()
	if failure != nil {
		f.r.Failures = append(f.r.Failures, fmt.Sprint(failure))
		f.t.Fatalf("simulation failed: %v", failure)
	}
}
func (f *fixture) schedule(ns float64, fn func()) {
	a := &action{fn: fn}
	a.EventBase = sim.NewEventBase(sim.VTimeInSec(ns*1e-9), a)
	f.p.Engine.Schedule(a)
}
func (f *fixture) issue(gpu int, offset uint64, data []byte, write bool, at float64) *operation {
	f.t.Helper()
	op := &operation{Name: fmt.Sprintf("op-%d", len(f.r.Operations)), GPU: gpu, Offset: offset, Write: write, Expected: append([]byte(nil), data...)}
	c := f.p.GPUs[gpu-1].CUs[0].(*cu.ComputeUnit)
	dst := c.VectorMemModules.Find(uint64(f.addr) + offset)
	info := &cu.VectorMemAccessInfo{ID: op.Name}
	if write {
		info.Write = mem.WriteReqBuilder{}.WithSrc(c.ToVectorMem).WithDst(dst).WithPID(f.pid).WithAddress(uint64(f.addr) + offset).WithData(append([]byte(nil), data...)).CanWaitForCoalesce().Build()
		op.req = info.Write
	} else {
		info.Read = mem.ReadReqBuilder{}.WithSrc(c.ToVectorMem).WithDst(dst).WithPID(f.pid).WithAddress(uint64(f.addr) + offset).WithByteSize(uint64(len(data))).CanWaitForCoalesce().Build()
		op.req = info.Read
	}
	f.r.Operations = append(f.r.Operations, op)
	f.ops[op.req] = op
	var send func()
	send = func() {
		op.req.Meta().SendTime = f.p.Engine.CurrentTime()
		if c.ToVectorMem.Send(op.req) != nil {
			f.schedule(f.now()+1, send)
			return
		}
		c.InFlightVectorMemAccess = append(c.InFlightVectorMemAccess, *info)
	}
	f.schedule(at, send)
	return op
}
func (f *fixture) access(gpu int, offset uint64, data []byte, write bool) *operation {
	op := f.issue(gpu, offset, data, write, f.now()+1)
	f.run()
	f.verifyOp(op)
	return op
}
func (f *fixture) verifyOp(op *operation) {
	f.check(op.Completions == 1, op.Name+" completes exactly once")
	f.check(op.CompleteNS > op.AdmitNS, op.Name+" consumes positive simulated time")
	if !op.Write {
		f.check(bytes.Equal(op.Received, op.Expected), op.Name+" bytes match independent reference")
	}
}
func (f *fixture) readPage(gpu int, p []byte) {
	for off := 0; off < pageBytes; off += 64 {
		f.access(gpu, uint64(off), p[off:off+64], false)
	}
}
func (f *fixture) end() {
	s := f.snapshot()
	f.check(s.Found && s.Page.Valid && !s.Page.IsMigrating, "final mapping valid and not migrating")
	f.check(!s.MigrationActive && !s.CopyActive && s.QueuedCopies == 0 && s.DrainACK+s.ShootdownACK+s.CopyACK+s.RestartACK+s.RDMARestartACK == 0, "driver migration bookkeeping empty")
	for _, op := range f.r.Operations {
		f.check(op.Completions == 1, op.Name+" final completion count is one")
	}
	for _, g := range f.p.GPUs {
		f.check(len(g.CUs[0].(*cu.ComputeUnit).InFlightVectorMemAccess) == 0, g.Domain.Name()+" CU has no outstanding vector request")
	}
	// Match each outgoing demand RDMA request with one returned response.
	rdmaIDs := map[string]int{}
	for _, e := range f.r.Events {
		if isRemote(e) {
			rdmaIDs[e.ID] = 0
		}
	}
	for _, e := range f.r.Events {
		if e.Action == "retrieve" && strings.Contains(e.Port, "RDMA.ToOutside") && (e.Type == "*mem.DataReadyRsp" || e.Type == "*mem.WriteDoneRsp") {
			_, ok := rdmaIDs[e.RspTo]
			f.check(ok, "RDMA response matches an issued demand request")
			rdmaIDs[e.RspTo]++
		}
	}
	for _, n := range rdmaIDs {
		f.check(n == 1, "demand RDMA request has exactly one response and none outstanding")
	}
	physical := f.events(0, func(e event) bool {
		return e.Action == "send" && strings.Contains(e.Port, "L1VAddrTrans") && strings.Contains(e.Port, "BottomPort") && (e.Type == "*mem.ReadReq" || e.Type == "*mem.WriteReq")
	})
	f.r.Metrics["physical_demand_transactions"] = len(physical)
	f.r.Metrics["rdma_demand_transactions_total"] = len(rdmaIDs)
	f.r.Metrics["local_physical_transactions"] = len(physical) - len(rdmaIDs)
	f.r.Metrics["cu_requests"] = len(f.r.Operations)
}
func (f *fixture) events(from int, pred func(event) bool) []event {
	var out []event
	for _, e := range f.r.Events[from:] {
		if pred(e) {
			out = append(out, e)
		}
	}
	return out
}
func isRemote(e event) bool {
	return e.Action == "send" && strings.Contains(e.Port, "RDMA") && strings.Contains(e.Port, "ToOutside") && (e.Type == "*mem.ReadReq" || e.Type == "*mem.WriteReq")
}
func isPull(e event) bool {
	return e.Action == "send" && e.Type == "*pagemigrationcontroller.DataPullReq"
}
func isMigration(e event) bool { return e.Action == "send" && e.Type == "*vm.PageMigrationReqToDriver" }

func TestP2A(t *testing.T) {
	f := newFixture(t, false)
	start := len(f.r.Events)
	f.readPage(1, pattern(1))
	p := pattern(2)
	for off := 0; off < pageBytes; off += 64 {
		f.access(1, uint64(off), p[off:off+64], true)
	}
	f.readPage(1, p)
	f.check(f.snapshot().Page == f.r.Initial.Page, "local access preserves entire page-table entry")
	f.check(len(f.events(start, isRemote)) == 0, "no remote demand traffic")
	f.check(len(f.events(start, isMigration)) == 0 && len(f.events(start, isPull)) == 0, "no migration or PMC copy traffic")
	f.r.Metrics["demand_remote_requests"] = len(f.events(start, isRemote))
	f.end()
}

func TestP2B(t *testing.T) {
	f := newFixture(t, false)
	start := len(f.r.Events)
	f.readPage(2, pattern(1))
	f.check(f.snapshot().Page == f.r.Initial.Page, "remote access preserves owner, physical address, and all page state")
	r := f.events(start, isRemote)
	f.check(len(r) == 64, "64 cold line reads use demand RDMA")
	f.check(len(f.events(start, isMigration)) == 0 && len(f.events(start, isPull)) == 0, "no migration or PMC copy traffic")
	for _, e := range r {
		f.check(e.Address >= f.r.Initial.Page.PAddr && e.Address < f.r.Initial.Page.PAddr+pageBytes, "RDMA targets original GPU 1 physical page")
	}
	f.r.Metrics["demand_remote_requests"] = len(r)
	f.end()
}

// validateMigration checks the actual control and data messages, rather than
// equating an updated page-table owner with a completed copy.
func (f *fixture) validateMigration(from int, expected []byte, demand *operation) {
	page := f.snapshot().Page
	f.check(page.DeviceID == 2 && page.PAddr != f.r.Initial.Page.PAddr && page.Valid && page.Unified && page.IsPinned && !page.IsMigrating, "destination mapping is GPU 2, valid, unified, pinned, and no longer migrating")
	f.check(page.PAddr >= 8*mem.GB && page.PAddr+pageBytes <= 12*mem.GB, "destination frame falls in GPU 2 physical range")
	migrations := f.events(from, isMigration)
	pulls := f.events(from, isPull)
	f.check(len(migrations) == 1, "exactly one MMU-to-driver migration")
	f.check(len(pulls) == 64, "4096-byte migration issues 64 PMC pulls")
	bytesRead := uint64(0)
	pullIDs := map[string]event{}
	offsets := map[uint64]bool{}
	for _, e := range pulls {
		bytesRead += e.Bytes
		pullIDs[e.ID] = e
		offsets[e.Address] = true
		f.check(e.Bytes == 64, "PMC pull granularity is 64 bytes")
	}
	f.check(bytesRead == pageBytes && len(offsets) == 64, "PMC requests cover 4096 distinct source bytes")
	payloads := f.events(from, func(e event) bool { return e.Action == "send" && e.Type == "*pagemigrationcontroller.DataPullRsp" })
	f.check(len(payloads) == 64, "64 PMC data responses")
	payloadBytes := uint64(0)
	for _, e := range payloads {
		p, ok := pullIDs[e.ID]
		f.check(ok, "PMC payload matches a pull ID")
		if !ok {
			continue
		}
		off := p.Address - f.r.Initial.Page.PAddr
		if off+e.Bytes > pageBytes {
			f.check(false, "PMC payload within source page")
			continue
		}
		f.check(e.DataSHA256 == fmt.Sprintf("%x", sha256.Sum256(expected[off:off+e.Bytes])), "copied PMC payload matches latest reference bytes")
		payloadBytes += e.Bytes
	}
	f.check(payloadBytes == pageBytes, "actual PMC payload is 4096 bytes")
	writes := f.events(from, func(e event) bool {
		return e.Action == "send" && e.Type == "*mem.WriteReq" && strings.Contains(e.Port, "PMC")
	})
	acks := f.events(from, func(e event) bool {
		return e.Action == "retrieve" && e.Type == "*mem.WriteDoneRsp" && strings.Contains(e.Port, "PMC")
	})
	f.check(len(writes) == 64 && len(acks) == 64, "64 destination writes and 64 write completions")
	wids := map[string]int{}
	written := uint64(0)
	for _, e := range writes {
		wids[e.ID] = 0
		written += e.Bytes
		f.check(e.Address >= page.PAddr && e.Address+e.Bytes <= page.PAddr+pageBytes, "PMC write targets destination frame")
	}
	for _, e := range acks {
		_, ok := wids[e.RspTo]
		f.check(ok, "PMC write response has an issued request")
		wids[e.RspTo]++
	}
	for _, n := range wids {
		f.check(n == 1, "PMC write completes once")
	}
	f.check(written == pageBytes, "destination writes total 4096 bytes")
	get := func(typ, action string) []event {
		return f.events(from, func(e event) bool { return e.Type == typ && e.Action == action })
	}
	stages := []struct{ name, typ, action string }{
		{"migration_request", "*vm.PageMigrationReqToDriver", "send"},
		{"drain_commands", "*protocol.RDMADrainCmdFromDriver", "send"},
		{"drain_acks", "*protocol.RDMADrainRspToDriver", "retrieve"},
		{"shootdown", "*protocol.ShootDownCommand", "send"},
		{"cache_flush", "*cache.FlushReq", "send"},
		{"cache_flush_acks", "*cache.FlushRsp", "retrieve"},
		{"tlb_invalidation", "*tlb.FlushReq", "send"},
		{"shootdown_complete", "*protocol.ShootDownCompleteRsp", "retrieve"},
		{"copy_command", "*protocol.PageMigrationReqToCP", "send"},
		{"pmc_begin", "*pagemigrationcontroller.PageMigrationReqToPMC", "retrieve"},
		{"pmc_complete", "*pagemigrationcontroller.PageMigrationRspFromPMC", "send"},
		{"gpu_restart", "*protocol.GPURestartReq", "send"},
		{"rdma_restart_acks", "*protocol.RDMARestartRspToDriver", "retrieve"},
	}
	stageTimes := map[string][]float64{}
	for _, s := range stages {
		es := get(s.typ, s.action)
		f.check(len(es) > 0, s.name+" observed")
		for _, e := range es {
			stageTimes[s.name] = append(stageTimes[s.name], e.NS)
		}
	}
	before := func(a, b string) {
		aa, bb := stageTimes[a], stageTimes[b]
		if len(aa) > 0 && len(bb) > 0 {
			f.check(aa[len(aa)-1] <= bb[0], a+" completes before "+b)
		}
	}
	before("drain_acks", "shootdown")
	// Check cache flush completion before TLB invalidation per GPU: independent
	// GPUs complete their shootdown cache flushes asynchronously relative to each other.
	flushAckMax := map[string]float64{}
	for _, e := range get("*cache.FlushRsp", "retrieve") {
		gpu := strings.SplitN(e.Port, ".", 2)[0]
		if cur, ok := flushAckMax[gpu]; !ok || e.NS > cur {
			flushAckMax[gpu] = e.NS
		}
	}
	tlbInvMin := map[string]float64{}
	for _, e := range get("*tlb.FlushReq", "send") {
		gpu := strings.SplitN(e.Port, ".", 2)[0]
		if cur, ok := tlbInvMin[gpu]; !ok || e.NS < cur {
			tlbInvMin[gpu] = e.NS
		}
	}
	for gpu, maxAck := range flushAckMax {
		if minInv, ok := tlbInvMin[gpu]; ok {
			f.check(maxAck < minInv, gpu+" cache_flush_acks completes before tlb_invalidation")
		}
	}
	before("shootdown_complete", "copy_command")
	before("pmc_complete", "gpu_restart")
	pmcDone := get("*pagemigrationcontroller.PageMigrationRspFromPMC", "send")
	if len(pmcDone) == 1 && len(acks) > 0 {
		f.check(acks[len(acks)-1].NS <= pmcDone[0].NS, "all destination write acknowledgements precede PMC completion")
		f.check(pmcDone[0].NS <= demand.CompleteNS, "copy completes before triggering demand completes")
	}
	translations := get("*vm.TranslationRsp", "send")
	for _, e := range translations {
		if e.Port == "MMU.ToTop" && e.Page.DeviceID == 2 && len(acks) > 0 {
			f.check(e.NS >= acks[len(acks)-1].NS, "MMU does not expose destination translation before copy writes complete")
		}
	}
	for _, g := range f.p.GPUs {
		for _, c := range append(append([]runner.TraceableComponent{}, g.L1VTLBs...), g.L2TLBs...) {
			v := c.(*tlb.TLB)
			_, p, found := v.Sets[int(uint64(f.addr)/pageBytes)%len(v.Sets)].Lookup(f.pid, uint64(f.addr))
			if found && p.Valid {
				f.check(p.PAddr == page.PAddr && p.DeviceID == page.DeviceID, "valid TLB mapping has current physical address and owner")
			}
		}
	}
	f.r.Metrics["protocol_stage_ns"] = stageTimes
	f.r.Metrics["migration_copy_bytes"] = payloadBytes
	f.r.Metrics["migration_write_bytes"] = written
	f.r.Metrics["pmc_timer_ns"] = float64(f.p.GPUs[1].PMC.TotalDataTransferTime) * 1e9
	if len(migrations) == 1 && len(stageTimes["rdma_restart_acks"]) > 0 {
		ss := stageTimes["rdma_restart_acks"]
		f.r.Metrics["migration_full_control_ns"] = ss[len(ss)-1] - migrations[0].NS
	}
	f.r.Metrics["migration_trigger_access_ns"] = demand.CompleteNS - demand.AdmitNS
	f.r.Metrics["demand_remote_requests"] = len(f.events(from, isRemote))
}

func TestP2C(t *testing.T) {
	f := newFixture(t, true)
	f.access(1, 0, pattern(1)[:64], false) // Populate an actual source TLB entry.
	from := len(f.r.Events)
	op := f.access(2, 0, pattern(1)[:64], false)
	f.readPage(2, pattern(1))
	f.validateMigration(from, pattern(1), op)
	f.check(len(f.events(from, isRemote)) == 0, "post-migration GPU 2 demand is local")
	f.end()
}

func TestP2D(t *testing.T) {
	f := newFixture(t, true)
	p := pattern(7)
	for off := 0; off < pageBytes; off += 64 {
		f.access(1, uint64(off), p[off:off+64], true)
	}
	from := len(f.r.Events)
	op := f.access(2, 0, p[:64], false)
	f.readPage(2, p)
	f.validateMigration(from, p, op)
	flushWrites := f.events(from, func(e event) bool {
		return e.Action == "retrieve" && e.Type == "*mem.WriteReq" && strings.Contains(e.Port, "DRAM") && strings.Contains(e.Src, "L2")
	})
	f.r.Metrics["dirty_flush_dram_writes"] = len(flushWrites)
	f.check(len(flushWrites) == 64, "64 dirty cache flush writes reach DRAM")
	copyStart := f.events(from, func(e event) bool { return e.Action == "send" && e.Type == "*protocol.PageMigrationReqToCP" })
	for _, w := range flushWrites {
		acks := f.events(from, func(e event) bool { return e.Action == "send" && e.Type == "*mem.WriteDoneRsp" && e.RspTo == w.ID })
		f.check(len(acks) == 1, "dirty flush write has one DRAM acknowledgement")
		if len(acks) == 1 && len(copyStart) == 1 {
			f.check(acks[0].NS <= copyStart[0].NS, "dirty flush write finishes before copy command")
		}
	}
	f.end()
}

func TestP2E(t *testing.T) {
	for _, mode := range []string{"destination_pending", "source_pending", "source_replay"} {
		t.Run(mode, func(t *testing.T) {
			f := newFixture(t, true)
			from := len(f.r.Events)
			var second *operation
			f.after = func(e event) {
				trigger := isMigration(e)
				if mode == "source_replay" {
					trigger = e.Action == "send" && e.Type == "*protocol.ShootDownCommand"
				}
				if !trigger || second != nil {
					return
				}
				gpu := 2
				if mode == "source_pending" || mode == "source_replay" {
					gpu = 1
				}
				second = f.issue(gpu, 64, pattern(1)[64:128], false, e.NS+1)
			}
			first := f.issue(2, 0, pattern(1)[:64], false, f.now()+1)
			f.run()
			f.after = nil
			f.verifyOp(first)
			f.check(second != nil, "second request issued after migration begins")
			if second == nil {
				return
			}
			f.verifyOp(second)
			if mode == "source_replay" {
				f.check(len(second.SendIDs) == 2, "source request discarded by shootdown is replayed once by stock CU")
			}
			f.r.Metrics["pending_request_admit_ns"] = second.AdmitNS
			f.validateMigration(from, pattern(1), first)
			copyDone := f.events(from, func(e event) bool {
				return e.Type == "*pagemigrationcontroller.PageMigrationRspFromPMC" && e.Action == "send"
			})
			if len(copyDone) == 1 {
				f.check(second.AdmitNS < copyDone[0].NS, "second request admitted while copy was pending")
				if mode == "destination_pending" {
					f.check(second.CompleteNS >= copyDone[0].NS, "destination pending request waits for complete copy")
				}
			}
			f.readPage(2, pattern(1))
			f.end()
		})
	}
}

func TestP2F(t *testing.T) {
	for _, concurrent := range []bool{false, true} {
		name := "serialized"
		if concurrent {
			name = "concurrent"
		}
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, true)
			from := len(f.r.Events)
			if concurrent {
				at := f.now() + 1
				a := f.issue(1, 0, pattern(1)[:64], false, at)
				b := f.issue(2, 64, pattern(1)[64:128], false, at)
				f.run()
				f.verifyOp(a)
				f.verifyOp(b)
				f.check(a.AdmitNS == b.AdmitNS, "two GPUs admitted at identical simulated timestamp")
			} else {
				f.access(1, 0, pattern(1)[:64], false)
				f.access(2, 64, pattern(1)[64:128], false)
			}
			f.check(len(f.events(from, isMigration)) == 1, "no conflicting migrations: exactly one migration")
			f.check(f.snapshot().Page.DeviceID == 2 && f.snapshot().Page.IsPinned, "concurrent readers converge to pinned GPU 2 owner")
			f.readPage(2, pattern(1))
			f.end()
		})
	}
}

func TestP2G(t *testing.T) {
	f := newFixture(t, true)
	from := len(f.r.Events)
	owners := []uint64{f.snapshot().Page.DeviceID}
	for _, gpu := range []int{1, 2, 1, 2} {
		f.access(gpu, 0, pattern(1)[:64], false)
		owners = append(owners, f.snapshot().Page.DeviceID)
	}
	f.check(fmt.Sprint(owners) == "[1 1 2 2 2]", "stock pinning blocks repeated owner transitions")
	f.check(len(f.events(from, isMigration)) == 1, "only first cross-GPU access migrates")
	f.check(len(f.events(from, isPull)) == 64, "only one 4096-byte copy")
	f.check(len(f.events(from, isRemote)) > 0, "GPU 1 return access uses remote demand after page pinned on GPU 2")
	f.r.Status = "BLOCKED"
	f.r.Metrics["owner_sequence"] = owners
	f.r.Metrics["migration_count"] = len(f.events(from, isMigration))
	f.r.Metrics["migration_copy_bytes"] = len(f.events(from, isPull)) * 64
	f.r.Metrics["demand_remote_requests"] = len(f.events(from, isRemote))
	f.r.Metrics["limitation"] = "Limitation assertions pass; repeated-migration capability is BLOCKED by stock permanent pinning."
	f.end()
}

func TestP2I(t *testing.T) {
	f := newFixture(t, false)
	from := len(f.r.Events)
	f.access(2, 0, pattern(1)[:64], false)
	translations := f.events(from, func(e event) bool {
		return e.Port == "MMU.ToTop" && e.Type == "*vm.TranslationRsp" && e.Action == "send"
	})
	f.check(len(translations) == 1, "ordinary demand causes exactly one MMU mapping response")
	if len(translations) == 1 {
		f.check(*translations[0].Page == f.r.Initial.Page, "remote translation points at unchanged GPU 1 page")
	}
	for _, v := range []runner.TraceableComponent{f.p.GPUs[1].L1VTLBs[0], f.p.GPUs[1].L2TLBs[0]} {
		tlb := v.(*tlb.TLB)
		_, p, found := tlb.Sets[int(uint64(f.addr)/pageBytes)%len(tlb.Sets)].Lookup(f.pid, uint64(f.addr))
		f.check(found && p == f.r.Initial.Page, "GPU 2 caches a valid owner-preserving remote PTE")
	}
	f.check(len(f.events(from, isRemote)) == 1 && len(f.events(from, isPull)) == 0 && len(f.events(from, isMigration)) == 0, "demand remote access is distinct from page copy")
	more := len(f.r.Events)
	f.access(2, 64, pattern(1)[64:128], false)
	f.check(len(f.events(more, func(e event) bool { return e.Port == "MMU.ToTop" && e.Type == "*vm.TranslationReq" })) == 0, "subsequent line reuses mapping without another page walk")
	f.check(f.snapshot().Page == f.r.Initial.Page, "remote mapping does not relocate page")
	f.r.Metrics["proactive_pte_prefetch"] = "NOT IMPLEMENTED; these are demand-driven TLB fills"
	f.end()
}

// This supplemental reproducer tests the MMU interface contract. The extra
// translation is injected at an existing L2 bottom port, deliberately bypassing
// L2 MSHR merging. It is NOT evidence that ordinary two-GPU CU requests generate
// duplicate LLC misses; TestP2E covers those ordinary requests separately.
// The real driver still allocates/publishes/copies/restarts the page.
func TestP2E_MMUQueue(t *testing.T) {
	f := newFixture(t, true)
	from := len(f.r.Events)
	injected := false
	f.r.Boundary = "supplemental MMU contract reproducer: second demand translation at existing L2 bottom port; bypasses L2 miss merging, not naturally generated by the tested CU workload"
	f.after = func(e event) {
		if injected || e.Action != "send" || e.Type != "*protocol.PageMigrationReqToCP" {
			return
		}
		injected = true
		v := f.p.GPUs[1].L2TLBs[0].(*tlb.TLB)
		req := vm.TranslationReqBuilder{}.WithSrc(v.GetPortByName("Bottom")).WithDst(v.LowModule).WithPID(f.pid).WithVAddr(uint64(f.addr)).WithDeviceID(2).Build()
		f.schedule(e.NS+1, func() {
			req.SendTime = f.p.Engine.CurrentTime()
			f.check(req.Src.Send(req) == nil, "supplemental translation admitted")
		})
	}
	op := f.issue(2, pageBytes-64, pattern(1)[pageBytes-64:], false, f.now()+1)
	f.run()
	f.after = nil
	f.check(injected, "reproducer reached real driver mapping publication")
	f.verifyOp(op)
	f.validateMigration(from, pattern(1), op)
	f.end()
}
