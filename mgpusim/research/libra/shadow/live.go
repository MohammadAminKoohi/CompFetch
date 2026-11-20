// Package shadow connects authentic P3 callbacks to the original MMP/estimator/
// PPC during serial simulation. It has no action executor or simulator mutation.
package shadow

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"github.com/sarchlab/mgpusim/v3/research/libra/replay"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
)

// Config is opt-in. Provider, if set, must be a read-only serial-thread snapshot
// or explicitly controlled diagnostic. It must never issue simulator work.
type Config struct {
	Enabled              bool
	Runtime              replay.ShadowConfig
	MaxLinks             uint64
	Trace, Frames, Audit io.Writer
	Context              context.Context
	Provider             func(string, lt.Record) ([]replay.Operation, error)
}

type Live struct {
	collector *lt.Collector
	session   *replay.ShadowSession
	err       error
	frames    uint64
}

// Attach does nothing in OFF mode; no predictor allocation or hooks are added.
func Attach(p *runner.Platform, cfg Config) (*Live, error) {
	if !cfg.Enabled {
		return nil, nil
	}
	if cfg.Trace == nil || cfg.Frames == nil || cfg.Audit == nil || cfg.Context == nil {
		return nil, fmt.Errorf("shadow requires bounded capture/audit outputs and context")
	}
	if len(cfg.Runtime.PPC.GPUs) != len(p.GPUs) {
		return nil, fmt.Errorf("shadow GPU set differs from platform")
	}
	for i, g := range cfg.Runtime.PPC.GPUs {
		if g != i+1 {
			return nil, fmt.Errorf("require actual platform GPU identifiers 1..N")
		}
	}
	l := &Live{}
	enc := json.NewEncoder(cfg.Audit)
	var err error
	l.session, err = replay.NewShadowSession(cfg.Context, cfg.Runtime, func(a pipeline.Audit) error { return enc.Encode(a) })
	if err != nil {
		return nil, err
	}
	frames := json.NewEncoder(cfg.Frames)
	l.collector, err = lt.Attach(p, lt.Config{Enabled: true, MaxRecords: cfg.Runtime.Trace.MaxRecords, MaxLinks: cfg.MaxLinks, Writer: cfg.Trace, OnRecord: func(r lt.Record) error {
		if l.err != nil {
			return l.err
		}
		f, e := l.session.Push(r, cfg.Provider)
		if e == nil {
			e = frames.Encode(f)
		}
		if e != nil {
			l.err = e
			return e
		}
		l.frames++
		return nil
	}})
	return l, err
}

// State is a read-only snapshot, available even inside a diagnostic provider.
// It does not call the collector or acquire simulator component locks.
func (l *Live) State() replay.ShadowState { return l.session.State() }

type Result struct {
	Enabled  bool               `json:"enabled"`
	Complete bool               `json:"complete"`
	Error    string             `json:"error"`
	Frames   uint64             `json:"frames"`
	Trace    lt.Summary         `json:"trace"`
	State    replay.ShadowState `json:"state"`
}

// Finish must be called outside the callback after simulation has stopped.
func (l *Live) Finish() Result {
	if l == nil {
		return Result{Complete: true}
	}
	t, err := l.collector.Finish()
	if l.err == nil {
		l.err = err
	}
	if l.err == nil {
		l.err = l.session.ValidateEnd()
	}
	r := Result{Enabled: true, Complete: t.Complete && l.err == nil && l.frames == t.Recorded, Frames: l.frames, Trace: t, State: l.State()}
	if l.err != nil {
		r.Error = l.err.Error()
	}
	return r
}
