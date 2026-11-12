package writeback

import (
	"bytes"
	"testing"

	"github.com/sarchlab/akita/v3/mem/cache"
	"github.com/sarchlab/akita/v3/mem/idealmemcontroller"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

type p10fVictimHook struct{ f func(sim.HookCtx) }

func (h *p10fVictimHook) Func(c sim.HookCtx) { h.f(c) }

// Controlled native cache/transport/memory test, not a GPU benchmark. A one-line
// cache makes the victim deterministic without changing any production profile.
// A's completed demand count and empty transaction lists do NOT close its dirty
// descendants: an unrelated B miss subsequently produces an A writeback.
func TestP10FUnrelatedMissProducesTargetWriteback(t *testing.T) {
	for _, write := range []bool{false, true} {
		t.Run(map[bool]string{false: "unrelated_read", true: "unrelated_write"}[write], func(t *testing.T) {
			p10fUnrelatedVictim(t, write)
		})
	}
}

func p10fUnrelatedVictim(t *testing.T, unrelatedWrite bool, cutOption ...bool) {
	t.Helper()
	cleanCut := len(cutOption) > 0 && cutOption[0]
	e := sim.NewSerialEngine()
	storage := mem.NewStorage(8 * mem.GB)
	memory := idealmemcontroller.MakeBuilder().WithEngine(e).WithStorage(storage).Build("P10FBackingMemory")
	bottom := memory.GetPortByName("Top")
	c := MakeBuilder().WithEngine(e).WithByteSize(64).WithWayAssociativity(1).
		WithLowModuleFinder(&mem.SingleLowModuleFinder{LowModule: bottom}).Build("P10FVictimCache")
	client := sim.NewLimitNumMsgPort(nil, 8, "P10FLogicalClient")
	top := sim.NewDirectConnection("P10FClientLink", e, sim.GHz)
	top.PlugIn(client, 8)
	top.PlugIn(c.topPort, 8)
	link := sim.NewDirectConnection("P10FBackingLink", e, sim.GHz)
	link.PlugIn(c.bottomPort, 8)
	link.PlugIn(bottom, 8)
	const a = uint64(0x100001000)
	const b = uint64(0x100002000)
	before := bytes.Repeat([]byte{0x11}, 64)
	after := bytes.Repeat([]byte{0x27}, 64)
	bData := bytes.Repeat([]byte{0x53}, 64)
	for pa, data := range map[uint64][]byte{a: before, b: bData} {
		if err := storage.Write(pa, data); err != nil {
			t.Fatal(err)
		}
	}
	if unrelatedWrite {
		bData = bytes.Repeat([]byte{0x65}, 64)
	}
	page := vm.Page{PID: 7, VAddr: 4096, PAddr: a, DeviceID: 1, PageSize: 4096, Unified: true, Valid: true}
	pt := vm.NewPageTable(12)
	pt.Insert(page)
	m, err := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(4))
	if err != nil {
		t.Fatal(err)
	}
	write := mem.WriteReqBuilder{}.WithSrc(client).WithDst(c.topPort).WithAddress(a).WithData(after).Build()
	if err := client.Send(write); err != nil {
		t.Fatal(err)
	}
	if err := e.Run(); err != nil {
		t.Fatal(err)
	}
	ack, ok := client.Retrieve(e.CurrentTime()).(*mem.WriteDoneRsp)
	if !ok || ack.RespondTo != write.ID || client.Peek() != nil || len(c.inFlightTransactions) != 0 || !c.PhysicalIdle() {
		t.Fatal("original demand did not finish exactly once with physical idle")
	}
	block := c.directory.Lookup(0, a)
	data, err := storage.Read(a, 64)
	if err != nil || !bytes.Equal(data, before) || block == nil || !block.IsDirty || block.IsLocked {
		t.Fatal("expected dirty completed write retained in real cache", err)
	}
	if cleanCut {
		control := sim.NewLimitNumMsgPort(nil, 8, "P10FGlobalCutClient")
		link := sim.NewDirectConnection("GlobalCutControl", e, sim.GHz)
		link.PlugIn(control, 8)
		link.PlugIn(c.controlPort, 8)
		flush := cache.FlushReqBuilder{}.WithSrc(control).WithDst(c.controlPort).WithSendTime(e.CurrentTime()).PauseAfterFlushing().InvalidateAllCacheLines().Build()
		if control.Send(flush) != nil {
			t.Fatal("real flush admission")
		}
		if err = e.Run(); err != nil {
			t.Fatal(err)
		}
		ack, ok := control.Retrieve(e.CurrentTime()).(*cache.FlushRsp)
		if !ok || ack.RspTo != flush.ID || !c.MigrationCleanCut() {
			t.Fatal("actual dirty flush/clean cut incomplete")
		}
		data, err = storage.Read(a, 64)
		if err != nil || !bytes.Equal(data, after) {
			t.Fatal("dirty A missing from pre-cut backing snapshot")
		}
		restart := cache.RestartReqBuilder{}.WithSrc(control).WithDst(c.controlPort).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
		if control.Send(restart) != nil {
			t.Fatal("real restart admission")
		}
		if err = e.Run(); err != nil {
			t.Fatal(err)
		}
		if ack, ok := control.Retrieve(e.CurrentTime()).(*cache.RestartRsp); !ok || ack.RspTo != restart.ID {
			t.Fatal("restart ACK missing")
		}
		if !c.MigrationSourceAbsent(0, a, 4096, false) {
			t.Fatal("A source state survived clean cut/restart")
		}
	}
	token, err := m.Begin(7, 4096, 2, write.ID, float64(e.CurrentTime()))
	if err != nil {
		t.Fatal(err)
	}
	cut := e.CurrentTime()
	var descendant *mem.WriteReq
	var descendantACK *mem.WriteDoneRsp
	var sentAt, ackAt sim.VTimeInSec
	bottom.AcceptHook(&p10fVictimHook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosPortMsgRecvd {
			if q, ok := h.Item.(*mem.WriteReq); ok && q.Address == a {
				if descendant != nil {
					t.Fatal("duplicate target writeback")
				}
				descendant, sentAt = q, e.CurrentTime()
			}
		}
	}})
	c.bottomPort.AcceptHook(&p10fVictimHook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosPortMsgRetrieve {
			if q, ok := h.Item.(*mem.WriteDoneRsp); ok && descendant != nil && q.RespondTo == descendant.ID {
				if descendantACK != nil {
					t.Fatal("duplicate writeback ACK")
				}
				descendantACK, ackAt = q, e.CurrentTime()
			}
		}
	}})
	var read mem.AccessReq = mem.ReadReqBuilder{}.WithSrc(client).WithDst(c.topPort).WithAddress(b).WithByteSize(64).Build()
	if unrelatedWrite {
		read = mem.WriteReqBuilder{}.WithSrc(client).WithDst(c.topPort).WithAddress(b).WithData(bData).Build()
	}
	read.Meta().SendTime = sim.GHz.NextTick(e.CurrentTime())
	if err := client.Send(read); err != nil {
		t.Fatal(err)
	}
	if err := e.Run(); err != nil {
		t.Fatal(err)
	}
	result := client.Retrieve(e.CurrentTime())
	if unrelatedWrite {
		rsp, ok := result.(*mem.WriteDoneRsp)
		if !ok || rsp.RespondTo != read.Meta().ID {
			t.Fatal("unrelated useful write did not finish exactly once")
		}
		resident := c.directory.Lookup(0, b)
		if resident == nil || !resident.IsValid || !resident.IsDirty {
			t.Fatal("unrelated written data not resident")
		}
		written, err := c.storage.Read(resident.CacheAddress, 64)
		if err != nil || !bytes.Equal(written, bData) {
			t.Fatal("unrelated written cache data incorrect", err)
		}
	} else {
		rsp, ok := result.(*mem.DataReadyRsp)
		if !ok || rsp.RespondTo != read.Meta().ID || !bytes.Equal(rsp.Data, bData) {
			t.Fatal("unrelated useful read did not finish exactly once")
		}
	}
	if client.Peek() != nil {
		t.Fatal("extra logical response")
	}
	data, err = storage.Read(a, 64)
	if cleanCut {
		if err != nil || !bytes.Equal(data, after) || descendant != nil || descendantACK != nil || !c.MigrationSourceAbsent(0, a, 4096, false) || !c.PhysicalIdle() {
			t.Fatal("B recreated an old-A descendant after the actual flush/invalidation cut", err)
		}
		t.Logf("POSITIVE CACHE CUT: original A=%s, post-cut B=%s (write=%v) completes once with correct data; real pre-cut dirty ACK persisted A; no new old-A writeback after restart", write.ID, read.Meta().ID, unrelatedWrite)
		return
	}
	if err != nil || !bytes.Equal(data, after) || descendant == nil || descendantACK == nil || !(cut < sentAt && sentAt < ackAt) || !bytes.Equal(descendant.Data, after) {
		t.Fatal("real target writeback/actual memory acknowledgment missing", err)
	}
	if len(c.inFlightTransactions) != 0 || !c.PhysicalIdle() || m.Active().Token != token || m.Active().SourceRetired || m.Active().SourceReleased {
		t.Fatal("unexpected completion or fake frame retirement")
	}
	t.Logf("CONTROLLED DIAGNOSTIC: A demand=%s complete before cut=%.0fns; epoch=%d; unrelated B demand=%s (write=%v) creates A victim write=%s PA=%#x at %.0fns, matched ACK=%s at %.0fns. Backing bytes change 0x11->0x27. PhysicalIdle before cut permitted resident dirty A; no snapshot/copy/release claimed.", write.ID, float64(cut)*1e9, token.Epoch, read.Meta().ID, unrelatedWrite, descendant.ID, descendant.Address, float64(sentAt)*1e9, descendantACK.RespondTo, float64(ackAt)*1e9)
}
