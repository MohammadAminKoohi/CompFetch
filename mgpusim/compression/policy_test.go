package compression

import (
	"math"
	"testing"
)

func TestMeasuredPolicy(t *testing.T) {
	q := PolicyRequest{Protocol: SIMTCalibrationProtocol, Pages: 1, LocalSize: 256, Profile: "sparse", CodeSHA256: "binary", LinkBytesPerSecond: 1e9, MaxForegroundPenaltySeconds: 5e-6}
	makeCost := func(id CodecID, comp, dec float64, n int) MeasuredCost {
		return MeasuredCost{Protocol: SIMTCalibrationProtocol, Codec: id, Variant: SIMTOptimized, Format: SIMTFormat(id, SIMTOptimized), CodeSHA256: "binary", Source: "mgpusim-gfx803-driver-interval", Profile: "sparse", Pages: 1, LocalSize: 256, TransferBytes: n, CompressSeconds: comp, DecompressSeconds: dec}
	}
	raw := makeCost(CodecBypass, 10e-6, 10e-6, PageSize)
	zero := makeCost(CodecZeroMask, 15e-6, 15e-6, 14000)
	d, err := ChooseMeasuredCodec(q, []MeasuredCost{raw, zero})
	if err != nil || d.Codec != CodecZeroMask || !d.DeadlineMet {
		t.Fatalf("beneficial: %+v %v", d, err)
	}
	for _, name := range []string{"fast-link", "deadline", "interference", "expansion", "unsupported-codec", "stale-binary", "wrong-format", "wrong-geometry", "target-source", "nan"} {
		t.Run(name, func(t *testing.T) {
			qq, c := q, zero
			switch name {
			case "fast-link":
				qq.LinkBytesPerSecond = 1e12
			case "deadline":
				qq.DeadlineSeconds = 1e-6
			case "interference":
				c.ForegroundPenaltySeconds = 6e-6
			case "expansion":
				c.TransferBytes = PageSize + HeaderSize
			case "unsupported-codec":
				c.Codec = CodecID(255)
				c.Format = "unsupported"
			case "stale-binary":
				c.CodeSHA256 = "other"
			case "wrong-format":
				c.Format = "other"
			case "wrong-geometry":
				c.LocalSize = 64
			case "target-source":
				c.Source = "spec-target"
			case "nan":
				c.CompressSeconds = math.NaN()
			}
			d, err := ChooseMeasuredCodec(qq, []MeasuredCost{raw, c})
			if err != nil || d.Codec != CodecBypass {
				t.Fatalf("unsafe candidate accepted %+v %v", d, err)
			}
			if name == "deadline" && d.DeadlineMet {
				t.Fatal("impossible deadline reported met")
			}
		})
	}
	if _, err := ChooseMeasuredCodec(q, []MeasuredCost{zero}); err == nil {
		t.Fatal("missing raw baseline accepted")
	}
}
