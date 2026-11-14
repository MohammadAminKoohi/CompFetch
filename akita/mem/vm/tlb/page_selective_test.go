package tlb

import (
	"reflect"
	"testing"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

// Real TLB ports/MSHR/fills and native mapping authority. The lower replies are
// controlled protocol stimuli, not benchmark events or measured GPU work.
func TestP10KSelectiveInvalidationPreservesBTranslationAndMSHR(t *testing.T) {
	e := sim.NewSerialEngine()
	x := MakeBuilder().WithEngine(e).WithNumWays(8).WithNumMSHREntry(4).Build("SelectiveTLB")
	client := sim.NewLimitNumMsgPort(nil, 16, "TranslationClient")
	lower := sim.NewLimitNumMsgPort(nil, 16, "NativeLower")
	control := sim.NewLimitNumMsgPort(nil, 8, "TLBControl")
	x.LowModule = lower
	for name, ports := range map[string][]sim.Port{
		"TopTranslations": {client, x.topPort}, "LowerTranslations": {lower, x.bottomPort}, "TranslationControl": {control, x.controlPort},
	} {
		link := sim.NewDirectConnection(name, e, sim.GHz)
		for _, port := range ports {
			link.PlugIn(port, 16)
		}
	}
	pt := vm.NewPageTable(12)
	for _, va := range []uint64{4096, 8192, 12288} {
		pt.Insert(vm.Page{PID: 7, VAddr: va, PAddr: 0x100000000 + va, DeviceID: 1, PageSize: 4096, Valid: true, Unified: true})
	}
	var err error
	x.Epochs, err = vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(4))
	if err != nil {
		t.Fatal(err)
	}
	run := func() {
		if err := e.Run(); err != nil {
			t.Fatal(err)
		}
	}
	send := func(va uint64) *vm.TranslationReq {
		q := vm.TranslationReqBuilder{}.WithSrc(client).WithDst(x.topPort).WithPID(7).WithVAddr(va).WithDeviceID(2).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
		if client.Send(q) != nil {
			t.Fatal("translation send")
		}
		run()
		return q
	}
	respond := func(q *vm.TranslationReq) {
		page, binding, ok := vm.LookupPageBinding(pt, q.PID, q.VAddr)
		if !ok {
			t.Fatal("real page identity missing")
		}
		r := vm.TranslationRspBuilder{}.WithSrc(lower).WithDst(x.bottomPort).WithRspTo(q.ID).WithPage(page).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
		r.Mapping = &binding
		if lower.Send(r) != nil {
			t.Fatal("native lower response")
		}
		run()
	}
	for _, va := range []uint64{4096, 8192} {
		q := send(va)
		bottom, ok := lower.Retrieve(e.CurrentTime()).(*vm.TranslationReq)
		if !ok {
			t.Fatal("real lower miss missing")
		}
		respond(bottom)
		if r, ok := client.Retrieve(e.CurrentTime()).(*vm.TranslationRsp); !ok || r.RespondTo != q.ID || r.Fault != "" {
			t.Fatal("real warm fill")
		}
	}
	_, bBefore, found := x.Sets[0].Lookup(7, 8192)
	if !found || !bBefore.Valid {
		t.Fatal("B resident translation missing")
	}
	cReq := send(12288)
	cBottom, ok := lower.Retrieve(e.CurrentTime()).(*vm.TranslationReq)
	if !ok || x.mshr.Query(7, 12288) == nil {
		t.Fatal("unrelated pending native MSHR missing")
	}
	mshrBefore := x.mshr.Query(7, 12288)
	// A genuine lower A miss captures an old valid translation before closure,
	// but its response is delayed until after the selective control.
	wayA, oldA, found := x.Sets[0].Lookup(7, 4096)
	if !found {
		t.Fatal("A translation missing")
	}
	invalidA := oldA
	invalidA.Valid = false
	x.Sets[0].Update(wayA, invalidA)
	aReq := send(4096)
	aBottom, ok := lower.Retrieve(e.CurrentTime()).(*vm.TranslationReq)
	if !ok {
		t.Fatal("old A translation request missing")
	}
	_, oldBinding, _ := vm.LookupPageBinding(pt, 7, 4096)
	k, err := x.Epochs.Begin(7, 4096, 2, "selective-translation", float64(e.CurrentTime()))
	if err != nil {
		t.Fatal(err)
	}
	q := FlushReqBuilder{}.WithPID(7).WithVAddrs([]uint64{4096}).WithSrc(control).WithDst(x.controlPort).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
	q.Correlate = true
	// Before the new field exists, the ordinary addressed flush is the real
	// failing-first counterexample. The assertions are identical afterward.
	if scope := reflect.ValueOf(q).Elem().FieldByName("PageScope"); scope.IsValid() {
		scope.Set(reflect.ValueOf(&k))
	}
	if control.Send(q) != nil {
		t.Fatal("selective TLB control")
	}
	run()
	if r, ok := control.Retrieve(e.CurrentTime()).(*FlushRsp); !ok || r.RespondTo != q.ID || control.Peek() != nil {
		t.Fatal("native correlated ACK")
	}
	_, bAfter, found := x.Sets[0].Lookup(7, 8192)
	if x.isPaused || !found || bAfter != bBefore || x.mshr.Query(7, 12288) != mshrBefore {
		t.Fatal("A invalidation reset unrelated B translation/MSHR or paused the TLB")
	}
	_, pageA, found := x.Sets[0].Lookup(7, 4096)
	if found && pageA.Valid {
		t.Fatal("A old translation still valid")
	}
	respond(cBottom)
	if r, ok := client.Retrieve(e.CurrentTime()).(*vm.TranslationRsp); !ok || r.RespondTo != cReq.ID || r.Fault != "" || r.Page.VAddr != 12288 {
		t.Fatal("pending B MSHR did not complete exactly once")
	}
	stale := vm.TranslationRspBuilder{}.WithSrc(lower).WithDst(x.bottomPort).WithRspTo(aBottom.ID).WithPage(oldA).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
	stale.Mapping = &oldBinding
	if lower.Send(stale) != nil {
		t.Fatal("delayed valid-before-cut A response")
	}
	run()
	if r, ok := client.Retrieve(e.CurrentTime()).(*vm.TranslationRsp); !ok || r.RespondTo != aReq.ID || r.Fault != "migration_pending" || r.Mapping != nil || r.Visibility != nil || x.mshr.Query(7, 4096) != nil {
		t.Fatal("A original must receive a retained-retry disposition, never a stale mapping or stranded MSHR")
	}
	qB := send(8192)
	if r, ok := client.Retrieve(e.CurrentTime()).(*vm.TranslationRsp); !ok || r.RespondTo != qB.ID || r.Page != bBefore || r.Fault != "" || lower.Peek() != nil || client.Peek() != nil {
		t.Fatal("preserved B translation did not hit once through its real port")
	}
	t.Logf("A=%#x invalidated; B=%#x resident identity retained, pending lower request=%s completes original=%s; subsequent B=%s hits without lower traffic", k.VAddr, bBefore.VAddr, cBottom.ID, cReq.ID, qB.ID)
}

