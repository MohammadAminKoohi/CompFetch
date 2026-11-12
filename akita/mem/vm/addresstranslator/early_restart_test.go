package addresstranslator

import (
	"fmt"
	"testing"

	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

func TestP10GNativePhysicalSendFence(t *testing.T) {
	for _, write := range []bool{false, true} {
		t.Run(map[bool]string{false: "read", true: "write"}[write], func(t *testing.T) {
			if q := p9cDelayedTranslation(t, write, func(a *AddressTranslator, m *vm.MigrationEpochs) {
				if err := a.BindMigrationFence(m); err != nil {
					t.Fatal(err)
				}
			}); q != nil {
				t.Fatal("native physical-send boundary accepted a mapping closed by its epoch")
			}
		})
	}
}

func TestP10GBackpressuredPhysicalSendRechecksMapping(t *testing.T) {
	c := gomock.NewController(t)
	defer c.Finish()
	pt := vm.NewPageTable(12)
	p := vm.Page{PID: 7, VAddr: 4096, PAddr: 0x100001000, DeviceID: 1, PageSize: 4096, Valid: true, Unified: true}
	pt.Insert(p)
	m, err := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(2))
	if err != nil {
		t.Fatal(err)
	}
	at := MakeBuilder().WithDeviceID(2).Build("BackpressuredFence")
	if err = at.BindMigrationFence(m); err != nil {
		t.Fatal(err)
	}
	translation, bottom, dst := NewMockPort(c), NewMockPort(c), NewMockPort(c)
	finder := NewMockLowModuleFinder(c)
	at.translationPort, at.bottomPort, at.lowModuleFinder = translation, bottom, finder
	root := mem.WriteReqBuilder{}.WithPID(7).WithAddress(4160).WithData([]byte{9, 8, 7}).Build()
	q := vm.TranslationReqBuilder{}.WithPID(7).WithVAddr(4096).WithDeviceID(2).WithWrite(true).Build()
	_, binding, _ := vm.LookupPageBinding(pt, 7, 4096)
	r := vm.TranslationRspBuilder{}.WithRspTo(q.ID).WithPage(p).Build()
	r.Mapping = &binding
	at.transactions = []*transaction{{incomingReqs: []mem.AccessReq{root}, translationReq: q, fenceBirth: binding.Allocation}}
	translation.EXPECT().Peek().Return(r).Times(2)
	finder.EXPECT().Find(p.PAddr + 64).Return(dst)
	bottom.EXPECT().Send(gomock.Any()).Return(sim.NewSendError())
	if at.parseTranslation(0) || len(at.inflightReqToBottom) != 0 {
		t.Fatal("backpressured send accepted")
	}
	if _, err = m.Begin(7, 4096, 2, "native_admission", 1); err != nil {
		t.Fatal(err)
	}
	translation.EXPECT().Retrieve(sim.VTimeInSec(2)).Return(r)
	if !at.parseTranslation(2) || len(at.inflightReqToBottom) != 0 || len(at.transactions) != 1 || !at.transactions[0].waitingForEpoch || at.transactions[0].incomingReqs[0] != root {
		t.Fatal("cached translation crossed the physical boundary on retry")
	}
}

