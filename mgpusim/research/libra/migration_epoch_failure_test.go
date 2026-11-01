package libra

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/sim"
)

// This is a fail-closed diagnostic, not a successful cancellation test. One
// actual destination ACK is corrupted on its real memory-controller port.
// The stock protocol has no copy-cancellation/recovery service.
func TestP7CIncompleteCopyRetainsSourceDiagnostic(t *testing.T) {
	x := p7cNew(t, 2, "native", nil)
	source := x.snapshot().Page
	corrupted := false
	for _, controller := range x.p.GPUs[1].MemControllers {
		for _, port := range controller.(sim.PortOwner).Ports() {
			port.AcceptHook(&hook{func(h sim.HookCtx) {
				if h.Pos != sim.HookPosPortMsgSend || corrupted {
					return
				}
				r, ok := h.Item.(*mem.WriteDoneRsp)
				if !ok || r.Dst.Component() != x.p.GPUs[1].PMC {
					return
				}
				if a := x.p.MigrationEpochs.Active(); a == nil || a.Stage != "copy_started" {
					return
				}
				corrupted = true
				r.RespondTo = "diagnostic-intentionally-corrupted-write-ack"
			}})
		}
	}
	op := x.issue(2, 0, pattern(1)[:64], false, x.now()+1)
	x.run()
	a := x.p.MigrationEpochs.Active()
	_, writes, copied, rejected := x.p.GPUs[1].PMC.InspectEpochCopy()
	if !corrupted || a == nil || a.Stage != "copy_started" || op.Completions != 0 || writes != 1 || copied != 4032 || rejected == 0 {
		t.Fatal("incomplete copy escaped native barrier", a, op.Completions, writes, copied, rejected)
	}
	if p := x.snapshot().Page; p.DeviceID != source.DeviceID || p.PAddr != source.PAddr {
		t.Fatal("failed copy published destination")
	}
	if e := x.p.Driver.CheckMemoryFailures(); e == nil {
		t.Fatal("unfinished migration reported success")
	}
	if e := x.p.MigrationEpochs.Abort(a.Token, "unsafe cancellation", float64(x.p.Engine.CurrentTime())); e == nil {
		t.Fatal("partial-copy destination released without cancellation barrier")
	}
	if _, e := x.p.MigrationEpochs.Begin(a.Token.PID, a.Token.VAddr, 2, "retry-without-cancel", float64(x.p.Engine.CurrentTime())); e == nil {
		t.Fatal("unfinished copy admitted replacement operation")
	}
	if e := x.p.Driver.FreeMemory(x.ctx, x.addr); e == nil {
		t.Fatal("source frame freed while copy outstanding")
	}
	out := x.live.Finish()
	if out.Complete {
		t.Fatal("incomplete capture marked complete")
	}
	t.Log("BLOCKED: post-copy cancellation/recovery unavailable; source owner retained; one legitimate write ACK outstanding; demand remains pending")
	if root := os.Getenv("LIBRA_P7_OUT"); root != "" {
		dir := filepath.Join(root, strings.ReplaceAll(t.Name(), "/", "_"))
		if e := os.MkdirAll(dir, 0755); e != nil {
			t.Fatal(e)
		}
		values := map[string]interface{}{"diagnostic.json": map[string]interface{}{"capability": "BLOCKED", "injection": "one real destination write ACK correlation corrupted", "epoch": a, "completed_demands": op.Completions, "outstanding_write_acks": writes, "acknowledged_bytes": copied, "rejected_acks": rejected, "shadow": out, "physical": x.r}}
		for name, v := range values {
			b, e := json.MarshalIndent(v, "", "  ")
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(filepath.Join(dir, name), append(b, '\n'), 0644); e != nil {
				t.Fatal(e)
			}
		}
		if e := os.WriteFile(filepath.Join(dir, "trace-incomplete.jsonl"), x.trace.Bytes(), 0644); e != nil {
			t.Fatal(e)
		}
	}
}
