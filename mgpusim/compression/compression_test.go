package compression

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"math"
	"math/bits"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func profilesForTest(t testing.TB) []DataProfile {
	t.Helper()
	p, err := SyntheticProfiles()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPortfolioRoundTrip(t *testing.T) {
	profiles := profilesForTest(t)
	for _, c := range Portfolio() {
		for _, p := range profiles {
			t.Run(c.Name()+"/"+p.Name, func(t *testing.T) {
				// Exercise the direct codec on a full page AND all four sub-chunks,
				// before the wrapper can hide an encoder error behind raw fallback.
				for _, src := range [][]byte{p.Page, p.Page[:SubChunkSize], p.Page[SubChunkSize : 2*SubChunkSize], p.Page[2*SubChunkSize : 3*SubChunkSize], p.Page[3*SubChunkSize:]} {
					before := append([]byte(nil), src...)
					encoded, err := c.Compress(src)
					if err != nil {
						t.Fatal(err)
					}
					decoded, err := c.Decompress(encoded, len(src))
					if err != nil {
						t.Fatal(err)
					}
					if !bytes.Equal(src, decoded) || !bytes.Equal(src, before) {
						t.Fatal("bit-exact round trip or input ownership violated")
					}
				}
				r, err := CompressPage(p.Page, c.ID(), 0x123456789abcd000)
				if err != nil {
					t.Fatal(err)
				}
				decoded, h, err := DecompressPage(r.Bytes)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(decoded, p.Page) || h != r.Header || h.OriginalVA != 0x123456789abcd000 {
					t.Fatal("page/header round trip mismatch")
				}
				if len(r.Bytes) > PageSize+HeaderSize {
					t.Fatal("page expanded past 64-byte bound")
				}
				for i := 3; i >= 0; i-- {
					sub := r.SubChunks[i]
					if sub.SubChunkIdx != i || sub.OriginalSize != SubChunkSize || sub.CompressedSize != len(sub.CompressedBytes) {
						t.Fatal("sub-chunk result mismatch")
					}
					if h.CRC32Checksums[i] != crc32.ChecksumIEEE(p.Page[i*SubChunkSize:(i+1)*SubChunkSize]) {
						t.Fatal("CRC mismatch")
					}
					offset, err := h.PayloadOffset(i)
					if err != nil {
						t.Fatal(err)
					}
					cut, err := DecompressSubChunk(h, i, r.Bytes[offset:offset+int(h.SubChunkSizes[i])])
					if err != nil {
						t.Fatal(err)
					}
					if !bytes.Equal(cut, p.Page[i*SubChunkSize:(i+1)*SubChunkSize]) {
						t.Fatal("out-of-order cut-through decode mismatch")
					}
				}
			})
		}
	}
}

func TestProfileThresholdsAndSignBitRegression(t *testing.T) {
	p := profilesForTest(t)
	for _, tc := range []struct {
		index  int
		id     CodecID
		metric string
		min    float64
	}{{0, CodecZeroMask, "Z", .75}, {1, CodecWavefrontBPC, "E", .70}, {2, CodecSIMTBDI, "D", .80}} {
		s, err := MicroSample(p[tc.index].Page)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]float64{"Z": s.Metrics.Z, "D": s.Metrics.D, "E": s.Metrics.E}
		if m[tc.metric] < tc.min || SelectCodec(s.Metrics, CodecWarpLZ4) != tc.id {
			t.Fatalf("wrong profile selection: %+v", s.Metrics)
		}
	}
	// Construct independently of SyntheticProfiles, using the requested formula.
	page := make([]byte, PageSize)
	for k := 0; k < PageSize/4; k++ {
		v := float32(.012345 * (1 + 1e-4*float64(k)))
		if k&1 != 0 {
			v = -v
		}
		le.PutUint32(page[k*4:], math.Float32bits(v))
	}
	s, err := MicroSample(page)
	if err != nil {
		t.Fatal(err)
	}
	naive := 0
	for _, wf := range s.V0 {
		for lane := 1; lane < len(wf); lane++ {
			if wf[lane] != 0 && bits.LeadingZeros32(wf[lane]^wf[lane-1]) >= 6 {
				naive++
			}
		}
	}
	naiveE := float64(naive) / 64
	if naiveE >= .05 || s.Metrics.E <= .85 {
		t.Fatalf("sign regression naive=%f fixed=%f", naiveE, s.Metrics.E)
	}
	r, err := CompressPageWithOptions(page, PageOptions{Adaptive: true})
	if err != nil {
		t.Fatal(err)
	}
	ratio := float64(PageSize) / float64(len(r.Bytes))
	if r.Header.CodecID != CodecWavefrontBPC || ratio <= 1.8 {
		t.Fatalf("codec=%d ratio=%f", r.Header.CodecID, ratio)
	}
	t.Logf("naive E=%.4f, fixed E=%.4f, BPC ratio=%.4fx including header", naiveE, s.Metrics.E, ratio)
}

