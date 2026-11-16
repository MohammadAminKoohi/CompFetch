package libra

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/mgpusim/v3/protocol"
	"os"
	"path/filepath"
	"testing"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/mmu"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"github.com/sarchlab/mgpusim/v3/timing/cu"
	pmc "github.com/sarchlab/mgpusim/v3/timing/pagemigrationcontroller"
)

// Controlled native actions prove physical lifecycle, not policy-generated ISA
// prefetches. The real-policy/kernel experiment is recorded separately.
func TestP9JNativeRepeatedMovement(t *testing.T) {
	for _, dirty := range []bool{false, true} {
		for _, overlap := range []bool{false, true} {
			t.Run(fmt.Sprintf("dirty=%v/overlap=%v", dirty, overlap), func(t *testing.T) { p9jMoves(t, dirty, false, overlap, false) })
		}
	}
}
func TestP9JNativeFrameReuse(t *testing.T) { p9jMoves(t, true, true, true, true) }

func TestP9JDelayedWriteSnapshot(t *testing.T) { p9jMoves(t, true, false, true, true) }

func p9jMoves(t *testing.T, dirty, reuse, overlap, delayed bool, earlyOption ...bool) {
	early := len(earlyOption) > 0 && earlyOption[0]
	selective := len(earlyOption) > 1 && earlyOption[1]
	concurrent := early || selective
	var edits []func(runner.R9NanoPlatformBuilder) runner.R9NanoPlatformBuilder
	// A bounded allocator-exhaustion fixture exercises real frame reuse without
	// changing physical HBM geometry. This is not a workload/performance profile.
	if reuse {
		edits = append(edits, func(b runner.R9NanoPlatformBuilder) runner.R9NanoPlatformBuilder {
			return b.WithGPUAllocatableBytes(32 * 1024 * 1024)
		})
	}
	var setup func(*runner.Platform)
	if len(earlyOption) > 2 && earlyOption[2] {
		setup = func(p *runner.Platform) {
			if e := p.EnableRemoteUncacheable(); e != nil {
				t.Fatal(e)
			}
		}
	}
	f := newFixtureConfigured(t, true, 4, setup, edits...)
	var independentRead, independentWrite driver.Ptr
	if concurrent {
		independentRead = f.p.Driver.AllocateUnifiedMemoryOnGPU(f.ctx, 4096, 4)
		independentWrite = f.p.Driver.AllocateUnifiedMemoryOnGPU(f.ctx, 4096, 4)
		q := f.p.Driver.CreateCommandQueue(f.ctx)
		f.p.Driver.EnqueueMemCopyH2D(q, independentRead, pattern(1))
		f.p.Driver.EnqueueMemCopyH2D(q, independentWrite, pattern(9))
		f.p.Driver.TickLater(f.p.Engine.CurrentTime())
		f.run()
	}
	v := vm.DefaultDemandVisibilityConfig(4)
	v.UnifiedEpochs = true
	if e := f.p.EnableDemandVisibility(v); e != nil {
		t.Fatal(e)
	}
	if e := f.p.EnableMigrationEpochs(vm.DefaultMigrationConfig(4)); e != nil {
		t.Fatal(e)
	}
	if e := f.p.EnableMigrationLifecycle(); e != nil {
		t.Fatal(e)
	}
	if concurrent {
		if selective {
			q, ok := interface{}(f.p).(interface{ EnablePageSelective() error })
			if !ok {
				t.Fatal("native page-selective isolation is not implemented")
			}
			if err := q.EnablePageSelective(); err != nil {
				t.Fatal(err)
			}
		} else if e := f.p.EnableEarlyRestart(); e != nil {
			t.Fatal(e)
		}
	}
	if overlap {
		if e := f.p.MigrationEpochs.EnableRestartOverlap(); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := f.p.DemandVisibility.RegisterPage(f.pid, uint64(f.addr), true); e != nil {
		t.Fatal(e)
	}
	if concurrent {
		for _, a := range []driver.Ptr{independentRead, independentWrite} {
			if _, e := f.p.DemandVisibility.RegisterPage(f.pid, uint64(a), true); e != nil {
				t.Fatal(e)
			}
		}
	}
	m := f.p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component().(*mmu.MMU)
	if e := m.EnablePageActions(f.pid, 32); e != nil {
		t.Fatal(e)
	}
	client := sim.NewLimitNumMsgPort(m, 8, "LifecycleClient")
	link := sim.NewDirectConnection("LifecycleLink", f.p.Engine, sim.GHz)
	link.PlugIn(client, 8)
	link.PlugIn(m.GetPortByName("PageActions"), 8)
	var counterStep func(int, []byte)
	if len(earlyOption) > 3 && earlyOption[3] {
		counterStep = p10nLifecycleCounter(t, f)
	}
	before, birth, ok := f.p.Driver.InspectBinding(f.pid, uint64(f.addr))
	if !ok {
		t.Fatal("binding")
	}
	free := map[int]uint64{}
	for g := 1; g <= 4; g++ {
		free[g], _ = f.p.Driver.AvailablePages(g)
	}
	expected := pattern(1)
	var waiting []*operation
	var independent []*operation
	var preControl []*operation
	var duringCopy []*operation
	retiredWhileBActive := false
	var issuedIndependentEpoch uint64
	if concurrent {
		// Genuine controlled B accesses establish non-target TLB entries before
		// the cut. The normal addressed invalidation retains those entries;
		// cache data still undergoes the complete P9J flush/reset.
		for gpu := 1; gpu <= 4; gpu++ {
			for unit := 1; unit <= 4; unit++ {
				op := p3Issue(f, gpu, unit, independentRead, 0, f.now()+1)
				f.run()
				f.verifyOp(op)
			}
		}
		warm := p10gIssueWrite(f, 4, 5, independentWrite, 128, pattern(9)[128:192], f.now()+1)
		f.run()
		f.verifyOp(warm)
		f.p.Engine.AcceptHook(&hook{func(h sim.HookCtx) {
			if h.Pos != sim.HookPosAfterEvent {
				return
			}
			a := f.p.MigrationEpochs.Active()
			if a == nil || a.Stage != "copy_started" || a.Token.Epoch == issuedIndependentEpoch {
				return
			}
			for gpu := 1; gpu <= 4; gpu++ {
				for unit := 1; unit <= 4; unit++ {
					if f.p.GPUs[gpu-1].CUs[unit].(*cu.ComputeUnit).MigrationProducerClosed() {
						return
					}
				}
			}
			if f.p.GPUs[3].CUs[5].(*cu.ComputeUnit).MigrationProducerClosed() {
				return
			}
			issuedIndependentEpoch = a.Token.Epoch
			if selective {
				duringCopy = nil
				for gpu := 1; gpu <= 4; gpu++ {
					off := uint64(1536 + gpu*64)
					duringCopy = append(duringCopy, f.issue(gpu, off, expected[off:off+64], false, f.now()+200))
				}
			}
			independent = nil
			for n := 0; n < 64; n++ {
				independent = append(independent, p3Issue(f, 4, 1+n%4, independentRead, uint64(n*64), f.now()+1+float64(n*8)))
			}
			independent = append(independent, p10gIssueWrite(f, 4, 5, independentWrite, 128, pattern(7)[128:192], f.now()+2))
			for gpu := 1; gpu <= 3; gpu++ {
				for n := 0; n < 16; n++ {
					independent = append(independent, p3Issue(f, gpu, 1+n%4, independentRead, uint64(n*64), f.now()+1+float64(n*8)))
				}
			}
		}})
	}
	f.p.Driver.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != vm.HookMigrationEpoch {
			return
		}
		x := h.Item.(vm.MigrationSnapshot)
		if x.Token.VAddr != uint64(f.addr) {
			return
		}
		if x.Stage == "reserved" {
			if selective {
				for n := 0; n < 32; n++ {
					preControl = append(preControl, p3Issue(f, 4, 1+n%4, independentRead, uint64(n*64), f.now()+1+float64(n*2)))
				}
			}
			waiting = nil
			for g := 1; g <= 4; g++ {
				off := uint64(512 + g*64)
				waiting = append(waiting, f.issue(g, off, expected[off:off+64], false, f.now()+1))
			}
		}
		if early && x.Stage == "copy_complete" {
			active := !f.p.MigrationEpochs.PhysicalTrafficIdle()
			retiredWhileBActive = retiredWhileBActive || active
			f.r.Metrics[fmt.Sprintf("epoch_%d_retired_with_unrelated_physical_traffic", x.Token.Epoch)] = active
		}
		p, b, ok := f.p.Driver.InspectBinding(f.pid, uint64(f.addr))
		if !ok || b.Allocation != birth.Allocation {
			t.Fatal("native lifetime changed")
		}
		if x.Stage != "committed" {
			if p.PAddr != x.Token.SourcePA || p.DeviceID != x.Token.SourceGPU || b.Version != x.Token.Mapping {
				t.Fatal("destination published early")
			}
		}
	}})
	var oldWrite *mem.WriteReq
	oldWriteACK := 0
	if delayed {
		oldWrite = mem.WriteReqBuilder{}.WithSrc(f.p.GPUs[2].RDMAEngine.ToL2).WithDst(f.p.GPUs[2].RDMAEngine.ToL1).WithAddress(before.PAddr + 256).WithData(pattern(7)[256:320]).Build()
		sent := false
		f.p.GPUs[2].CommandProcessor.ToDriver.AcceptHook(&hook{func(h sim.HookCtx) {
			if h.Pos == sim.HookPosPortMsgRetrieve && !sent {
				if q, ok := h.Item.(*protocol.ShootDownCommand); ok && q.ProducerClosure {
					oldWrite.SendTime = f.p.Engine.CurrentTime()
					if e := oldWrite.Src.Send(oldWrite); e != nil {
						t.Fatal(e)
					}
					sent = true
				}
			}
		}})
		f.p.Engine.AcceptHook(&hook{func(h sim.HookCtx) {
			if h.Pos == sim.HookPosAfterEvent {
				if r, ok := oldWrite.Src.Peek().(*mem.WriteDoneRsp); ok && r.RespondTo == oldWrite.ID {
					oldWrite.Src.Retrieve(f.p.Engine.CurrentTime())
					oldWriteACK++
				}
			}
		}})
	}
	controlACKs := map[uint64]map[string]map[string]bool{}
	f.p.Driver.GetPortByName("GPU").AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != sim.HookPosPortMsgRetrieve {
			return
		}
		q, ok := h.Item.(interface {
			sim.Msg
			MigrationControlInfo() *protocol.MigrationControl
		})
		if !ok {
			return
		}
		v := q.MigrationControlInfo()
		if v.Migration == nil || v.Migration.VAddr != uint64(f.addr) {
			return
		}
		switch h.Item.(type) {
		case *protocol.RDMADrainRspToDriver, *protocol.ShootDownCompleteRsp, *protocol.GPURestartRsp, *protocol.RDMARestartRspToDriver:
			key := fmt.Sprintf("%T/%v/%s", h.Item, v.ProducerClosure, v.RestartPart)
			epoch := v.Migration.Epoch
			if controlACKs[epoch] == nil {
				controlACKs[epoch] = map[string]map[string]bool{}
			}
			if controlACKs[epoch][key] == nil {
				controlACKs[epoch][key] = map[string]bool{}
			}
			if v.RespondTo == "" || controlACKs[epoch][key][q.Meta().Src.Name()] {
				t.Fatal("duplicate/uncorrelated native ACK")
			}
			controlACKs[epoch][key][q.Meta().Src.Name()] = true
		}
	}})
	var reusedAllocation driver.Ptr
	var pulls []*pmc.DataPullReq
	for _, g := range f.p.GPUs {
		g.PMC.GetPortByName("Remote").AcceptHook(&hook{func(h sim.HookCtx) {
			if h.Pos == sim.HookPosPortMsgSend {
				if q, ok := h.Item.(*pmc.DataPullReq); ok {
					c := *q
					pulls = append(pulls, &c)
				}
			}
		}})
	}
	for step, dst := range []uint64{2, 3, 1} {
		page, b, _ := f.p.Driver.InspectBinding(f.pid, uint64(f.addr))
		owner := int(page.DeviceID)
		if dirty {
			expected = pattern(step + 2)
			for off := 0; off < 4096; off += 64 {
				f.access(owner, uint64(off), expected[off:off+64], true)
			}
		}
		grants := []vm.VisibilityToken{}
		for g := 1; g <= 4; g++ {
			f.access(g, uint64(128+g*64), expected[128+g*64:192+g*64], false)
		}
		// Existing grants from all participants must fail after this ownership change.
		for g := 1; g <= 4; g++ {
			q := &vm.TranslationReq{MsgMeta: sim.MsgMeta{ID: fmt.Sprintf("inspect-grant-%d-%d", step, g)}, PID: f.pid, VAddr: uint64(f.addr), DeviceID: uint64(g)}
			state, p := f.p.DemandVisibility.Admit(q)
			if state == "ready" && p.Token != nil {
				grants = append(grants, *p.Token)
			}
		}
		if delayed && step == 0 {
			copy(expected[256:320], pattern(7)[256:320])
		}
		id := fmt.Sprintf("controlled-p9j-%d", step)
		req := &vm.PageActionReq{MsgMeta: sim.MsgMeta{ID: id, Src: client, Dst: m.GetPortByName("PageActions")}, DecisionID: id, PredictionRequestID: "controlled-native-not-policy", EventID: uint64(step + 1), PID: f.pid, VAddr: uint64(f.addr), Requester: dst, Destination: dst, Owner: page.DeviceID, Expected: b, Kind: "migrate"}
		f.schedule(f.now()+1, func() {
			req.SendTime = f.p.Engine.CurrentTime()
			if e := client.Send(req); e != nil {
				t.Fatal(e)
			}
		})
		startEvents := len(f.r.Events)
		f.run()
		rsp, ok := client.Retrieve(f.p.Engine.CurrentTime()).(*vm.PageActionRsp)
		if !ok || rsp.Failure != "" || rsp.Epoch == nil || rsp.Epoch.Stage != "complete" {
			t.Fatal("native completion", rsp)
		}
		s := rsp.Epoch
		if counterStep != nil {
			counterStep(int(dst), expected)
		}

		if selective && (!s.PageSelective || s.EarlyRestart) {
			t.Fatal("wrong selective protocol")
		}
		if early && !s.EarlyRestart {
			t.Fatal("early native protocol was not selected")
		}
		phases := 5
		if early {
			phases = 6
		}
		if selective {
			phases = 3
		}
		if len(controlACKs[s.Token.Epoch]) != phases {
			t.Fatal("native ACK phase omitted", controlACKs[s.Token.Epoch])
		}
		for _, ports := range controlACKs[s.Token.Epoch] {
			if len(ports) != 4 {
				t.Fatal("native participant omitted")
			}
			for _, g := range f.p.GPUs {
				if !ports[g.CommandProcessor.ToDriver.Name()] {
					t.Fatal("wrong ACK source")
				}
			}
		}
		sourcePort := f.p.GPUs[owner-1].PMC.GetPortByName("LocalMem").Name()
		reads := map[string]bool{}
		completedReads := map[string]bool{}
		for _, e := range f.r.Events[startEvents:] {
			if concurrent && e.Action == "send" && e.Type == "*mem.WriteReq" && e.Address >= page.PAddr && e.Address-page.PAddr < 4096 && e.NS >= s.Times["isolated"]*1e9 && e.NS <= s.Times["source_released"]*1e9 {
				t.Fatal("ordinary write modified isolated source after clean cut", e)
			}
			if e.Action == "send" && e.Type == "*mem.ReadReq" && e.Src == sourcePort && e.Address >= page.PAddr && e.Address < page.PAddr+4096 {
				reads[e.ID] = true
			}
		}
		for _, e := range f.r.Events[startEvents:] {
			if e.Action == "retrieve" && e.Type == "*mem.DataReadyRsp" && e.Dst == sourcePort && reads[e.RspTo] {
				if completedReads[e.RspTo] || e.NS > s.Times["source_retired"]*1e9 {
					t.Fatal("source read not retired exactly once before source certificate")
				}
				completedReads[e.RspTo] = true
			}
		}
		if len(reads) != 64 || len(completedReads) != 64 {
			t.Fatal("source physical descendant population", len(reads), len(completedReads))
		}
		for _, op := range waiting {
			f.verifyOp(op)
			if op.Completions != 1 || op.CompleteNS < s.Times["complete"]*1e9 {
				t.Fatal("waiter completed before commit/Finish or twice")
			}
		}
		if len(waiting) != 4 {
			t.Fatal("waiting CU omitted")
		}
		if delayed && step == 0 && oldWriteACK != 1 {
			t.Fatal("old write not acknowledged exactly once")
		}
		if s.Times["source_retired"] < s.Times["copy_complete"] || !concurrent && s.Times["source_retired"] > s.Times["gpu_restarted"] || s.Times["source_released"] < s.Times["committed"] {
			t.Fatal("lifetime barrier ordering")
		}
		if concurrent {
			inside := 0
			for _, op := range independent {
				f.verifyOp(op)
				if s.Times["copy_started"]*1e9 < op.CompleteNS && op.CompleteNS < s.Times["copy_complete"]*1e9 {
					inside++
				}
			}
			if inside == 0 {
				t.Fatal("no unrelated CU completion strictly during physical copying")
			}
			if early && !(s.Times["isolated"] <= s.Times["copy_started"] && s.Times["isolated"] <= s.Times["early_restarted"] && s.Times["early_restarted"] <= s.Times["early_copy_joined"] && s.Times["copy_complete"] <= s.Times["early_copy_joined"]) {
				t.Fatal("copy before certified early restart")
			}
			f.r.Metrics[fmt.Sprintf("copy_%d_unrelated_completions", step)] = inside
			t.Logf("controlled native epoch%d: actual copy %.0f..%.0f ns, independent CU completions strictly inside=%d; source retired/released after complete copy", s.Token.Epoch, s.Times["copy_started"]*1e9, s.Times["copy_complete"]*1e9, inside)
			check := p3Issue(f, 4, 5, independentWrite, 128, f.now()+1)
			check.Expected = pattern(7)[128:192]
			f.run()
			f.verifyOp(check)
		}
		if selective {
			if len(duringCopy) != 4 {
				t.Fatal("copy-time A demand participant omitted")
			}
			for _, op := range duringCopy {
				f.verifyOp(op)
				if op.AdmitNS <= s.Times["copy_started"]*1e9 || op.AdmitNS >= s.Times["copy_complete"]*1e9 || op.CompleteNS < s.Times["complete"]*1e9 {
					t.Fatal("new A demand did not wait for authoritative post-copy binding", op)
				}
			}
			beforeCopy := 0
			for _, op := range preControl {
				f.verifyOp(op)
				if s.Times["reserved"]*1e9 < op.CompleteNS && op.CompleteNS < s.Times["isolated"]*1e9 {
					beforeCopy++
				}
			}
			if beforeCopy == 0 {
				t.Fatal("no unrelated CU completion during pre-copy isolation")
			}
			t.Logf("epoch%d unrelated CU completions during page isolation=%d", s.Token.Epoch, beforeCopy)
			preControl = nil
		}
		if s.SourceRetained || !s.SourceRetired || !s.SourceReleased || s.Committed.IsPinned {
			t.Fatal("native source was not retired/released and destination remains pinned", s)
		}
		p, now, _ := f.p.Driver.InspectBinding(f.pid, uint64(f.addr))
		if now.Allocation != birth.Allocation || now.Version != birth.Version+uint64(step+1) || p.DeviceID != dst || p.IsMigrating {
			t.Fatal("logical lifetime/owner", p, now)
		}
		if s.Bytes != 4096 || s.Token.SourcePA != page.PAddr || s.Token.SourceGPU != page.DeviceID || s.Token.DestinationGPU != dst {
			t.Fatal("copy identity", s)
		}
		f.readPage(int(dst), expected)
		for _, old := range grants {
			if f.p.DemandVisibility.Validate(&vm.TranslationReq{PID: f.pid, VAddr: uint64(f.addr), DeviceID: 4}, &old) {
				t.Fatal("old grant valid")
			}
		}
		for g := 1; g <= 4; g++ {
			n, _ := f.p.Driver.AvailablePages(g)
			want := free[g]
			if g == 1 {
				want++
			}
			if uint64(g) == dst {
				want--
			}
			if n != want {
				t.Fatal("capacity conservation", step, g, n, want)
			}
		}
		if reuse && step == 0 {
			f.p.Driver.SelectGPU(f.ctx, owner)
			n, _ := f.p.Driver.AvailablePages(owner)
			allocations := []driver.Ptr{}
			var reused driver.Ptr
			for j := uint64(0); j < n; j++ {
				a := f.p.Driver.AllocateMemory(f.ctx, 4096)
				allocations = append(allocations, a)
				p, nb, found := f.p.Driver.InspectBinding(f.pid, uint64(a))
				if found && p.PAddr == before.PAddr {
					if nb.Allocation == birth.Allocation {
						t.Fatal("birth reused")
					}
					reused = a
				}
			}
			// Exhausted return destination: real admission must fail before controls,
			// preserving the current GPU2 mapping and both allocations' data.
			cur, curb, _ := f.p.Driver.InspectBinding(f.pid, uint64(f.addr))
			oom := &vm.PageActionReq{MsgMeta: sim.MsgMeta{ID: "controlled-p9j-return-oom", Src: client, Dst: m.GetPortByName("PageActions")}, DecisionID: "controlled-p9j-return-oom", PredictionRequestID: "controlled-native-not-policy", EventID: 99, PID: f.pid, VAddr: uint64(f.addr), Requester: 1, Destination: 1, Owner: cur.DeviceID, Expected: curb, Kind: "migrate"}
			oldPulls := len(pulls)
			f.schedule(f.now()+1, func() {
				oom.SendTime = f.p.Engine.CurrentTime()
				if e := client.Send(oom); e != nil {
					t.Fatal(e)
				}
			})
			f.run()
			failed, ok := client.Retrieve(f.p.Engine.CurrentTime()).(*vm.PageActionRsp)
			after, ab, _ := f.p.Driver.InspectBinding(f.pid, uint64(f.addr))
			if !ok || failed.Failure == "" || after.DeviceID != cur.DeviceID || after.PAddr != cur.PAddr || ab != curb || len(pulls) != oldPulls || f.p.MigrationEpochs.Active() != nil {
				t.Fatal("next OOM move did not safely preserve current allocation")
			}
			reusedAllocation = reused
			if reused == 0 {
				t.Fatal("actual source frame not reused")
			}
			q := f.p.Driver.CreateCommandQueue(f.ctx)
			f.p.Driver.EnqueueMemCopyH2D(q, reused, pattern(9))
			f.p.Driver.TickLater(f.p.Engine.CurrentTime())
			f.run()
			reads := 0
			f.p.GPUs[0].PMC.GetPortByName("LocalMem").AcceptHook(&hook{func(h sim.HookCtx) {
				if h.Pos == sim.HookPosPortMsgSend {
					reads++
				}
			}})
			f.p.GPUs[0].PMC.LegacyUnvalidatedPulls = true // cannot disable protection in a supported lifecycle
			for _, old := range pulls {
				old.SendTime = f.p.Engine.CurrentTime()
				if e := old.Src.Send(old); e != nil { // real one-packet link backpressure: run accepted traffic before retrying this same rejected probe.
					f.run()
					old.SendTime = f.p.Engine.CurrentTime()
					if e = old.Src.Send(old); e != nil {
						t.Fatal(e)
					}
				}
				f.run()
			}
			f.p.GPUs[0].PMC.LegacyUnvalidatedPulls = false
			if reads != 0 {
				t.Fatal("stale PMC pull reached reused physical frame", reads)
			}
			got := make([]byte, 4096)
			f.p.Driver.EnqueueMemCopyD2H(q, got, reused)
			f.p.Driver.TickLater(f.p.Engine.CurrentTime())
			f.run()
			if !bytes.Equal(got, pattern(9)) {
				t.Fatal("reused allocation corrupted")
			}
			f.readPage(2, expected)
			// Leave space for the later GPU3→GPU1 return while retaining the reused page.
			for _, p := range allocations {
				if p != reused {
					if e := f.p.Driver.FreeMemory(f.ctx, p); e != nil {
						t.Fatal(e)
					}
				}
			}
			free[1]-- // the independently live reused allocation consumes exactly one frame.
		}
		t.Logf("step%d owner%d→%d mapping%d bytes%d source retained=%v pinned=%v", step, owner, dst, now.Version, s.Bytes, s.SourceRetained, p.IsPinned)
	}
	if reusedAllocation != 0 {
		q := f.p.Driver.CreateCommandQueue(f.ctx)
		got := make([]byte, 4096)
		f.p.Driver.EnqueueMemCopyD2H(q, got, reusedAllocation)
		f.p.Driver.TickLater(f.p.Engine.CurrentTime())
		f.run()
		if !bytes.Equal(got, pattern(9)) {
			t.Fatal("late old dirty descendant corrupted reused frame after later global flushes")
		}
		f.readPage(1, expected)
	}
	if early && !retiredWhileBActive {
		t.Fatal("native retirement was never exercised with unrelated physical traffic active")
	}
	if root := os.Getenv("LIBRA_P9J_OUT"); root != "" {
		dir := filepath.Join(root, t.Name())
		if e := os.MkdirAll(dir, 0755); e != nil {
			t.Fatal(e)
		}
		b, _ := json.MarshalIndent(map[string]interface{}{"history": f.p.MigrationEpochs.History(), "operations": f.r.Operations, "events": f.r.Events, "reuse_fixture": reuse, "source_retained": false}, "", "  ")
		if e := os.WriteFile(filepath.Join(dir, "native.json"), append(b, '\n'), 0644); e != nil {
			t.Fatal(e)
		}
	}
}
