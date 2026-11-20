package compression

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestGDeflateIndependentFixtures(t *testing.T) {
	var fixtures struct {
		Cases []struct {
			Name           string
			Input, Encoded []byte
		}
	}
	b, err := os.ReadFile("testdata/gdeflate/fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(b, &fixtures); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for index, f := range fixtures.Cases {
		t.Run(f.Name, func(t *testing.T) {
			got, err := DecompressGDeflateRaw(f.Encoded, len(f.Input))
			if err != nil || !bytes.Equal(got, f.Input) {
				t.Fatalf("external decode: %v equal=%t", err, bytes.Equal(got, f.Input))
			}
			encoded, err := CompressGDeflateRaw(f.Input)
			if err != nil {
				t.Fatal(err)
			}
			got, err = DecompressGDeflateRaw(encoded, len(f.Input))
			if err != nil || !bytes.Equal(got, f.Input) {
				t.Fatalf("raw round trip: %v", err)
			}
			for suffix, data := range map[string][]byte{".bin": f.Input, ".gdeflate": encoded} {
				if err = os.WriteFile(filepath.Join(dir, fmt.Sprint(index)+suffix), data, 0644); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
	if library := os.Getenv("GDEFLATE_LIBRARY"); library != "" {
		cmd := exec.Command("python3", "tools/gdeflate_oracle.py", "--library", library, "--check-dir", dir)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("independent CPU-encoder verification: %v\n%s", err, out)
		} else {
			t.Logf("%s", out)
		}
	}
}

func TestGDeflateMalformedPages(t *testing.T) {
	page := make([]byte, SubChunkSize)
	encoded, err := CompressGDeflateRaw(page)
	if err != nil {
		t.Fatal(err)
	}
	reserved := append([]byte(nil), encoded...)
	reserved[0] = reserved[0]&^6 | 6
	for _, bad := range [][]byte{nil, encoded[:127], encoded[:len(encoded)-4], append(append([]byte(nil), encoded...), 0, 0, 0, 0), reserved} {
		if _, err := DecompressGDeflateRaw(bad, len(page)); err == nil {
			t.Fatal("malformed GDeflate accepted")
		}
	}
	if _, err := DecompressGDeflateRaw(encoded, SubChunkSize-1); err == nil {
		t.Fatal("wrong original size accepted")
	}
}

func TestGDeflateEntropyProfile(t *testing.T) {
	profiles, err := SyntheticProfiles()
	if err != nil {
		t.Fatal(err)
	}
	page := profiles[4].Page
	dynamic, err := CompressGDeflateRaw(page)
	if err != nil {
		t.Fatal(err)
	}
	fixed, err := compressGDeflateRaw(page, false)
	if err != nil {
		t.Fatal(err)
	}
	if (dynamic[0]>>1)&3 != 2 || len(dynamic)*10 >= len(page)*7 {
		t.Fatalf("dynamic Huffman did not exploit entropy slack: dynamic%d fixed%d original%d", len(dynamic), len(fixed), len(page))
	}
}

func FuzzGDeflateRaw(f *testing.F) {
	for _, n := range []int{0, 31, SubChunkSize} {
		b, _ := CompressGDeflateRaw(make([]byte, n))
		f.Add(b, n)
	}
	f.Fuzz(func(t *testing.T, b []byte, n int) {
		if len(b) > 2*PageSize {
			return
		}
		out, err := DecompressGDeflateRaw(b, n)
		if err == nil && len(out) != n {
			t.Fatal("successful decoder returned wrong size")
		}
	})
}
