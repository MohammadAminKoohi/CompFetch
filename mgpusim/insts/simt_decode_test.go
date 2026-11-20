package insts

import (
	"encoding/hex"
	"testing"
)

func TestSIMTOperandWidths(t *testing.T) {
	for _, tc := range []struct {
		machine    string
		format     FormatType
		opcode     Opcode
		src0, src1 int
	}{
		{"040d81be", SOP1, 13, 2, 0},
		{"028012bf", SOPC, 18, 2, 2},
		{"8010da7d", VOPC, 237, 2, 2},
	} {
		b, _ := hex.DecodeString(tc.machine)
		i, err := NewDisassembler().Decode(b)
		if err != nil {
			t.Fatal(err)
		}
		if i.FormatType != tc.format || i.Opcode != tc.opcode || i.Src0.RegCount != tc.src0 {
			t.Fatalf("bad decode %x: %+v", b, i)
		}
		if tc.src1 != 0 && i.Src1.RegCount != tc.src1 {
			t.Fatal("lost high source half")
		}
	}
	b, _ := hex.DecodeString("08008cd204000100")
	i, err := NewDisassembler().Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if i.Opcode != 652 || i.Src2 != nil {
		t.Fatal("MBCNT has only mask and accumulator operands")
	}
	for _, code := range []string{"1f047ad807000009", "00007ed800030000"} {
		b, _ := hex.DecodeString(code)
		i, err := NewDisassembler().Decode(b)
		if err != nil {
			t.Fatal(err)
		}
		if i.Dst == nil || i.Dst.RegCount != 1 {
			t.Fatal("shuffle destination missing")
		}
		if i.Opcode == 63 && (i.Data == nil || i.Data.RegCount != 1) {
			t.Fatal("bpermute payload missing")
		}
	}
}

func TestGDeflateBorrowOperand(t *testing.T) {
	// Actual gfx803 instruction emitted while constructing Huffman ranks:
	// v_subb_u32_e64 v4, s[4:5], v4, v5, s[4:5]. The borrow-in aliases
	// borrow-out and must read BOTH scalar registers, including lanes 32..63.
	b, _ := hex.DecodeString("04041dd1040b1200")
	i, err := NewDisassembler().Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	if i.Opcode != 285 || i.FormatType != VOP3b || i.Src2 == nil {
		t.Fatalf("lost V_SUBB borrow-in: %+v", i)
	}
	if i.Src2.Register != SReg(4) || i.Src2.RegCount != 2 || i.SDst.Register != SReg(4) || i.SDst.RegCount != 2 {
		t.Fatalf("borrow mask width/alias: src=%+v dst=%+v", i.Src2, i.SDst)
	}
}
