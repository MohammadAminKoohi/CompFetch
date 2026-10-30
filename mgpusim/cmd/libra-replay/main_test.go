package main

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/sarchlab/mgpusim/v3/research/libra/replay"
	"os"
	"path/filepath"
	"testing"
)

func TestCLIRejectsInvalidAndCancelledRuns(t *testing.T) {
	for _, args := range [][]string{{"--unknown"}, {"--trigger", "far_fault"}, {"--policy", "grit"}, {"extra"}} {
		var out, err bytes.Buffer
		if code := run(context.Background(), args, &out, &err); code == 0 || out.Len() != 0 {
			t.Fatal("invalid CLI success", args, code, out.String())
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out, err bytes.Buffer
	path := filepath.Join(t.TempDir(), "interrupted")
	if code := run(ctx, []string{"--out", path}, &out, &err); code == 0 {
		t.Fatal("cancelled CLI succeeded")
	}
	if _, e := os.Stat(filepath.Join(path, "metrics.json")); !os.IsNotExist(e) {
		t.Fatal("cancelled CLI published metrics")
	}
}
func TestCLIEffectiveConfigAndFlagOverride(t *testing.T) {
	dir := t.TempDir()
	s := replay.SyntheticScenarios()[0]
	fixture := filepath.Join(dir, "fixture.json")
	b, e := json.Marshal(s.Fixture)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(fixture, b, 0644); e != nil {
		t.Fatal(e)
	}
	cfg := replay.DefaultConfig()
	cfg.Mode = "synthetic_fixture"
	cfg.InputOrigin = "synthetic_fixture"
	cfg.Fixture = fixture
	cfg.Evidence = "synthetic_counter_threshold"
	config := filepath.Join(dir, "config.json")
	b, _ = json.Marshal(cfg)
	if e = os.WriteFile(config, b, 0644); e != nil {
		t.Fatal(e)
	}
	var out, err bytes.Buffer
	destination := filepath.Join(dir, "run")
	code := run(context.Background(), []string{"--config", config, "--candidate-budget", "2", "--out", destination}, &out, &err)
	if code != 0 {
		t.Fatal(code, err.String())
	}
	var actual replay.Config
	if e = replay.DecodeStrict(filepath.Join(destination, "effective-config.json"), &actual); e != nil {
		t.Fatal(e)
	}
	if actual.Components == nil || actual.Components.MMP.DepthThresholdPercent != 50 {
		t.Fatal("effective component defaults/threshold missing", actual.Components)
	}
	if actual.Budget != 2 || actual.Fixture != fixture || actual.Evidence != cfg.Evidence {
		t.Fatal("config default silently overwritten", actual)
	}
	if code = run(context.Background(), []string{"--config", config, "--out", destination}, &out, &err); code == 0 {
		t.Fatal("existing output overwritten")
	}
}
