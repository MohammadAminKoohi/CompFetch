package switching

import (
	gomock "github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/sarchlab/akita/v3/noc/messaging"
	"github.com/sarchlab/akita/v3/sim"
)

var _ = Describe("End Point", func() {
	var (
		mockCtrl          *gomock.Controller
		engine            *MockEngine
		devicePort        *MockPort
		networkPort       *MockPort
		defaultSwitchPort *MockPort
		endPoint          *EndPoint
	)

	BeforeEach(func() {
		mockCtrl = gomock.NewController(GinkgoT())
		engine = NewMockEngine(mockCtrl)
		devicePort = NewMockPort(mockCtrl)
		networkPort = NewMockPort(mockCtrl)
		defaultSwitchPort = NewMockPort(mockCtrl)

		devicePort.EXPECT().SetConnection(gomock.Any())

		endPoint = MakeEndPointBuilder().
			WithEngine(engine).
			WithFreq(1).
			WithFlitByteSize(32).
			WithDevicePorts([]sim.Port{devicePort}).
			Build("EndPoint")
		endPoint.NetworkPort = networkPort
		endPoint.DefaultSwitchDst = defaultSwitchPort
	})

	AfterEach(func() {
		mockCtrl.Finish()
	})

	It("should send flits", func() {
		msg := &sampleMsg{}
		msg.TrafficBytes = 33

		networkPort.EXPECT().Peek().Return(nil).AnyTimes()

		engine.EXPECT().Schedule(gomock.Any())
		endPoint.Send(msg)
		devicePort.EXPECT().NotifyAvailable(gomock.Any()).AnyTimes()

		madeProgress := endPoint.Tick(10)
		Expect(madeProgress).To(BeTrue())

		networkPort.EXPECT().Send(gomock.Any()).Do(func(flit *messaging.Flit) {
			Expect(flit.SendTime).To(Equal(sim.VTimeInSec(11)))
			Expect(flit.Src).To(Equal(networkPort))
			Expect(flit.Dst).To(Equal(defaultSwitchPort))
			Expect(flit.SeqID).To(Equal(0))
			Expect(flit.NumFlitInMsg).To(Equal(2))
			Expect(flit.Msg).To(BeIdenticalTo(msg))
		})

		madeProgress = endPoint.Tick(11)
		Expect(madeProgress).To(BeTrue())

		networkPort.EXPECT().Send(gomock.Any()).Do(func(flit *messaging.Flit) {
			Expect(flit.SendTime).To(Equal(sim.VTimeInSec(12)))
			Expect(flit.Src).To(Equal(networkPort))
			Expect(flit.Dst).To(Equal(defaultSwitchPort))
			Expect(flit.SeqID).To(Equal(1))
			Expect(flit.NumFlitInMsg).To(Equal(2))
			Expect(flit.Msg).To(BeIdenticalTo(msg))
		})

		madeProgress = endPoint.Tick(12)

		Expect(madeProgress).To(BeTrue())

		madeProgress = endPoint.Tick(13)

		Expect(madeProgress).To(BeFalse())
	})

	It("should not stall when queuing multiple messages (len(msgOutBuf) > numOutputChannels)", func() {
		endPoint.msgOutBufSize = 4

		msg1 := &sampleMsg{}
		msg1.ID = "msg1"
		msg1.TrafficBytes = 32 // 1 flit

		msg2 := &sampleMsg{}
		msg2.ID = "msg2"
		msg2.TrafficBytes = 32 // 1 flit

		networkPort.EXPECT().Peek().Return(nil).AnyTimes()
		engine.EXPECT().Schedule(gomock.Any()).AnyTimes()

		err := endPoint.Send(msg1)
		Expect(err).To(BeNil())
		err = endPoint.Send(msg2)
		Expect(err).To(BeNil())
		Expect(endPoint.msgOutBuf).To(HaveLen(2))

		madeProgress := endPoint.Tick(10)
		Expect(madeProgress).To(BeTrue())
		Expect(endPoint.msgOutBuf).To(BeEmpty())
		Expect(endPoint.flitsToSend).To(HaveLen(2))

		networkPort.EXPECT().Send(gomock.Any()).Do(func(flit *messaging.Flit) {
			Expect(flit.SendTime).To(Equal(sim.VTimeInSec(11)))
			Expect(flit.Src).To(Equal(networkPort))
			Expect(flit.Dst).To(Equal(defaultSwitchPort))
			Expect(flit.SeqID).To(Equal(0))
			Expect(flit.NumFlitInMsg).To(Equal(1))
			Expect(flit.Msg).To(BeIdenticalTo(msg1))
		})
		madeProgress = endPoint.Tick(11)
		Expect(madeProgress).To(BeTrue())
		Expect(endPoint.flitsToSend).To(HaveLen(1))

		networkPort.EXPECT().Send(gomock.Any()).Do(func(flit *messaging.Flit) {
			Expect(flit.SendTime).To(Equal(sim.VTimeInSec(12)))
			Expect(flit.Src).To(Equal(networkPort))
			Expect(flit.Dst).To(Equal(defaultSwitchPort))
			Expect(flit.SeqID).To(Equal(0))
			Expect(flit.NumFlitInMsg).To(Equal(1))
			Expect(flit.Msg).To(BeIdenticalTo(msg2))
		})
		devicePort.EXPECT().NotifyAvailable(sim.VTimeInSec(12))

		madeProgress = endPoint.Tick(12)
		Expect(madeProgress).To(BeTrue())
		Expect(endPoint.flitsToSend).To(BeEmpty())

		madeProgress = endPoint.Tick(13)
		Expect(madeProgress).To(BeFalse())
	})

	It("should handle burst of multi-flit messages with numOutputChannels = 2", func() {
		endPoint.msgOutBufSize = 8
		endPoint.numOutputChannels = 2

		msg1 := &sampleMsg{}
		msg1.ID = "msg1"
		msg1.TrafficBytes = 64 // 2 flits (SeqID 0, 1)

		msg2 := &sampleMsg{}
		msg2.ID = "msg2"
		msg2.TrafficBytes = 32 // 1 flit (SeqID 0)

		msg3 := &sampleMsg{}
		msg3.ID = "msg3"
		msg3.TrafficBytes = 64 // 2 flits (SeqID 0, 1)

		networkPort.EXPECT().Peek().Return(nil).AnyTimes()
		engine.EXPECT().Schedule(gomock.Any()).AnyTimes()

		Expect(endPoint.Send(msg1)).To(BeNil())
		Expect(endPoint.Send(msg2)).To(BeNil())
		Expect(endPoint.Send(msg3)).To(BeNil())
		Expect(endPoint.msgOutBuf).To(HaveLen(3))

		madeProgress := endPoint.Tick(10)
		Expect(madeProgress).To(BeTrue())
		Expect(endPoint.msgOutBuf).To(BeEmpty())
		Expect(endPoint.flitsToSend).To(HaveLen(5))

		networkPort.EXPECT().Send(gomock.Any()).Times(2)
		madeProgress = endPoint.Tick(11)
		Expect(madeProgress).To(BeTrue())
		Expect(endPoint.flitsToSend).To(HaveLen(3))

		networkPort.EXPECT().Send(gomock.Any()).Times(2)
		madeProgress = endPoint.Tick(12)
		Expect(madeProgress).To(BeTrue())
		Expect(endPoint.flitsToSend).To(HaveLen(1))

		networkPort.EXPECT().Send(gomock.Any()).Times(1)
		devicePort.EXPECT().NotifyAvailable(sim.VTimeInSec(13))
		madeProgress = endPoint.Tick(13)
		Expect(madeProgress).To(BeTrue())
		Expect(endPoint.flitsToSend).To(BeEmpty())

		madeProgress = endPoint.Tick(14)
		Expect(madeProgress).To(BeFalse())
	})

	It("should receive message", func() {
		msg := &sampleMsg{}
		msg.Dst = devicePort

		flit0 := messaging.FlitBuilder{}.
			WithSeqID(0).
			WithNumFlitInMsg(2).
			WithMsg(msg).
			Build()
		flit1 := messaging.FlitBuilder{}.
			WithSeqID(0).
			WithNumFlitInMsg(2).
			WithMsg(msg).
			Build()

		networkPort.EXPECT().Peek().Return(flit0)
		networkPort.EXPECT().Peek().Return(flit1)
		networkPort.EXPECT().Peek().Return(nil).Times(3)
		networkPort.EXPECT().Retrieve(gomock.Any()).Times(2)
		devicePort.EXPECT().Recv(msg)

		madeProgress := endPoint.Tick(10)
		Expect(madeProgress).To(BeTrue())

		madeProgress = endPoint.Tick(11)
		Expect(madeProgress).To(BeTrue())

		madeProgress = endPoint.Tick(12)
		Expect(madeProgress).To(BeTrue())

		madeProgress = endPoint.Tick(13)
		Expect(madeProgress).To(BeTrue())

		madeProgress = endPoint.Tick(14)
		Expect(madeProgress).To(BeFalse())
	})
})
