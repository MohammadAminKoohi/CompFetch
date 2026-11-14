package addresstranslator

import (
	"bytes"
	"testing"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

// Translation-attempt retry is not a logical CU fault/completion. Real native
// ports retain A while B progresses; a terminal event enables a fresh query.
func TestP10KPageRetryDispositionRetainsOriginalLogicalRequest(t *testing.T) {
	for _, replace := range []bool{false, true} {
		t.Run(map[bool]string{false: "same_birth", true: "retired_birth"}[replace], func(t *testing.T) {
			e := sim.NewSerialEngine()
			client := sim.NewLimitNumMsgPort(nil, 16, "RetryCU")
			provider := sim.NewLimitNumMsgPort(nil, 16, "RetryTLB")
			physical := sim.NewLimitNumMsgPort(nil, 16, "RetryMemory")
			at := MakeBuilder().WithEngine(e).WithDeviceID(2).WithTranslationProvider(provider).
				WithLowModuleFinder(&mem.SingleLowModuleFinder{LowModule: physical}).Build("PageRetryAT")
			for name, ports := range map[string][]sim.Port{"Logical": {client, at.topPort}, "Translation": {provider, at.translationPort}, "Physical": {physical, at.bottomPort}} {
				link := sim.NewDirectConnection(name, e, sim.GHz)
				for _, port := range ports {
					link.PlugIn(port, 16)
				}
			}
			pt := vm.NewPageTable(12)
			for _, va := range []uint64{4096, 8192} {
				pt.Insert(vm.Page{PID: 7, VAddr: va, PAddr: 0x100000000 + va, PageSize: 4096, DeviceID: 1, Valid: true, Unified: true})
			}
			m, err := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(4))
			if err != nil || at.BindMigrationFence(m) != nil {
				t.Fatal("native cold setup", err)
			}
			run := func() {
				if err := e.Run(); err != nil {
					t.Fatal(err)
				}
			}
			a := mem.ReadReqBuilder{}.WithSrc(client).WithDst(at.topPort).WithPID(7).WithAddress(4160).WithByteSize(64).Build()
			if client.Send(a) != nil {
				t.Fatal("original A demand")
			}
			run()
			qa, ok := provider.Retrieve(e.CurrentTime()).(*vm.TranslationReq)
			if !ok || qa.VAddr != 4096 {
				t.Fatal("A translation attempt missing")
			}
			page, birth, _ := vm.LookupPageBinding(pt, 7, 4096)
			k, err := m.Begin(7, 4096, 2, "retry-test-epoch", float64(e.CurrentTime()))
			if err != nil {
				t.Fatal(err)
			}
			r := vm.TranslationRspBuilder{}.WithSrc(provider).WithDst(at.translationPort).WithRspTo(qa.ID).WithPage(page).WithFault("migration_pending").WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
			if provider.Send(r) != nil {
				t.Fatal("negative scoped translation disposition")
			}
			run()
			if client.Peek() != nil || physical.Peek() != nil || len(at.transactions) != 1 || at.transactions[0].incomingReqs[0] != a || !at.transactions[0].waitingForEpoch || at.transactions[0].fenceBirth != birth.Allocation {
				t.Fatal("translation retry became a logical fault, lost A, or issued retired source")
			}
			b := mem.ReadReqBuilder{}.WithSrc(client).WithDst(at.topPort).WithPID(7).WithAddress(8256).WithByteSize(64).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
			if client.Send(b) != nil {
				t.Fatal("unrelated B")
			}
			run()
			qb, ok := provider.Retrieve(e.CurrentTime()).(*vm.TranslationReq)
			if !ok || qb.VAddr != 8192 || provider.Peek() != nil {
				t.Fatal("held A blocks B translation")
			}
			bp, binding, _ := vm.LookupPageBinding(pt, 7, 8192)
			br := vm.TranslationRspBuilder{}.WithSrc(provider).WithDst(at.translationPort).WithRspTo(qb.ID).WithPage(bp).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
			br.Mapping = &binding
			if provider.Send(br) != nil {
				t.Fatal("valid B translation")
			}
			run()
			pb, ok := physical.Retrieve(e.CurrentTime()).(mem.AccessReq)
			if !ok || pb.GetAddress() != bp.PAddr+64 {
				t.Fatal("B physical progress")
			}
			data := bytes.Repeat([]byte{0x73}, 64)
			done := mem.DataReadyRspBuilder{}.WithSrc(physical).WithDst(at.bottomPort).WithRspTo(pb.Meta().ID).WithData(data).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
			if physical.Send(done) != nil {
				t.Fatal("real B reply")
			}
			run()
			if rsp, ok := client.Retrieve(e.CurrentTime()).(*mem.DataReadyRsp); !ok || rsp.RespondTo != b.ID || !bytes.Equal(rsp.Data, data) || client.Peek() != nil {
				t.Fatal("B completion/data identity")
			}
			// Controlled safe pre-control cancellation, not a physical copy.
			if err := m.Abort(k, "pre_control_test", float64(e.CurrentTime())); err != nil {
				t.Fatal(err)
			}
			if _, err := m.Finish(k, float64(e.CurrentTime())); err != nil {
				t.Fatal(err)
			}
			if replace {
				pt.Remove(7, 4096)
				pt.Insert(page)
			}
			at.WakeMigration(k, e.CurrentTime())
			run()
			if replace {
				fault, ok := client.Retrieve(e.CurrentTime()).(*mem.AccessFaultRsp)
				if !ok || fault.RespondTo != a.ID || fault.Fault != "stale_allocation" || physical.Peek() != nil || provider.Peek() != nil {
					t.Fatal("old request reached new allocation birth")
				}
			} else {
				retry, ok := provider.Retrieve(e.CurrentTime()).(*vm.TranslationReq)
				if !ok || retry.ID == qa.ID || retry.VAddr != 4096 || retry.PID != 7 || len(at.transactions) != 1 || at.transactions[0].incomingReqs[0] != a || physical.Peek() != nil {
					t.Fatal("A must retranslate with retained ancestry before any physical send")
				}
			}
		})
	}
}
