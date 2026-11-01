package driver

import (
	"bytes"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/mmu"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

// Passive boundary peers deliberately cannot synthesize drain/copy success.
// This test covers the native MMU/driver/allocator failure path, before GPUs
// participate. Successful copying is tested with full real GPUs elsewhere.
type epochPassive struct{ *sim.ComponentBase }
type epochTestHook struct{ f func(sim.HookCtx) }

func (h *epochTestHook) Func(c sim.HookCtx) { h.f(c) }

func (p *epochPassive) Handle(sim.Event) error                  { return nil }
func (p *epochPassive) NotifyRecv(sim.VTimeInSec, sim.Port)     {}
func (p *epochPassive) NotifyPortFree(sim.VTimeInSec, sim.Port) {}

func TestP7CNativeOOMCompletesExplicitly(t *testing.T) {
	e := sim.NewSerialEngine()
	pt := vm.NewPageTable(12)
	storage := mem.NewStorage(5 * mem.GB)
	d := MakeBuilder().WithEngine(e).WithPageTable(pt).WithLog2PageSize(12).WithGlobalStorage(storage).Build("OOMDriver")
	peer := &epochPassive{sim.NewComponentBase("PassiveBoundaries")}
	client := sim.NewLimitNumMsgPort(peer, 16, "Client")
	client.AcceptHook(&epochTestHook{func(h sim.HookCtx) { t.Logf("client pos=%v msg=%+v", h.Pos, h.Item) }})
	for _, name := range []string{"GPU1", "GPU2"} {
		d.RegisterGPU(sim.NewLimitNumMsgPort(peer, 16, name), DeviceProperties{CUCount: 64, DRAMSize: 4096})
	}
	c := d.Init()
	va := d.AllocateUnifiedMemory(c, 4096)
	source, _, _ := vm.LookupPageBinding(pt, c.pid, uint64(va))
	d.SelectGPU(c, 2)
	block := d.AllocateMemory(c, 4096)
	data := bytes.Repeat([]byte{0xa7, 0x43, 0x19, 0xff}, 1024)
	if err := storage.Write(source.PAddr, data); err != nil {
		t.Fatal(err)
	}
	m := mmu.MakeBuilder().WithEngine(e).WithPageTable(pt).WithMigrationServiceProvider(d.mmuPort).Build("OOMMMU")
	m.GetPortByName("Top").AcceptHook(&epochTestHook{func(h sim.HookCtx) { t.Logf("mmu top pos=%v msg=%+v", h.Pos, h.Item) }})
	if err := m.EnableMigrationEpochs(vm.DefaultMigrationConfig(2)); err != nil {
		t.Fatal(err)
	}
	if err := d.EnableMigrationEpochs(m.Epochs); err != nil {
		t.Fatal(err)
	}
	link := sim.NewDirectConnection("OOMLink", e, sim.GHz)
	for _, p := range []sim.Port{client, m.GetPortByName("Top"), m.GetPortByName("Migration"), d.mmuPort, d.gpuPort, d.GPUs[0], d.GPUs[1]} {
		link.PlugIn(p, 16)
	}
	for i := 0; i < 2; i++ {
		// A new host admission occurs on the next tick, after quiescence. This is
		// input ordering, not a retry/delay inside the migration protocol.
		r := vm.TranslationReqBuilder{}.WithSendTime(e.CurrentTime() + sim.VTimeInSec(1e-9)).WithSrc(client).WithDst(m.GetPortByName("Top")).WithPID(c.pid).WithVAddr(uint64(va)).WithDeviceID(2).Build()
		if client.Send(r) != nil {
			t.Fatal("input not admitted")
		}
		if err := e.Run(); err != nil {
			t.Fatal(err)
		}
		rsp, ok := client.Retrieve(e.CurrentTime()).(*vm.TranslationRsp)
		if !ok || rsp.RespondTo != r.ID || rsp.Fault == "" || rsp.Page.Valid || client.Peek() != nil {
			t.Fatal("OOM not one explicit negative", rsp, "active", m.Epochs.Active(), "history", m.Epochs.History(), "driver", d.CheckMemoryFailures(), "driver_mmu", d.mmuPort.Peek(), "mmu_top", m.GetPortByName("Top").Peek(), "migration", m.GetPortByName("Migration").Peek())
		}
		h := m.Epochs.History()
		if len(h) != i+1 || h[i].Stage != "failed" || h[i].Pending != nil || h[i].Bytes != 0 || h[i].Token.RequestID != r.ID {
			t.Fatal("failed epoch state", h)
		}
		if p, b, ok := vm.LookupPageBinding(pt, c.pid, uint64(va)); !ok || p != source || b.Version != 1 {
			t.Fatal("failure changed committed source", p)
		}
		if d.GPUs[0].Peek() != nil || d.GPUs[1].Peek() != nil || len(d.epochAllocator().MigrationReservations()) != 0 || d.CheckMemoryFailures() != nil {
			t.Fatal("failure leaked control/reservation")
		}
		if got, err := storage.Read(source.PAddr, 4096); err != nil || !bytes.Equal(got, data) {
			t.Fatal("source data changed")
		}
	}
	if err := d.FreeMemory(c, block); err != nil {
		t.Fatal(err)
	}
	k, err := m.Epochs.Begin(c.pid, uint64(va), 2, "capacity-retry", float64(e.CurrentTime()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = d.epochAllocator().ReserveMigration(k, float64(e.CurrentTime())); err != nil {
		t.Fatal("later capacity unavailable", err)
	}
	if err = d.epochAllocator().AbortMigration(k, "pre-command diagnostic cleanup", float64(e.CurrentTime())); err != nil {
		t.Fatal(err)
	}
	if _, err = m.Epochs.Finish(k, float64(e.CurrentTime())); err != nil {
		t.Fatal(err)
	}
	if err = d.CheckMemoryFailures(); err != nil {
		t.Fatal(err)
	}
	t.Log("two native failed epochs completed once each; no GPU controls; original source bytes/owner/version preserved; capacity reused by a fresh pre-command reservation")
}