func TestSamplerIsolationAndDeltaBoundaries(t *testing.T) {
	p := make([]byte, PageSize)
	for i := range p {
		p[i] = 0xcc
	}
	for wf := 0; wf < 4; wf++ {
		for lane := 0; lane < 16; lane++ {
			le.PutUint32(p[wf*SubChunkSize+lane*4:], uint32(1000*wf+lane))
		}
	}
	s, err := MicroSample(p)
	if err != nil {
		t.Fatal(err)
	}
	if s.ComputeCycles != 8 || s.HBMBytesRead != 256 || s.Metrics.Z != 1.0/64 || s.Metrics.D != 60.0/64 || s.Metrics.D8 != 60.0/64 {
		t.Fatalf("incorrect sampler accounting %+v", s)
	}
	for wf := range s.V0 {
		if s.Offsets[wf] != wf*SubChunkSize || s.V0[wf][15] != uint32(1000*wf+15) {
			t.Fatal("wrong contiguous ownership")
		}
	}
	// Mutating every unsampled byte must leave all sampler state unchanged.
	for i := range p {
		if i%SubChunkSize >= CacheLineSize {
			p[i] ^= byte(i)
		}
	}
	after, _ := MicroSample(p)
	if after != s {
		t.Fatal("sampler read outside its four cache lines")
	}
	for _, delta := range []int32{-32769, -32768, -129, -128, 127, 128, 32767, 32768} {
		for wf := 0; wf < 4; wf++ {
			for lane := 0; lane < 16; lane++ {
				le.PutUint32(p[wf*SubChunkSize+lane*4:], uint32(100000+int32(lane)*delta))
			}
		}
		s, _ := MicroSample(p)
		want8, want16 := 0.0, 0.0
		if delta >= -128 && delta <= 127 {
			want8 = 60.0 / 64
		}
		if delta >= -32768 && delta <= 32767 {
			want16 = 60.0 / 64
		}
		if s.Metrics.D8 != want8 || s.Metrics.D16 != want16 || s.Metrics.D != want16 {
			t.Fatalf("delta=%d metrics=%+v", delta, s.Metrics)
		}
	}
	for wf := 0; wf < 4; wf++ {
		for lane := 0; lane < 16; lane++ {
			v := uint32(0x7fffffff)
			if lane&1 != 0 {
				v = 0x80000000
			}
			le.PutUint32(p[wf*SubChunkSize+lane*4:], v)
		}
	}
	s, _ = MicroSample(p)
	if s.Metrics.D != 0 {
		t.Fatal("int32 subtraction overflow falsely classified a narrow delta")
	}
	zero, _ := MicroSample(make([]byte, PageSize))
	if zero.Metrics.E != 0 || zero.Metrics.Z != 1 || SelectCodec(zero.Metrics, CodecGDeflate) != CodecZeroMask {
		t.Fatal("zero exponent false positive")
	}
	if _, err := MicroSample(p[:SubChunkSize]); err == nil {
		t.Fatal("accepted partial page")
	}
	if SelectCodec(ProfileMetrics{}, CodecGDeflate) != CodecGDeflate || SelectCodec(ProfileMetrics{}, CodecBypass) != CodecWarpLZ4 {
		t.Fatal("LZ fallback policy")
	}
}

