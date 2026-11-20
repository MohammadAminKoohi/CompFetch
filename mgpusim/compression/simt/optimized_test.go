package simt_test

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/bits"
	"testing"

	"github.com/sarchlab/mgpusim/v3/compression"
	"github.com/sarchlab/mgpusim/v3/insts"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

func TestOptimizedSIMT(t *testing.T) {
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
	for id := compression.CodecBypass; id <= compression.CodecGDeflate; id++ {
		for _, profile := range profiles {
			t.Run(fmt.Sprintf("codec%d/%s", id, profile.Name), func(t *testing.T) {
				for _, decode := range []bool{false, true} {
					k, err := compression.SIMTKernelVariant(id, decode, compression.SIMTOptimized)
					if err != nil {
						t.Fatal(err)
					}
					t.Logf("%s VGPR=%d SGPR=%d LDS=%d private=%d", k.Symbol.Name, k.WIVgprCount, k.WFSgprCount, k.WGGroupSegmentByteSize, k.WIPrivateSegmentByteSize)
					code := k.InstructionData()
					d := insts.NewDisassembler()
					for off := 0; off < len(code); {
						i, e := d.Decode(code[off:])
						if e != nil {
							t.Fatal(e)
						}
						if i.FormatType == insts.FLAT && (!i.GlobalLevelCoherent || !i.SystemLevelCoherent) {
							t.Fatalf("%s unqualified memory instruction at %x", k.Symbol.Name, off)
						}
						off += i.ByteSize
					}
				}
				r, err := compression.SIMTBatchRoundTrip(p.Driver, ctx, p.Engine, [][]byte{profile.Page}, compression.SIMTBatchOptions{CodecID: id, Variant: compression.SIMTOptimized, LocalSize: 256, ValidateBeforeDecode: true})
				if err != nil {
					t.Fatal(err)
				}
				if id == compression.CodecGDeflate && profile.Name == "E_SkewedSymbols" && r.EncodedBytes*10 >= compression.PageSize*7 {
					t.Fatalf("GDeflate dynamic Huffman missed entropy slack: %d bytes", r.EncodedBytes)
				}
				if err == nil {
					frame, h, e := compression.FrameSIMTPage(profile.Page, id, 0x10000, r.Encoded)
					if e != nil {
						t.Fatal(e)
					}
					decoded, _, e := compression.DecompressSIMTPage(frame)
					if e != nil || !bytes.Equal(decoded, profile.Page) {
						t.Fatalf("SMP1 page round trip %v", e)
					}
					if len(frame) > compression.PageSize+compression.HeaderSize {
						t.Fatal("expansion guard")
					}
					for i, b := range r.Encoded {
						if len(b) >= compression.SubChunkSize && h.SubChunkMask&(1<<i) != 0 {
							t.Fatal("expanded sub-chunk marked compressed")
						}
					}
					if _, _, e := compression.DecompressPage(frame); e == nil {
						t.Fatal("CPU decoder accepted GPU stream")
					}
					frame[28] ^= 1
					if _, _, e := compression.DecompressSIMTPage(frame); e == nil {
						t.Fatal("corrupt frame accepted")
					}
				}

			})
		}
	}
}

func TestOptimizedSIMTBoundaries(t *testing.T) {
	p := runner.MakeEmuBuilder().WithNumGPU(1).Build()
	ctx := p.Driver.Init()
	p.Driver.SelectGPU(ctx, 1)
	p.Driver.Run()
	defer p.Driver.Terminate()
	defer p.Engine.Finished()
	for _, pattern := range []string{"all-zero", "all-ones", "narrow8-sparse", "narrow16-sparse"} {
		page := make([]byte, compression.PageSize)
		for i := 0; i < len(page)/4; i++ {
			var x uint32
			lane := i % 64
			switch pattern {
			case "all-ones":
				x = 0xffffffff
			case "narrow8-sparse":
				if lane%17 != 0 {
					x = uint32(10000 + lane - 32)
				}
			case "narrow16-sparse":
				if lane%17 != 0 {
					x = uint32(1000000 + lane*200 - 6400)
				}
			}
			binary.LittleEndian.PutUint32(page[i*4:], x)
		}
		for id := compression.CodecZeroMask; id <= compression.CodecGDeflate; id++ {
			t.Run(fmt.Sprintf("%s/codec%d", pattern, id), func(t *testing.T) {
				_, err := compression.SIMTBatchRoundTrip(p.Driver, ctx, p.Engine, [][]byte{page}, compression.SIMTBatchOptions{CodecID: id, Variant: compression.SIMTOptimized, LocalSize: 64, ValidateBeforeDecode: true})
				if err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestSIMTPrimitiveProbes(t *testing.T) {
	p := runner.MakeEmuBuilder().WithNumGPU(1).Build()
	ctx := p.Driver.Init()
	p.Driver.SelectGPU(ctx, 1)
	p.Driver.Run()
	defer p.Driver.Terminate()
	defer p.Engine.Finished()
	for _, name := range []string{"alu", "ballot", "shuffle", "lds"} {
		t.Run(name, func(t *testing.T) {
			r, err := compression.SIMTBatchRoundTrip(p.Driver, ctx, p.Engine, [][]byte{make([]byte, compression.PageSize)}, compression.SIMTBatchOptions{CodecID: compression.CodecBypass, Variant: compression.SIMTOptimized, LocalSize: 256, Probe: name})
			if err != nil {
				t.Fatal(err)
			}
			for wave, b := range r.Encoded {
				var values [64]uint32
				for lane := range values {
					values[lane] = uint32(lane + 1)
					if name == "lds" {
						values[lane] += uint32(wave * 64)
					}
				}
				for i := uint32(0); i < 256; i++ {
					before := values
					var mask uint64
					for lane, x := range before {
						if (x^i)&1 != 0 {
							mask |= 1 << lane
						}
					}
					for lane := range values {
						switch name {
						case "alu":
							values[lane]++
						case "ballot":
							values[lane] = uint32(mask) + uint32(bits.OnesCount64(mask&((uint64(1)<<lane)-1))) + i
						case "shuffle":
							values[lane] = before[lane^1] + i
						case "lds":
							values[lane] += i
						}
					}
				}
				for lane, want := range values {
					if got := binary.LittleEndian.Uint32(b[lane*4:]); got != want {
						t.Fatalf("wave%d lane%d got %x want %x", wave, lane, got, want)
					}
				}
			}
		})
	}
}