// Controlled real port queues exercise A hold, independent B progress, native
// terminal wake/retranslation and allocation-birth rejection. No policy input
// or observed access estimate is supplied by these component tests.
func TestP10GHeldPageDoesNotBlockUnrelatedTranslation(t *testing.T) {
	for _, retired := range []bool{false, true} {
		t.Run(map[bool]string{false: "same_birth", true: "retired_birth"}[retired], func(t *testing.T) {
			e := sim.NewSerialEngine()
			physical, client, provider := sim.NewLimitNumMsgPort(nil, 8, "Physical"), sim.NewLimitNumMsgPort(nil, 8, "CU"), sim.NewLimitNumMsgPort(nil, 8, "TLB")
			at := MakeBuilder().WithEngine(e).WithDeviceID(2).WithTranslationProvider(provider).
				WithLowModuleFinder(&mem.SingleLowModuleFinder{LowModule: physical}).Build("FencedAT")
			for name, pair := range map[string][2]sim.Port{"Root": {client, at.topPort}, "Translation": {provider, at.translationPort}, "Physical": {physical, at.bottomPort}} {
				c := sim.NewDirectConnection(name, e, sim.GHz)
				c.PlugIn(pair[0], 8)
				c.PlugIn(pair[1], 8)
			}
			pt := vm.NewPageTable(12)
			page := vm.Page{PID: 7, VAddr: 4096, PAddr: 0x100001000, DeviceID: 1, PageSize: 4096, Unified: true, Valid: true}
			pt.Insert(page)
			bpage := page
			bpage.VAddr, bpage.PAddr = 8192, 0x200002000
			pt.Insert(bpage)
			m, err := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(2))
			if err != nil || at.BindMigrationFence(m) != nil {
				t.Fatal("cold binding", err)
			}
			if at.BindMigrationFence(m) == nil {
				t.Fatal("binding replaced")
			}
			k, err := m.Begin(7, 4096, 2, "controlled_native", 0)
			if err != nil {
				t.Fatal(err)
			}
			a := mem.ReadReqBuilder{}.WithSrc(client).WithDst(at.topPort).WithPID(7).WithAddress(4160).WithByteSize(64).Build()
			b := mem.ReadReqBuilder{}.WithSrc(client).WithDst(at.topPort).WithPID(7).WithAddress(8256).WithByteSize(64).Build()
			if at.topPort.Recv(a) != nil || !at.translate(0) || at.topPort.Recv(b) != nil || !at.translate(0) {
				t.Fatal("could not consume A and B through the real AT")
			}
			if len(at.transactions) != 2 || !at.transactions[0].waitingForEpoch || at.transactions[0].incomingReqs[0] != a {
				t.Fatal("A ancestry not retained")
			}
			if err = e.Run(); err != nil {
				t.Fatal(err)
			}
			qb := provider.Retrieve(e.CurrentTime()).(*vm.TranslationReq)
			if qb.VAddr != 8192 || provider.Peek() != nil {
				t.Fatal("A unnecessarily occupied shared translation hierarchy")
			}
			_, binding, _ := vm.LookupPageBinding(pt, 7, 8192)
			rsp := vm.TranslationRspBuilder{}.WithSrc(provider).WithDst(at.translationPort).WithRspTo(qb.ID).WithPage(bpage).Build()
			rsp.Mapping = &binding
			rsp.RecvTime = sim.GHz.NextTick(e.CurrentTime())
			if at.translationPort.Recv(rsp) != nil {
				t.Fatal("B translation receive")
			}
			if err = e.Run(); err != nil {
				t.Fatal(err)
			}
			q := physical.Retrieve(e.CurrentTime()).(mem.AccessReq)
			if q.GetAddress() != bpage.PAddr+64 || len(at.transactions) != 1 || at.transactions[0].incomingReqs[0] != a {
				t.Fatal("B did not cross physical send while A was retained")
			}
			// Complete the controlled B read through the actual response parser.
			done := mem.DataReadyRspBuilder{}.WithSrc(physical).WithDst(at.bottomPort).WithRspTo(q.Meta().ID).WithData(make([]byte, 64)).Build()
			done.RecvTime = sim.GHz.NextTick(e.CurrentTime())
			if at.bottomPort.Recv(done) != nil {
				t.Fatal("B response receive")
			}
			if err = e.Run(); err != nil {
				t.Fatal(err)
			}
			if got, ok := client.Retrieve(e.CurrentTime()).(*mem.DataReadyRsp); !ok || got.RespondTo != b.ID || client.Peek() != nil {
				t.Fatal("B completion not exactly once")
			}
			if err = m.Abort(k, "safe_pre_control_rejection", float64(e.CurrentTime())); err != nil {
				t.Fatal(err)
			}
			if _, err = m.Finish(k, float64(e.CurrentTime())); err != nil {
				t.Fatal(err)
			}
			if retired {
				pt.Remove(7, 4096)
				pt.Insert(page)
			}
			at.TickLater(e.CurrentTime()) // the same native-terminal wake used by the platform
			if err = e.Run(); err != nil {
				t.Fatal(err)
			}
			if retired {
				fault, ok := client.Retrieve(e.CurrentTime()).(*mem.AccessFaultRsp)
				if !ok || fault.RespondTo != a.ID || fault.Fault != "stale_allocation" || provider.Peek() != nil || physical.Peek() != nil || len(at.transactions) != 0 {
					t.Fatal("old request reached reused logical allocation")
				}
			} else {
				qa, ok := provider.Retrieve(e.CurrentTime()).(*vm.TranslationReq)
				if !ok || qa.VAddr != 4096 || qa.PID != 7 || qa.DeviceID != 2 || len(at.transactions) != 1 || at.transactions[0].incomingReqs[0] != a {
					t.Fatal("original A request not retranslated after native completion")
				}
			}
		})
	}
}

func TestP10GCrossPagePhysicalRequestCannotBypassFence(t *testing.T) {
	for _, unified := range []bool{true, false} {
		t.Run(fmt.Sprintf("unified_B=%v", unified), func(t *testing.T) { p10gCrossPage(t, unified) })
	}
}

