package writeback

import (
	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/cache"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

func TestStreamingDirtyHitDoesNotPromoteLRU(t *testing.T) {
	for _, write := range []bool{false, true} {
		ctrl := gomock.NewController(t)
		c := MakeBuilder().Build("L2")
		dir := NewMockDirectory(ctrl)
		mshr := NewMockMSHR(ctrl)
		buf := NewMockBuffer(ctrl)
		bank := NewMockBuffer(ctrl)
		c.directory = dir
		c.mshr = mshr
		c.dirToBankBuffers = []sim.Buffer{bank}
		ds := &directoryStage{cache: c, buf: buf}
		block := &cache.Block{Tag: 0x1000, IsValid: true, IsDirty: true}
		mshr.EXPECT().Query(gomock.Any(), uint64(0x1000)).Return(nil)
		dir.EXPECT().Lookup(gomock.Any(), uint64(0x1000)).Return(block)
		dir.EXPECT().WayAssociativity().Return(4)
		bank.EXPECT().CanPush().Return(true)
		bank.EXPECT().Push(gomock.Any())
		buf.EXPECT().Pop()
		var trans *transaction
		if write {
			trans = &transaction{write: mem.WriteReqBuilder{}.WithAddress(0x1000).WithData(make([]byte, 64)).WithGLC(true).WithSLC(true).Build()}
			if !ds.doWrite(0, trans) {
				t.Fatal("dirty write hit stalled")
			}
		} else {
			trans = &transaction{read: mem.ReadReqBuilder{}.WithAddress(0x1000).WithByteSize(64).WithGLC(true).WithSLC(true).Build()}
			if !ds.doRead(0, trans) {
				t.Fatal("dirty read hit stalled")
			}
		}
		if trans.block != block || !block.IsDirty || len(c.streaming) != 0 {
			t.Fatal("dirty resident line bypassed to HBM")
		}
		// An unexpected Directory.Visit or FindVictim fails this mock test.
		ctrl.Finish()
	}
}
func TestStreamingMissNeverSelectsForegroundVictim(t *testing.T) {
	for _, write := range []bool{false, true} {
		ctrl := gomock.NewController(t)
		c := MakeBuilder().Build("L2")
		dir := NewMockDirectory(ctrl)
		mshr := NewMockMSHR(ctrl)
		buf := NewMockBuffer(ctrl)
		sender := NewMockBufferedSender(ctrl)
		finder := NewMockLowModuleFinder(ctrl)
		c.directory = dir
		c.mshr = mshr
		c.bottomSender = sender
		c.lowModuleFinder = finder
		ds := &directoryStage{cache: c, buf: buf}
		mshr.EXPECT().Query(gomock.Any(), uint64(0x1000)).Return(nil)
		dir.EXPECT().Lookup(gomock.Any(), uint64(0x1000)).Return(nil)
		finder.EXPECT().Find(uint64(0x1000)).Return(nil)
		sender.EXPECT().CanSend(1).Return(true)
		buf.EXPECT().Pop()
		sender.EXPECT().Send(gomock.Any()).Do(func(msg sim.Msg) {
			switch r := msg.(type) {
			case *mem.ReadReq:
				if !r.GLC || !r.SLC {
					t.Fatal("read flags lost")
				}
			case *mem.WriteReq:
				if !r.GLC || !r.SLC {
					t.Fatal("write flags lost")
				}
			}
		})
		if write {
			if !ds.doWrite(0, &transaction{write: mem.WriteReqBuilder{}.WithAddress(0x1000).WithData(make([]byte, 64)).WithGLC(true).WithSLC(true).Build()}) {
				t.Fatal("write miss stalled")
			}
		} else {
			if !ds.doRead(0, &transaction{read: mem.ReadReqBuilder{}.WithAddress(0x1000).WithByteSize(64).WithGLC(true).WithSLC(true).Build()}) {
				t.Fatal("read miss stalled")
			}
		}
		if len(c.streaming) != 1 {
			t.Fatal("streaming transaction not tracked")
		}
		ctrl.Finish()
	}
}
