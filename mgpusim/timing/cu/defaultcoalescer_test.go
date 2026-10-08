package cu

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/sarchlab/mgpusim/v3/insts"
	"github.com/sarchlab/mgpusim/v3/timing/wavefront"
)

var _ = Describe("Default Coalescer", func() {
	var (
		wf *wavefront.Wavefront
		c  defaultCoalescer
	)

	BeforeEach(func() {
		wf = wavefront.NewWavefront(nil)
		c = defaultCoalescer{
			log2CacheLineSize: 6,
		}
	})

	It("should write one byte at a cache-line boundary without dirtying neighbors", func() {
		inst := insts.NewInst()
		inst.FormatType = insts.FLAT
		inst.Opcode = 24
		wf.SetDynamicInst(wavefront.NewInst(inst))
		sp := wf.Scratchpad().AsFlat()
		sp.EXEC = 3
		sp.ADDR[0], sp.DATA[0] = 63, 0xaabbccdd
		sp.ADDR[1], sp.DATA[4] = 64, 0x11223344
		reqs := c.generateWriteReqs(wf)
		Expect(reqs).To(HaveLen(2))
		Expect(reqs[0].Data[63]).To(Equal(byte(0xdd)))
		Expect(reqs[1].Data[0]).To(Equal(byte(0x44)))
		for i := 0; i < 64; i++ {
			Expect(reqs[0].DirtyMask[i]).To(Equal(i == 63))
			Expect(reqs[1].DirtyMask[i]).To(Equal(i == 0))
		}
	})

	It("should coalesce to a single cacheline", func() {
		inst := insts.NewInst()
		inst.FormatType = insts.FLAT
		inst.Opcode = 20 // flat_load_dword
		inst.Dst = insts.NewRegOperand(0, 0, 1)
		wf.SetDynamicInst(wavefront.NewInst(inst))

		sp := wf.Scratchpad().AsFlat()
		sp.EXEC = 0xffffffffffffffff
		for i := 0; i < 64; i++ {
			sp.ADDR[i] = 0x1000
		}

		memTransactions := c.generateMemTransactions(wf)

		Expect(memTransactions).To(HaveLen(1))
		Expect(memTransactions[0].laneInfo).To(HaveLen(64))
	})

	It("should coalesce to multiple cachelines", func() {
		inst := insts.NewInst()
		inst.FormatType = insts.FLAT
		inst.Opcode = 20 // flat_load_dword
		inst.Dst = insts.NewVRegOperand(0, 0, 1)
		wf.SetDynamicInst(wavefront.NewInst(inst))

		sp := wf.Scratchpad().AsFlat()
		sp.EXEC = 0xffffffffffffffff
		for i := 0; i < 64; i++ {
			sp.ADDR[i] = uint64(0x1000 + i*4)
		}

		memTransactions := c.generateMemTransactions(wf)

		Expect(memTransactions).To(HaveLen(4))
		Expect(memTransactions[0].laneInfo).To(HaveLen(16))
		Expect(memTransactions[1].laneInfo).To(HaveLen(16))
		Expect(memTransactions[2].laneInfo).To(HaveLen(16))
		Expect(memTransactions[3].laneInfo).To(HaveLen(16))
	})

	It("should not generate cross-cache-line requests", func() {
		inst := insts.NewInst()
		inst.FormatType = insts.FLAT
		inst.Opcode = 21 // flat_load_dwordx2
		inst.Dst = insts.NewVRegOperand(0, 0, 1)
		wf.SetDynamicInst(wavefront.NewInst(inst))

		sp := wf.Scratchpad().AsFlat()
		sp.EXEC = 0xffffffffffffffff
		for i := 0; i < 64; i++ {
			sp.ADDR[i] = uint64(0x1004 + i*4)
		}

		memTransactions := c.generateMemTransactions(wf)

		Expect(memTransactions).To(HaveLen(5))
		Expect(memTransactions[0].laneInfo).To(HaveLen(29))
		Expect(memTransactions[1].laneInfo).To(HaveLen(32))
		Expect(memTransactions[2].laneInfo).To(HaveLen(32))
		Expect(memTransactions[3].laneInfo).To(HaveLen(32))
		Expect(memTransactions[4].laneInfo).To(HaveLen(3))
	})

	It("should coalesce store instructions", func() {
		inst := insts.NewInst()
		inst.FormatType = insts.FLAT
		inst.Opcode = 28 // flat_store_dword
		wf.SetDynamicInst(wavefront.NewInst(inst))

		sp := wf.Scratchpad().AsFlat()
		sp.EXEC = 0xffffffffffffffff
		for i := 0; i < 64; i++ {
			sp.ADDR[i] = uint64(0x1000 + i*4)
			sp.DATA[i*4] = 1
		}

		memTransactions := c.generateMemTransactions(wf)

		Expect(memTransactions).To(HaveLen(4))
	})
})
