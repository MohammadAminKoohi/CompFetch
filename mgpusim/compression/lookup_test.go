package compression

import (
	"encoding/csv"
	"strings"
	"testing"
)

func TestMeasuredLookupProvenanceAndFallback(t *testing.T) {
	var b strings.Builder
	w := csv.NewWriter(&b)
	w.Write([]string{"CodecID", "Variant", "Format", "CodeSHA256", "Source", "DataProfile", "Pages", "LocalSize", "FramedTransferBytes", "FallbackSubChunks", "DriverCompSeconds", "DriverDecompSeconds", "Experiment", "CalibrationProtocol"})
	base := []string{"0", "optimized", SIMTFormat(CodecBypass, SIMTOptimized), SIMTCodeSHA256(), "mgpusim-gfx803-driver-interval", "sparse", "1", "256", "65536", "0", ".00001", ".00001", "isolated", SIMTCalibrationProtocol}
	w.Write(base)
	for _, tc := range []struct {
		index int
		value string
	}{{3, "stale"}, {4, "spec-target"}, {9, "1"}, {10, "NaN"}, {12, "primitive-alu"}} {
		r := append([]string(nil), base...)
		r[tc.index] = tc.value
		w.Write(r)
	}
	w.Flush()
	costs, err := ReadMeasuredLookup(strings.NewReader(b.String()))
	if err != nil || len(costs) != 1 {
		t.Fatalf("lookup %+v %v", costs, err)
	}
	if _, err := ReadMeasuredLookup(strings.NewReader("wrong\ncolumn\n")); err == nil {
		t.Fatal("missing fields accepted")
	}
}

func TestMeasuredPolicyForegroundUnknownAndExtraCost(t *testing.T) {
	q := PolicyRequest{Protocol: SIMTCalibrationProtocol, Pages: 1, LocalSize: 256, Profile: "sparse", CodeSHA256: "binary", LinkBytesPerSecond: 1e9, MaxForegroundPenaltySeconds: 1}
	raw := MeasuredCost{Protocol: SIMTCalibrationProtocol, Codec: CodecBypass, Variant: SIMTOptimized, Format: SIMTFormat(CodecBypass, SIMTOptimized), CodeSHA256: "binary", Source: "mgpusim-gfx803-driver-interval", Profile: "sparse", Pages: 1, LocalSize: 256, TransferBytes: PageSize, CompressSeconds: 1e-5, DecompressSeconds: 1e-5}
	c := raw
	c.Codec = CodecZeroMask
	c.Format = SIMTFormat(c.Codec, c.Variant)
	c.TransferBytes = 14000
	q.ForegroundActive = true
	d, err := ChooseMeasuredCodec(q, []MeasuredCost{raw, c})
	if err != nil || d.Codec != CodecBypass {
		t.Fatal("unknown foreground cost accepted")
	}
	c.ForegroundPenaltyKnown = true
	d, err = ChooseMeasuredCodec(q, []MeasuredCost{raw, c})
	if err != nil || d.Codec != CodecZeroMask {
		t.Fatal("known profitable foreground cost rejected")
	}
	q.CompressionOverheadSeconds = .001
	d, err = ChooseMeasuredCodec(q, []MeasuredCost{raw, c})
	if err != nil || d.Codec != CodecBypass {
		t.Fatal("framing cost ignored")
	}
}

func TestCopyInterferenceScopeAndWorstOrder(t *testing.T) {
	var b strings.Builder
	w := csv.NewWriter(&b)
	w.Write([]string{"BackgroundPages", "ForegroundPenaltySeconds", "ConcurrentOnSameCU", "CodeSHA256", "CalibrationProtocol"})
	for _, r := range [][]string{{"4", ".00001", "true", SIMTCodeSHA256(), SIMTCalibrationProtocol}, {"4", ".00002", "true", SIMTCodeSHA256(), SIMTCalibrationProtocol}, {"4", "1", "true", "stale", SIMTCalibrationProtocol}, {"4", "1", "false", SIMTCodeSHA256(), SIMTCalibrationProtocol}} {
		w.Write(r)
	}
	w.Flush()
	c := MeasuredCost{Protocol: SIMTCalibrationProtocol, Codec: CodecZeroMask, Variant: SIMTOptimized, Profile: "A_SparseReLU", LocalSize: 256, Pages: 4, CodeSHA256: SIMTCodeSHA256()}
	other := c
	other.Profile = "other"
	costs := []MeasuredCost{c, other}
	if err := ApplyCopyInterference(costs, strings.NewReader(b.String())); err != nil {
		t.Fatal(err)
	}
	if !costs[0].ForegroundPenaltyKnown || costs[0].ForegroundPenaltySeconds != .00002 || costs[1].ForegroundPenaltyKnown {
		t.Fatal("interference provenance or workload scope")
	}
}
