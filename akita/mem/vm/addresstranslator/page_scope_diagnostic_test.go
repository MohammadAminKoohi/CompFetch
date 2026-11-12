package addresstranslator

import (
	"testing"

	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

// Boundary diagnostic, not a page-scoped implementation: a correctly
// correlated response was valid before admission and waits at the AT port.
// The current global AT discard prevents this state surviving synchronization.
// Omitting that discard requires a new native admission fence at this boundary.
func p9cDelayedTranslation(t *testing.T, write bool, setup ...func(*AddressTranslator, *vm.MigrationEpochs)) mem.AccessReq {
	t.Helper()
	c := gomock.NewController(t)
	defer c.Finish()
	pt := vm.NewPageTable(12)
	page := vm.Page{PID: 7, VAddr: 4096, PAddr: (1 << 32) + 4096, PageSize: 4096, DeviceID: 1, Valid: true, Unified: true}
	pt.Insert(page)
	m, err := vm.NewMigrationEpochs(pt, vm.DefaultMigrationConfig(2))
	if err != nil {
		t.Fatal(err)
	}
	_, birth, found := vm.LookupPageBinding(pt, 7, 4096)
	if !found {
		t.Fatal("native source missing")
	}
	port, bottom, dest := NewMockPort(c), NewMockPort(c), NewMockPort(c)
	tlbPort := NewMockPort(c)
	translation := vm.TranslationReqBuilder{}.WithSrc(port).WithDst(tlbPort).WithPID(7).WithVAddr(4096).WithDeviceID(2).WithWrite(write).Build()
	if !m.ValidateMapping(translation, page, &birth) {
		t.Fatal("initial response was not valid")
	}
	rsp := vm.TranslationRspBuilder{}.WithSrc(tlbPort).WithDst(port).WithRspTo(translation.ID).WithPage(page).Build()
	rsp.Mapping = &birth
	// Opaque user data is not a native epoch or lifetime proof.
	info := &struct{ Root string }{Root: "controlled-original-CU-request"}
	var demand mem.AccessReq = mem.ReadReqBuilder{}.WithPID(7).WithAddress(4096 + 64).WithByteSize(64).WithInfo(info).Build()
	if write {
		demand = mem.WriteReqBuilder{}.WithPID(7).WithAddress(4096 + 64).WithData(make([]byte, 64)).WithInfo(info).Build()
	}
	token, err := m.Begin(7, 4096, 2, "real-native-admission", 1)
	if err != nil {
		t.Fatal(err)
	}
	if m.ValidateMapping(translation, page, &birth) {
		t.Fatal("active page unexpectedly validates")
	}
	finder := NewMockLowModuleFinder(c)
	x := MakeBuilder().WithDeviceID(2).WithLowModuleFinder(finder).Build("P9CDelayedAT")
	for _, configure := range setup {
		configure(x, m)
	}
	x.translationPort, x.bottomPort = port, bottom
	x.transactions = []*transaction{{incomingReqs: []mem.AccessReq{demand}, translationReq: translation}}
	port.EXPECT().Peek().Return(rsp)
	port.EXPECT().Retrieve(sim.VTimeInSec(2)).Return(rsp).MaxTimes(1)
	finder.EXPECT().Find(page.PAddr + 64).Return(dest).MaxTimes(1)
	var forwarded mem.AccessReq
	bottom.EXPECT().Send(gomock.Any()).DoAndReturn(func(q sim.Msg) *sim.SendError { forwarded = q.(mem.AccessReq); return nil }).MaxTimes(1)
	x.parseTranslation(2)
	if m.Active().Token != token || m.Active().Committed.DeviceID != 1 {
		t.Fatal("diagnostic native mapping/address assumption changed", forwarded, m.Active())
	}
	if forwarded == nil {
		// A real fence must retain the original logical request. Suppressing a
		// Send alone cannot satisfy the capability if the request was lost.
		if len(x.transactions) != 1 || len(x.transactions[0].incomingReqs) != 1 || x.transactions[0].incomingReqs[0] != demand || len(x.inflightReqToBottom) != 0 {
			t.Fatal("blocked request lost, duplicated or physically outstanding")
		}
		return nil
	}
	if forwarded.GetAddress() != page.PAddr+64 || forwarded.GetPID() != 0 {
		t.Fatal("diagnostic physical convention changed", forwarded)
	}
	switch q := forwarded.(type) {
	case *mem.ReadReq:
		if q.Info != info {
			t.Fatal("original read user Info lost at AT")
		}
	case *mem.WriteReq:
		if q.Info != info {
			t.Fatal("original write user Info lost at AT")
		}
	}
	t.Logf("DIAGNOSTIC ONLY: original PID7 birth=%+v epoch=%d; delayed valid response forwards PID%d PA=%#x while page active. Native TLB proof rejects the same old mapping. No global AT discard was executed in this isolated counterexample.", birth, token.Epoch, forwarded.GetPID(), forwarded.GetAddress())
	return forwarded
}

func TestP9CObserveUnfencedDelayedTranslation(t *testing.T) {
	for _, write := range []bool{false, true} {
		t.Run(map[bool]string{false: "read", true: "write"}[write], func(t *testing.T) {
			if p9cDelayedTranslation(t, write) == nil {
				t.Fatal("legacy behavior changed; re-audit native fence binding")
			}
		})
	}
}