func p10gCrossPage(t *testing.T, unified bool) {
	e := sim.NewSerialEngine()
	physical, client := sim.NewLimitNumMsgPort(nil, 8, "Physical"), sim.NewLimitNumMsgPort(nil, 8, "CU")
	at := MakeBuilder().WithEngine(e).WithLowModuleFinder(&mem.SingleLowModuleFinder{LowModule: physical}).Build("CrossPageAT")
	for name, pair := range map[string][2]sim.Port{"Root": {client, at.topPort}, "Physical": {physical, at.bottomPort}} {
		c := sim.NewDirectConnection(name, e, sim.GHz)
		c.PlugIn(pair[0], 8)
		c.PlugIn(pair[1], 8)
	}
	pt := vm.NewPageTable(12)
	a := vm.Page{PID: 7, VAddr: 4096, PAddr: 0x100001000, DeviceID: 1, PageSize: 4096, Unified: true, Valid: true}
	b := a
	b.VAddr, b.PAddr, b.Unified = 8192, a.PAddr-4096, unified
	pt.Insert(a)
	pt.Insert(b)
	m, err := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(2))
	if err != nil || at.BindMigrationFence(m) != nil {
		t.Fatal("cold setup", err)
	}
	if _, err = m.Begin(7, 4096, 2, "native_A", 0); err != nil {
		t.Fatal(err)
	}
	root := mem.WriteReqBuilder{}.WithSrc(client).WithPID(7).WithAddress(8192 + 4090).WithData(make([]byte, 64)).Build()
	q := vm.TranslationReqBuilder{}.WithPID(7).WithVAddr(8192).WithDeviceID(1).WithWrite(true).Build()
	_, birth, _ := vm.LookupPageBinding(pt, 7, 8192)
	at.transactions = []*transaction{{incomingReqs: []mem.AccessReq{root}, translationReq: q, fenceBirth: birth.Allocation}}
	r := vm.TranslationRspBuilder{}.WithDst(at.translationPort).WithRspTo(q.ID).WithPage(b).Build()
	r.Mapping = &birth
	if at.translationPort.Recv(r) != nil || !at.parseTranslation(0) {
		t.Fatal("response not consumed")
	}
	if err = e.Run(); err != nil {
		t.Fatal(err)
	}
	if physical.Peek() != nil || len(at.inflightReqToBottom) != 0 {
		t.Fatal("B request crossed its own page boundary into isolated A")
	}
	fault, ok := client.Retrieve(e.CurrentTime()).(*mem.AccessFaultRsp)
	if !ok || fault.RespondTo != root.ID || fault.Fault != "cross_page_physical_request" {
		t.Fatal("unsupported span did not fail closed")
	}
}

// Retried translations and fresh logical admissions share the original AT
// translation issue budget. Transport queue capacity is not extra hardware.
func TestP10GRetrySharesOriginalTranslationIssueBudget(t *testing.T) {
	e := sim.NewSerialEngine()
	provider, client := sim.NewLimitNumMsgPort(nil, 8, "BudgetTLB"), sim.NewLimitNumMsgPort(nil, 8, "BudgetCU")
	at := MakeBuilder().WithEngine(e).WithNumReqPerCycle(1).WithTranslationProvider(provider).Build("BudgetAT")
	c := sim.NewDirectConnection("BudgetConnection", e, sim.GHz)
	c.PlugIn(provider, 8)
	c.PlugIn(at.translationPort, 8)
	pt := vm.NewPageTable(12)
	a := vm.Page{PID: 7, VAddr: 4096, PAddr: 0x100001000, DeviceID: 1, PageSize: 4096, Unified: true, Valid: true}
	b := a
	b.VAddr, b.PAddr = 8192, a.PAddr+4096
	pt.Insert(a)
	pt.Insert(b)
	m, err := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(2))
	if err != nil || at.BindMigrationFence(m) != nil {
		t.Fatal("cold setup", err)
	}
	_, birth, _ := m.Lookup(7, 4096)
	old := mem.ReadReqBuilder{}.WithSrc(client).WithPID(7).WithAddress(4096).WithByteSize(64).Build()
	at.transactions = []*transaction{{incomingReqs: []mem.AccessReq{old}, fenceBirth: birth.Allocation, waitingForEpoch: true}}
	fresh := mem.ReadReqBuilder{}.WithSrc(client).WithDst(at.topPort).WithPID(7).WithAddress(8192).WithByteSize(64).Build()
	if at.topPort.Recv(fresh) != nil {
		t.Fatal("fresh admission")
	}
	sent := 0
	at.translationPort.AcceptHook(&p10gBudgetHook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosPortMsgSend {
			sent++
		}
	}})
	at.runPipeline(0)
	if sent > at.numReqPerCycle {
		t.Fatalf("retry and fresh paths issued %d translations with original budget %d", sent, at.numReqPerCycle)
	}
	if sent != 1 {
		t.Fatal("eligible retained request did not progress")
	}
}

type p10gBudgetHook struct{ f func(sim.HookCtx) }

func (h *p10gBudgetHook) Func(c sim.HookCtx) { h.f(c) }
