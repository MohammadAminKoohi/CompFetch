package tlb

import (
	"fmt"
	"testing"

	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

// TestTLB_Restart_PortDraining_VaryingQueueLengths verifies that handleTLBRestart
// cleanly drains topPort and bottomPort under varying queue lengths (0, 1, 2, 3, 5, 7, 10),
// calling Retrieve exactly N+1 times per port, dropping zero messages, and terminating
// promptly without panic.
func TestTLB_Restart_PortDraining_VaryingQueueLengths(t *testing.T) {
	testCounts := []int{0, 1, 2, 3, 5, 7, 10}

	for _, topCount := range testCounts {
		for _, bottomCount := range testCounts {
			testName := fmt.Sprintf("Top=%d_Bottom=%d", topCount, bottomCount)
			t.Run(testName, func(t *testing.T) {
				ctrl := gomock.NewController(t)
				defer ctrl.Finish()

				engine := NewMockEngine(ctrl)
				topPort := NewMockPort(ctrl)
				bottomPort := NewMockPort(ctrl)
				controlPort := NewMockPort(ctrl)

				tlb := MakeBuilder().WithEngine(engine).Build("TLB")
				tlb.topPort = topPort
				tlb.bottomPort = bottomPort
				tlb.controlPort = controlPort
				tlb.isPaused = true

				now := sim.VTimeInSec(10.0)

				restartReq := RestartReqBuilder{}.
					WithSrc(nil).
					WithDst(nil).
					WithSendTime(now).
					Build()

				controlPort.EXPECT().Peek().Return(restartReq).Times(1)
				controlPort.EXPECT().Retrieve(now).Return(restartReq).Times(1)
				controlPort.EXPECT().Send(gomock.Any()).Return(nil).Times(1)

				// Setup topPort queue messages
				topMsgs := make([]sim.Msg, topCount)
				for i := 0; i < topCount; i++ {
					topMsgs[i] = vm.TranslationReqBuilder{}.
						WithVAddr(uint64(0x1000 + i*0x1000)).
						Build()
				}

				topRetrieveCalls := 0
				topRetrievedMsgs := make([]sim.Msg, 0, topCount)
				topPort.EXPECT().Retrieve(now).DoAndReturn(func(time sim.VTimeInSec) sim.Msg {
					callIdx := topRetrieveCalls
					topRetrieveCalls++
					if callIdx < topCount {
						topRetrievedMsgs = append(topRetrievedMsgs, topMsgs[callIdx])
						return topMsgs[callIdx]
					}
					return nil
				}).Times(topCount + 1)

				// Setup bottomPort queue messages
				bottomMsgs := make([]sim.Msg, bottomCount)
				for i := 0; i < bottomCount; i++ {
					bottomMsgs[i] = vm.TranslationRspBuilder{}.Build()
				}

				bottomRetrieveCalls := 0
				bottomRetrievedMsgs := make([]sim.Msg, 0, bottomCount)
				bottomPort.EXPECT().Retrieve(now).DoAndReturn(func(time sim.VTimeInSec) sim.Msg {
					callIdx := bottomRetrieveCalls
					bottomRetrieveCalls++
					if callIdx < bottomCount {
						bottomRetrievedMsgs = append(bottomRetrievedMsgs, bottomMsgs[callIdx])
						return bottomMsgs[callIdx]
					}
					return nil
				}).Times(bottomCount + 1)

				madeProgress := tlb.performCtrlReq(now)

				if !madeProgress {
					t.Fatalf("expected performCtrlReq to make progress, but returned false")
				}

				if tlb.isPaused {
					t.Fatalf("expected tlb.isPaused to be false after restart, got true")
				}

				// Check exact call counts
				if topRetrieveCalls != topCount+1 {
					t.Fatalf("topPort.Retrieve called %d times; expected exactly %d",
						topRetrieveCalls, topCount+1)
				}
				if bottomRetrieveCalls != bottomCount+1 {
					t.Fatalf("bottomPort.Retrieve called %d times; expected exactly %d",
						bottomRetrieveCalls, bottomCount+1)
				}

				// Check that all messages were retrieved in exact FIFO order
				if len(topRetrievedMsgs) != topCount {
					t.Fatalf("retrieved %d messages from topPort; expected %d",
						len(topRetrievedMsgs), topCount)
				}
				for i, msg := range topRetrievedMsgs {
					if msg != topMsgs[i] {
						t.Fatalf("topPort message mismatch at index %d", i)
					}
				}

				if len(bottomRetrievedMsgs) != bottomCount {
					t.Fatalf("retrieved %d messages from bottomPort; expected %d",
						len(bottomRetrievedMsgs), bottomCount)
				}
				for i, msg := range bottomRetrievedMsgs {
					if msg != bottomMsgs[i] {
						t.Fatalf("bottomPort message mismatch at index %d", i)
					}
				}
			})
		}
	}
}

// TestTLB_Restart_RealLimitNumMsgPorts tests restart port draining using concrete
// LimitNumMsgPort instances to ensure buffer state is fully cleared in reality.
func TestTLB_Restart_RealLimitNumMsgPorts(t *testing.T) {
	testCounts := []int{0, 1, 2, 3, 5, 10}

	for _, count := range testCounts {
		t.Run(fmt.Sprintf("Count=%d", count), func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			engine := NewMockEngine(ctrl)
			engine.EXPECT().Schedule(gomock.Any()).AnyTimes()
			controlPort := NewMockPort(ctrl)

			tlb := MakeBuilder().WithEngine(engine).Build("TLB")

			// Concrete ports with buffer capacity 32
			topPort := sim.NewLimitNumMsgPort(tlb, 32, "TLB.TopPort")
			bottomPort := sim.NewLimitNumMsgPort(tlb, 32, "TLB.BottomPort")

			tlb.topPort = topPort
			tlb.bottomPort = bottomPort
			tlb.controlPort = controlPort
			tlb.isPaused = true

			now := sim.VTimeInSec(5.0)

			// Pre-populate topPort buffer
			for i := 0; i < count; i++ {
				req := vm.TranslationReqBuilder{}.
					WithVAddr(uint64(0x1000 + i*0x1000)).
					Build()
				err := topPort.Recv(req)
				if err != nil {
					t.Fatalf("failed to push to topPort: %v", err)
				}
			}

			// Pre-populate bottomPort buffer
			for i := 0; i < count; i++ {
				rsp := vm.TranslationRspBuilder{}.Build()
				err := bottomPort.Recv(rsp)
				if err != nil {
					t.Fatalf("failed to push to bottomPort: %v", err)
				}
			}

			restartReq := RestartReqBuilder{}.
				WithSrc(nil).
				WithDst(nil).
				WithSendTime(now).
				Build()

			controlPort.EXPECT().Peek().Return(restartReq).Times(1)
			controlPort.EXPECT().Retrieve(now).Return(restartReq).Times(1)
			controlPort.EXPECT().Send(gomock.Any()).Return(nil).Times(1)

			madeProgress := tlb.performCtrlReq(now)

			if !madeProgress {
				t.Fatalf("expected progress on performCtrlReq")
			}
			if tlb.isPaused {
				t.Fatalf("expected isPaused == false")
			}

			// Verify both concrete ports are completely empty
			if topPort.Peek() != nil {
				t.Fatalf("topPort not empty after restart; peek returned %v", topPort.Peek())
			}
			if topPort.Retrieve(now) != nil {
				t.Fatalf("topPort Retrieve returned non-nil after restart draining")
			}

			if bottomPort.Peek() != nil {
				t.Fatalf("bottomPort not empty after restart; peek returned %v", bottomPort.Peek())
			}
			if bottomPort.Retrieve(now) != nil {
				t.Fatalf("bottomPort Retrieve returned non-nil after restart draining")
			}
		})
	}
}

