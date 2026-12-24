package libra

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/akita/v3/tracing"
	"github.com/sarchlab/mgpusim/v3/driver"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"github.com/sarchlab/mgpusim/v3/timing/cu"
)

// Uses actual source CU ports; no origin is inferred from the address.
func p3Issue(f *fixture, gpu, cuID int, addr driver.Ptr, offset uint64, at float64) *operation {
	c := f.p.GPUs[gpu-1].CUs[cuID].(*cu.ComputeUnit)
	f.watch(c.ToVectorMem)
	op := &operation{Name: fmt.Sprintf("op-%d", len(f.r.Operations)), GPU: gpu, Offset: offset, Expected: append([]byte(nil), pattern(1)[offset:offset+64]...)}
	req := mem.ReadReqBuilder{}.WithSrc(c.ToVectorMem).WithDst(c.VectorMemModules.Find(uint64(addr) + offset)).WithPID(f.pid).WithAddress(uint64(addr) + offset).WithByteSize(64).CanWaitForCoalesce().Build()
	op.req = req
	f.ops[req] = op
	f.r.Operations = append(f.r.Operations, op)
	f.schedule(at, func() {
		req.SendTime = f.p.Engine.CurrentTime()
		if err := req.Src.Send(req); err != nil {
			f.check(false, "controlled admission must fit")
			return
		}
		c.InFlightVectorMemAccess = append(c.InFlightVectorMemAccess, cu.VectorMemAccessInfo{ID: op.Name, Read: req})
	})
	return op
}

type p3Outcome struct {
	Counts      map[string]int
	Summary     lt.Summary
	Records     []lt.Record
	Latencies   []float64
	EndNS       float64
	Events      uint64
	Memory      driver.MemoryInspection
	Completions int
	DataHash    string
}

