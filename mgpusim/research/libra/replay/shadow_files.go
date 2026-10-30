package replay

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"reflect"

	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
)

// ShadowManifest binds the complete authentic trace and causal sidecar. It is
// published only after simulation/collection success. Partial captures cannot
// serve as successful replay evidence.
type ShadowManifest struct {
	Version     int          `json:"version"`
	Complete    bool         `json:"complete"`
	Config      ShadowConfig `json:"config"`
	TraceSHA256 string       `json:"trace_sha256"`
	FrameSHA256 string       `json:"frame_sha256"`
	State       ShadowState  `json:"state"`
}

// ReplayShadow is the narrow P6 adapter for the exact P7 causal envelope. It
// reuses the strict P3 parser, original MMP and pipeline's common streaming path.
// There is no counterfactual model, fake outcome, sorting or future lookahead.
func ReplayShadow(ctx context.Context, cfg ShadowConfig, trace, frames io.Reader, sink func(pipeline.Audit) error) (ShadowState, error) {
	s, err := NewShadowSession(ctx, cfg, sink)
	if err != nil {
		return ShadowState{}, err
	}
	br := bufio.NewReaderSize(frames, 512*1024)
	err = lt.Read(trace, func(r lt.Record) error {
		if err := checkContext(ctx); err != nil {
			return err
		}
		line, err := br.ReadSlice('\n')
		if err != nil {
			return fmt.Errorf("frame %d truncated/missing/oversized: %w", r.EventID, err)
		}
		var f ShadowFrame
		if err = decodeStrictBytes(line, &f); err != nil {
			return fmt.Errorf("frame %d: %w", r.EventID, err)
		}
		if f.Version != 1 || !reflect.DeepEqual(f.Record, r) {
			return fmt.Errorf("frame %d does not match authentic record", r.EventID)
		}
		learningStage := false
		_, err = s.Push(r, func(stage string, _ lt.Record) ([]Operation, error) {
			switch stage {
			case "before":
				return f.Before, nil
			case "after_learning":
				learningStage = true
				return f.AfterLearning, nil
			default:
				if !learningStage && len(f.AfterLearning) != 0 {
					return nil, fmt.Errorf("unused after-learning evidence")
				}
				return f.After, nil
			}
		})
		return err
	})
	if err == nil {
		if _, e := br.ReadByte(); e != io.EOF {
			err = fmt.Errorf("extra frame or trailing invalid data")
		}
	}
	return s.State(), err
}

// VerifyShadowFiles requires a complete hash-bound capture, then compares all
// final component state and the exact audit digest, not just decision counts.
func VerifyShadowFiles(ctx context.Context, manifest, trace, frames string, sink func(pipeline.Audit) error) (ShadowState, error) {
	var m ShadowManifest
	if err := DecodeStrict(manifest, &m); err != nil {
		return ShadowState{}, err
	}
	if m.Version != 1 || !m.Complete {
		return ShadowState{}, fmt.Errorf("incomplete shadow manifest")
	}
	// Check each named binding even when callers accidentally alias paths.
	// Recheck after replay: readers may buffer a prefix before an input changes.
	checkBindings := func() error {
		for _, input := range []struct{ path, expected string }{{trace, m.TraceSHA256}, {frames, m.FrameSHA256}} {
			h, err := Hash(input.path)
			if err != nil || h != input.expected {
				return fmt.Errorf("shadow capture hash mismatch: %s", input.path)
			}
		}
		return nil
	}
	if err := checkBindings(); err != nil {
		return ShadowState{}, err
	}
	t, err := os.Open(trace)
	if err != nil {
		return ShadowState{}, err
	}
	defer t.Close()
	f, err := os.Open(frames)
	if err != nil {
		return ShadowState{}, err
	}
	defer f.Close()
	s, err := ReplayShadow(ctx, m.Config, t, f, sink)
	if err == nil && !reflect.DeepEqual(s, m.State) {
		err = fmt.Errorf("live/offline state or audit parity mismatch")
	}
	if err == nil {
		err = checkBindings()
	}
	return s, err
}
