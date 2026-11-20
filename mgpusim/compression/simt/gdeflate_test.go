package simt_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/sarchlab/mgpusim/v3/compression"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

func TestGDeflateExternalGPU(t *testing.T) {
	var fixtures struct {
		Cases []struct {
			Name           string
			Size           int
			Input, Encoded []byte
		}
	}
	b, err := os.ReadFile("../testdata/gdeflate/fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(b, &fixtures); err != nil {
		t.Fatal(err)
	}
	p := runner.MakeEmuBuilder().WithNumGPU(1).Build()
	ctx := p.Driver.Init()
	p.Driver.SelectGPU(ctx, 1)
	p.Driver.Run()
	defer p.Driver.Terminate()
	defer p.Engine.Finished()
	for _, f := range fixtures.Cases {
		if f.Size != compression.SubChunkSize {
			continue
		}
		t.Run(f.Name, func(t *testing.T) {
			chunks := [][]byte{f.Encoded, f.Encoded, f.Encoded, f.Encoded}
			got, _, err := compression.SIMTDecodeGDeflate(p.Driver, ctx, p.Engine, chunks, 256)
			if err != nil {
				t.Fatal(err)
			}
			for _, page := range got {
				if !bytes.Equal(page, f.Input) {
					t.Fatal("external GDeflate GPU decode mismatch")
				}
			}
		})
	}
	good, err := compression.CompressGDeflateRaw(make([]byte, compression.SubChunkSize))
	if err != nil {
		t.Fatal(err)
	}
	bad := append([]byte(nil), good...)
	bad[0] = bad[0]&^6 | 6
	for _, encoded := range [][]byte{bad, good[:len(good)-4], good[:127]} {
		if _, _, err := compression.SIMTDecodeGDeflate(p.Driver, ctx, p.Engine, [][]byte{encoded, encoded, encoded, encoded}, 256); err == nil {
			t.Fatal("malformed device stream accepted")
		}
	}
}

func TestGDeflateGPUEncoderInterop(t *testing.T) {
	library := os.Getenv("GDEFLATE_LIBRARY")
	if library == "" {
		t.Skip("set GDEFLATE_LIBRARY to independently verify GPU-produced streams")
	}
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
	dir := t.TempDir()
	for _, variant := range []compression.SIMTVariant{compression.SIMTReference, compression.SIMTOptimized} {
		for i, profile := range profiles {
			r, err := compression.SIMTBatchRoundTrip(p.Driver, ctx, p.Engine, [][]byte{profile.Page}, compression.SIMTBatchOptions{CodecID: compression.CodecGDeflate, Variant: variant, LocalSize: 256, ValidateBeforeDecode: true})
			if err != nil {
				if path := os.Getenv("GDEFLATE_DUMP_FAILURE"); path != "" {
					os.MkdirAll(path, 0755)
					for j, b := range r.Encoded {
						base := filepath.Join(path, fmt.Sprint(j))
						os.WriteFile(base+".gdeflate", b, 0644)
						os.WriteFile(base+".bin", profile.Page[j*compression.SubChunkSize:(j+1)*compression.SubChunkSize], 0644)
					}
				}
				t.Fatal(err)
			}
			for j, b := range r.Encoded {
				base := filepath.Join(dir, fmt.Sprintf("%s-profile%d-sub%d", variant, i, j))
				if err = os.WriteFile(base+".gdeflate", b, 0644); err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(base+".bin", profile.Page[j*compression.SubChunkSize:(j+1)*compression.SubChunkSize], 0644); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	cmd := exec.Command("python3", "../tools/gdeflate_oracle.py", "--library", library, "--check-dir", dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("NVIDIA decode GPU output: %v\n%s", err, out)
	} else {
		t.Logf("%s", out)
	}
}
