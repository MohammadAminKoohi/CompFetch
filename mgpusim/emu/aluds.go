package emu

import (
	"encoding/binary"
	"log"
)

func (u *ALUImpl) runDS(state InstEmuState) {
	inst := state.Inst()
	switch inst.Opcode {
	case 31, 60:
		sp := state.Scratchpad().AsDS()
		for lane := uint(0); lane < 64; lane++ {
			if laneMasked(sp.EXEC, lane) {
				addr := sp.ADDR[lane] + inst.Offset0
				if inst.Opcode == 31 {
					binary.LittleEndian.PutUint16(u.lds[addr:addr+2], uint16(sp.DATA[lane*4]))
				} else {
					sp.DST[lane*4] = uint32(binary.LittleEndian.Uint16(u.lds[addr : addr+2]))
				}
			}
		}
	case 62:
		sp := state.Scratchpad().AsDS()
		var temporary [64]uint32
		// Increasing lane order implements the documented highest-lane winner.
		for lane := uint(0); lane < 64; lane++ {
			if laneMasked(sp.EXEC, lane) {
				index := ((sp.ADDR[lane] + inst.Offset0) >> 2) & 63
				temporary[index] = sp.DATA[lane*4]
			}
		}
		for lane := uint(0); lane < 64; lane++ {
			if laneMasked(sp.EXEC, lane) {
				sp.DST[lane*4] = temporary[lane]
			}
		}
	case 61, 63:
		sp := state.Scratchpad().AsDS()
		var source [64]uint32
		for lane := uint(0); lane < 64; lane++ {
			if laneMasked(sp.EXEC, lane) {
				if inst.Opcode == 61 {
					source[lane] = sp.ADDR[lane]
				} else {
					source[lane] = sp.DATA[lane*4]
				}
			}
		}
		for lane := uint(0); lane < 64; lane++ {
			if !laneMasked(sp.EXEC, lane) {
				continue
			}
			var index uint32
			if inst.Opcode == 63 {
				index = ((sp.ADDR[lane] + inst.Offset0) >> 2) & 63
			} else {
				pattern := inst.Offset0
				if pattern&0x8000 != 0 {
					index = uint32(lane)&^3 | ((pattern >> (2 * (lane & 3))) & 3)
				} else {
					index = uint32(lane)&32 | (((uint32(lane) & (pattern & 31)) | ((pattern >> 5) & 31)) ^ ((pattern >> 10) & 31))
				}
			}
			sp.DST[lane*4] = source[index]
		}
	case 13:
		u.runDSWRITEB32(state)
	case 14:
		u.runDSWRITE2B32(state)
	case 54:
		u.runDSREADB32(state)
	case 55:
		u.runDSREAD2B32(state)
	case 78:
		u.runDSWRITE2B64(state)
	case 118:
		u.runDSREADB64(state)
	case 119:
		u.runDSREAD2B64(state)
	default:
		log.Panicf("Opcode %d for DS format is not implemented", inst.Opcode)
	}
}

func (u *ALUImpl) runDSWRITEB32(state InstEmuState) {
	inst := state.Inst()
	sp := state.Scratchpad()
	layout := sp.AsDS()
	lds := u.LDS()

	i := uint(0)
	for i = 0; i < 64; i++ {
		if !laneMasked(layout.EXEC, i) {
			continue
		}

		addr0 := layout.ADDR[i] + inst.Offset0
		data0offset := uint(8 + 64*4)

		copy(lds[addr0:addr0+4], sp[data0offset+i*16:data0offset+i*16+4])
	}
}

