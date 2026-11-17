package main

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/mmu"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/benchmarks/heteromark/fir"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/kernels"
	"github.com/sarchlab/mgpusim/v3/protocol"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

// Controlled physical migration plus ORIGINAL ISA work, not a PPC benchmark.
// The same native source fence protects a newly launched kernel's A accesses.
func TestP10ONativePreparedKernelDuringMigration(t *testing.T) {
	for _, mode := range []string{"global", "early", "selective", "selective-A", "selective-A-noret"} {
		t.Run(mode, func(t *testing.T) { testP10OLaunch(t, mode) })
	}
}

func testP10OLaunch(t *testing.T, mode string) {
	wd, _ := os.Getwd()
	if err := os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)
	p := runner.MakeR9NanoBuilder().WithNumGPU(4).WithLog2PageSize(12).Build()
	if strings.HasSuffix(mode, "-noret") {
		if err := p.EnableRemoteUncacheable(); err != nil {
			t.Fatal(err)
		}
	}
	d := p.Driver
	c := d.Init()
	input := make([]float32, 1024)
	for i := range input {
		input[i] = float32(i)
	}
	a := d.AllocateUnifiedMemoryOnGPU(c, 4096, 1)
	d.SelectGPU(c, 3)
	q := d.CreateCommandQueue(c)
	b := d.AllocateMemory(c, 4096)
	out := d.AllocateMemory(c, 4096)
	filter := d.AllocateMemory(c, 64)
	hist := d.AllocateMemory(c, 64)
	d.EnqueueMemCopyH2D(q, a, input)
	d.EnqueueMemCopyH2D(q, b, input)
	d.EnqueueMemCopyH2D(q, out, make([]float32, 1024))
	d.EnqueueMemCopyH2D(q, filter, filterBankCoefficients(false))
	d.EnqueueMemCopyH2D(q, hist, make([]float32, 16))
	if strings.Contains(mode, "-A") {
		b = a
	}
	co := kernels.LoadProgram("benchmarks/heteromark/fir/kernels.hsaco", "FIR")
	if co == nil {
		t.Fatal("original ISA missing")
	}
	args := fir.KernelArgs{Input: b, Output: out, Filter: filter, History: hist, NumTaps: 16}
	d.EnqueueLaunchKernel(q, co, [3]uint32{1024, 1, 1}, [3]uint16{256, 1, 1}, &args)
	init := d.CreateCommandQueue(c)
	var prepared *driver.LaunchKernelCommand
	for _, cmd := range commands(q) {
		if k, ok := cmd.(*driver.LaunchKernelCommand); ok {
			prepared = k
		} else {
			init.Enqueue(cmd)
		}
	}
	if prepared == nil {
		t.Fatal("prepared native launch missing")
	}
	v := vm.DefaultDemandVisibilityConfig(4)
	v.UnifiedEpochs = true
	v.MaxPages = 4096
	if err := p.EnableDemandVisibility(v); err != nil {
		t.Fatal(err)
	}
	if err := p.EnableMigrationEpochs(vm.DefaultMigrationConfig(4)); err != nil {
		t.Fatal(err)
	}
	if err := p.EnableMigrationLifecycle(); err != nil {
		t.Fatal(err)
	}
	selective := strings.HasPrefix(mode, "selective")
	if selective {
		if err := p.EnablePageSelective(); err != nil {
			t.Fatal(err)
		}
	}
	if mode == "early" {
		if err := p.EnableEarlyRestart(); err != nil {
			t.Fatal(err)
		}
	}
	for va := uint64(4096); va <= uint64(prepared.DPacket); va += 4096 {
		if _, _, ok := d.InspectBinding(c.ProcessID(), va); ok {
			if _, err := p.DemandVisibility.RegisterPage(c.ProcessID(), va, true); err != nil {
				t.Fatal(err)
			}
		}
	}
	m := p.GPUs[0].L2TLBs[0].(*tlb.TLB).LowModule.Component().(*mmu.MMU)
	if err := m.EnablePageActions(c.ProcessID(), 16); err != nil {
		t.Fatal(err)
	}
	client := sim.NewLimitNumMsgPort(m, 8, "PreparedLaunchClient")
	link := sim.NewDirectConnection("PreparedLaunchLink", p.Engine, sim.GHz)
	link.PlugIn(client, 8)
	link.PlugIn(m.GetPortByName("PageActions"), 8)
	metrics := watch(p, c.ProcessID())
	run := func() {
		d.TickLater(p.Engine.CurrentTime())
		if err := p.RunChecked(); err != nil {
			t.Fatal(err)
		}
	}
	run()
	before, birth, ok := d.InspectBinding(c.ProcessID(), uint64(a))
	if !ok {
		t.Fatal("source birth")
	}
	free := map[int]uint64{}
	for g := 1; g <= 4; g++ {
		free[g], _ = d.AvailablePages(g)
	}
	queued, admitted := false, false
	var admitStage string
	d.GetPortByName("GPU").AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos != sim.HookPosPortMsgSend {
			return
		}
		if x, ok := h.Item.(*protocol.ShootDownCommand); ok && x.ProducerClosure && !queued {
			queued = true
			q.Enqueue(prepared)
			d.TickLater(p.Engine.CurrentTime())
		}
		if x, ok := h.Item.(*protocol.LaunchKernelReq); ok && x.HsaCo == co {
			s := p.MigrationEpochs.Active()
			admitted = s != nil && s.Stage != "committed" && s.Stage != "complete"
			if s != nil {
				admitStage = s.Stage
			}
		}
	}})

	req := &vm.PageActionReq{MsgMeta: sim.MsgMeta{ID: "controlled-prepared-launch", Src: client, Dst: m.GetPortByName("PageActions"), SendTime: p.Engine.CurrentTime()}, DecisionID: "controlled-native", PredictionRequestID: "not-policy-workload", EventID: 1, PID: c.ProcessID(), VAddr: uint64(a), Requester: 3, Destination: 2, Owner: 1, Expected: birth, Kind: "migrate"}
	if err := client.Send(req); err != nil {
		t.Fatal(err)
	}
	run()
	rsp, ok := client.Retrieve(p.Engine.CurrentTime()).(*vm.PageActionRsp)
	if !ok || rsp.Failure != "" || rsp.Epoch == nil || rsp.Epoch.Stage != "complete" || !rsp.Epoch.SourceReleased || rsp.Epoch.Bytes != 4096 {
		t.Fatal("incomplete real copy", rsp)
	}
	if !queued || admitted != selective || q.NumCommand() != 0 || len(metrics.Kernels) != 1 {
		t.Fatalf("admission mode=%s queued=%v inside=%v stage=%s kernels=%d", mode, queued, admitted, admitStage, len(metrics.Kernels))
	}
	if metrics.CopyPulls != 64 || metrics.CopyBytes != 4096 || client.Peek() != nil {
		t.Fatal("native copy/chunk or response accounting", metrics.CopyPulls, metrics.CopyBytes)
	}
	startedBeforeFinish, completedDuringCopy := 0, 0
	var examples []string
	for id, x := range metrics.Requests {
		if x.Completions != 1 || x.ReplayedAs != "" {
			t.Fatal("logical completion", id, x)
		}
		if x.StartNS < rsp.Epoch.Times["complete"]*1e9 {
			startedBeforeFinish++
		}
		if rsp.Epoch.Times["copy_started"]*1e9 < x.EndNS && x.EndNS < rsp.Epoch.Times["copy_complete"]*1e9 {
			completedDuringCopy++
			if len(examples) < 4 && x.Path != "instruction" {
				examples = append(examples, fmt.Sprintf("id=%s GPU%d %s VA0x%x end%.0fns", id, x.GPU, x.Path, x.VA, x.EndNS))
			}
		}
	}
	if selective && startedBeforeFinish == 0 {
		t.Fatal("admitted kernel made no original CU request before migration finished")
	}
	if mode == "selective" && completedDuringCopy == 0 {
		t.Fatal("new unrelated kernel has no real CU progress during copy")
	}
	result := make([]float32, 1024)
	source := make([]float32, 1024)
	d.EnqueueMemCopyD2H(q, result, out)
	d.EnqueueMemCopyD2H(q, source, a)
	run()
	ref := filterBankReference(input, false)
	for i := range input {
		if result[i] != ref[i] || source[i] != input[i] {
			t.Fatal("native data", i, result[i], ref[i], source[i])
		}
	}
	page, after, ok := d.InspectBinding(c.ProcessID(), uint64(a))
	if !ok || page.DeviceID != 2 || page.PAddr == before.PAddr || after.Allocation != birth.Allocation || after.Version != birth.Version+1 || page.IsPinned || page.IsMigrating {
		t.Fatal("authority changed", page, after)
	}
	free[1]++
	free[2]--
	for g, want := range free {
		n, _ := d.AvailablePages(g)
		if n != want {
			t.Fatal("capacity", g, n, want)
		}
	}
	t.Log(fmt.Sprintf("original ISA mode=%s admittedBeforeCommit=%v stage=%s logical=%d startedBeforeFinish=%d completionsStrictlyDuringCopy=%d copy4096 sourceReleased CPU1024correct", mode, admitted, admitStage, len(metrics.Requests), startedBeforeFinish, completedDuringCopy))
	t.Logf("native=%s epoch=%d birth=%d mapping=%d sourcePA0x%x destinationPA0x%x copyInterval[%.0f,%.0f]ns examples=%v", req.ID, rsp.Epoch.Token.Epoch, birth.Allocation, birth.Version, before.PAddr, page.PAddr, rsp.Epoch.Times["copy_started"]*1e9, rsp.Epoch.Times["copy_complete"]*1e9, examples)
}
