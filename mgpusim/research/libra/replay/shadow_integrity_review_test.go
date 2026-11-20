package replay

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
)

// File integrity must cover the complete verification window, independently of
// shared live/replay algorithm parity. A buffered reader may retain old bytes.
func TestShadowReviewRejectsInputMutation(t *testing.T) {
	for _, which := range []string{"trace", "frames"} {
		t.Run(which, func(t *testing.T) {
			cfg, _, trace, frames, state := shadowFixture(t)
			dir := t.TempDir()
			tf, ff, mf := filepath.Join(dir, "trace.jsonl"), filepath.Join(dir, "frames.jsonl"), filepath.Join(dir, "capture.json")
			if e := os.WriteFile(tf, trace, 0644); e != nil {
				t.Fatal(e)
			}
			if e := os.WriteFile(ff, frames, 0644); e != nil {
				t.Fatal(e)
			}
			th, _ := Hash(tf)
			fh, _ := Hash(ff)
			m := ShadowManifest{Version: 1, Complete: true, Config: cfg, TraceSHA256: th, FrameSHA256: fh, State: state}
			b, e := json.Marshal(m)
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(mf, b, 0644); e != nil {
				t.Fatal(e)
			}
			mutated := false
			_, e = VerifyShadowFiles(context.Background(), mf, tf, ff, func(pipeline.Audit) error {
				if mutated {
					return nil
				}
				mutated = true
				path := tf
				if which == "frames" {
					path = ff
				}
				f, err := os.OpenFile(path, os.O_WRONLY, 0)
				if err != nil {
					return err
				}
				_, err = f.WriteAt([]byte("["), 0)
				closeErr := f.Close()
				if err != nil {
					return err
				}
				return closeErr
			})
			if !mutated {
				t.Fatal("mutation boundary was not exercised")
			}
			if e == nil {
				t.Fatal("accepted capture changed after initial hash check")
			}
		})
	}
}

func TestShadowReviewChecksBothBindingsForAliasedPaths(t *testing.T) {
	cfg := DefaultShadowConfig([]int{1, 2})
	s, e := NewShadowSession(context.Background(), cfg, nil)
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	data, mf := filepath.Join(dir, "empty.jsonl"), filepath.Join(dir, "capture.json")
	if e = os.WriteFile(data, nil, 0644); e != nil {
		t.Fatal(e)
	}
	h, _ := Hash(data)
	m := ShadowManifest{Version: 1, Complete: true, Config: cfg, TraceSHA256: "incorrect-trace-binding", FrameSHA256: h, State: s.State()}
	b, e := json.Marshal(m)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(mf, b, 0644); e != nil {
		t.Fatal(e)
	}
	if _, e = VerifyShadowFiles(context.Background(), mf, data, data, nil); e == nil {
		t.Fatal("same-path input silently bypassed trace binding")
	}
}
