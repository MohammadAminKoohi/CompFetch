package main

import (
	"fmt"
	"os"
	"reflect"
	"testing"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm/mmu"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"github.com/sarchlab/mgpusim/v3/timing/cu"
)

// Explicit read-only progress diagnostic. It preserves pending commands and
// request identities, including when stock execution cannot finish.
func TestP10JBankProgressDiagnostic(t *testing.T) {
	dir := os.Getenv("LIBRA_P10J_DIAGNOSTIC")
	if dir == "" {
		t.Skip("explicit stock diagnostic")
	}
	wd, _ := os.Getwd()
	if err := os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	p := runner.MakeR9NanoBuilder().WithNumGPU(4).WithLog2PageSize(12).Build()
	d := p.Driver
	c := d.Init()
	m := watch(p, c.ProcessID())
	a := attachCausalAudit(p, true, dir)
	input := make([]float32, 16384)
	for i := range input {
		input[i] = float32(i)
	}
	plan := prepareFilterBank(d, c, input, 2)
	path := []interface{}{}
	ports := []sim.Port{}
	for _, pt := range p.GPUs[2].CommandProcessor.AddressTranslators {
		if pt.Component().Name() == "GPU[3].SA[10].L1VAddrTrans[0]" {
			for _, n := range []string{"Top", "Bottom", "Control"} {
				ports = append(ports, pt.Component().GetPortByName(n))
			}
		}
	}
	for _, n := range []string{"Top", "Bottom", "Control"} {
		ports = append(ports, p.GPUs[2].L1VCaches[40].(sim.Component).GetPortByName(n))
	}
	for _, pt := range ports {
		pt := pt
		pt.AcceptHook(&hook{func(h sim.HookCtx) {
			if h.Pos != sim.HookPosPortMsgSend && h.Pos != sim.HookPosPortMsgRetrieve {
				return
			}
			m := h.Item.(sim.Msg)
			v := map[string]interface{}{"time_s": p.Engine.CurrentTime(), "port": pt.Name(), "pos": h.Pos, "type": fmt.Sprintf("%T", m), "id": m.Meta().ID}
			if q, ok := m.(mem.AccessReq); ok {
				v["address"] = q.GetAddress()
			}
			if q, ok := m.(sim.Rsp); ok {
				v["respond_to"] = q.GetRspTo()
			}
			if len(path) >= 50000 {
				t.Fatal("bounded diagnostic exhausted")
			}
			path = append(path, v)
		}})
	}
	run := func() {
		d.TickLater(p.Engine.CurrentTime())
		if err := p.RunChecked(); err != nil {
			t.Fatal(err)
		}
	}
	run()
	for i := 0; i < 4; i++ {
		for _, cmd := range plan.Parked[i] {
			plan.Queues[plan.GPU[i]-1].Enqueue(cmd)
		}
	}
	run()
	for i := 4; i < len(plan.Parked); i++ {
		for _, cmd := range plan.Parked[i] {
			plan.Queues[plan.GPU[i]-1].Enqueue(cmd)
		}
	}
	run()
	qs, gs := []interface{}{}, []interface{}{}
	pending := 0
	for _, q := range plan.Queues {
		pending += q.NumCommand()
		qs = append(qs, map[string]interface{}{"gpu": q.GPUID, "pending": q.NumCommand(), "running": q.IsRunning, "head": p10bState(q.Peek())})
	}
	for _, g := range p.GPUs {
		cus, ats := map[string]interface{}{}, map[string]interface{}{}
		for _, x := range g.CUs {
			u := x.(*cu.ComputeUnit)
			if len(u.InFlightInstFetch)+len(u.InFlightScalarMemAccess)+len(u.InFlightVectorMemAccess) > 0 || p10bState(u)["isPaused"] == true {
				cus[u.Name()] = p10bState(u)
			}
		}
		for _, pt := range g.CommandProcessor.AddressTranslators {
			st := p10bState(pt.Component())
			if st["isFlushing"] == true || st["transactions_length"] != 0 || st["inflightReqToBottom_length"] != 0 {
				ats[pt.Component().Name()] = st
			}
		}
		dispatch := []interface{}{}
		for _, x := range g.CommandProcessor.Dispatchers {
			dispatch = append(dispatch, p10bState(x))
		}
		deep := map[string]interface{}{}
		if len(gs) == 2 {
			for _, pt := range g.CommandProcessor.AddressTranslators {
				if pt.Component().Name() == "GPU[3].SA[10].L1VAddrTrans[0]" {
					deep[pt.Component().Name()] = p10bDeep(reflect.ValueOf(pt.Component()).Elem().FieldByName("inflightReqToBottom"), 6)
				}
			}
			for _, x := range g.L1VCaches[40:41] {
				cs := map[string]interface{}{}
				for _, n := range []string{"transactions", "mshr", "postCoalesceTransactions", "isPaused"} {
					cs[n] = p10bDeep(reflect.ValueOf(x).Elem().FieldByName(n), 6)
				}
				deep[x.Name()] = cs
			}
		}
		gs = append(gs, map[string]interface{}{"CP": p10bState(g.CommandProcessor), "RDMA": p10bState(g.RDMAEngine), "PMC": p10bState(g.PMC), "CUs": cus, "ATs": ats, "dispatchers": dispatch, "sample_physical_chain": deep})
	}
	unresolved, pages := map[string]interface{}{}, map[uint64]interface{}{}
	for id, r := range m.Requests {
		if r.Completions == 0 && r.ReplayedAs == "" {
			unresolved[id] = r
			page, b, ok := d.InspectBinding(c.ProcessID(), r.VA/4096*4096)
			pages[r.VA/4096] = map[string]interface{}{"page": page, "binding": b, "found": ok}
		}
	}
	nativeMMU := p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component().(*mmu.MMU)
	write(dir, "quiescence.json", map[string]interface{}{"time_s": p.Engine.CurrentTime(), "queues": qs, "driver": p10bState(d), "MMU": p10bState(nativeMMU), "GPUs": gs, "kernels": m.Kernels, "unresolved": unresolved, "pages": pages})
	a.output.close()
	write(dir, "physical-path.json", path)
	if pending != 0 {
		t.Fatal(fmt.Sprintf("stock bank incomplete: %d commands", pending))
	}
	front := filterBankReference(input, false)
	refs := [][]float32{front, filterBankReference(front, false), filterBankReference(front, true)}
	for i, dst := range plan.Output {
		got := make([]float32, len(input))
		d.EnqueueMemCopyD2H(plan.Queues[plan.GPU[i]-1], got, dst)
		run()
		for j, v := range got {
			if v != refs[i/4][j] {
				t.Fatalf("CPU stage%d GPU%d[%d]:%g want%g", i/4, plan.GPU[i], j, v, refs[i/4][j])
			}
		}
	}
	write(dir, "CPU-verified.json", map[string]interface{}{"values": 12 * len(input), "kernels": len(m.Kernels), "correct": true})
}
