package vm

import (
	"fmt"
	"github.com/sarchlab/akita/v3/sim"
	"math"
)

var HookMigrationEpoch = &sim.HookPos{Name: "Native demand migration epoch stage"}
var HookEpochTranslationFailure = &sim.HookPos{Name: "Native epoch translation rejected"}

type EpochTranslationFailure struct {
	Req    *TranslationReq
	Reason string
}

// ValidateEvidence checks typed native evidence without executing a protocol or
// creating a prediction. Event origin/correlation is validated by its consumer.
func (s MigrationSnapshot) ValidateEvidence(now float64) error {
	if s.ProtocolRequestID == "" {
		return fmt.Errorf("missing actual protocol request identity")
	}
	t := s.Token
	if e := t.Validate(); e != nil {
		return e
	}
	unitPageSize := t.PageBytes
	if t.IsBatch() {
		unitPageSize = 4096
		if t.PageBytes != uint64(t.PageCount())*unitPageSize {
			return fmt.Errorf("invalid batch epoch page bytes")
		}
	}
	source := s.Source
	if !source.Valid || !source.Unified || source.PID != t.PID || source.VAddr != t.VAddr || source.PAddr != t.SourcePA || source.DeviceID != t.SourceGPU || source.PageSize != unitPageSize || s.SourceRetained == s.SourceReleased {
		return fmt.Errorf("invalid epoch committed source")
	}
	order := s.StageOrder()
	position := func(name string) int {
		for i, k := range order {
			if k == name {
				return i
			}
		}
		return -1
	}
	copyIndex, commitIndex, completeIndex := position("copy_complete"), position("committed"), position("complete")
	index := -1
	for i, k := range order {
		if k == s.Stage {
			index = i
		}
	}
	failed := s.Stage == "aborted" || s.Stage == "failed"
	if index < 0 && !failed {
		return fmt.Errorf("unknown epoch stage")
	}
	if failed && s.Failure == "" || !failed && s.Failure != "" {
		return fmt.Errorf("inconsistent epoch failure")
	}
	// A snapshot contains exactly the completed prefix, never future barriers.
	prefix := index + 1
	if failed {
		prefix = 0
		for _, k := range order {
			if _, ok := s.Times[k]; !ok {
				break
			}
			prefix++
		}
		if prefix < 1 || prefix > 2 {
			return fmt.Errorf("failure lacks a safe pre-control prefix")
		}
	}
	for i, k := range order {
		_, ok := s.Times[k]
		if ok != (i < prefix) {
			return fmt.Errorf("non-prefix epoch barrier %s", k)
		}
	}
	if failed {
		v, ok := s.Times["aborted"]
		if !ok || v < s.Times[order[prefix-1]] {
			return fmt.Errorf("invalid abort barrier")
		}
		if v2, ok := s.Times["failed"]; ok != (s.Stage == "failed") || ok && v2 < v {
			return fmt.Errorf("invalid failed terminal barrier")
		}
	} else {
		if _, ok := s.Times["aborted"]; ok {
			return fmt.Errorf("abort on successful epoch")
		}
		if _, ok := s.Times["failed"]; ok {
			return fmt.Errorf("failed barrier on successful epoch")
		}
	}
	last := float64(0)
	retired, hasRetired := s.Times["source_retired"]
	released, hasReleased := s.Times["source_released"]
	if s.SourceRetired != hasRetired || s.SourceReleased != hasReleased || s.SourceReleased && !s.SourceRetired || hasRetired && (index < copyIndex || retired < s.Times["copy_complete"] || !s.EarlyRestart && !s.PageSelective && index >= position("gpu_restarted") && retired > s.Times["gpu_restarted"]) || hasReleased && (index < commitIndex || released < s.Times["committed"] || index >= completeIndex && released > s.Times["complete"]) {
		return fmt.Errorf("invalid source lifetime barriers")
	}
	for i, k := range order {
		v, ok := s.Times[k]
		if !failed && i <= index && !ok {
			return fmt.Errorf("missing epoch barrier %s", k)
		}
		if ok {
			if math.IsNaN(v) || math.IsInf(v, 0) || v < last || v > now {
				return fmt.Errorf("invalid epoch time")
			}
			last = v
		}
	}
	for k, v := range s.Times {
		valid := k == "aborted" || k == "failed" || k == "source_retired" || k == "source_released" || s.EarlyRestart && (k == "early_restarted" || k == "early_receivers_ready")
		for _, o := range order {
			valid = valid || o == k
		}
		if !valid || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > now {
			return fmt.Errorf("invalid epoch timestamp field")
		}
	}
	if s.EarlyRestart {
		receivers, hasReceivers := s.Times["early_receivers_ready"]
		restart, hasRestart := s.Times["early_restarted"]
		joined := position("early_copy_joined")
		if hasReceivers && (index < position("isolated") || receivers < s.Times["isolated"]) || index >= position("copy_started") && (!hasReceivers || receivers > s.Times["copy_started"]) || hasRestart && (!hasReceivers || restart < receivers || index >= joined && restart > s.Times["early_copy_joined"]) || index >= joined && (!hasRestart || !s.SourceRetired) {
			return fmt.Errorf("incomplete early restart/copy join")
		}
	}
	if _, ok := s.Times[s.Stage]; !ok {
		return fmt.Errorf("missing current epoch time")
	}
	if prefix >= 2 && s.Pending == nil || prefix == 1 && s.Pending != nil {
		return fmt.Errorf("reserved destination missing")
	}
	if p := s.Pending; p != nil {
		if !p.Valid || !p.Unified || p.PID != t.PID || p.VAddr != t.VAddr || p.PAddr == 0 || p.PAddr%4096 != 0 || p.PAddr == t.SourcePA || p.DeviceID != t.DestinationGPU || p.PageSize != unitPageSize {
			return fmt.Errorf("invalid pending frame")
		}
	}
	if index >= copyIndex && s.Bytes != t.PageBytes || (failed || index >= 0 && index < copyIndex) && s.Bytes != 0 {
		return fmt.Errorf("invalid copy accounting")
	}
	p := s.Committed
	if !p.Valid || !p.Unified || p.PID != t.PID || p.VAddr != t.VAddr || p.PageSize != unitPageSize || p.IsMigrating != (!failed && s.Stage != "complete") {
		return fmt.Errorf("invalid committed mapping")
	}
	if index >= commitIndex {
		if s.Pending == nil || p.DeviceID != t.DestinationGPU || p.PAddr != s.Pending.PAddr || p.IsPinned != !(s.Stage == "complete" && s.SourceReleased) {
			return fmt.Errorf("invalid epoch commit")
		}
	} else if p.DeviceID != t.SourceGPU || p.PAddr != t.SourcePA {
		return fmt.Errorf("pending destination exposed")
	}
	return nil
}