func TestIncompressibilitySafetyGuard(t *testing.T) {
	profiles := profilesForTest(t)
	random := profiles[5].Page
	for _, c := range Portfolio() {
		t.Run(c.Name(), func(t *testing.T) {
			// All-random and mixed zero/random pages exercise every mask bit.
			for _, rawIndices := range []uint8{15, 1, 2, 4, 8, 5, 10} {
				page := make([]byte, PageSize)
				for i := 0; i < 4; i++ {
					if rawIndices&(1<<i) != 0 {
						copy(page[i*SubChunkSize:(i+1)*SubChunkSize], random[i*SubChunkSize:(i+1)*SubChunkSize])
					}
				}
				r, err := CompressPage(page, c.ID(), 0)
				if err != nil {
					t.Fatal(err)
				}
				for i := 0; i < 4; i++ {
					candidate, err := c.Compress(page[i*SubChunkSize : (i+1)*SubChunkSize])
					if err != nil {
						t.Fatal(err)
					}
					storedRaw := r.Header.SubChunkMask&(1<<i) == 0
					if storedRaw != (len(candidate) >= SubChunkSize) {
						t.Fatal("fallback must include equality")
					}
					if storedRaw && (r.Header.SubChunkSizes[i] != SubChunkSize || !bytes.Equal(r.SubChunks[i].CompressedBytes, page[i*SubChunkSize:(i+1)*SubChunkSize])) {
						t.Fatal("raw fallback data/length mismatch")
					}
				}
				if len(r.Bytes) > PageSize+HeaderSize {
					t.Fatal("expansion bound exceeded")
				}
				if rawIndices == 15 && (r.Header.SubChunkMask != 0 || len(r.Bytes) != PageSize+HeaderSize) {
					t.Fatal("random page should fall back completely")
				}
				out, _, err := DecompressPage(r.Bytes)
				if err != nil || !bytes.Equal(out, page) {
					t.Fatalf("mixed decode failed: %v", err)
				}
			}
		})
	}
	// Bypass has exactly equal size, exercising the >= guard at equality.
	r, err := CompressPage(random, CodecBypass, 0)
	if err != nil || r.Header.SubChunkMask != 0 || len(r.Bytes) != PageSize+HeaderSize {
		t.Fatalf("equality guard failed: %v", err)
	}
}

func TestBitPatternsAndFormatOracles(t *testing.T) {
	page := make([]byte, PageSize)
	patterns := []uint32{0, 0x80000000, 0x7f800000, 0xff800000, 0x7fc01234, 0x7fa00001, 1, 0x80000001, 0x7fffffff, 0xffffffff, 0x01010101}
	for i := 0; i < PageSize/4; i++ {
		le.PutUint32(page[i*4:], patterns[i%len(patterns)])
	}
	for _, c := range Portfolio() {
		encoded, err := c.Compress(page)
		if err != nil {
			t.Fatal(err)
		}
		out, err := c.Decompress(encoded, PageSize)
		if err != nil || !bytes.Equal(out, page) {
			t.Fatalf("special bit patterns %s: %v", c.Name(), err)
		}
	}
	// Independently specified Zero-Mask block: only lane 63 is nonzero.
	block := make([]byte, 256)
	le.PutUint32(block[252:], 0xabcdef01)
	encoded := compressZero(block)
	want := []byte{0, 0, 0, 0, 0, 0, 0, 128, 1, 239, 205, 171}
	if !bytes.Equal(encoded, want) {
		t.Fatalf("zero-mask golden %x", encoded)
	}
	// Independently check BDI width choices, base, mask, and signed deltas.
	for _, tc := range []struct {
		delta int32
		width byte
	}{{127, 1}, {-128, 1}, {128, 2}, {-129, 2}, {32767, 2}, {32768, 4}, {-32769, 4}} {
		block = make([]byte, 256)
		le.PutUint32(block, 100000)
		le.PutUint32(block[4:], uint32(100000+tc.delta))
		encoded = compressBDI(block)
		if encoded[0] != tc.width || le.Uint32(encoded[1:]) != 100000 || le.Uint64(encoded[5:]) != 3 {
			t.Fatalf("BDI golden delta=%d header=%x", tc.delta, encoded[:13])
		}
		decoded, err := decompressBDI(encoded, 256)
		if err != nil || !bytes.Equal(decoded, block) {
			t.Fatalf("BDI boundary %v", err)
		}
	}
	// All negative zero: only the rotated sign plane is set; no exponent
	// plane may become nonzero through an accidental sign/exponent XOR.
	block = make([]byte, 256)
	for i := 0; i < 64; i++ {
		le.PutUint32(block[i*4:], 0x80000000)
	}
	encoded = compressBPC(block)
	if !bytes.Equal(encoded, []byte{254, 255, 255, 255, 1, 255, 255, 255, 255, 255}) {
		t.Fatalf("BPC sign-plane golden: %x", encoded)
	}
	// Standard LZ4 raw block with literal Z and an overlapping offset-1 match.
	want = []byte{0x1f, 'Z', 1, 0}
	for i := 0; i < 64; i++ {
		want = append(want, 255)
	}
	want = append(want, 39, 0x50, 'Z', 'Z', 'Z', 'Z', 'Z')
	encoded = compressLZ4(bytes.Repeat([]byte{'Z'}, SubChunkSize))
	if !bytes.Equal(encoded, want) {
		t.Fatalf("LZ4 format oracle differs: %x", encoded)
	}
	decoded, err := decompressLZ4(want, SubChunkSize)
	if err != nil || !bytes.Equal(decoded, bytes.Repeat([]byte{'Z'}, SubChunkSize)) {
		t.Fatalf("LZ4 oracle decode %v", err)
	}
	// GDeflate is checked against independent NVIDIA/libdeflate fixtures in
	// gdeflate_interop_test.go; an ordinary DEFLATE inflater is not its oracle.

}