func (u *ALUImpl) runDSWRITE2B32(state InstEmuState) {
	inst := state.Inst()
	sp := state.Scratchpad()
	layout := sp.AsDS()
	lds := u.LDS()

	i := uint(0)
	for i = 0; i < 64; i++ {
		if !laneMasked(layout.EXEC, i) {
			continue
		}

		addr0 := layout.ADDR[i] + inst.Offset0*4
		data0offset := uint(8 + 64*4)
		addr1 := layout.ADDR[i] + inst.Offset1*4
		data1offset := uint(8 + 64*4 + 256*4)

		copy(lds[addr0:addr0+4], sp[data0offset+i*16:data0offset+i*16+4])
		copy(lds[addr1:addr1+4], sp[data1offset+i*16:data1offset+i*16+4])
	}
}

func (u *ALUImpl) runDSREADB32(state InstEmuState) {
	inst := state.Inst()
	sp := state.Scratchpad()
	layout := sp.AsDS()
	lds := u.LDS()

	i := uint(0)
	for i = 0; i < 64; i++ {
		if !laneMasked(layout.EXEC, i) {
			continue
		}

		addr0 := layout.ADDR[i] + inst.Offset0
		// addr0 := layout.ADDR[i]
		dstOffset := uint(8 + 64*4 + 256*4*2)
		copy(sp[dstOffset+i*16:dstOffset+i*16+4], lds[addr0:addr0+4])
	}
}

func (u *ALUImpl) runDSREAD2B32(state InstEmuState) {
	inst := state.Inst()
	sp := state.Scratchpad()
	layout := sp.AsDS()
	lds := u.LDS()

	i := uint(0)
	for i = 0; i < 64; i++ {
		if !laneMasked(layout.EXEC, i) {
			continue
		}

		addr0 := layout.ADDR[i] + inst.Offset0*4
		dstOffset := uint(8 + 64*4 + 256*4*2)
		copy(sp[dstOffset+i*16:dstOffset+i*16+4], lds[addr0:addr0+4])

		addr1 := layout.ADDR[i] + inst.Offset1*4
		copy(sp[dstOffset+i*16+4:dstOffset+i*16+8], lds[addr1:addr1+4])
	}
}

func (u *ALUImpl) runDSWRITE2B64(state InstEmuState) {
	inst := state.Inst()
	sp := state.Scratchpad()
	layout := sp.AsDS()
	lds := u.LDS()

	i := uint(0)
	for i = 0; i < 64; i++ {
		if !laneMasked(layout.EXEC, i) {
			continue
		}

		addr0 := layout.ADDR[i] + inst.Offset0*8
		data0Offset := uint(8 + 64*4)
		copy(lds[addr0:addr0+8], sp[data0Offset+i*16:data0Offset+i*16+8])

		addr1 := layout.ADDR[i] + inst.Offset1*8
		data1Offset := uint(8 + 64*4 + 256*4)
		copy(lds[addr1:addr1+8], sp[data1Offset+i*16:data1Offset+i*16+8])
	}
}

func (u *ALUImpl) runDSREADB64(state InstEmuState) {
	sp := state.Scratchpad()
	layout := sp.AsDS()
	lds := u.LDS()

	i := uint(0)
	for i = 0; i < 64; i++ {
		if !laneMasked(layout.EXEC, i) {
			continue
		}

		addr := layout.ADDR[i]
		dstOffset := uint(8 + 64*4 + 256*4*2)
		copy(sp[dstOffset+i*16:dstOffset+i*16+8], lds[addr:addr+8])
	}
}

func (u *ALUImpl) runDSREAD2B64(state InstEmuState) {
	inst := state.Inst()
	sp := state.Scratchpad()
	layout := sp.AsDS()
	lds := u.LDS()

	i := uint(0)
	for i = 0; i < 64; i++ {
		if !laneMasked(layout.EXEC, i) {
			continue
		}

		addr0 := layout.ADDR[i] + inst.Offset0*8
		dstOffset := uint(8 + 64*4 + 256*4*2)
		copy(sp[dstOffset+i*16:dstOffset+i*16+8], lds[addr0:addr0+8])

		addr1 := layout.ADDR[i] + inst.Offset1*8
		copy(sp[dstOffset+i*16+8:dstOffset+i*16+16], lds[addr1:addr1+8])
	}
}
