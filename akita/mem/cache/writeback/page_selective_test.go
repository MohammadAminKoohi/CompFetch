package writeback

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/sarchlab/akita/v3/mem/cache"
	"github.com/sarchlab/akita/v3/mem/idealmemcontroller"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

// Controlled component test, not a native migration or performance result.
// Before the new selector exists this deliberately exercises the ordinary
// flush: its real ACK loses B, reproducing the missing selective guarantee.
// Reflection only allows the same failing-first test to compile on that source.
func TestP10KSelectiveDirtyFlushPreservesUnrelatedWork(t *testing.T) {
	e := sim.NewSerialEngine()
	storage := mem.NewStorage(8 * mem.GB)
	memory := idealmemcontroller.MakeBuilder().WithEngine(e).WithStorage(storage).Build("Memory")
	c := MakeBuilder().WithEngine(e).WithByteSize(256).WithWayAssociativity(4).
		WithLowModuleFinder(&mem.SingleLowModuleFinder{LowModule: memory.GetPortByName("Top")}).Build("Cache")
	client := sim.NewLimitNumMsgPort(nil, 32, "Client")
	control := sim.NewLimitNumMsgPort(nil, 8, "Control")
	for name, ports := range map[string][]sim.Port{
		"TopLink": {client, c.topPort}, "MemoryLink": {c.bottomPort, memory.GetPortByName("Top")}, "ControlLink": {control, c.controlPort},
	} {
		link := sim.NewDirectConnection(name, e, sim.GHz)
		for _, port := range ports {
			link.PlugIn(port, 32)
		}
	}
	const a, b, other = uint64(0x100001000), uint64(0x100002000), uint64(0x100003000)
	oldA, newA := bytes.Repeat([]byte{0x11}, 64), bytes.Repeat([]byte{0x27}, 64)
	oldB, newB := bytes.Repeat([]byte{0x33}, 64), bytes.Repeat([]byte{0x45}, 64)
	dataC := bytes.Repeat([]byte{0x66}, 64)
	for address, data := range map[uint64][]byte{a: oldA, b: oldB, other: dataC} {
		if err := storage.Write(address, data); err != nil {
			t.Fatal(err)
		}
	}
	pt := vm.NewPageTable(12)
	pt.Insert(vm.Page{PID: 7, VAddr: 4096, PAddr: a, DeviceID: 1, PageSize: 4096, Valid: true, Unified: true})
	m, err := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(4))
	if err != nil {
		t.Fatal(err)
	}
	if binder, ok := interface{}(c).(interface {
		BindPageMigration(*vm.MigrationEpochs) error
	}); ok {
		if err := binder.BindPageMigration(m); err != nil {
			t.Fatal(err)
		}
	}
	run := func() {
		if err := e.Run(); err != nil {
			t.Fatal(err)
		}
	}
	for address, data := range map[uint64][]byte{a: newA, b: newB} {
		q := mem.WriteReqBuilder{}.WithSrc(client).WithDst(c.topPort).WithAddress(address).WithData(data).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
		if client.Send(q) != nil {
			t.Fatal("warm dirty write")
		}
		run()
		if ack, ok := client.Retrieve(e.CurrentTime()).(*mem.WriteDoneRsp); !ok || ack.RespondTo != q.ID || client.Peek() != nil {
			t.Fatal("warm logical identity")
		}
	}
	bBlock := c.directory.Lookup(0, b)
	if bBlock == nil || !bBlock.IsDirty || !bBlock.IsValid {
		t.Fatal("missing actual dirty B")
	}
	token, err := m.Begin(7, 4096, 2, "selective-test", float64(e.CurrentTime()))
	if err != nil {
		t.Fatal(err)
	}
	pending := vm.Page{PID: 7, VAddr: 4096, PAddr: 0x200001000, DeviceID: 2, PageSize: 4096, Valid: true, Unified: true}
	if err := m.Reserve(token, pending, float64(e.CurrentTime())); err != nil {
		t.Fatal(err)
	}
	if err := m.StartSynchronization(token); err != nil {
		t.Fatal(err)
	}
	if err := m.Advance(token, "drained", float64(e.CurrentTime()), 0); err != nil {
		t.Fatal(err)
	}
	q := cache.FlushReqBuilder{}.WithSrc(control).WithDst(c.controlPort).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
	if scope := reflect.ValueOf(q).Elem().FieldByName("PageScope"); scope.IsValid() {
		scope.Set(reflect.ValueOf(&token))
	}
	var targetWrite *mem.WriteReq
	var usefulB, pendingB *mem.ReadReq
	var writeACK, flushACK, usefulAt, pendingAt sim.VTimeInSec
	memory.GetPortByName("Top").AcceptHook(&p10fVictimHook{func(h sim.HookCtx) {
		if h.Pos != sim.HookPosPortMsgRecvd {
			return
		}
		w, ok := h.Item.(*mem.WriteReq)
		if !ok || w.Address != a {
			return
		}
		if targetWrite != nil {
			t.Fatal("duplicate A eviction")
		}
		targetWrite = w
		usefulB = mem.ReadReqBuilder{}.WithSrc(client).WithDst(c.topPort).WithAddress(b).WithByteSize(64).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
		pendingB = mem.ReadReqBuilder{}.WithSrc(client).WithDst(c.topPort).WithAddress(other).WithByteSize(64).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
		if client.Send(usefulB) != nil || client.Send(pendingB) != nil {
			t.Fatal("real unrelated requests")
		}
	}})
	c.bottomPort.AcceptHook(&p10fVictimHook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosPortMsgRetrieve {
			if a, ok := h.Item.(*mem.WriteDoneRsp); ok && targetWrite != nil && a.RespondTo == targetWrite.ID {
				writeACK = e.CurrentTime()
			}
		}
	}})
	control.AcceptHook(&p10fVictimHook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosPortMsgRecvd {
			if a, ok := h.Item.(*cache.FlushRsp); ok && a.RspTo == q.ID {
				flushACK = e.CurrentTime()
			}
		}
	}})
	client.AcceptHook(&p10fVictimHook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosPortMsgRecvd {
			if r, ok := h.Item.(*mem.DataReadyRsp); ok && usefulB != nil {
				if r.RespondTo == usefulB.ID {
					usefulAt = e.CurrentTime()
				}
				if r.RespondTo == pendingB.ID {
					pendingAt = e.CurrentTime()
				}
			}
		}
	}})
	if control.Send(q) != nil {
		t.Fatal("native selective command send")
	}
	run()
	if ack, ok := control.Retrieve(e.CurrentTime()).(*cache.FlushRsp); !ok || ack.RspTo != q.ID || control.Peek() != nil {
		t.Fatal("missing exactly-one native flush response")
	}
	if c.state != cacheStateRunning || c.directory.Lookup(0, b) != bBlock || !bBlock.IsValid || !bBlock.IsDirty {
		t.Fatal("page-A flush destroyed unrelated B cache contents or stopped B")
	}
	if c.directory.Lookup(0, a) != nil {
		t.Fatal("old A data remained resident")
	}
	data, err := storage.Read(a, 64)
	if err != nil || !bytes.Equal(data, newA) || targetWrite == nil || writeACK == 0 || flushACK < writeACK {
		t.Fatal("A snapshot/real write ACK missing", err)
	}
	data, err = storage.Read(b, 64)
	if err != nil || !bytes.Equal(data, oldB) {
		t.Fatal("unrelated dirty B was unnecessarily flushed", err)
	}
	seen := map[string]bool{}
	for r := client.Retrieve(e.CurrentTime()); r != nil; r = client.Retrieve(e.CurrentTime()) {
		v, ok := r.(*mem.DataReadyRsp)
		if !ok || seen[v.RespondTo] {
			t.Fatal("duplicate/wrong unrelated reply")
		}
		seen[v.RespondTo] = true
		expected := dataC
		if v.RespondTo == usefulB.ID {
			expected = newB
		} else if v.RespondTo != pendingB.ID {
			t.Fatal("wrong request identity")
		}
		if !bytes.Equal(v.Data, expected) {
			t.Fatal("unrelated bytes changed")
		}
	}
	if len(seen) != 2 || !(q.SendTime < usefulAt && usefulAt < flushACK) || !(flushACK < pendingAt) {
		t.Fatal("B hit must progress during flush and B MSHR must survive its ACK", usefulAt, flushACK, pendingAt)
	}
	t.Logf("A write=%s ACK=%.0fns, scoped ACK=%.0fns; B hit=%s completes %.0fns; B MSHR=%s completes %.0fns; exact bytes and dirty B retained", targetWrite.ID, float64(writeACK)*1e9, float64(flushACK)*1e9, usefulB.ID, float64(usefulAt)*1e9, pendingB.ID, float64(pendingAt)*1e9)
}

