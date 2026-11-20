package mem_test

import (
	"fmt"
	"math"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
)

var _ = Describe("Memory Protocol Adversarial Stress Tests", func() {
	var (
		port1 *sim.LimitNumMsgPort
		port2 *sim.LimitNumMsgPort
	)

	BeforeEach(func() {
		port1 = sim.NewLimitNumMsgPort(nil, 4, "Port1")
		port2 = sim.NewLimitNumMsgPort(nil, 4, "Port2")
	})

	AfterEach(func() {
		// Restore defaults to avoid polluting subsequent tests
		mem.SetAccessReqByteOverhead(mem.DefaultAccessReqByteOverhead)
		mem.SetAccessRspByteOverhead(mem.DefaultAccessRspByteOverhead)
		mem.SetControlMsgByteOverhead(mem.DefaultControlMsgByteOverhead)
	})

	Context("PCIe Spec Physical Realism Audit", func() {
		It("should strictly adhere to PCIe 3.0/4.0/5.0 TLP framing rules", func() {
			// PCIe 64-bit Memory Read/Write:
			// 4DW Header (16B) + 1DW LCRC (4B) = 20B minimum overhead.
			Expect(mem.DefaultAccessReqByteOverhead).To(Equal(20))
			Expect(mem.AccessReqByteOverhead()).To(Equal(20))

			// PCIe Completion (Cpl, CplD):
			// 3DW Header (12B) + 1DW LCRC (4B) = 16B minimum overhead.
			Expect(mem.DefaultAccessRspByteOverhead).To(Equal(16))
			Expect(mem.AccessRspByteOverhead()).To(Equal(16))

			// PCIe Message/Control:
			// 3-4DW Header (12-16B) + 1DW LCRC (4B) = 16B minimum overhead.
			Expect(mem.DefaultControlMsgByteOverhead).To(Equal(16))
			Expect(mem.ControlMsgByteOverhead()).To(Equal(16))
		})
	})

	Context("Comprehensive Payload Size Sweep Across All Protocol Messages", func() {
		// Test varying payload sizes: boundary cases (0, 1, 2, 3), power-of-2 (4, 8, 16, 32, 64, 128, 256, 512, 1024, 4096),
		// and large transfers (64KB).
		payloadSizes := []int{0, 1, 2, 3, 4, 8, 16, 32, 64, 128, 256, 512, 1024, 4096, 65536}

		for _, size := range payloadSizes {
			payloadLen := size

			It(fmt.Sprintf("should accurately calculate wire traffic for payload %d bytes", payloadLen), func() {
				data := make([]byte, payloadLen)

				// 1. ReadReq (header only, no write data payload)
				read := mem.ReadReqBuilder{}.
					WithSrc(port1).
					WithDst(port2).
					WithAddress(0x1000).
					WithByteSize(uint64(payloadLen)).
					Build()
				Expect(read.TrafficBytes).To(Equal(20))

				// 2. WriteReq (header + data payload)
				write := mem.WriteReqBuilder{}.
					WithSrc(port1).
					WithDst(port2).
					WithAddress(0x2000).
					WithData(data).
					Build()
				Expect(write.TrafficBytes).To(Equal(payloadLen + 20))

				// 3. DataReadyRsp (completion header + data payload)
				dataRsp := mem.DataReadyRspBuilder{}.
					WithSrc(port2).
					WithDst(port1).
					WithRspTo("req-1").
					WithData(data).
					Build()
				Expect(dataRsp.TrafficBytes).To(Equal(payloadLen + 16))

				// 4. WriteDoneRsp (completion header only)
				doneRsp := mem.WriteDoneRspBuilder{}.
					WithSrc(port2).
					WithDst(port1).
					WithRspTo("req-1").
					Build()
				Expect(doneRsp.TrafficBytes).To(Equal(16))

				// 5. ControlMsg (control header only)
				ctrl := mem.ControlMsgBuilder{}.
					WithSrc(port1).
					WithDst(port2).
					ToRestart().
					Build()
				Expect(ctrl.TrafficBytes).To(Equal(16))

				// 6. Invalidate Req/Rsp (control header only)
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
		}
	})

	Context("Dynamic Overhead API Parameter Sweeps & Architectural Exploration", func() {
		It("should support custom physical-layer framing overheads", func() {
			// Sweep through hypothetical interconnect configurations:
			// Config A: PCIe with 4B Physical Layer Framing (STP + END tokens) -> Req 24B, Rsp 20B, Ctrl 20B
			// Config B: Infinity Fabric / NVLink-like packet framing -> Req 32B, Rsp 24B, Ctrl 24B
			// Config C: Zero-overhead idealized fabric -> Req 0B, Rsp 0B, Ctrl 0B
			configs := []struct {
				name                 string
				req, rsp, ctrl       int
				expectedReqTraffic   int
				expectedWrite64      int
				expectedDataRsp64    int
				expectedDoneRsp      int
				expectedCtrlTraffic  int
			}{
				{
					name: "PCIe Full Physical Framing",
					req:  24, rsp: 20, ctrl: 20,
					expectedReqTraffic: 24, expectedWrite64: 64 + 24,
					expectedDataRsp64: 64 + 20, expectedDoneRsp: 20, expectedCtrlTraffic: 20,
				},
				{
					name: "High-Overhead Coherent Fabric",
					req:  32, rsp: 24, ctrl: 24,
					expectedReqTraffic: 32, expectedWrite64: 64 + 32,
					expectedDataRsp64: 64 + 24, expectedDoneRsp: 24, expectedCtrlTraffic: 24,
				},
				{
					name: "Zero Overhead Idealized Fabric",
					req:  0, rsp: 0, ctrl: 0,
					expectedReqTraffic: 0, expectedWrite64: 64,
					expectedDataRsp64: 64, expectedDoneRsp: 0, expectedCtrlTraffic: 0,
				},
			}

			for _, cfg := range configs {
				mem.SetAccessReqByteOverhead(cfg.req)
				mem.SetAccessRspByteOverhead(cfg.rsp)
				mem.SetControlMsgByteOverhead(cfg.ctrl)

				Expect(mem.AccessReqByteOverhead()).To(Equal(cfg.req))
				Expect(mem.AccessRspByteOverhead()).To(Equal(cfg.rsp))
				Expect(mem.ControlMsgByteOverhead()).To(Equal(cfg.ctrl))

				read := mem.ReadReqBuilder{}.Build()
				Expect(read.TrafficBytes).To(Equal(cfg.expectedReqTraffic))

				write64 := mem.WriteReqBuilder{}.WithData(make([]byte, 64)).Build()
				Expect(write64.TrafficBytes).To(Equal(cfg.expectedWrite64))

				dataRsp64 := mem.DataReadyRspBuilder{}.WithData(make([]byte, 64)).Build()
				Expect(dataRsp64.TrafficBytes).To(Equal(cfg.expectedDataRsp64))

				doneRsp := mem.WriteDoneRspBuilder{}.Build()
				Expect(doneRsp.TrafficBytes).To(Equal(cfg.expectedDoneRsp))

				ctrl := mem.ControlMsgBuilder{}.Build()
				Expect(ctrl.TrafficBytes).To(Equal(cfg.expectedCtrlTraffic))

				invReq := mem.GL0InvalidateReqBuilder{}.Build()
				Expect(invReq.TrafficBytes).To(Equal(cfg.expectedCtrlTraffic))
			}
		})
	})

	Context("Adversarial Extreme & Boundary Conditions", func() {
		It("should handle extreme integer overheads without panics or memory corruption", func() {
			hugeOverhead := 1000000
			mem.SetAccessReqByteOverhead(hugeOverhead)
			mem.SetAccessRspByteOverhead(hugeOverhead)
			mem.SetControlMsgByteOverhead(hugeOverhead)

			read := mem.ReadReqBuilder{}.Build()
			Expect(read.TrafficBytes).To(Equal(hugeOverhead))

			write := mem.WriteReqBuilder{}.WithData(make([]byte, 1024)).Build()
			Expect(write.TrafficBytes).To(Equal(1024 + hugeOverhead))

			rsp := mem.DataReadyRspBuilder{}.WithData(make([]byte, 1024)).Build()
			Expect(rsp.TrafficBytes).To(Equal(1024 + hugeOverhead))

			ctrl := mem.ControlMsgBuilder{}.Build()
			Expect(ctrl.TrafficBytes).To(Equal(hugeOverhead))
		})

		It("should evaluate flit packetization oracle for standard PCIe memory messages", func() {
			// Flit size = 32B (standard Akita PCIe flit size)
			flitByteSize := 32
			encodingOverhead := 0.0

			calcFlits := func(trafficBytes int) int {
				numFlit := 1
				if trafficBytes > 0 {
					traffic := trafficBytes + int(math.Ceil(float64(trafficBytes)*encodingOverhead))
					numFlit = (traffic-1)/flitByteSize + 1
				}
				return numFlit
			}

			// ReadReq: 20 bytes -> (20 - 1)/32 + 1 = 1 flit
			read := mem.ReadReqBuilder{}.Build()
			Expect(calcFlits(read.TrafficBytes)).To(Equal(1))

			// WriteReq 64B cacheline: 64 + 20 = 84 bytes -> (84 - 1)/32 + 1 = 3 flits
			write64 := mem.WriteReqBuilder{}.WithData(make([]byte, 64)).Build()
			Expect(calcFlits(write64.TrafficBytes)).To(Equal(3))

			// DataReadyRsp 64B cacheline: 64 + 16 = 80 bytes -> (80 - 1)/32 + 1 = 3 flits
			dataRsp64 := mem.DataReadyRspBuilder{}.WithData(make([]byte, 64)).Build()
			Expect(calcFlits(dataRsp64.TrafficBytes)).To(Equal(3))

			// WriteDoneRsp: 16 bytes -> 1 flit
			doneRsp := mem.WriteDoneRspBuilder{}.Build()
			Expect(calcFlits(doneRsp.TrafficBytes)).To(Equal(1))

			// GL0InvalidateReq: 16 bytes -> 1 flit
			invReq := mem.GL0InvalidateReqBuilder{}.Build()
			Expect(calcFlits(invReq.TrafficBytes)).To(Equal(1))

			// With 8b/10b encoding overhead (25%):
			// WriteReq 84B * 1.25 = 105B -> (105 - 1)/32 + 1 = 4 flits
			encodingOverhead = 0.25
			Expect(calcFlits(write64.TrafficBytes)).To(Equal(4))

			// DataReadyRsp 80B * 1.25 = 100B -> (100 - 1)/32 + 1 = 4 flits
			Expect(calcFlits(dataRsp64.TrafficBytes)).To(Equal(4))
		})
	})
})
