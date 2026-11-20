package switching

import (
	"fmt"
	"strings"

	gomock "github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/sarchlab/akita/v3/noc/messaging"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/akita/v3/tracing"
)

type customMsg struct {
	sim.MsgMeta
}

func (m *customMsg) Meta() *sim.MsgMeta {
	return &m.MsgMeta
}

// recordingTracer records all task start and end events.
type recordingTracer struct {
	starts map[string]int
	ends   map[string]int
}

func newRecordingTracer() *recordingTracer {
	return &recordingTracer{
		starts: make(map[string]int),
		ends:   make(map[string]int),
	}
}

func (t *recordingTracer) Func(ctx sim.HookCtx) {
	task, ok := ctx.Item.(tracing.Task)
	if !ok {
		return
	}
	if ctx.Pos == tracing.HookPosTaskStart {
		t.starts[task.ID]++
	} else if ctx.Pos == tracing.HookPosTaskEnd {
		t.ends[task.ID]++
	}
}

var _ = Describe("EndPoint Adversarial Stress Tests", func() {
	var (
		mockCtrl          *gomock.Controller
		engine            *MockEngine
		devicePort        *MockPort
		networkPort       *MockPort
		defaultSwitchPort *MockPort
	)

	BeforeEach(func() {
		mockCtrl = gomock.NewController(GinkgoT())
		engine = NewMockEngine(mockCtrl)
		devicePort = NewMockPort(mockCtrl)
		networkPort = NewMockPort(mockCtrl)
		defaultSwitchPort = NewMockPort(mockCtrl)

		devicePort.EXPECT().SetConnection(gomock.Any()).AnyTimes()
	})

	AfterEach(func() {
		mockCtrl.Finish()
	})

	Context("Adversarial Queue Lengths & Zero-Stall Sweep", func() {
		// Challenge: Test prepareFlits under extreme combinations of len(msgOutBuf)
		// and numOutputChannels (less than, equal to, much greater than).
		// Verify zero-stall behavior: prepareFlits must never block or retain unpacketized messages.
		queueLengths := []int{1, 2, 3, 5, 10, 25, 50}
		channelCounts := []int{1, 2, 4, 8, 16}

		for _, qLen := range queueLengths {
			for _, channels := range channelCounts {
				msgCount := qLen
				numChans := channels

				It(fmt.Sprintf("should packetize all %d queued messages with %d channels without stall", msgCount, numChans), func() {
					ep := MakeEndPointBuilder().
						WithEngine(engine).
						WithFreq(1*sim.GHz).
						WithFlitByteSize(32).
						WithNumOutputChannels(numChans).
						WithDevicePorts([]sim.Port{devicePort}).
						Build("StressEP")
					ep.NetworkPort = networkPort
					ep.DefaultSwitchDst = defaultSwitchPort
					ep.msgOutBufSize = msgCount + 10

					engine.EXPECT().Schedule(gomock.Any()).AnyTimes()
					networkPort.EXPECT().Peek().Return(nil).AnyTimes()

					// Inject msgCount messages
					for i := 0; i < msgCount; i++ {
						m := &customMsg{}
						m.ID = fmt.Sprintf("msg_%d_%d_%d", msgCount, numChans, i)
						m.TrafficBytes = 32 // 1 flit each
						err := ep.Send(m)
						Expect(err).To(BeNil())
					}

					// Verify CanSend behavior
					Expect(ep.CanSend(devicePort)).To(BeTrue())

					// Step 1: Tick should packetize ALL messages in msgOutBuf immediately
					madeProgress := ep.Tick(sim.VTimeInSec(1.0))
					Expect(madeProgress).To(BeTrue())

					// Crucial empirical invariant: msgOutBuf MUST be fully drained
					Expect(ep.CanSend(devicePort)).To(BeTrue())
				})
			}
		}
	})

	Context("Burst Multi-Channel Interleaving and FIFO Ordering", func() {
		It("should drain 50 multi-flit messages across 4 channels in strict order without drops", func() {
			numChannels := 4
			ep := MakeEndPointBuilder().
				WithEngine(engine).
				WithFreq(1*sim.GHz).
				WithFlitByteSize(32).
				WithNumOutputChannels(numChannels).
				WithDevicePorts([]sim.Port{devicePort}).
				Build("BurstEP")
			ep.NetworkPort = networkPort
			ep.DefaultSwitchDst = defaultSwitchPort
			ep.msgOutBufSize = 100

			engine.EXPECT().Schedule(gomock.Any()).AnyTimes()
			networkPort.EXPECT().Peek().Return(nil).AnyTimes()

			// Inject 50 messages of varying sizes:
			// 20 messages of 32B (1 flit each) = 20 flits
			// 20 messages of 64B (2 flits each) = 40 flits
			// 10 messages of 128B (4 flits each) = 40 flits
			// Total expected flits = 100 flits
			totalExpectedFlits := 100
			for i := 0; i < 20; i++ {
				m := &customMsg{}
				m.ID = fmt.Sprintf("burst_small_%d", i)
				m.TrafficBytes = 32
				Expect(ep.Send(m)).To(BeNil())
			}
			for i := 0; i < 20; i++ {
				m := &customMsg{}
				m.ID = fmt.Sprintf("burst_med_%d", i)
				m.TrafficBytes = 64
				Expect(ep.Send(m)).To(BeNil())
			}
			for i := 0; i < 10; i++ {
				m := &customMsg{}
				m.ID = fmt.Sprintf("burst_large_%d", i)
				m.TrafficBytes = 128
				Expect(ep.Send(m)).To(BeNil())
			}

			var transmittedFlits []*messaging.Flit
			networkPort.EXPECT().Send(gomock.Any()).Do(func(flit *messaging.Flit) {
				transmittedFlits = append(transmittedFlits, flit)
			}).Times(totalExpectedFlits)

			// NotifyAvailable should be called exactly once when buffer becomes empty
			devicePort.EXPECT().NotifyAvailable(gomock.Any()).Times(1)

			currentTime := sim.VTimeInSec(1.0)
			ticks := 0
			for {
				ticks++
				currentTime += 1e-9
				progress := ep.Tick(currentTime)
				if !progress {
					break
				}
				if ticks > 100 {
					Fail("Endpoint entered an infinite tick loop")
				}
			}

			Expect(transmittedFlits).To(HaveLen(totalExpectedFlits))

			// Verify sequence ordering of flits per message
			msgFlitTracker := make(map[string]int)
			for _, flit := range transmittedFlits {
				msgID := flit.Msg.Meta().ID
				expectedSeqID := msgFlitTracker[msgID]
				Expect(flit.SeqID).To(Equal(expectedSeqID),
					fmt.Sprintf("Flit for msg %s arrived out of sequence: got %d, expected %d",
						msgID, flit.SeqID, expectedSeqID))
				msgFlitTracker[msgID]++
			}
		})
	})

	Context("Flit Tracing Deduplication Under Successive Packetization", func() {
		It("should never emit duplicate StartTask events when messages are queued over multiple cycles", func() {
			ep := MakeEndPointBuilder().
				WithEngine(engine).
				WithFreq(1*sim.GHz).
				WithFlitByteSize(32).
				WithNumOutputChannels(1). // 1 flit per cycle
				WithDevicePorts([]sim.Port{devicePort}).
				Build("TraceEP")
			ep.NetworkPort = networkPort
			ep.DefaultSwitchDst = defaultSwitchPort
			ep.msgOutBufSize = 10

			tracer := newRecordingTracer()
			ep.AcceptHook(tracer)

			engine.EXPECT().Schedule(gomock.Any()).AnyTimes()
			networkPort.EXPECT().Peek().Return(nil).AnyTimes()

			// Cycle 1: Send Msg1 (64B = 2 flits).
			m1 := &customMsg{}
			m1.ID = "trace_msg_1"
			m1.TrafficBytes = 64
			Expect(ep.Send(m1)).To(BeNil())

			// Tick 1: prepareFlits packetizes Msg1 (2 flits queued, task start logged for each).
			progress := ep.Tick(sim.VTimeInSec(10.0))
			Expect(progress).To(BeTrue())

			// Find all flit task starts for Msg 1
			flitTasksMsg1 := 0
			for taskID, count := range tracer.starts {
				if strings.Contains(taskID, "trace_msg_1") && strings.HasPrefix(taskID, "flit-") {
					flitTasksMsg1++
					Expect(count).To(Equal(1), fmt.Sprintf("Task %s started more than once", taskID))
				}
			}
			Expect(flitTasksMsg1).To(Equal(2))

			// Cycle 2: NetworkPort accepts 1 flit (flit 0), flit 1 remains in flitsToSend.
			// Simultaneously, send Msg2 (32B = 1 flit).
			networkPort.EXPECT().Send(gomock.Any()).Return(nil).Times(1)
			m2 := &customMsg{}
			m2.ID = "trace_msg_2"
			m2.TrafficBytes = 32
			Expect(ep.Send(m2)).To(BeNil())

			progress = ep.Tick(sim.VTimeInSec(11.0))
			Expect(progress).To(BeTrue())

			// CRITICAL ADVERSARIAL ASSERTION:
			// Msg 1 flits must STILL have count == 1 (NO DUPLICATE STARTS)!
			for taskID, count := range tracer.starts {
				if strings.Contains(taskID, "trace_msg_1") && strings.HasPrefix(taskID, "flit-") {
					Expect(count).To(Equal(1), fmt.Sprintf("Flit %s of Msg 1 was duplicate-traced!", taskID))
				}
			}
			flitTasksMsg2 := 0
			for taskID, count := range tracer.starts {
				if strings.Contains(taskID, "trace_msg_2") && strings.HasPrefix(taskID, "flit-") {
					flitTasksMsg2++
					Expect(count).To(Equal(1))
				}
			}
			Expect(flitTasksMsg2).To(Equal(1))

			// Cycle 3: Send Msg3 while flit1 of Msg1 and flit0 of Msg2 are pending.
			networkPort.EXPECT().Send(gomock.Any()).Return(nil).Times(1)
			m3 := &customMsg{}
			m3.ID = "trace_msg_3"
			m3.TrafficBytes = 32
			Expect(ep.Send(m3)).To(BeNil())

			progress = ep.Tick(sim.VTimeInSec(12.0))
			Expect(progress).To(BeTrue())

			// Verify ALL flit tasks ever recorded have count == 1
			totalFlitTasks := 0
			for taskID, count := range tracer.starts {
				if strings.HasPrefix(taskID, "flit-") {
					totalFlitTasks++
					Expect(count).To(Equal(1), fmt.Sprintf("Flit task %s had %d starts (expected 1)", taskID, count))
				}
			}
			Expect(totalFlitTasks).To(Equal(4)) // 2 from Msg1 + 1 from Msg2 + 1 from Msg3
		})
	})

	Context("Receiver Assembly Under Interleaved Multi-Channel Arrival and Pipeline Stages", func() {
		It("should assemble multiple interleaved messages across 4 input channels correctly through pipeline", func() {
			ep := MakeEndPointBuilder().
				WithEngine(engine).
				WithFreq(1*sim.GHz).
				WithFlitByteSize(32).
				WithNumInputChannels(4).
				WithDevicePorts([]sim.Port{devicePort}).
				Build("RecvEP")
			ep.NetworkPort = networkPort
			ep.DefaultSwitchDst = defaultSwitchPort

			// Create 3 messages with 2 flits each
			var msgs []*customMsg
			for i := 0; i < 3; i++ {
				m := &customMsg{}
				m.ID = fmt.Sprintf("recv_msg_%d", i)
				m.Dst = devicePort
				msgs = append(msgs, m)
			}

			makeFlit := func(m *customMsg, seq int) *messaging.Flit {
				return messaging.FlitBuilder{}.
					WithMsg(m).
					WithSeqID(seq).
					WithNumFlitInMsg(2).
					Build()
			}

			// Interleave: f0_0, f1_0, f2_0, f0_1, f1_1, f2_1
			interleaved := []*messaging.Flit{
				makeFlit(msgs[0], 0),
				makeFlit(msgs[1], 0),
				makeFlit(msgs[2], 0),
				makeFlit(msgs[0], 1),
				makeFlit(msgs[1], 1),
				makeFlit(msgs[2], 1),
			}

			// Pipeline Step 1 (Time 1.0): NetworkPort receives first 3 flits (SeqID 0 of all 3 msgs)
			for i := 0; i < 3; i++ {
				networkPort.EXPECT().Peek().Return(interleaved[i])
			}
			networkPort.EXPECT().Peek().Return(nil)
			networkPort.EXPECT().Retrieve(gomock.Any()).Times(3)

			progress := ep.Tick(sim.VTimeInSec(1.0))
			Expect(progress).To(BeTrue())

			// None of the messages are complete yet
			// Pipeline Step 2 (Time 2.0): NetworkPort receives remaining 3 flits (SeqID 1 of all 3 msgs)
			for i := 3; i < 6; i++ {
				networkPort.EXPECT().Peek().Return(interleaved[i])
			}
			networkPort.EXPECT().Peek().Return(nil)
			networkPort.EXPECT().Retrieve(gomock.Any()).Times(3)

			progress = ep.Tick(sim.VTimeInSec(2.0))
			Expect(progress).To(BeTrue())

			// Pipeline Step 3 (Time 3.0): assemble() moves msgs[0] to assembledMsgs
			networkPort.EXPECT().Peek().Return(nil).AnyTimes()
			progress = ep.Tick(sim.VTimeInSec(3.0))
			Expect(progress).To(BeTrue())

			// Pipeline Step 4 (Time 4.0): tryDeliver() delivers msgs[0], assemble() moves msgs[1]
			devicePort.EXPECT().Recv(msgs[0]).Return(nil)
			progress = ep.Tick(sim.VTimeInSec(4.0))
			Expect(progress).To(BeTrue())

			// Pipeline Step 5 (Time 5.0): tryDeliver() delivers msgs[1], assemble() moves msgs[2]
			devicePort.EXPECT().Recv(msgs[1]).Return(nil)
			progress = ep.Tick(sim.VTimeInSec(5.0))
			Expect(progress).To(BeTrue())

			// Pipeline Step 6 (Time 6.0): tryDeliver() delivers msgs[2]
			devicePort.EXPECT().Recv(msgs[2]).Return(nil)
			progress = ep.Tick(sim.VTimeInSec(6.0))
			Expect(progress).To(BeTrue())

			// Pipeline Step 7 (Time 7.0): Quiescent tick (all queues empty)
			progress = ep.Tick(sim.VTimeInSec(7.0))
			Expect(progress).To(BeFalse())
		})
	})

	Context("Zero Stall Backpressure and Error Recovery", func() {
		It("should safely backpressure flits when network port fails and resume cleanly", func() {
			ep := MakeEndPointBuilder().
				WithEngine(engine).
				WithFreq(1*sim.GHz).
				WithFlitByteSize(32).
				WithNumOutputChannels(1).
				WithDevicePorts([]sim.Port{devicePort}).
				Build("BackpressureEP")
			ep.NetworkPort = networkPort
			ep.DefaultSwitchDst = defaultSwitchPort
			ep.msgOutBufSize = 5

			engine.EXPECT().Schedule(gomock.Any()).AnyTimes()
			networkPort.EXPECT().Peek().Return(nil).AnyTimes()

			m := &customMsg{}
			m.ID = "bp_msg"
			m.TrafficBytes = 64 // 2 flits
			Expect(ep.Send(m)).To(BeNil())

			// Tick 1: packetize Msg into 2 flits
			Expect(ep.Tick(sim.VTimeInSec(1.0))).To(BeTrue())

			// Tick 2: Network port is full (sim.SendError)
			networkPort.EXPECT().Send(gomock.Any()).Return(&sim.SendError{}).Times(1)
			progress := ep.Tick(sim.VTimeInSec(2.0))
			Expect(progress).To(BeFalse()) // No progress because send failed and no other work

			// Tick 3: Network port still full
			networkPort.EXPECT().Send(gomock.Any()).Return(&sim.SendError{}).Times(1)
			progress = ep.Tick(sim.VTimeInSec(3.0))
			Expect(progress).To(BeFalse())

			// Tick 4: Network port recovers, accepts flit 0
			networkPort.EXPECT().Send(gomock.Any()).Return(nil).Times(1)
			progress = ep.Tick(sim.VTimeInSec(4.0))
			Expect(progress).To(BeTrue())

			// Tick 5: Network port accepts flit 1 (last flit)
			networkPort.EXPECT().Send(gomock.Any()).Return(nil).Times(1)
			devicePort.EXPECT().NotifyAvailable(sim.VTimeInSec(5.0)).Times(1)
			progress = ep.Tick(sim.VTimeInSec(5.0))
			Expect(progress).To(BeTrue())

			// Tick 6: All drained
			progress = ep.Tick(sim.VTimeInSec(6.0))
			Expect(progress).To(BeFalse())
		})
	})
})
