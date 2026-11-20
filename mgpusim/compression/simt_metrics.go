package compression

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// SIMTDispatchMetrics reports observed residency and CU-boundary traffic.
// MeanResidentWaves is time-weighted over the dispatch residency span per used CU.
type SIMTDispatchMetrics struct {
	CUs, Waves, PeakResidentWaves                                                        int
	Cycles                                                                               uint64
	MeanResidentWaves, Seconds, PerCU_GBps                                               float64
	Instructions, ReadTransactions, WriteTransactions, ReadBytes, WriteBytes, DirtyBytes uint64
}

func SummarizeSIMT(stats []SIMTWaveStats, kernel string, inputBytes int, frequencyHz uint64) (SIMTDispatchMetrics, error) {
	var r SIMTDispatchMetrics
	type event struct {
		time  float64
		delta int
	}
	events := map[string][]event{}
	first, last, resFirst, resLast := math.Inf(1), 0.0, math.Inf(1), 0.0
	var area float64
	for _, s := range stats {
		if s.Kernel != kernel {
			continue
		}
		if s.Instructions == 0 || s.LastComplete < s.FirstIssue || s.ResidentEnd < s.ResidentStart {
			return r, fmt.Errorf("incomplete wavefront trace")
		}
		r.Waves++
		first = math.Min(first, float64(s.FirstIssue))
		last = math.Max(last, float64(s.LastComplete))
		a, b := float64(s.ResidentStart), float64(s.ResidentEnd)
		resFirst = math.Min(resFirst, a)
		resLast = math.Max(resLast, b)
		area += b - a
		events[s.CU] = append(events[s.CU], event{a, 1}, event{b, -1})
		r.Instructions += s.Instructions
		r.ReadTransactions += s.ReadTransactions
		r.WriteTransactions += s.WriteTransactions
		r.ReadBytes += s.ReadBytes
		r.WriteBytes += s.WriteBytes
		r.DirtyBytes += s.DirtyBytes
	}
	if r.Waves == 0 || frequencyHz == 0 || inputBytes <= 0 {
		return r, fmt.Errorf("empty dispatch or invalid dimensions")
	}
	r.CUs = len(events)
	r.Cycles = uint64(math.Round((last-first)*float64(frequencyHz))) + 1
	r.Seconds = float64(r.Cycles) / float64(frequencyHz)
	r.PerCU_GBps = float64(inputBytes) / (r.Seconds * float64(r.CUs) * 1e9)
	if resLast > resFirst {
		r.MeanResidentWaves = area / ((resLast - resFirst) * float64(r.CUs))
	}
	for _, es := range events {
		sort.Slice(es, func(i, j int) bool {
			if es[i].time == es[j].time {
				return es[i].delta < es[j].delta
			}
			return es[i].time < es[j].time
		})
		n := 0
		for _, e := range es {
			n += e.delta
			if n > r.PeakResidentWaves {
				r.PeakResidentWaves = n
			}
		}
	}
	return r, nil
}

func SIMTDecodeKernelName(compress string) string {
	return strings.TrimSuffix(compress, "_compress") + "_decompress"
}