// A's completed demand is gone; only B's separate victim identity and real
// eviction ACK protect the snapshot. Injecting a wrong-source matching-ID ACK
// must not release that existing child. No real request is removed or retried.
func TestP10KSelectiveFlushJoinsBVictimAcknowledgment(t *testing.T) {
	e := sim.NewSerialEngine()
	storage := mem.NewStorage(8 * mem.GB)
	memory := idealmemcontroller.MakeBuilder().WithEngine(e).WithStorage(storage).Build("VictimMemory")
	c := MakeBuilder().WithEngine(e).WithByteSize(64).WithWayAssociativity(1).
		WithLowModuleFinder(&mem.SingleLowModuleFinder{LowModule: memory.GetPortByName("Top")}).Build("VictimCache")
	client := sim.NewLimitNumMsgPort(nil, 16, "VictimClient")
	control := sim.NewLimitNumMsgPort(nil, 8, "VictimControl")
	for name, ports := range map[string][]sim.Port{
		"VictimTop": {client, c.topPort}, "VictimMemoryLink": {c.bottomPort, memory.GetPortByName("Top")}, "VictimControlLink": {control, c.controlPort},
	} {
		link := sim.NewDirectConnection(name, e, sim.GHz)
		for _, port := range ports {
			link.PlugIn(port, 16)
		}
	}
	const a, b = uint64(0x100001000), uint64(0x100002000)
	dataA, dataB := bytes.Repeat([]byte{0x29}, 64), bytes.Repeat([]byte{0x67}, 64)
	pt := vm.NewPageTable(12)
	pt.Insert(vm.Page{PID: 7, VAddr: 4096, PAddr: a, DeviceID: 1, PageSize: 4096, Valid: true, Unified: true})
	m, err := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(4))
	if err != nil || c.BindPageMigration(m) != nil {
		t.Fatal("cold native binding", err)
	}
	run := func() {
		if err := e.Run(); err != nil {
			t.Fatal(err)
		}
	}
	write := mem.WriteReqBuilder{}.WithSrc(client).WithDst(c.topPort).WithAddress(a).WithData(dataA).Build()
	if client.Send(write) != nil {
		t.Fatal("A write")
	}
	run()
	if r, ok := client.Retrieve(e.CurrentTime()).(*mem.WriteDoneRsp); !ok || r.RespondTo != write.ID {
		t.Fatal("A demand completion")
	}
	k, err := m.Begin(7, 4096, 2, "victim-cut", float64(e.CurrentTime()))
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Reserve(k, vm.Page{PID: 7, VAddr: 4096, PAddr: 0x200001000, DeviceID: 2, PageSize: 4096, Valid: true, Unified: true}, float64(e.CurrentTime())); err != nil {
		t.Fatal(err)
	}
	if err := m.StartSynchronization(k); err != nil {
		t.Fatal(err)
	}
	if err := m.Advance(k, "drained", float64(e.CurrentTime()), 0); err != nil {
		t.Fatal(err)
	}
	var victim *mem.WriteReq
	var command *cache.FlushReq
	var acknowledged, flushDone sim.VTimeInSec
	wrong := sim.NewLimitNumMsgPort(nil, 8, "WrongPhysicalSource")
	memory.GetPortByName("Top").AcceptHook(&p10fVictimHook{func(h sim.HookCtx) {
		if h.Pos != sim.HookPosPortMsgRecvd {
			return
		}
		w, ok := h.Item.(*mem.WriteReq)
		if !ok || w.Address != a {
			return
		}
		victim = w
		command = cache.FlushReqBuilder{}.WithSrc(control).WithDst(c.controlPort).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
		command.PageScope = &k
		if control.Send(command) != nil {
			t.Fatal("scoped victim control")
		}
		bad := mem.WriteDoneRspBuilder{}.WithSrc(wrong).WithDst(c.bottomPort).WithRspTo(w.ID).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
		bad.RecvTime = bad.SendTime
		if c.bottomPort.Recv(bad) != nil {
			t.Fatal("wrong-source response injection")
		}
	}})
	c.bottomPort.AcceptHook(&p10fVictimHook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosPortMsgRetrieve {
			if r, ok := h.Item.(*mem.WriteDoneRsp); ok && victim != nil && r.RespondTo == victim.ID && r.Src == memory.GetPortByName("Top") {
				acknowledged = e.CurrentTime()
			}
		}
	}})
	control.AcceptHook(&p10fVictimHook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosPortMsgRecvd {
			if r, ok := h.Item.(*cache.FlushRsp); ok && command != nil && r.RspTo == command.ID {
				flushDone = e.CurrentTime()
			}
		}
	}})
	unrelated := mem.WriteReqBuilder{}.WithSrc(client).WithDst(c.topPort).WithAddress(b).WithData(dataB).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
	if client.Send(unrelated) != nil {
		t.Fatal("B creates dirty A victim")
	}
	run()
	if r, ok := client.Retrieve(e.CurrentTime()).(*mem.WriteDoneRsp); !ok || r.RespondTo != unrelated.ID || client.Peek() != nil {
		t.Fatal("B logical completion")
	}
	if r, ok := control.Retrieve(e.CurrentTime()).(*cache.FlushRsp); !ok || r.RspTo != command.ID || r.Failure != "" || control.Peek() != nil {
		t.Fatal("native scoped acknowledgment")
	}
	if acknowledged == 0 || flushDone <= acknowledged || victim == nil || !bytes.Equal(victim.Data, dataA) {
		t.Fatal("B's A victim retired before its real write ACK", acknowledged, flushDone)
	}
	data, err := storage.Read(a, 64)
	if err != nil || !bytes.Equal(data, dataA) {
		t.Fatal("snapshot excludes accepted A write", err)
	}
	block := c.directory.Lookup(0, b)
	if block == nil || !block.IsDirty || !block.IsValid {
		t.Fatal("B dirty resident lost")
	}
	data, err = c.storage.Read(block.CacheAddress, 64)
	if err != nil || !bytes.Equal(data, dataB) || !c.PageTransactionsIdle(k) {
		t.Fatal("B data/target descendant retirement", err)
	}
	t.Logf("B demand=%s, separate A victim=%s, genuine ACK=%.0fns, selective ACK=%.0fns; wrong-source ACK earns no retirement", unrelated.ID, victim.ID, float64(acknowledged)*1e9, float64(flushDone)*1e9)
}
