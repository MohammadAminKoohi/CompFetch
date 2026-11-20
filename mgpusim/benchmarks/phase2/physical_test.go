package phase2

import (
	"bytes"
	codec "github.com/sarchlab/mgpusim/v3/compression"
	"strings"
	"testing"
)

func TestPhysicalGPURejectsCorruptedData(t *testing.T) {
	p := codec.DataProfile{Name: "dense-corruption", Page: bytes.Repeat([]byte{127}, codec.PageSize)}
	r, err := physicalTransfer(p, codec.CodecZeroMask, 16, 1, true)
	if err == nil || r.Verified || !strings.Contains(err.Error(), "peer GPU reported error") {
		t.Fatalf("corrupt payload did not produce a GPU error acknowledgement: %v", err)
	}
}

func TestPhysicalPersistentPipeline(t *testing.T) {
	p := codec.DataProfile{Name: "sparse", Page: make([]byte, codec.PageSize)}
	for i := 0; i < len(p.Page); i += 64 {
		p.Page[i] = byte(i/64%251 + 1)
	}
	for _, id := range []codec.CodecID{codec.CodecBypass, codec.CodecZeroMask} {
		t.Run(idString(id), func(t *testing.T) {
			r, err := PhysicalTransfer(p, id, 16, 1)
			if err != nil {
				t.Fatal(err)
			}
			if !r.Verified || r.Source.QueueReadBytes == 0 || r.Destination.PayloadWriteBytes == 0 {
				t.Fatal("physical path missing")
			}
			if id != codec.CodecBypass && (r.Instructions == 0 || r.SleepInstructions == 0 || r.Source.QueueWriteBytes == 0 || r.Destination.QueueWriteBytes == 0) {
				t.Fatal("helper used a synthetic shortcut")
			}
			t.Logf("physical codec%d %.3fus instructions%d queue%d/%d", id, r.TransferUS, r.Instructions, r.Source.QueueReadBytes, r.Destination.QueueReadBytes)
		})
	}
}
func idString(id codec.CodecID) string { return string(rune('0' + id)) }

func TestPhysicalAllCodecs(t *testing.T) {
	p := codec.DataProfile{Name: "sparse", Page: make([]byte, codec.PageSize)}
	for i := 0; i < len(p.Page); i += 64 {
		p.Page[i] = byte(i/64%251 + 1)
	}
	for id := codec.CodecSIMTBDI; id <= codec.CodecGDeflate; id++ {
		t.Run(idString(id), func(t *testing.T) {
			r, err := PhysicalTransfer(p, id, 16, 1)
			if err != nil {
				t.Fatal(err)
			}
			if !r.Verified || r.Instructions == 0 {
				t.Fatal("missing actual GPU execution")
			}
			t.Logf("codec%d %.3fus inst%d", id, r.TransferUS, r.Instructions)
		})
	}
}

func TestPhysicalRingProcessesSecondPage(t *testing.T) {
	p := codec.DataProfile{Name: "two-page-reuse", Page: make([]byte, codec.PageSize)}
	for i := 0; i < len(p.Page); i += 128 {
		p.Page[i] = byte(i/128%251 + 1)
	}
	r, err := PhysicalTransfer(p, codec.CodecZeroMask, 16, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Verified || r.ActualHelperWaves != 8 || r.Pages != 2 {
		t.Fatal("persistent workers failed to process the second queue slot")
	}
}

func TestPhysicalLightCodecCRCProfiles(t *testing.T) {
	profiles, err := codec.SyntheticProfiles()
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range profiles {
		for _, id := range []codec.CodecID{codec.CodecZeroMask, codec.CodecSIMTBDI} {
			t.Run(profile.Name+"/"+idString(id), func(t *testing.T) {
				r, err := PhysicalTransfer(profile, id, 16, 1)
				if err != nil {
					t.Fatal(err)
				}
				if !r.Verified {
					t.Fatal("GPU CRC/roundtrip was not verified")
				}
			})
		}
	}
}
