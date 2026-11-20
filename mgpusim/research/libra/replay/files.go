package replay

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Publish creates a fresh output directory and leaves a visible incomplete/failure
// marker on errors or interruption. Success files appear only after full replay.
func Publish(ctx context.Context, cfg Config, out string) (Result, error) {
	if out == "" {
		return Result{}, fmt.Errorf("output directory required")
	}
	if err := os.Mkdir(out, 0755); err != nil {
		return Result{}, err
	}
	marker := map[string]interface{}{"version": Version, "evidence_class": cfg.Class(), "mode": cfg.Mode, "policy": cfg.Policy, "complete": false, "status": "INCOMPLETE"}
	write := func(name string, v interface{}) error {
		b, e := json.MarshalIndent(v, "", "  ")
		if e != nil {
			return e
		}
		return os.WriteFile(filepath.Join(out, name), append(b, '\n'), 0644)
	}
	if err := write("run.json", marker); err != nil {
		return Result{}, err
	}
	fail := func(r Result, err error) (Result, error) {
		marker["status"] = "FAIL"
		marker["error"] = err.Error()
		_ = write("run.json", marker)
		return r, err
	}
	if err := write("effective-config.json", cfg); err != nil {
		return fail(Result{}, err)
	}
	f, err := os.OpenFile(filepath.Join(out, "audit.partial.jsonl"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return fail(Result{}, err)
	}
	enc := json.NewEncoder(f)
	r, runErr := Run(ctx, cfg, func(a Audit) error { return enc.Encode(a) })
	closeErr := f.Close()
	if runErr != nil {
		return fail(r, runErr)
	}
	if closeErr != nil {
		return fail(r, closeErr)
	}
	if err = checkContext(ctx); err != nil {
		return fail(r, err)
	}
	if err = write("effective-config.json", r.Config); err != nil {
		return fail(r, err)
	}
	if err = write("metrics.partial.json", r); err != nil {
		return fail(r, err)
	}
	// Provenance is host metadata; it does not enter any policy or score.
	git := func(args ...string) string { b, _ := exec.Command("git", args...).Output(); return string(b) }
	marker["commit"] = git("rev-parse", "HEAD")
	marker["branch"] = git("branch", "--show-current")
	marker["dirty_status"] = git("status", "--short")
	marker["input_hashes"] = r.InputHashes
	marker["output_records"] = r.OutputRecords
	if err = os.Rename(filepath.Join(out, "audit.partial.jsonl"), filepath.Join(out, "audit.jsonl")); err != nil {
		return fail(r, err)
	}
	if err = os.Rename(filepath.Join(out, "metrics.partial.json"), filepath.Join(out, "metrics.json")); err != nil {
		return fail(r, err)
	}
	marker["complete"] = true
	marker["status"] = r.Status
	if err = write("run.json", marker); err != nil {
		return fail(r, err)
	}
	return r, nil
}