func p3Run(t *testing.T, scenario string, enabled bool) p3Outcome {
	f := newFixture(t, scenario == "migration" || scenario == "invalidation")
	second := f.addr
	if scenario == "separate" || scenario == "multiple_pages" {
		second = f.p.Driver.AllocateMemory(f.ctx, pageBytes)
		q := f.p.Driver.CreateCommandQueue(f.ctx)
		f.p.Driver.EnqueueMemCopyH2D(q, second, pattern(1))
		f.p.Driver.TickLater(f.p.Engine.CurrentTime())
		f.run()
	}
	counts := map[string]int{}
	// Independent counters observe raw successful sends/requests and native TLB
	// steps, separately from collector attribution/encoding.
	for _, g := range f.p.GPUs {
		for _, x := range g.CUs {
			u := x.(*cu.ComputeUnit)
			u.ToVectorMem.AcceptHook(&hook{func(h sim.HookCtx) {
				if h.Pos == sim.HookPosPortMsgSend {
					if _, ok := h.Item.(mem.AccessReq); ok {
						counts["demand_access"]++
					}
				}
			}})
		}
		g.RDMAEngine.ToOutside.AcceptHook(&hook{func(h sim.HookCtx) {
			if h.Pos == sim.HookPosPortMsgSend {
				if _, ok := h.Item.(mem.AccessReq); ok {
					counts["remote_access"]++
				}
			}
		}})
		for _, v := range append(append([]tracing.NamedHookable{}, toNamed(g.L1VTLBs)...), toNamed(g.L2TLBs)...) {
			name := v.Name()
			v.AcceptHook(&hook{func(h sim.HookCtx) {
				if h.Pos != tracing.HookPosTaskStep {
					return
				}
				task := h.Item.(tracing.Task)
				for _, s := range task.Steps {
					kind := map[string]string{"hit": "tlb_hit", "miss": "tlb_miss", "mshr-hit": "tlb_merge"}[s.What]
					if kind != "" {
						counts[kind]++
						if strings.Contains(name, "L2TLB") {
							counts["L2_"+kind]++
						}
					}
				}
			}})
		}
	}
	mmu := f.p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component()
	mmu.GetPortByName("Top").AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosPortMsgRetrieve {
			if _, ok := h.Item.(*vm.TranslationReq); ok {
				counts["page_walk"]++
			}
		}
		if h.Pos == sim.HookPosPortMsgSend {
			if _, ok := h.Item.(*vm.TranslationRsp); ok {
				counts["pte_map"]++
			}
		}
	}})
	mmu.GetPortByName("Migration").AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosPortMsgSend {
			counts["migration_start"]++
		}
		if h.Pos == sim.HookPosPortMsgRetrieve {
			counts["migration_complete"]++
		}
	}})
	var output bytes.Buffer
	c, err := lt.Attach(f.p, lt.Config{Enabled: enabled, MaxRecords: 10000, MaxLinks: 100000, Writer: &output})
	if err != nil {
		t.Fatal(err)
	}
	var eventCount uint64
	f.p.Engine.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosBeforeEvent {
			eventCount++
		}
	}})
	run := func(gpu, unit int, addr driver.Ptr, off uint64) {
		op := p3Issue(f, gpu, unit, addr, off, f.now()+1)
		f.run()
		f.verifyOp(op)
	}
	switch scenario {
	case "local":
		run(1, 0, f.addr, 0)
	case "cached":
		run(1, 0, f.addr, 0)
		run(1, 0, f.addr, 64)
	case "lower_hit":
		run(1, 0, f.addr, 0)
		run(1, 1, f.addr, 64)
	case "separate":
		a := p3Issue(f, 1, 0, f.addr, 0, f.now()+1)
		b := p3Issue(f, 1, 1, second, 64, f.now()+1)
		f.run()
		f.verifyOp(a)
		f.verifyOp(b)
	case "multiple_pages":
		run(1, 0, f.addr, 0)
		run(1, 0, second, 64)
	case "shared":
		a := p3Issue(f, 1, 0, f.addr, 0, f.now()+1)
		b := p3Issue(f, 1, 1, f.addr, 64, f.now()+1)
		f.run()
		f.verifyOp(a)
		f.verifyOp(b)
	case "remote":
		run(2, 0, f.addr, 0)
		run(2, 0, f.addr, 64)
	case "migration":
		run(2, 0, f.addr, 0)
		run(2, 0, f.addr, 64)
	case "invalidation":
		run(1, 0, f.addr, 0)
		run(2, 0, f.addr, 64)
		run(1, 0, f.addr, 128)
	}
	f.end()
	s, err := c.Finish()
	if err != nil {
		t.Fatal(err)
	}
	var records []lt.Record
	if enabled {
		if err := lt.Read(bytes.NewReader(output.Bytes()), func(r lt.Record) error { records = append(records, r); return nil }); err != nil {
			t.Fatal(err)
		}
		if !s.Complete || s.Unattributed != 0 {
			t.Fatalf("incomplete trace: %+v", s)
		}
		for kind, n := range counts {
			if strings.HasPrefix(kind, "L2_") {
				continue
			}
			if kind == "migration_start" || kind == "migration_complete" || kind == "page_walk" || kind == "pte_map" || kind == "demand_access" || kind == "remote_access" || strings.HasPrefix(kind, "tlb_") {
				if s.RecordedCounts[kind] != uint64(n) {
					t.Errorf("%s independent=%d trace=%d", kind, n, s.RecordedCounts[kind])
				}
			}
		}
		l2 := 0
		cus := map[int]bool{}
		for _, r := range records {
			if r.Type == "tlb_miss" && r.Level != nil && *r.Level == "L2" {
				l2++
			}
			if r.Type == "demand_access" {
				cus[r.CU] = true
			}
		}

		if scenario == "separate" || scenario == "lower_hit" || scenario == "shared" {
			for _, r := range records {
				if r.Type == "demand_access" {
					want := uint64(f.addr)
					if r.CU == 1 {
						want = uint64(second) + 64
					}
					if r.VA != want {
						t.Fatalf("actual CU %d address mismatch: got %#x want %#x", r.CU, r.VA, want)
					}
				}
			}
		}
		if scenario == "shared" {
			var miss, merge *lt.Record
			for i := range records {
				r := &records[i]
				if r.Level != nil && *r.Level == "L2" {
					if r.Type == "tlb_miss" {
						miss = r
					}
					if r.Type == "tlb_merge" {
						merge = r
					}
				}
			}
			if miss == nil || merge == nil || miss.CU == merge.CU || miss.RelatedID == nil || merge.RelatedID == nil || *miss.RelatedID != *merge.RelatedID {
				t.Fatal("merged CUs/downstream correlation not authentic")
			}
		}
		if s.RecordedCounts["migration_trigger"] != uint64(counts["migration_start"]) {
			t.Fatal("migration decision/start mismatch in one-page fixture")
		}
		if l2 != counts["page_walk"] {
			t.Errorf("L2 misses %d != walks %d", l2, counts["page_walk"])
		}
		// After shootdown TLB invalidation, the replayed post-migration demand
		// incurs an extra L2 TLB miss (migration: 1->2, invalidation: 3->4).
		want := 1
		if scenario == "separate" || scenario == "multiple_pages" || scenario == "migration" {
			want = 2
		}
		if scenario == "invalidation" {
			want = 4
		}
		if l2 != want {
			t.Errorf("expected %d last-level misses, got %d", want, l2)
		}
		if scenario == "separate" || scenario == "shared" || scenario == "lower_hit" {
			if !cus[0] || !cus[1] || len(cus) != 2 {
				t.Fatal("two authentic CU sources not distinguished", cus)
			}
		}
		if scenario == "shared" && counts["L2_tlb_merge"] != 1 {
			t.Errorf("expected one L2 merge: %v", counts)
		}
		if scenario == "cached" && counts["tlb_hit"] != 1 {
			t.Errorf("expected repeated L1 hit: %v", counts)
		}
		if scenario == "lower_hit" && counts["L2_tlb_hit"] != 1 {
			t.Errorf("expected L2 hit for CU 1: %v", counts)
		}
	}
	out := p3Outcome{Counts: counts, Summary: s, Records: records, EndNS: f.now(), Events: eventCount, Memory: f.snapshot()}
	var data []byte
	for _, o := range f.r.Operations {
		out.Latencies = append(out.Latencies, o.CompleteNS-o.AdmitNS)
		out.Completions += o.Completions
		data = append(data, o.Received...)
	}
	out.DataHash = fmt.Sprintf("%x", sha256.Sum256(data))
	if dir := os.Getenv("LIBRA_P3_OUT"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		label := strings.ReplaceAll(t.Name(), "/", "_")
		if enabled {
			label += "-on"
		} else {
			label += "-off"
		}
		if enabled {
			if err := os.WriteFile(filepath.Join(dir, label+".jsonl"), output.Bytes(), 0644); err != nil {
				t.Fatal(err)
			}
		}
		b, _ := json.MarshalIndent(out, "", "  ")
		if err := os.WriteFile(filepath.Join(dir, label+".json"), b, 0644); err != nil {
			t.Fatal(err)
		}
	}
	return out
}
func TestP3Controlled(t *testing.T) {
	for _, s := range []string{"local", "cached", "lower_hit", "separate", "multiple_pages", "shared", "remote", "migration", "invalidation"} {
		t.Run(s, func(t *testing.T) {
			off := p3Run(t, s, false)
			on := p3Run(t, s, true)
			if !reflect.DeepEqual(off.Counts, on.Counts) || off.Completions != on.Completions || off.DataHash != on.DataHash {
				t.Fatal("tracing changed memory activity/data", off.Counts, on.Counts)
			}
			// Each fresh fixture has a distinct process ID. Compare all other page state.
			off.Memory.Page.PID = 0
			on.Memory.Page.PID = 0
			if off.Memory != on.Memory {
				t.Fatal("tracing changed final memory state")
			}
			if s != "separate" && s != "migration" && s != "invalidation" && off.Events != on.Events {
				t.Fatal("deterministic event count changed")
			}
			if s != "migration" && s != "invalidation" {
				if off.EndNS != on.EndNS || !reflect.DeepEqual(off.Latencies, on.Latencies) {
					t.Fatalf("deterministic behavior changed: off time/events=%v/%d on=%v/%d", off.EndNS, off.Events, on.EndNS, on.Events)
				}
			}
		})
	}
}

func toNamed(in []runner.TraceableComponent) []tracing.NamedHookable {
	out := make([]tracing.NamedHookable, len(in))
	for i, v := range in {
		out[i] = v
	}
	return out
}

// Diagnose natural ordering variability with off/off controls before relaxing
// any paired event-count expectation for the concurrent separate-page case.
func TestP3OrderingControl(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		for i := 0; i < 5; i++ {
			t.Run(fmt.Sprintf("enabled-%t-run-%d", enabled, i), func(t *testing.T) {
				o := p3Run(t, "separate", enabled)
				t.Logf("enabled=%t end_ns=%v events=%d latencies=%v counts=%v", enabled, o.EndNS, o.Events, o.Latencies, o.Counts)
			})
		}
	}
}
