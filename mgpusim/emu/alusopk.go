package emu

import (
	"log"
)

func (u *ALUImpl) runSOPK(state InstEmuState) {
	inst := state.Inst()
	switch inst.Opcode {
	case 0:
		u.runSMOVKI32(state)
	case 2: // s_cmpk_eq_i32
		sp := state.Scratchpad().AsSOPK()
		sp.SCC = 0
		if int32(sp.DST) == int32(int16(sp.IMM)) {
			sp.SCC = 1
		}
	case 3:
		u.runSCMPKLGI32(state)
	case 10: // s_cmpk_gt_u32: unsigned 16-bit immediate
		sp := state.Scratchpad().AsSOPK()
		sp.SCC = 0
		if uint32(sp.DST) > uint32(uint16(sp.IMM)) {
			sp.SCC = 1
		}
	case 12: // s_cmpk_lt_u32
		sp := state.Scratchpad().AsSOPK()
		sp.SCC = 0
		if uint32(sp.DST) < uint32(uint16(sp.IMM)) {
			sp.SCC = 1
		}
	case 14: // s_addk_i32, SCC reports signed overflow.
		sp := state.Scratchpad().AsSOPK()
		a, b := int64(int32(sp.DST)), int64(int16(sp.IMM))
		sum := a + b
		sp.DST = uint64(uint32(sum))
		sp.SCC = 0
		if sum > 2147483647 || sum < -2147483648 {
			sp.SCC = 1
		}
	case 15:
		u.runSMULKI32(state)
	default:
		log.Panicf("Opcode %d for SOPK format is not implemented", inst.Opcode)
	}
}

func (u *ALUImpl) runSMOVKI32(state InstEmuState) {
	sp := state.Scratchpad().AsSOPK()
	imm := asInt16(uint16(sp.IMM & 0xffff))
	sp.DST = uint64(imm)
}

func (u *ALUImpl) runSCMPKLGI32(state InstEmuState) {
	sp := state.Scratchpad().AsSOPK()
	imm := asInt16(uint16(sp.IMM & 0xffff))
	if asInt16(uint16(sp.DST)) != imm {
		sp.SCC = 1
	} else {
		sp.SCC = 0
	}
}

func (u *ALUImpl) runSMULKI32(state InstEmuState) {
	sp := state.Scratchpad().AsSOPK()
	imm := asInt16(uint16(sp.IMM & 0xffff))
	dst := asInt32(uint32(sp.DST))

	sp.DST = int64ToBits(int64(int32(imm) * dst))
}