func TestHeaderLayoutCorruptionAndBounds(t *testing.T) {
	page := profilesForTest(t)[1].Page
	r, err := CompressPage(page, CodecWavefrontBPC, 0x8877665544332211)
	if err != nil {
		t.Fatal(err)
	}
	b := r.Bytes
	if string(b[:4]) != "CMP1" || b[4] != 3 || b[5] != 15 || le.Uint16(b[6:]) != 0 || le.Uint64(b[8:]) != 0x8877665544332211 || le.Uint32(b[16:]) != uint32(len(b)) {
		t.Fatal("header field offsets")
	}
	for i := 0; i < 4; i++ {
		if le.Uint16(b[20+2*i:]) != uint16(r.SubChunks[i].CompressedSize) || le.Uint32(b[28+4*i:]) != crc32.ChecksumIEEE(page[i*SubChunkSize:(i+1)*SubChunkSize]) {
			t.Fatal("array offsets")
		}
	}
	if b[44] != 0 || b[45] != 0 || b[46] != quantize(60.0/64) || !bytes.Equal(b[47:64], make([]byte, 17)) {
		t.Fatal("profile field offsets")
	}
	mutations := []struct {
		name   string
		mutate func([]byte)
	}{
		{"magic", func(b []byte) { b[0] ^= 1 }}, {"codec", func(b []byte) { b[4] = 255 }}, {"mask", func(b []byte) { b[5] |= 128 }}, {"reserved", func(b []byte) { b[6] = 1 }},
		{"total", func(b []byte) { b[16] ^= 1 }}, {"zero-size", func(b []byte) { le.PutUint16(b[20:], 0) }}, {"oversize", func(b []byte) { le.PutUint16(b[20:], 65535) }},
		{"mask-size", func(b []byte) { b[5] &= ^byte(1) }}, {"CRC", func(b []byte) { b[28] ^= 1 }}, {"padding", func(b []byte) { b[63] = 1 }}, {"payload", func(b []byte) { b[HeaderSize+10] ^= 1 }},
	}
	for _, tc := range mutations {
		t.Run(tc.name, func(t *testing.T) {
			bad := append([]byte(nil), b...)
			tc.mutate(bad)
			if _, _, err := DecompressPage(bad); err == nil {
				t.Fatal("accepted corruption")
			}
		})
	}
	for _, n := range []int{0, 1, 63, 64, 65, len(b) - 1} {
		if _, _, err := DecompressPage(b[:n]); err == nil {
			t.Fatalf("accepted truncation %d", n)
		}
	}
	if _, _, err := DecompressPage(append(append([]byte(nil), b...), 0)); err == nil {
		t.Fatal("accepted trailing page byte")
	}
	for _, i := range []int{-1, 4} {
		if _, err := r.Header.PayloadOffset(i); err == nil {
			t.Fatal("accepted invalid index")
		}
	}
	if _, err := DecompressSubChunk(r.Header, 0, nil); err == nil {
		t.Fatal("accepted partial sub-chunk")
	}
	if _, err := NewCodec(255); err == nil {
		t.Fatal("accepted unknown codec")
	}
	if _, err := CompressPage(page[:100], CodecZeroMask, 0); err == nil {
		t.Fatal("accepted short page")
	}
	h := r.Header
	h.CodecID = CodecBypass
	if _, err := h.MarshalBinary(); err == nil {
		t.Fatal("accepted compressed bypass")
	}
}

