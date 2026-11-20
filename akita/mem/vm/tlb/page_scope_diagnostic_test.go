package tlb

import (
	"testing"

	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

func TestP9CObserveUnrelatedMSHRReset(t *testing.T) {
	c := gomock.NewController(t)
	defer c.Finish()
	x := MakeBuilder().Build("P9CGlobalTLB")
	var err error
	x.Epochs, err = vm.NewMigrationEpochs(vm.NewPageTable(12), vm.DefaultMigrationConfig(2))
	if err != nil {
		t.Fatal(err)
	}
	x.mshr.Add(7, 4096)
	b := x.mshr.Add(7, 8192)
	b.Requests = []*vm.TranslationReq{vm.TranslationReqBuilder{}.WithPID(7).WithVAddr(8192).Build()}
	x.respondingMSHREntry = b
	p := NewMockPort(c)
	x.controlPort = p
	q := FlushReqBuilder{}.WithPID(7).WithVAddrs([]uint64{4096}).Build()
	q.Correlate = true
	p.EXPECT().Send(gomock.Any()).DoAndReturn(func(r sim.Msg) *sim.SendError {
		if r.(*FlushRsp).RespondTo != q.ID {
			t.Fatal("ACK correlation lost")
		}
		return nil
	})
	if !x.handleTLBFlush(1, q) || !x.isPaused || x.mshr.IsEntryPresent(7, 8192) || x.respondingMSHREntry != nil {
		t.Fatal("global flush behavior changed; re-audit the non-target guarantee")
	}
	t.Log("DIAGNOSTIC ONLY: flush VA A=4096 resets pending unrelated B=8192 and pauses this TLB. Native global CU replay is required; target VA selection is not lossless page-scoped MSHR control.")
}
