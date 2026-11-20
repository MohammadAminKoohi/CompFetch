package mem_test

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
)

var _ = Describe("Memory Protocol PCIe Overhead", func() {
	var (
		port1 *sim.LimitNumMsgPort
		port2 *sim.LimitNumMsgPort
	)

	BeforeEach(func() {
		port1 = sim.NewLimitNumMsgPort(nil, 4, "Port1")
		port2 = sim.NewLimitNumMsgPort(nil, 4, "Port2")
	})

	Context("Default PCIe Gen3/Gen4 Overhead Standards", func() {
		It("should assign spec-accurate overhead to ReadReq (min 20B)", func() {
			read := mem.ReadReqBuilder{}.
				WithSrc(port1).
				WithDst(port2).
				WithAddress(0x1000).
				WithByteSize(64).
				Build()

			Expect(read.TrafficBytes).To(Equal(20))
			Expect(read.TrafficBytes).To(BeNumerically(">=", 20))
		})

		It("should assign spec-accurate overhead plus payload to WriteReq", func() {
			data := make([]byte, 64)
			write := mem.WriteReqBuilder{}.
				WithSrc(port1).
				WithDst(port2).
				WithAddress(0x2000).
				WithData(data).
				Build()

			Expect(write.TrafficBytes).To(Equal(64 + 20))

			writeNil := mem.WriteReqBuilder{}.
				WithSrc(port1).
				WithDst(port2).
				WithAddress(0x2000).
				Build()
			Expect(writeNil.TrafficBytes).To(Equal(20))
		})

		It("should assign spec-accurate overhead plus payload to DataReadyRsp (min 16B)", func() {
			data := make([]byte, 64)
			rsp := mem.DataReadyRspBuilder{}.
				WithSrc(port2).
				WithDst(port1).
				WithRspTo("req-id").
				WithData(data).
				Build()

			Expect(rsp.TrafficBytes).To(Equal(64 + 16))
			Expect(rsp.TrafficBytes).To(BeNumerically(">=", 64 + 16))

			rspNil := mem.DataReadyRspBuilder{}.
				WithSrc(port2).
				WithDst(port1).
				WithRspTo("req-id").
				Build()
			Expect(rspNil.TrafficBytes).To(Equal(16))
		})

		It("should assign spec-accurate overhead to WriteDoneRsp (min 16B)", func() {
			rsp := mem.WriteDoneRspBuilder{}.
				WithSrc(port2).
				WithDst(port1).
				WithRspTo("req-id").
				Build()

			Expect(rsp.TrafficBytes).To(Equal(16))
			Expect(rsp.TrafficBytes).To(BeNumerically(">=", 16))
		})

		It("should assign spec-accurate overhead to ControlMsg (min 16B)", func() {
			ctrl := mem.ControlMsgBuilder{}.
				WithSrc(port1).
				WithDst(port2).
				ToRestart().
				Build()

			Expect(ctrl.TrafficBytes).To(Equal(16))
			Expect(ctrl.TrafficBytes).To(BeNumerically(">=", 16))
		})

		It("should populate TrafficBytes on GL0InvalidateReq and GL0InvalidateRsp", func() {
			invReq := mem.GL0InvalidateReqBuilder{}.
				WithSrc(port1).
				WithDst(port2).
				Build()
			Expect(invReq.TrafficBytes).To(Equal(16))

			invRsp := mem.GL0InvalidateRspBuilder{}.
				WithSrc(port2).
				WithDst(port1).
				WithRspTo(invReq.ID).
				Build()
			Expect(invRsp.TrafficBytes).To(Equal(16))
		})
	})

	Context("Dynamic Overhead Configuration", func() {
		AfterEach(func() {
			mem.SetAccessReqByteOverhead(mem.DefaultAccessReqByteOverhead)
			mem.SetAccessRspByteOverhead(mem.DefaultAccessRspByteOverhead)
			mem.SetControlMsgByteOverhead(mem.DefaultControlMsgByteOverhead)
		})

		It("should allow sweeping full-wire 24B/20B framing models", func() {
			mem.SetAccessReqByteOverhead(24)
			mem.SetAccessRspByteOverhead(20)
			mem.SetControlMsgByteOverhead(20)

			read := mem.ReadReqBuilder{}.Build()
			Expect(read.TrafficBytes).To(Equal(24))

			rsp := mem.WriteDoneRspBuilder{}.Build()
			Expect(rsp.TrafficBytes).To(Equal(20))

			ctrl := mem.ControlMsgBuilder{}.Build()
			Expect(ctrl.TrafficBytes).To(Equal(20))
		})
	})
})
