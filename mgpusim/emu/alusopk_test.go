package emu

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/sarchlab/mgpusim/v3/insts"
)

var _ = Describe("ALU", func() {

	var (
		alu   *ALUImpl
		state *mockInstState
	)

	BeforeEach(func() {
		alu = NewALU(nil)

		state = new(mockInstState)
		state.scratchpad = make([]byte, 4096)
	})

	It("should sign-extend addk immediates and detect signed overflow", func() {
		state.inst = insts.NewInst()
		state.inst.FormatType = insts.SOPK
		state.inst.Opcode = 14
		sp := state.Scratchpad().AsSOPK()
		sp.DST = 0x7fffffff
		sp.IMM = 1
		alu.Run(state)
		Expect(sp.DST).To(Equal(uint64(0x80000000)))
		Expect(sp.SCC).To(Equal(uint8(1)))
		sp.DST = 10
		sp.IMM = 0xfffe
		alu.Run(state)
		Expect(sp.DST).To(Equal(uint64(8)))
		Expect(sp.SCC).To(Equal(uint8(0)))
	})

	It("should run s_movk_i32", func() {
		state.inst = insts.NewInst()
		state.inst.FormatType = insts.SOPK
		state.inst.Opcode = 0

		sp := state.Scratchpad().AsSOPK()
		sp.IMM = uint64(int16ToBits(-12))

		alu.Run(state)

		Expect(asInt16(uint16(sp.DST))).To(Equal(int16(-12)))
	})

	It("should compare a signed immediate with the full 32-bit register", func() {
		state.inst = insts.NewInst()
		state.inst.FormatType = insts.SOPK
		state.inst.Opcode = 2
		sp := state.Scratchpad().AsSOPK()
		sp.IMM, sp.DST = 0xffff, 0xffffffff
		alu.Run(state)
		Expect(sp.SCC).To(Equal(uint8(1)))
		sp.DST = 0xffff
		alu.Run(state)
		Expect(sp.SCC).To(Equal(uint8(0)))
		state.inst.Opcode = 12
		sp.DST = 0xfffe
		alu.Run(state)
		Expect(sp.SCC).To(Equal(uint8(1)))
		sp.DST = 0x10000
		alu.Run(state)
		Expect(sp.SCC).To(Equal(uint8(0)))
	})

	It("should compare unsigned registers with zero-extended unsigned immediates", func() {
		state.inst = insts.NewInst()
		state.inst.FormatType = insts.SOPK
		state.inst.Opcode = 10
		sp := state.Scratchpad().AsSOPK()
		sp.IMM, sp.DST = 0xffff, 0x10000
		alu.Run(state)
		Expect(sp.SCC).To(Equal(uint8(1)))
		sp.DST = 0xffff
		alu.Run(state)
		Expect(sp.SCC).To(Equal(uint8(0)))
	})

	It("should run s_cmpk_lg_i32", func() {
		state.inst = insts.NewInst()
		state.inst.FormatType = insts.SOPK
		state.inst.Opcode = 3

		sp := state.Scratchpad().AsSOPK()
		sp.IMM = uint64(int16ToBits(100))
		sp.DST = 200

		alu.Run(state)

		Expect(sp.SCC).To(Equal(uint8(1)))
	})

	It("should run s_mulk_i32", func() {
		state.inst = insts.NewInst()
		state.inst.FormatType = insts.SOPK
		state.inst.Opcode = 15

		sp := state.Scratchpad().AsSOPK()
		sp.IMM = uint64(int16ToBits(100))
		sp.DST = 200

		alu.Run(state)

		Expect(sp.DST).To(Equal(uint64(20000)))
	})

	It("should run s_mulk_i32", func() {
		state.inst = insts.NewInst()
		state.inst.FormatType = insts.SOPK
		state.inst.Opcode = 15

		sp := state.Scratchpad().AsSOPK()
		sp.IMM = uint64(int16ToBits(-100))
		sp.DST = 200

		alu.Run(state)

		Expect(asInt64(sp.DST)).To(Equal(int64(-20000)))
	})

})