// TestTLB_Restart_SendError_AbortsDraining verifies that if sending the RestartRsp
// fails, ports are NOT drained and paused status is preserved.
func TestTLB_Restart_SendError_AbortsDraining(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	engine := NewMockEngine(ctrl)
	topPort := NewMockPort(ctrl)
	bottomPort := NewMockPort(ctrl)
	controlPort := NewMockPort(ctrl)

	tlb := MakeBuilder().WithEngine(engine).Build("TLB")
	tlb.topPort = topPort
	tlb.bottomPort = bottomPort
	tlb.controlPort = controlPort
	tlb.isPaused = true

	now := sim.VTimeInSec(10.0)

	restartReq := RestartReqBuilder{}.
		WithSrc(nil).
		WithDst(nil).
		WithSendTime(now).
		Build()

	controlPort.EXPECT().Peek().Return(restartReq).Times(1)
	controlPort.EXPECT().Retrieve(now).Return(restartReq).Times(1)
	// Sending RestartRsp fails:
	controlPort.EXPECT().Send(gomock.Any()).Return(sim.NewSendError()).Times(1)

	// Neither topPort nor bottomPort should be drained!
	topPort.EXPECT().Retrieve(gomock.Any()).Times(0)
	bottomPort.EXPECT().Retrieve(gomock.Any()).Times(0)

	madeProgress := tlb.performCtrlReq(now)

	if madeProgress {
		t.Fatalf("expected performCtrlReq to return false on send failure")
	}
	if !tlb.isPaused {
		t.Fatalf("expected tlb.isPaused to remain true on send failure")
	}
}
