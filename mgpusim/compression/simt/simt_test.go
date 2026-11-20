package simt_test

import (
	"github.com/sarchlab/mgpusim/v3/insts"
	"os"
	"testing"

	"github.com/sarchlab/mgpusim/v3/compression"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

func TestSIMTKernelABI(t *testing.T) {
	for id := compression.CodecZeroMask; id <= compression.CodecGDeflate; id++ {
		for _, decode := range []bool{false, true} {
			k, err := compression.SIMTKernel(id, decode)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("codec=%d decode=%t VGPR=%d SGPR=%d LDS=%d private=%d", id, decode, k.WIVgprCount, k.WFSgprCount, k.WGGroupSegmentByteSize, k.WIPrivateSegmentByteSize)
		}
	}
}

func TestSIMTInstructionEncoding(t *testing.T) {
	for id := compression.CodecZeroMask; id <= compression.CodecGDeflate; id++ {
		for _, decode := range []bool{false, true} {
			k, err := compression.SIMTKernel(id, decode)
			if err != nil {
				t.Fatal(err)
			}
			code := k.InstructionData()
			d := insts.NewDisassembler()
			for offset := 0; offset < len(code); {
				i, err := d.Decode(code[offset:])
				if err != nil {
					t.Fatalf("codec %d offset %x: %v", id, offset, err)
				}
				if i.FormatType == insts.FLAT && (!i.GlobalLevelCoherent || !i.SystemLevelCoherent) {
					t.Fatalf("unqualified vector memory access codec %d offset %x", id, offset)
				}
				if i.FormatType == insts.DS && i.Opcode == 61 {
					t.Logf("swizzle instruction=%s encoding=%x addr=%+v data=%+v", i.String(nil), code[offset:offset+i.ByteSize], i.Addr, i.Data)
				}
				offset += i.ByteSize
			}
		}
	}
}

func TestSIMTFunctional(t *testing.T) {
	profiles, err := compression.SyntheticProfiles()
	if err != nil {
		t.Fatal(err)
	}
	p := runner.MakeEmuBuilder().WithNumGPU(1).Build()
	ctx := p.Driver.Init()
	p.Driver.SelectGPU(ctx, 1)
	p.Driver.Run()
	defer p.Driver.Terminate()
	defer p.Engine.Finished()
	for id := compression.CodecZeroMask; id <= compression.CodecGDeflate; id++ {
		c, _ := compression.NewCodec(id)
		for _, profile := range profiles {
			t.Run(c.Name()+"/"+profile.Name, func(t *testing.T) {
				if filter := os.Getenv("SIMT_CODEC"); filter != "" && filter != c.Name() {
					t.Skip("selected codec only")
				}
				r, err := compression.SIMTRoundTrip(p.Driver, ctx, p.Engine, id, profile.Page, 256)
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("sample=%v sizes=[%d %d %d %d]", r.SampleCounts, len(r.Encoded[0]), len(r.Encoded[1]), len(r.Encoded[2]), len(r.Encoded[3]))
			})
		}
	}
}
