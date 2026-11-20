package compression

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"strconv"
)

// CalibrateFromCSV fits effective bytes/second from measured CU-active cycles,
// weighted by total service time. Trace columns are exactly:
// CodecID,OriginalBytes,CompCycles,DecompCycles,FrequencyHz.
// Each row represents ONE CU, not a four-CU aggregate. Remove launch, sampler,
// queueing and HBM stalls before collecting codec-active service cycles. Fits
// have zero intercept, matching Calibration.Estimate's throughput-only model.
func CalibrateFromCSV(r io.Reader) (map[CodecID]Calibration, error) {
	cr := csv.NewReader(r)
	header, err := cr.Read()
	if err != nil {
		return nil, err
	}
	want := []string{"CodecID", "OriginalBytes", "CompCycles", "DecompCycles", "FrequencyHz"}
	if len(header) != len(want) {
		return nil, fmt.Errorf("invalid calibration CSV header")
	}
	for i := range want {
		if header[i] != want[i] {
			return nil, fmt.Errorf("calibration column %d: want %s", i, want[i])
		}
	}
	type accumulator struct{ bytes, compSeconds, decompSeconds float64 }
	acc := make(map[CodecID]accumulator)
	for row := 2; ; row++ {
		fields, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		var n [5]uint64
		for i, field := range fields {
			n[i], err = strconv.ParseUint(field, 10, 64)
			if err != nil || n[i] == 0 {
				return nil, fmt.Errorf("invalid calibration row %d column %s", row, want[i])
			}
		}
		if n[0] > uint64(CodecGDeflate) || !validSize(int(n[1])) || n[1] > PageSize {
			return nil, fmt.Errorf("invalid codec/size in calibration row %d", row)
		}
		id := CodecID(n[0])
		a := acc[id]
		a.bytes += float64(n[1])
		a.compSeconds += float64(n[2]) / float64(n[4])
		a.decompSeconds += float64(n[3]) / float64(n[4])
		acc[id] = a
	}
	if len(acc) == 0 {
		return nil, fmt.Errorf("empty calibration trace")
	}
	result := make(map[CodecID]Calibration)
	for id, a := range acc {
		c, _ := CalibrationFor(id)
		c.CompGBps = a.bytes / (a.compSeconds * 1e9)
		c.DecompGBps = a.bytes / (a.decompSeconds * 1e9)
		if math.IsInf(c.CompGBps, 0) || math.IsInf(c.DecompGBps, 0) {
			return nil, fmt.Errorf("calibration rate overflow")
		}
		result[id] = c
	}
	return result, nil
}
