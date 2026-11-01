// A small real FIR-kernel feasibility experiment, not a paper benchmark port.
// All policy code is the original P3/P4/P5/P6/P7/P8 implementation.
package main

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/benchmarks/heteromark/fir"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/kernels"
	"github.com/sarchlab/mgpusim/v3/protocol"
	"github.com/sarchlab/mgpusim/v3/research/libra/active"
	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/traceadapter"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"github.com/sarchlab/mgpusim/v3/timing/cu"
	pmc "github.com/sarchlab/mgpusim/v3/timing/pagemigrationcontroller"
)

type hook struct{ f func(sim.HookCtx) }

func (h *hook) Func(c sim.HookCtx) { h.f(c) }
func must(e error) {
	if e != nil {
		panic(e)
	}
}
func require(b bool, s string) {
	if !b {
		panic(s)
	}
}

type request struct {
	StartNS     float64
	GPU         int
	VA          uint64
	Bytes       uint64
	Path        string
	Completions int
	EndNS       float64
	Owner       uint64
	Replaces    string
	ReplayedAs  string
}
type boundary struct {
	ID      string
	GPU     int
	BeginNS float64
	EndNS   float64
}
type metrics struct {
	Requests                                                        map[string]*request
	Kernels                                                         []boundary
	EngineEvents, RemoteRequests, RemoteBytes, CopyPulls, CopyBytes uint64
	NetworkPackets, NetworkBytes                                    uint64
}

func watch(p *runner.Platform, pid vm.PID) *metrics {
	m := &metrics{Requests: map[string]*request{}}
	// CU migration flush/restart reissues the same request object with a new
	// ID. Preserve both actual send attempts and their authentic object link;
	// a superseded ID is not an independently completed logical access.
	lastSend := map[mem.AccessReq]string{}
	now := func() float64 { return float64(p.Engine.CurrentTime()) * 1e9 }
	p.Engine.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosBeforeEvent {
			m.EngineEvents++
		}
	}})
	for gi, g := range p.GPUs {
		gpu := gi + 1
		for _, unit := range g.CUs {
			u := unit.(*cu.ComputeUnit)
			for path, port := range map[string]sim.Port{"vector": u.ToVectorMem, "scalar": u.ToScalarMem, "instruction": u.ToInstMem} {
				kind := path
				port.AcceptHook(&hook{func(h sim.HookCtx) {
					if h.Pos == sim.HookPosPortMsgSend {
						if q, ok := h.Item.(mem.AccessReq); ok {
							require(q.GetPID() == pid, "unexpected CU process")
							require(m.Requests[q.Meta().ID] == nil, "duplicate CU issue")
							page, _, found := p.Driver.InspectBinding(q.GetPID(), q.GetAddress()/4096*4096)
							require(found, "CU request has no native mapping")
							m.Requests[q.Meta().ID] = &request{Owner: page.DeviceID, StartNS: now(), GPU: gpu, VA: q.GetAddress(), Bytes: q.GetByteSize(), Path: kind}
							if oldID := lastSend[q]; oldID != "" {
								old := m.Requests[oldID]
								require(old.Completions == 0 && old.ReplayedAs == "", "reissue of completed or already superseded access")
								old.ReplayedAs = q.Meta().ID
								m.Requests[q.Meta().ID].Replaces = oldID
								mustIdentity := old.GPU == gpu && old.VA == q.GetAddress() && old.Bytes == q.GetByteSize() && old.Path == kind
								require(mustIdentity, "CU reissue changed logical access")
							}
							lastSend[q] = q.Meta().ID
						}
					}
					if h.Pos == sim.HookPosPortMsgRetrieve {
						if r, ok := h.Item.(mem.AccessRsp); ok {
							q := m.Requests[r.GetRspTo()]
							require(q != nil, "uncorrelated CU response")
							q.Completions++
							q.EndNS = now()
							require(q.Completions == 1, "duplicate CU completion")
						}
					}
				}})
			}
		}
		g.RDMAEngine.ToOutside.AcceptHook(&hook{func(h sim.HookCtx) {
			if h.Pos == sim.HookPosPortMsgSend {
				q := h.Item.(sim.Msg)
				m.NetworkPackets++
				m.NetworkBytes += uint64(q.Meta().TrafficBytes)
				if r, ok := q.(mem.AccessReq); ok {
					m.RemoteRequests++
					m.RemoteBytes += r.GetByteSize()
				}
			}
		}})
		g.PMC.GetPortByName("Remote").AcceptHook(&hook{func(h sim.HookCtx) {
			if h.Pos == sim.HookPosPortMsgSend {
				if _, ok := h.Item.(*pmc.DataPullReq); ok {
					m.CopyPulls++
				}
				if r, ok := h.Item.(*pmc.DataPullRsp); ok {
					m.CopyBytes += uint64(len(r.Data))
				}
			}
		}})
	}
	p.Driver.GetPortByName("GPU").AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosPortMsgSend {
			if q, ok := h.Item.(*protocol.LaunchKernelReq); ok {
				require(q.PID == pid, "kernel process differs from native context")
				gpu := 0
				for i, g := range p.GPUs {
					if g.CommandProcessor.ToDriver == q.Dst {
						gpu = i + 1
					}
				}
				require(gpu > 0, "unknown kernel destination")
				m.Kernels = append(m.Kernels, boundary{ID: q.ID, GPU: gpu, BeginNS: now()})
			}
		}
		if h.Pos == sim.HookPosPortMsgRetrieve {
			if r, ok := h.Item.(*protocol.LaunchKernelRsp); ok {
				found := false
				for i := range m.Kernels {
					if m.Kernels[i].ID == r.RspTo {
						require(m.Kernels[i].EndNS == 0, "duplicate kernel completion")
						m.Kernels[i].EndNS = now()
						found = true
					}
				}
				require(found, "uncorrelated kernel completion")
			}
		}
	}})
	return m
}