// A delayed response from an earlier isolated page can arrive after a later
// page's control. A single 'last flushed VA' must not strand its original MSHR.
func TestP10KOlderPageReplyAfterLaterPageControl(t *testing.T) {
	e := sim.NewSerialEngine()
	x := MakeBuilder().WithEngine(e).WithNumWays(8).WithNumMSHREntry(4).Build("OldPageTLB")
	client := sim.NewLimitNumMsgPort(nil, 8, "OldTranslationClient")
	lower := sim.NewLimitNumMsgPort(nil, 8, "OldTranslationLower")
	ctrl := sim.NewLimitNumMsgPort(nil, 8, "OldTranslationControl")
	x.LowModule = lower
	for name, ports := range map[string][]sim.Port{"OldTop": {client, x.topPort}, "OldBottom": {lower, x.bottomPort}, "OldControl": {ctrl, x.controlPort}} {
		l := sim.NewDirectConnection(name, e, sim.GHz)
		for _, p := range ports {
			l.PlugIn(p, 8)
		}
	}
	pt := vm.NewPageTable(12)
	for _, va := range []uint64{4096, 8192} {
		pt.Insert(vm.Page{PID: 7, VAddr: va, PAddr: 0x100000000 + va, DeviceID: 1, PageSize: 4096, Valid: true, Unified: true})
	}
	x.Epochs, _ = vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(4))
	if x.Epochs.EnablePhysicalQuiescence(func() bool { return true }) != nil || x.Epochs.EnableLifecycle(func(vm.MigrationToken) bool { return true }) != nil || x.Epochs.EnablePageSelective(func(vm.MigrationToken) bool { return true }, func(vm.MigrationToken) bool { return true }, func(vm.MigrationToken) bool { return true }) != nil {
		t.Fatal("controlled mode")
	}
	run := func() {
		if e.Run() != nil {
			t.Fatal("engine")
		}
	}
	old := vm.TranslationReqBuilder{}.WithSrc(client).WithDst(x.topPort).WithPID(7).WithVAddr(4096).WithDeviceID(2).Build()
	if client.Send(old) != nil {
		t.Fatal("query")
	}
	run()
	child, ok := lower.Retrieve(e.CurrentTime()).(*vm.TranslationReq)
	if !ok {
		t.Fatal("original lower child")
	}
	page, birth, _ := vm.LookupPageBinding(pt, 7, 4096)
	flush := func(k vm.MigrationToken) {
		q := FlushReqBuilder{}.WithSrc(ctrl).WithDst(x.controlPort).WithPID(k.PID).WithVAddrs([]uint64{k.VAddr}).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
		q.PageScope = &k
		q.Correlate = true
		if ctrl.Send(q) != nil {
			t.Fatal("page control")
		}
		run()
		if r, ok := ctrl.Retrieve(e.CurrentTime()).(*FlushRsp); !ok || r.RespondTo != q.ID || r.Failure != "" {
			t.Fatal("page ACK")
		}
	}
	k, err := x.Epochs.Begin(7, 4096, 2, "first-cut", float64(e.CurrentTime()))
	if err != nil {
		t.Fatal(err)
	}
	flush(k)
	// A safe pre-control cancellation reopens the page. Allocation retirement is
	// real native page-table removal/insertion; no old physical frame is copied
	// or reclaimed by this translation-only test.
	if x.Epochs.Abort(k, "pre_control_cancel", float64(e.CurrentTime())) != nil {
		t.Fatal("cancel")
	}
	if _, e := x.Epochs.Finish(k, float64(e.CurrentTime())); e != nil {
		t.Fatal(e)
	}
	pt.Remove(7, 4096)
	pt.Insert(page)
	k2, err := x.Epochs.Begin(7, 8192, 2, "second-cut", float64(e.CurrentTime()))
	if err != nil {
		t.Fatal(err)
	}
	flush(k2)
	rsp := vm.TranslationRspBuilder{}.WithSrc(lower).WithDst(x.bottomPort).WithRspTo(child.ID).WithPage(page).WithSendTime(sim.GHz.NextTick(e.CurrentTime())).Build()
	rsp.Mapping = &birth
	if lower.Send(rsp) != nil {
		t.Fatal("old actual response")
	}
	run()
	r, ok := client.Retrieve(e.CurrentTime()).(*vm.TranslationRsp)
	if !ok || r.RespondTo != old.ID || r.Fault != "migration_pending" || r.Mapping != nil || x.mshr.Query(7, 4096) != nil {
		t.Fatal("older page's translation attempt lost after later page control; original root would wait forever")
	}
}
