package compression

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
)

// ReadMeasuredLookup consumes simt-characterize output. Expanding candidates
// are excluded: their fallback copy/repack route has not been measured. Bypass
// is still available. Interference is supplied separately by the caller, using
// a matching co-run measurement or a conservative budget.
func ReadMeasuredLookup(input io.Reader) ([]MeasuredCost, error) {
	r := csv.NewReader(input)
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("empty measured lookup")
	}
	columns := map[string]int{}
	for i, name := range rows[0] {
		columns[name] = i
	}
	for _, name := range []string{"CodecID", "Variant", "Format", "CodeSHA256", "Source", "DataProfile", "Pages", "LocalSize", "FramedTransferBytes", "FallbackSubChunks", "DriverCompSeconds", "DriverDecompSeconds", "Experiment", "CalibrationProtocol"} {
		if _, ok := columns[name]; !ok {
			return nil, fmt.Errorf("lookup missing %s", name)
		}
	}
	var result []MeasuredCost
	for line, row := range rows[1:] {
		get := func(name string) string { return row[columns[name]] }
		if get("Experiment") != "isolated" && get("Experiment") != "occupancy" {
			continue
		}
		ints := make([]int, 5)
		for i, name := range []string{"CodecID", "Pages", "LocalSize", "FramedTransferBytes", "FallbackSubChunks"} {
			ints[i], err = strconv.Atoi(get(name))
			if err != nil {
				return nil, fmt.Errorf("row %d %s: %w", line+2, name, err)
			}
		}
		comp, e1 := strconv.ParseFloat(get("DriverCompSeconds"), 64)
		dec, e2 := strconv.ParseFloat(get("DriverDecompSeconds"), 64)
		if e1 != nil || e2 != nil {
			return nil, fmt.Errorf("row %d invalid time", line+2)
		}
		if ints[0] < 0 || ints[0] > int(CodecGDeflate) || ints[4] != 0 {
			continue
		}
		c := MeasuredCost{Codec: CodecID(ints[0]), Pages: ints[1], LocalSize: ints[2], TransferBytes: ints[3], Variant: SIMTVariant(get("Variant")), Format: get("Format"), CodeSHA256: get("CodeSHA256"), Source: get("Source"), Protocol: get("CalibrationProtocol"), Profile: get("DataProfile"), CompressSeconds: comp, DecompressSeconds: dec}
		if c.Protocol != SIMTCalibrationProtocol || c.Source != "mgpusim-gfx803-driver-interval" || c.CodeSHA256 != SIMTCodeSHA256() || c.Format != SIMTFormat(c.Codec, c.Variant) || !finiteNonnegative(comp) || comp == 0 || !finiteNonnegative(dec) || dec == 0 {
			continue
		}
		result = append(result, c)
	}
	return result, nil
}

// ApplyCopyInterference attaches the worst observed queue-order penalty for
// the measured four-page foreground-copy proxy. Its scope is intentionally
// limited to optimized Zero-Mask on A_SparseReLU, local256, matching batch size
// and binary. It does not certify interference for other foreground workloads.
func ApplyCopyInterference(costs []MeasuredCost, input io.Reader) error {
	r := csv.NewReader(input)
	rows, err := r.ReadAll()
	if err != nil {
		return err
	}
	if len(rows) < 2 {
		return fmt.Errorf("empty interference lookup")
	}
	cols := map[string]int{}
	for i, name := range rows[0] {
		cols[name] = i
	}
	for _, name := range []string{"BackgroundPages", "ForegroundPenaltySeconds", "ConcurrentOnSameCU", "CodeSHA256", "CalibrationProtocol"} {
		if _, ok := cols[name]; !ok {
			return fmt.Errorf("missing interference column %s", name)
		}
	}
	penalties := map[int]float64{}
	for _, row := range rows[1:] {
		if row[cols["CalibrationProtocol"]] != SIMTCalibrationProtocol || row[cols["CodeSHA256"]] != SIMTCodeSHA256() || row[cols["ConcurrentOnSameCU"]] != "true" {
			continue
		}
		n, e1 := strconv.Atoi(row[cols["BackgroundPages"]])
		v, e2 := strconv.ParseFloat(row[cols["ForegroundPenaltySeconds"]], 64)
		if e1 != nil || e2 != nil || n <= 0 || !finiteNonnegative(v) {
			return fmt.Errorf("invalid interference sample")
		}
		if old, ok := penalties[n]; !ok || v > old {
			penalties[n] = v
		}
	}
	for i := range costs {
		c := &costs[i]
		v, ok := penalties[c.Pages]
		if ok && c.Codec == CodecZeroMask && c.Variant == SIMTOptimized && c.Profile == "A_SparseReLU" && c.LocalSize == 256 && c.CodeSHA256 == SIMTCodeSHA256() && c.Protocol == SIMTCalibrationProtocol {
			c.ForegroundPenaltySeconds = v
			c.ForegroundPenaltyKnown = true
		}
	}
	return nil
}