type compressed struct {
	f *os.File
	z *gzip.Writer
}

func output(dir, name string) *compressed {
	f, e := os.Create(filepath.Join(dir, name+".jsonl.gz"))
	must(e)
	return &compressed{f, gzip.NewWriter(f)}
}
func (o *compressed) close() {
	if o.z == nil {
		return
	}
	must(o.z.Close())
	must(o.f.Close())
	o.z = nil
}
func write(dir, name string, v interface{}) {
	b, e := json.MarshalIndent(v, "", "  ")
	must(e)
	must(os.WriteFile(filepath.Join(dir, name), append(b, '\n'), 0644))
}
func commands(q *driver.CommandQueue) []driver.Command {
	var a []driver.Command
	for q.NumCommand() > 0 {
		a = append(a, q.Dequeue())
	}
	return a
}
func main() {
	mode := flag.String("mode", "off", "off, trace, shadow, visibility, native, proxy-shadow, proxy-pte")
	out := flag.String("out", "", "fresh result directory")
	size := flag.Int("length", 4096, "FIR float count, multiple of256; fixed before experiments")
	remote := flag.Uint64("remote-ns", 370, "separately calibrated raw remote service cost")
	migration := flag.Uint64("migration-ns", 4648, "separately calibrated full migration cost")
	unified := flag.Bool("unified", false, "separate diagnostic: unified GPU1 input; no stationary registration")
	flag.Parse()
	flag.Visit(func(f *flag.Flag) {
		require(f.Name == "mode" || f.Name == "out" || f.Name == "length" || f.Name == "remote-ns" || f.Name == "migration-ns" || f.Name == "unified", "this pilot always uses timing, verification and serial engine; unsupported flag: "+f.Name)
	})
	allowed := map[string]bool{"off": true, "trace": true, "shadow": true, "visibility": true, "native": true, "proxy-shadow": true, "proxy-pte": true}
	require(allowed[*mode] && *size >= 256 && *size%256 == 0 && *size <= 4096 && *out != "", "invalid pilot configuration")
	_, e := os.Stat(*out)
	require(os.IsNotExist(e), "output must be fresh")
	must(os.MkdirAll(*out, 0755))
	must(os.WriteFile(filepath.Join(*out, "INCOMPLETE"), []byte("kernel/trace/physical completion not yet verified\n"), 0644))
	start := time.Now()
	p := runner.MakeR9NanoBuilder().WithNumGPU(2).WithLog2PageSize(12).Build()
	d := p.Driver
	c := d.Init()
	pid := c.ProcessID()
	m := watch(p, pid)
	input := make([]float32, *size)
	for i := range input {
		input[i] = float32(i%127 - 63)
	}
	coeff := make([]float32, 16)
	for i := range coeff {
		coeff[i] = float32(i%5 - 2)
	}
	history := make([]float32, 16)
	d.SelectGPU(c, 1)
	var in driver.Ptr
	if *unified {
		in = d.AllocateUnifiedMemory(c, uint64(*size*4))
	} else {
		in = d.AllocateMemory(c, uint64(*size*4))
	}
	hist := d.AllocateMemory(c, 64)
	init := d.CreateCommandQueue(c)
	d.EnqueueMemCopyH2D(init, in, input)
	d.EnqueueMemCopyH2D(init, hist, history)
	co := kernels.LoadProgram("benchmarks/heteromark/fir/kernels.hsaco", "FIR")
	require(co != nil, "missing original FIR kernel")
	var queues []*driver.CommandQueue
	var parked [][]driver.Command
	var outs []driver.Ptr
	var maxVA uint64
	for gpu := 1; gpu <= 2; gpu++ {
		d.SelectGPU(c, gpu)
		filter := d.AllocateMemory(c, 64)
		dest := d.AllocateMemory(c, uint64(*size*4))
		outs = append(outs, dest)
		q := d.CreateCommandQueue(c)
		d.EnqueueMemCopyH2D(q, filter, coeff)
		d.EnqueueMemCopyH2D(q, dest, make([]float32, *size))
		args := fir.KernelArgs{Output: dest, Filter: filter, Input: in, History: hist, NumTaps: 16}
		d.EnqueueLaunchKernel(q, co, [3]uint32{uint32(*size), 1, 1}, [3]uint16{256, 1, 1}, &args)
		for _, cmd := range commands(q) {
			if k, ok := cmd.(*driver.LaunchKernelCommand); ok {
				if uint64(k.DPacket) > maxVA {
					maxVA = uint64(k.DPacket)
				}
			}
			if len(parked) <= gpu-1 {
				parked = append(parked, nil)
			}
			parked[gpu-1] = append(parked[gpu-1], cmd)
		}
		queues = append(queues, q)
	}
	visibility := *mode == "visibility" || *mode == "native" || *mode == "proxy-shadow" || *mode == "proxy-pte"
	policyOn := *mode == "shadow" || *mode == "native" || *mode == "proxy-shadow" || *mode == "proxy-pte"
	proxy := *mode == "proxy-shadow" || *mode == "proxy-pte"
	activeOn := *mode == "native" || *mode == "proxy-pte"
	var registrations []vm.VisibilityToken
	if visibility {
		must(p.EnableDemandVisibility(vm.DefaultDemandVisibilityConfig(2)))
		for va := uint64(4096); va <= maxVA; va += 4096 {
			page, _, ok := d.InspectBinding(pid, va)
			if ok && !page.Unified {
				t, e := p.DemandVisibility.RegisterPage(pid, va, true)
				must(e)
				registrations = append(registrations, t)
			}
		}
	}
	if visibility || *unified {
		must(p.EnableMigrationEpochs(vm.DefaultMigrationConfig(2)))
	}
	var conn *pipeline.Connection
	var executor *active.Executor
	var collector *lt.Collector
	var stream *traceadapter.Stream
	var tr, pol, act *compressed
	var synthetic uint64
	var handoffs []pipeline.Handoff
	triggered := map[string]bool{}
	if policyOn {
		predictor, e := mmp.New(mmp.DefaultConfig())
		must(e)
		ec := estimator.DefaultConfig()
		if proxy {
			ec.Label = mmp.Tier1DemandProxy
		}
		pc := ppc.DefaultConfig()
		pc.Costs = &ppc.Costs{Remote: ppc.Duration{Value: *remote, Unit: "ns"}, Migration: ppc.Duration{Value: *migration, Unit: "ns"}, Evidence: "p08p_separate_calibration; sensitivity_parameters_not_paper"}
		pol = output(*out, "pipeline")
		enc := json.NewEncoder(pol.z)
		conn, e = pipeline.New(predictor, pipeline.Config{Enabled: true, Monitoring: true, DemandProxy: proxy}, ec, pc, func(a pipeline.Audit) error { return enc.Encode(a) })
		must(e)
		if activeOn {
			act = output(*out, "actions")
			executor, e = active.Attach(p, conn, active.Config{Enabled: true, PID: pid, MaxActions: 128, MaxObservations: 100000, Audit: act.z})
			must(e)
		}
		for gpu := 1; gpu <= 2; gpu++ {
			n, known := d.AvailablePages(gpu)
			require(known, "unknown allocator capacity")
			can := visibility
			must(conn.Capacity(ppc.Capacity{GPU: gpu, FreePages: &n, CanMap: &can, Cause: mmp.Cause{ID: fmt.Sprintf("setup_capacity_%d", gpu), Sequence: 1}, Evidence: "actual_cold_allocator_snapshot"}))
		}
		cfg := traceadapter.DefaultConfig()
		cfg.Selection = traceadapter.Vector
		cfg.TriggerMode = traceadapter.VisibilityAndStock
		cfg.MaxRecords = 100000
		options := pipeline.TraceOptions{}
		if executor != nil {
			options.HoldObservedPage = executor.HoldObservedPage
		}
		if proxy {
			options.AfterRecord = func(r lt.Record) error {
				// Explicit synthetic trigger diagnostic on a real cached local hit.
				// Counts remain actual owner-verified local-send proxies, never seeded.
				if r.Type != "tlb_hit" || r.Level == nil || *r.Level != "L1" || r.Path != "vector" {
					return nil
				}
				page, known := conn.PPC.Snapshot(ppc.PageKey{PID: uint64(r.PID), VPN: r.VPN})
				if !known || page.Owner == nil || *page.Owner != r.GPU {
					return nil
				}
				source := mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}
				state, _ := conn.MMP.Snapshot(source)
				countKnown := false
				for _, way := range state.Ways {
					countKnown = countKnown || way.AccessKnown
				}
				if !countKnown {
					return nil
				}
				key := fmt.Sprintf("%d:%d:%d", r.PID, r.GPU, r.VPN)
				if triggered[key] {
					return nil
				}
				triggered[key] = true
				synthetic++
				h, e := conn.Trigger(mmp.FaultTrigger{Kind: mmp.Synthetic, Event: mmp.Event{Source: source, Sequence: r.EventID, TimeS: r.Time, RequestID: r.RequestID, VPN: r.VPN}}, "")
				if e == nil {
					handoffs = append(handoffs, h)
				}
				return e
			}
		}
		stream, e = conn.NewTraceStream(cfg, options, func(h pipeline.Handoff) error { handoffs = append(handoffs, h); return nil })
		must(e)
	}
	if policyOn || *mode == "trace" {
		tr = output(*out, "trace")
		collector, e = lt.Attach(p, lt.Config{Enabled: true, MaxRecords: 100000, MaxLinks: 1000000, Writer: tr.z, OnRecord: func(r lt.Record) error {
			if executor != nil {
				if e := executor.Observe(r); e != nil {
					return e
				}
			}
			if stream != nil {
				return stream.Process(r)
			}
			return nil
		}})
		must(e)
	}
	var initial []struct {
		Page    vm.Page
		Binding vm.MappingIdentity
	}
	for va := uint64(4096); va <= maxVA; va += 4096 {
		page, b, ok := d.InspectBinding(pid, va)
		if ok {
			initial = append(initial, struct {
				Page    vm.Page
				Binding vm.MappingIdentity
			}{page, b})
		}
	}
	write(*out, "config.json", map[string]interface{}{"mode": *mode, "length": *size, "taps": 16, "gpu_ids": []int{1, 2}, "pid": pid, "page_bytes": 4096, "serial": true, "magic_copy": false, "visibility": visibility, "epochs": p.MigrationEpochs != nil, "active": activeOn, "proxy_counts": proxy, "synthetic_hit_triggers": proxy, "remote_cost_ns": *remote, "migration_cost_ns": *migration, "unified_input": *unified, "registrations": registrations, "initial_mappings": initial})
	run := func() {
		d.TickLater(p.Engine.CurrentTime())
		must(p.RunChecked())
		if executor != nil {
			must(executor.Check())
		}
	}
	run() // Ordinary timed initialization; no CU event has occurred yet.
	initNS := float64(p.Engine.CurrentTime()) * 1e9
	for i, q := range queues {
		for _, cmd := range parked[i] {
			q.Enqueue(cmd)
		}
		run()
		require(q.NumCommand() == 0, "kernel queue remains pending")
	}
	workNS := float64(p.Engine.CurrentTime()) * 1e9
	require(len(m.Kernels) == 2, "not two real launches")
	for _, k := range m.Kernels {
		require(k.EndNS > k.BeginNS, "kernel did not complete")
	}
	completed := len(m.Requests)
	var unfinished []string
	var replayed, terminal int
	for id, q := range m.Requests {
		if q.ReplayedAs != "" {
			replayed++
			require(q.Completions == 0 && m.Requests[q.ReplayedAs].Replaces == id, "invalid CU replay correlation")
		} else if q.Completions == 1 {
			terminal++
		} else {
			unfinished = append(unfinished, id)
		}
	}
	sort.Strings(unfinished)
	var hashes []string
	for i, q := range queues {
		result := make([]float32, *size)
		d.EnqueueMemCopyD2H(q, result, outs[i])
		run()
		require(q.NumCommand() == 0, "verification queue pending")
		for j, v := range result {
			var expected float32
			for tap := 0; tap < 16; tap++ {
				if j >= tap {
					expected += coeff[tap] * input[j-tap]
				}
			}
			require(v == expected, fmt.Sprintf("GPU%d output[%d] expected%g got%g", i+1, j, expected, v))
		}
		buf := make([]byte, len(result)*4)
		for j, v := range result {
			binary.LittleEndian.PutUint32(buf[j*4:], math.Float32bits(v))
		}
		hashes = append(hashes, fmt.Sprintf("%x", sha256.Sum256(buf)))
	}
	var pages []vm.Page
	for va := uint64(in); va < uint64(in)+uint64(*size*4); va += 4096 {
		page, _, ok := d.InspectBinding(pid, va)
		require(ok && page.Valid, "missing input mapping")
		if !*unified {
			require(page.DeviceID == 1, "stationary input moved")
		}
		pages = append(pages, page)
	}
	var summary lt.Summary
	if collector != nil {
		summary, e = collector.Finish()
		must(e)
		require(summary.Complete, "incomplete P3 capture")
		require(summary.RecordedCounts["demand_access"] == uint64(completed), "CU/P3 demand count mismatch")
		tr.close()
		f, e := os.Open(filepath.Join(*out, "trace.jsonl.gz"))
		must(e)
		z, e := gzip.NewReader(f)
		must(e)
		must(lt.Read(z, nil))
		must(z.Close())
		must(f.Close())
	}
	if pol != nil {
		pol.close()
	}
	if act != nil {
		act.close()
	}
	if !*unified {
		require(m.CopyPulls == 0 && m.CopyBytes == 0, "stationary experiment copied a page")
	}
	requests := output(*out, "requests")
	enc := json.NewEncoder(requests.z)
	ids := make([]string, 0, len(m.Requests))
	for id := range m.Requests {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		must(enc.Encode(struct {
			ID string
			*request
		}{id, m.Requests[id]}))
	}
	requests.close()
	m.Requests = nil
	report := map[string]interface{}{"correct": true, "complete": len(unfinished) == 0, "cu_requests": completed, "unfinished_cu_requests": unfinished, "mode": *mode, "workload_end_ns": workNS, "initialization_end_ns": initNS, "kernel_span_ns": m.Kernels[1].EndNS - m.Kernels[0].BeginNS, "total_end_to_end_ns": float64(p.Engine.CurrentTime()) * 1e9, "wall_seconds": time.Since(start).Seconds(), "output_sha256": hashes, "metrics": m, "input_pages": pages, "trace": summary, "synthetic_triggers": synthetic, "handoffs": handoffs, "genuine_paper_far_faults_available": false, "hardware_counter_evidence_available": false}
	report["cu_replayed_attempts"] = replayed
	report["cu_completed_logical_requests"] = terminal
	if stream != nil {
		report["stream"] = stream.Summary()
		report["estimator"] = conn.Estimator.Snapshot()
		report["ppc"] = conn.PPC.SnapshotStats()
	}
	if executor != nil {
		report["executor"] = executor.Stats()
	}
	if p.DemandVisibility != nil {
		report["visibility"] = p.DemandVisibility.Snapshot()
		report["proactive_services"] = p.DemandVisibility.ProactiveServices
	}
	if p.MigrationEpochs != nil {
		report["migration_history"] = p.MigrationEpochs.History()
	}
	write(*out, "run.json", report)
	require(len(unfinished) == 0, "missing CU completion; inspect unfinished IDs and epoch in run.json")
	must(os.Remove(filepath.Join(*out, "INCOMPLETE")))
	fmt.Printf("Passed real FIR kernels mode=%s work_ns=%.0f kernel_span_ns=%.0f synthetic_triggers=%d\n", *mode, workNS, m.Kernels[1].EndNS-m.Kernels[0].BeginNS, synthetic)
}