func TestDecoderRejectsMalformedStreams(t *testing.T) {
	page := profilesForTest(t)[3].Page
	for _, c := range Portfolio() {
		t.Run(c.Name(), func(t *testing.T) {
			encoded, err := c.Compress(page[:SubChunkSize])
			if err != nil {
				t.Fatal(err)
			}
			for _, bad := range [][]byte{nil, encoded[:1], encoded[:len(encoded)/2], encoded[:len(encoded)-1], append(append([]byte(nil), encoded...), 0)} {
				if _, err := c.Decompress(bad, SubChunkSize); err == nil {
					t.Fatal("accepted truncated/trailing stream")
				}
			}
			if _, err := c.Compress(page[:64]); err == nil {
				t.Fatal("accepted invalid input size")
			}
			if _, err := c.Decompress(encoded, math.MaxInt); err == nil {
				t.Fatal("accepted huge output allocation")
			}
			if _, err := c.Decompress(make([]byte, 2*SubChunkSize+1), SubChunkSize); err == nil {
				t.Fatal("accepted huge input")
			}
		})
	}
	if _, err := decompressLZ4([]byte{0, 0, 0}, SubChunkSize); err == nil {
		t.Fatal("accepted zero offset")
	}
	if _, err := decompressLZ4([]byte{0, 1, 0}, SubChunkSize); err == nil {
		t.Fatal("accepted offset before output")
	}
	if _, err := decompressBDI(make([]byte, 13), SubChunkSize); err == nil {
		t.Fatal("accepted bad BDI width")
	}
	if _, err := decompressGDeflate([]byte{0, 128}, SubChunkSize); err == nil {
		t.Fatal("accepted invalid raw tile")
	}
}

func TestTimingTrafficAndCalibration(t *testing.T) {
	p := profilesForTest(t)
	for _, c := range Portfolio() {
		cal, err := CalibrationFor(c.ID())
		if err != nil {
			t.Fatal(err)
		}
		est, err := c.Estimate(SubChunkSize, 1000, DefaultFrequencyHz)
		if err != nil {
			t.Fatal(err)
		}
		want := uint64(math.Ceil(float64(SubChunkSize) / cal.CompGBps))
		if est.ComputeCycles != want || est.HBMBytesRead != SubChunkSize || est.HBMBytesWritten != 1000 || est.DecompHBMBytesRead != 1000 || est.DecompHBMBytesWritten != SubChunkSize {
			t.Fatal("timing estimate mismatch")
		}
		for _, page := range []DataProfile{p[0], p[1], p[5]} {
			r, err := CompressPage(page.Page, c.ID(), 0)
			if err != nil {
				t.Fatal(err)
			}
			var comp, dec, maxDec uint64
			for _, sub := range r.SubChunks {
				comp += sub.ComputeCycles
				dec += sub.DecompCycles
				if sub.DecompCycles > maxDec {
					maxDec = sub.DecompCycles
				}
			}
			if r.WorkgroupCompCycles != comp+8 || r.FourCUCompCycles != want+8 || r.WorkgroupDecompCycles != dec || r.FourCUDecompCycles != maxDec {
				t.Fatal("single-CU vs four-CU timing mismatch")
			}
			if r.HBMBytesRead != PageSize || r.HBMBytesWritten != uint64(len(r.Bytes)) || r.DecompHBMBytesRead != uint64(len(r.Bytes)) || r.DecompHBMBytesWritten != PageSize {
				t.Fatal("sample/header HBM accounting mismatch")
			}
		}
	}
	custom := Calibration{CompGBps: 1, DecompGBps: 2, LDSBytes: 4096}
	r, err := CompressPageWithOptions(p[0].Page, PageOptions{CodecID: CodecZeroMask, FrequencyHz: 2e9, Calibration: &custom})
	if err != nil {
		t.Fatal(err)
	}
	if r.SubChunks[0].ComputeCycles != 32768 || r.SubChunks[0].DecompCycles != 16384 || CyclesToMicroseconds(r.SubChunks[0].ComputeCycles, 2e9) != 16.384 {
		t.Fatal("custom clock calibration mismatch")
	}
	for _, bad := range []Calibration{{}, {CompGBps: math.NaN(), DecompGBps: 1}, {CompGBps: 1, DecompGBps: math.Inf(1)}, {CompGBps: 1e-300, DecompGBps: 1}} {
		if _, err := bad.Estimate(SubChunkSize, 100, 1e9); err == nil {
			t.Fatal("accepted invalid calibration")
		}
	}
	if _, err := custom.Estimate(SubChunkSize, 100, 0); err == nil {
		t.Fatal("accepted zero clock")
	}
	if _, err := CalibrationFor(255); err == nil {
		t.Fatal("accepted unknown codec calibration")
	}
	trace := "CodecID,OriginalBytes,CompCycles,DecompCycles,FrequencyHz\n1,16384,16384,8192,1000000000\n1,65536,131072,65536,2000000000\n"
	fitted, err := CalibrateFromCSV(strings.NewReader(trace))
	if err != nil {
		t.Fatal(err)
	}
	if fitted[1].CompGBps != 1 || fitted[1].DecompGBps != 2 {
		t.Fatalf("incorrect trace fit %+v", fitted)
	}
	for _, bad := range []string{"", "wrong,header\n", "CodecID,OriginalBytes,CompCycles,DecompCycles,FrequencyHz\n", strings.Replace(trace, "1,16384", "6,16384", 1), strings.Replace(trace, "16384,8192", "0,8192", 1), strings.Replace(trace, "1,16384", "1,12", 1), strings.Replace(trace, "1000000000", "nan", 1)} {
		if _, err := CalibrateFromCSV(strings.NewReader(bad)); err == nil {
			t.Fatal("accepted invalid trace")
		}
	}
}

