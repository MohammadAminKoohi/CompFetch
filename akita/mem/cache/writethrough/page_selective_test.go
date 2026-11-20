package writethrough

import (
	"bytes"
	"testing"

	"github.com/sarchlab/akita/v3/mem/idealmemcontroller"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/addresstranslator"
	"github.com/sarchlab/akita/v3/sim"
)

// The R9 instruction cache is virtual and BEFORE its AT. A physical-send fence
// alone cannot close cached instruction A. This uses real cache/AT/memory, with
// controlled native translation replies, not ISA/prediction performance input.
func TestP10KVirtualInstructionPageHoldPreservesB(t *testing.T) {
	for _, replace := range []bool{false, true} {
		t.Run(map[bool]string{false: "same_birth", true: "retired_birth"}[replace], func(t *testing.T) {
			e := sim.NewSerialEngine()
			memory := idealmemcontroller.MakeBuilder().WithEngine(e).WithNewStorage(8 * mem.GB).Build("InstructionMemory")
			provider := sim.NewLimitNumMsgPort(nil, 16, "InstructionTLB")
			client := sim.NewLimitNumMsgPort(nil, 16, "InstructionCU")
			at := addresstranslator.MakeBuilder().WithEngine(e).WithDeviceID(2).WithTranslationProvider(provider).
				WithLowModuleFinder(&mem.SingleLowModuleFinder{LowModule: memory.GetPortByName("Top")}).Build("InstructionAT")
			c := NewBuilder().WithEngine(e).WithTotalByteSize(256).WithWayAssociativity(4).
				WithLowModuleFinder(&mem.SingleLowModuleFinder{LowModule: at.GetPortByName("Top")}).Build("VirtualInstructionCache")
			for name, ports := range map[string][]sim.Port{
				"Instructions": {client, c.topPort}, "VirtualMiss": {c.bottomPort, at.GetPortByName("Top")},
				"InstructionTranslation": {provider, at.GetPortByName("Translation")}, "InstructionPhysical": {at.GetPortByName("Bottom"), memory.GetPortByName("Top")},
			} {
				link := sim.NewDirectConnection(name, e, sim.GHz)
				for _, port := range ports {
					link.PlugIn(port, 16)
				}
			}
			pt := vm.NewPageTable(12)
			for _, va := range []uint64{4096, 8192} {
				pt.Insert(vm.Page{PID: 7, VAddr: va, PAddr: 0x100000000 + va, PageSize: 4096, DeviceID: 1, Valid: true, Unified: true})
				if err := memory.Storage.Write(0x100000000+va, bytes.Repeat([]byte{byte(va / 4096)}, 64)); err != nil {
					t.Fatal(err)
				}
			}
			m, err := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(4))
			if err != nil || at.BindMigrationFence(m) != nil {
				t.Fatal("native AT fence", err)
			}
			if binder, ok := interface{}(c).(interface {
				BindPageMigration(*vm.MigrationEpochs, bool) error
			}); ok {
				if err := binder.BindPageMigration(m, true); err != nil {
					t.Fatal(err)
				}
			}
			run := func() {
				for {
					if err := e.Run(); err != nil {
						t.Fatal(err)
					}
					q, ok := provider.Retrieve(e.CurrentTime()).(*vm.TranslationReq)
					if !ok {
						return
					}
					if a := m.Active(); a != nil && a.Token.PID == q.PID && a.Token.VAddr == q.VAddr {
						t.Fatal("new held A unexpectedly consumed a translation")
					}
					page, binding, found := vm.LookupPageBinding(pt, q.PID, q.VAddr)
					if !found {
						t.Fatal("native binding")
					}
					r := vm.TranslationRspBuilder{}.WithSrc(provider).WithDst(at.GetPortByName("Translation")).WithRspTo(q.ID).WithPage(page).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
					r.Mapping = &binding
					if provider.Send(r) != nil {
						t.Fatal("translation delivery")
					}
				}
			}
			send := func(va uint64) *mem.ReadReq {
				q := mem.ReadReqBuilder{}.WithSrc(client).WithDst(c.topPort).WithPID(7).WithAddress(va).WithByteSize(64).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
				if client.Send(q) != nil {
					t.Fatal("instruction request")
				}
				return q
			}
			for _, va := range []uint64{4096, 8192} {
				q := send(va)
				run()
				if rsp, ok := client.Retrieve(e.CurrentTime()).(*mem.DataReadyRsp); !ok || rsp.RespondTo != q.ID || !bytes.Equal(rsp.Data, bytes.Repeat([]byte{byte(va / 4096)}, 64)) {
					t.Fatal("real warm instruction bytes")
				}
			}
			bBlock := c.directory.Lookup(7, 8192)
			page, _, _ := vm.LookupPageBinding(pt, 7, 4096)
			k, err := m.Begin(7, 4096, 2, "virtual-instruction-cut", float64(e.CurrentTime()))
			if err != nil {
				t.Fatal(err)
			}
			a := send(4096)
			b := send(8192)
			run()
			rsp, ok := client.Retrieve(e.CurrentTime()).(*mem.DataReadyRsp)
			if !ok || rsp.RespondTo != b.ID || !bytes.Equal(rsp.Data, bytes.Repeat([]byte{2}, 64)) || client.Peek() != nil {
				t.Fatal("virtual A served old cached data or obstructed B despite native AT closure")
			}
			if c.directory.Lookup(7, 8192) != bBlock || !bBlock.IsValid || c.isPaused {
				t.Fatal("virtual fence discarded B cache state")
			}
			if err := m.Abort(k, "safe_pre_control_cancel", float64(e.CurrentTime())); err != nil {
				t.Fatal(err)
			}
			if _, err := m.Finish(k, float64(e.CurrentTime())); err != nil {
				t.Fatal(err)
			}
			if replace {
				pt.Remove(7, 4096)
				pt.Insert(page)
			}
			if wake, ok := interface{}(c).(interface {
				WakePageMigration(vm.MigrationToken, sim.VTimeInSec)
			}); ok {
				wake.WakePageMigration(k, e.CurrentTime())
			}
			run()
			if replace {
				rsp, ok := client.Retrieve(e.CurrentTime()).(*mem.AccessFaultRsp)
				if !ok || rsp.RespondTo != a.ID || rsp.Fault != "stale_allocation" {
					t.Fatal("held instruction reached a new allocation birth")
				}
			} else {
				rsp, ok := client.Retrieve(e.CurrentTime()).(*mem.DataReadyRsp)
				if !ok || rsp.RespondTo != a.ID || !bytes.Equal(rsp.Data, bytes.Repeat([]byte{1}, 64)) {
					t.Fatal("same original instruction request not resumed exactly once")
				}
			}
			if client.Peek() != nil || provider.Peek() != nil || len(c.transactions) != 0 || len(c.postCoalesceTransactions) != 0 {
				t.Fatal("unfinished/duplicate original instruction lifetime")
			}
		})
	}
}
