// Literature Provenance (Adaptive Compression Admission & Selection Policy):
//   - HyComp (Arelakis et al., MICRO '15): hybrid data-type-specific codec selection.
//     Ref: docs/references/2015_MICRO_HyComp_Arelakis.pdf
//   - Adaptive Cache Comp. (Alameldeen & Wood, ISCA '04): cost-benefit compression admission.
//     Ref: docs/references/2004_ISCA_AdaptiveCacheCompression_Alameldeen.pdf
//   - Toggle-Aware (Pekhimenko et al., HPCA '16): dynamic compression enable/bypass gating.
//     Ref: docs/references/2016_HPCA_ToggleAwareCompression_Pekhimenko.pdf
package compression

import (
	"fmt"
	"math"
)

const SIMTCalibrationProtocol = "fresh-platform-1sa4cu-1GHz-coherent-streaming-pcie-v3"

// MeasuredCost describes one dispatch geometry and format. Seconds cover the
// complete batch, including fused sampling. No target-derived rates are accepted.
type MeasuredCost struct {
	Codec                               CodecID
	Variant                             SIMTVariant
	Format, CodeSHA256, Source, Profile string
	Protocol                            string
	Pages, LocalSize, TransferBytes     int
	CompressSeconds, DecompressSeconds  float64
	// Measured or conservatively budgeted time charged to foreground work.
	ForegroundPenaltySeconds float64
	ForegroundPenaltyKnown   bool
}

type PolicyRequest struct {
	Pages, LocalSize   int
	Profile            string
	LinkBytesPerSecond float64
	// Costs common to both paths cancel in selection but still affect deadlines.
	CommonSeconds               float64
	CompressionOverheadSeconds  float64 // framing, fallback staging, extra launch costs
	ForegroundActive            bool
	DeadlineSeconds             float64 // relative completion budget; zero disables
	MaxForegroundPenaltySeconds float64
	MinimumSavingSeconds        float64
	CodeSHA256                  string
	Protocol                    string
}
type PolicyDecision struct {
	Codec                                        CodecID
	Variant                                      SIMTVariant
	Format                                       string
	RawSeconds, CompletionSeconds, SavingSeconds float64
	DeadlineMet                                  bool
	Reason                                       string
}

func finiteNonnegative(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) && x >= 0 }

// ChooseMeasuredCodec minimizes serialized encode + transfer + decode cost.
// It deliberately assumes no compute/transfer overlap without measured evidence.
// The raw baseline must match the requested batch, profile, geometry and binary.
func ChooseMeasuredCodec(q PolicyRequest, costs []MeasuredCost) (PolicyDecision, error) {
	var result PolicyDecision
	if q.Pages < 1 || q.Pages > 128 || (q.LocalSize != 64 && q.LocalSize != 256) || q.Profile == "" || q.CodeSHA256 == "" || q.Protocol != SIMTCalibrationProtocol || !finiteNonnegative(q.LinkBytesPerSecond) || q.LinkBytesPerSecond == 0 {
		return result, fmt.Errorf("invalid policy geometry, provenance or link bandwidth")
	}
	for _, x := range []float64{q.CommonSeconds, q.CompressionOverheadSeconds, q.DeadlineSeconds, q.MaxForegroundPenaltySeconds, q.MinimumSavingSeconds} {
		if !finiteNonnegative(x) {
			return result, fmt.Errorf("invalid policy budget")
		}
	}
	matching := func(c MeasuredCost) bool {
		return c.Protocol == q.Protocol && c.Pages == q.Pages && c.LocalSize == q.LocalSize && c.Profile == q.Profile && c.CodeSHA256 == q.CodeSHA256 && c.Source == "mgpusim-gfx803-driver-interval" && c.Format == SIMTFormat(c.Codec, c.Variant) && (c.Variant == SIMTReference || c.Variant == SIMTOptimized) && c.Codec <= CodecGDeflate && c.TransferBytes > 0 && finiteNonnegative(c.CompressSeconds) && c.CompressSeconds > 0 && finiteNonnegative(c.DecompressSeconds) && c.DecompressSeconds > 0 && finiteNonnegative(c.ForegroundPenaltySeconds)
	}
	completion := func(c MeasuredCost) float64 {
		extra := 0.0
		if c.Codec != CodecBypass {
			extra = q.CompressionOverheadSeconds
		}
		return q.CommonSeconds + extra + c.CompressSeconds + float64(c.TransferBytes)/q.LinkBytesPerSecond + c.DecompressSeconds
	}
	bestRaw := math.Inf(1)
	for _, c := range costs {
		if matching(c) && c.Codec == CodecBypass && c.TransferBytes == q.Pages*PageSize && c.ForegroundPenaltySeconds <= q.MaxForegroundPenaltySeconds {
			if n := completion(c); n < bestRaw {
				bestRaw = n
				result = PolicyDecision{Codec: CodecBypass, Variant: c.Variant, Format: c.Format, RawSeconds: n, CompletionSeconds: n, Reason: "raw baseline has the lowest eligible measured cost"}
			}
		}
	}
	if math.IsInf(bestRaw, 1) {
		return result, fmt.Errorf("matching measured raw baseline is required")
	}
	objective := bestRaw
	for _, c := range costs {
		if !matching(c) || c.Codec == CodecBypass || c.TransferBytes >= q.Pages*PageSize || c.TransferBytes < q.Pages*(HeaderSize+4) || c.ForegroundPenaltySeconds > q.MaxForegroundPenaltySeconds {
			continue
		}
		if q.ForegroundActive && !c.ForegroundPenaltyKnown {
			continue
		}
		n := completion(c)
		if q.DeadlineSeconds > 0 && n > q.DeadlineSeconds {
			continue
		}
		// Foreground delay is an externality in selection, not falsely added to
		// this page's elapsed completion time.
		score := n + c.ForegroundPenaltySeconds
		if bestRaw-score > q.MinimumSavingSeconds && score < objective {
			objective = score
			result.Codec = c.Codec
			result.Variant = c.Variant
			result.Format = c.Format
			result.CompletionSeconds = n
			result.SavingSeconds = bestRaw - score
			result.Reason = "measured end-to-end saving satisfies deadline and foreground budget"
		}
	}
	result.DeadlineMet = q.DeadlineSeconds == 0 || result.CompletionSeconds <= q.DeadlineSeconds
	if !result.DeadlineMet {
		result.Reason = "no eligible measured path meets the deadline; raw bypass retained"
	}
	return result, nil
}