func TestPhase1MicrobenchmarkTable(t *testing.T) {
	rows, err := Characterize(profilesForTest(t), DefaultFrequencyHz, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 30 {
		t.Fatalf("want 30 rows, got %d", len(rows))
	}
	dir := os.Getenv("PHASE1_ARTIFACT_DIR")
	if dir == "" {
		dir = "."
	}
	if err := WriteCharacterizationArtifacts(dir, rows, nil); err != nil {
		t.Fatal(err)
	}
	var md bytes.Buffer
	if err := WriteCharacterizationMarkdown(&md, rows); err != nil {
		t.Fatal(err)
	}
	t.Log("\n" + md.String())
	f, err := os.Open(filepath.Join(dir, "phase1_codec_characterization.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	records, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 31 || len(records[0]) != len(characterizationColumns) {
		t.Fatal("CSV dimensions")
	}
	for i, want := range characterizationColumns {
		if records[0][i] != want {
			t.Fatal("CSV columns")
		}
	}
	for _, row := range rows {
		if row.CalibrationSource != "specification-target" || row.HBMBytesRead != PageSize || row.FrequencyHz != DefaultFrequencyHz {
			t.Fatal("artifact provenance/traffic")
		}
	}
	calBytes, err := os.ReadFile(filepath.Join(dir, "phase1_calibration.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cal map[CodecID]Calibration
	if err := json.Unmarshal(calBytes, &cal); err != nil || len(cal) != 5 {
		t.Fatalf("calibration artifact: %v", err)
	}
}

func BenchmarkPortfolio(b *testing.B) {
	profiles := profilesForTest(b)
	for _, c := range Portfolio() {
		for _, p := range profiles {
			b.Run(fmt.Sprintf("%s/%s", c.Name(), p.Name), func(b *testing.B) {
				b.SetBytes(PageSize)
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					r, err := CompressPage(p.Page, c.ID(), 0)
					if err != nil {
						b.Fatal(err)
					}
					out, _, err := DecompressPage(r.Bytes)
					if err != nil || !bytes.Equal(out, p.Page) {
						b.Fatalf("round trip: %v", err)
					}
				}
			})
		}
	}
}

func FuzzDecoders(f *testing.F) {
	f.Add(uint8(1), []byte{0, 1, 2, 255})
	f.Add(uint8(3), bytes.Repeat([]byte{255}, 512))
	f.Add(uint8(5), []byte{0, 0, 0})
	for _, c := range Portfolio() {
		encoded, err := c.Compress(make([]byte, SubChunkSize))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(uint8(c.ID()), encoded)
		page, err := CompressPage(make([]byte, PageSize), c.ID(), 0)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(uint8(c.ID()), page.Bytes)
	}
	f.Fuzz(func(t *testing.T, id uint8, data []byte) {
		c, _ := NewCodec(CodecID(id % 6))
		out, err := c.Decompress(data, SubChunkSize)
		if err == nil && len(out) != SubChunkSize {
			t.Fatal("decoder output size invariant")
		}
		DecompressPage(data)
	})
}
