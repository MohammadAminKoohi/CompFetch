package libra

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
)

// Controlled inputs/cancellation isolate the original PPC argmax connection.
// This is NOT a real-kernel counter/trigger/performance result. Real CU traffic,
// the actual original MMP prediction and native four-GPU copy path are used.
func TestP9GOriginalPPCNonRequesterDestination(t *testing.T) {
	for _, cfg := range []struct{ dirty, quiescence, lifecycle, early, selective bool }{{false, false, false, false, false}, {true, false, false, false, false}, {false, true, false, false, false}, {true, true, false, false, false}, {false, true, true, false, false}, {true, true, true, false, false}, {false, true, true, true, false}, {true, true, true, true, false}, {false, true, true, false, true}, {true, true, true, false, true}} {
		dirty, quiescence := cfg.dirty, cfg.quiescence
		name := fmt.Sprintf("dirty=%v", dirty)
		if quiescence {
			name = "physical-quiescence/" + name
		}
		if cfg.lifecycle {
			name = "lifecycle/" + name
		}
		if cfg.early {
			name = "early-cut/" + name
		}
		if cfg.selective {
			name = "page-selective/" + name
		}
		t.Run(name, func(t *testing.T) {
			mode := "epoch"
			if cfg.lifecycle {
				mode = "lifecycle"
			}
			x := p8NewPlatformGPUs(t, mode, 4, nil)
			if cfg.selective {
				if err := x.p.EnablePageSelective(); err != nil {
					t.Fatal(err)
				}
			}
			if cfg.early {
				if err := x.p.EnableEarlyRestart(); err != nil {
					t.Fatal(err)
				}
			}
			if quiescence && !cfg.lifecycle {
				if err := x.p.EnablePhysicalQuiescence(); err != nil {
					t.Fatal(err)
				}
			}
			x.addr = x.u
			if err := x.p.MigrationEpochs.EnableRestartOverlap(); err != nil {
				t.Fatal(err)
			}
			x.train(1, 0, x.target, 28, true)
			x.train(1, 1, x.u, 4, true)
			// Prior genuine CU reads with an explicitly controlled demand-proxy trigger.
			// Cancel its original proposal before issue, retaining observed GPU3 demand.
			x.train(3, 0, x.peerTraining, 100, false)
			x.read(3, 0, x.u, 0)
			x.cancelBeforeIssue = true
			x.armed = true
			x.armGPU = 3
			x.armCU = 0
			x.armVA = uint64(x.u)
			x.read(3, 0, x.u, 64)
			x.cancelBeforeIssue = false
			x.read(4, 5, x.u, 0)
			expected := pattern(1)
			if dirty {
				expected = pattern(2)
				for off := 0; off < 4096; off += 64 {
					x.fixture.access(1, uint64(off), expected[off:off+64], true)
				}
			}
			x.train(2, 0, x.q, 28, false)
			x.read(2, 0, x.stridePage, 0)
			x.r.Initial = x.snapshot()
			start := len(x.r.Events)
			free := map[int]uint64{}
			for gpu := 1; gpu <= 4; gpu++ {
				n, ok := x.p.Driver.AvailablePages(gpu)
				if !ok {
					t.Fatal("capacity")
				}
				free[gpu] = n
			}
			pendingAfterCommit := false
			x.p.Engine.AcceptHook(&hook{func(h sim.HookCtx) {
				if h.Pos != sim.HookPosAfterEvent {
					return
				}
				history := x.p.MigrationEpochs.History()
				if len(history) != 1 || history[0].Stage != "complete" {
					return
				}
				page, ok := x.c.PPC.Snapshot(ppc.PageKey{PID: uint64(x.pid), VPN: uint64(x.u) / 4096})
				if ok && page.Pending != nil {
					if page.Owner == nil || *page.Owner != 1 {
						t.Fatal("PPC confirmed before requester grant", page)
					}
					pendingAfterCommit = true
				}
			}})
			x.armed = true
			x.armGPU = 2
			x.armCU = 0
			x.armVA = uint64(x.stridePage)
			x.read(2, 0, x.stridePage, 64)
			stats := x.executor.Stats()
			if stats.Migrations != 1 || stats.MigrationBytes != 4096 {
				t.Fatal("selected non-requester migration not executed", stats, x.c.PPC.SnapshotStats())
			}
			h := x.handoffs[len(x.handoffs)-1]
			var original *ppc.Decision
			for i := range h.Batch.Entries {
				d := &h.Batch.Entries[i]
				if d.Request.Page.VPN == uint64(x.u)/4096 {
					original = d
				}
			}
			if original == nil || original.Action != ppc.Migrate || original.Request.Event.GPU != 2 || original.To != 3 || !original.NeedsRequesterMapping || *original.UsedRequesterEstimate != 28 {
				t.Fatal("original argmax/requester lost", original)
			}
			history := x.p.MigrationEpochs.History()
			if len(history) != 1 {
				t.Fatal("native history", history)
			}
			native := history[0]
			if native.ActionID != original.ID || native.Token.SourceGPU != 1 || native.Token.DestinationGPU != 3 || native.Committed.DeviceID != 3 || native.Committed.IsPinned == cfg.lifecycle || native.SourceRetained == cfg.lifecycle || cfg.lifecycle && (!native.SourceRetired || !native.SourceReleased) {
				t.Fatal("native destination/identity", native)
			}
			state, ok := x.c.PPC.Snapshot(original.Request.Page)
			if !ok || state.Owner == nil || *state.Owner != 3 || state.Pending != nil || state.Mappings[2] != state.Revision {
				t.Fatal("owner or requester mapping not confirmed", state)
			}
			type receipt struct {
				Stage    string
				TimeS    float64
				Handoff  *pipeline.Handoff
				Decision *ppc.Decision
				Request  *struct{ Requester, Destination uint64 }
				Response *struct{ Visibility *vm.VisibilityToken }
			}
			var confirmed *receipt
			dec := json.NewDecoder(bytes.NewReader(x.audit.Bytes()))
			for dec.More() {
				var a receipt
				if err := dec.Decode(&a); err != nil {
					t.Fatal(err)
				}
				if a.Stage == "confirmed" && a.Decision.ID == original.ID {
					copy := a
					confirmed = &copy
				}
			}
			if confirmed == nil || !reflect.DeepEqual(*confirmed.Decision, *original) || !reflect.DeepEqual(confirmed.Handoff.Prediction, h.Prediction) || confirmed.Request.Requester != 2 || confirmed.Request.Destination != 3 || confirmed.Response.Visibility == nil {
				t.Fatal("original object or remote receipt missing", confirmed)
			}
			req := &vm.TranslationReq{PID: x.pid, VAddr: uint64(x.u), DeviceID: 2}
			if !x.p.DemandVisibility.Validate(req, confirmed.Response.Visibility) || confirmed.Response.Visibility.Owner != 3 || !pendingAfterCommit || confirmed.TimeS < native.Times["complete"]+31e-9 {
				t.Fatal("false local/early grant", confirmed)
			}
			for gpu := 1; gpu <= 4; gpu++ {
				n, _ := x.p.Driver.AvailablePages(gpu)
				want := free[gpu]
				if gpu == 1 && cfg.lifecycle {
					want++
				}
				if gpu == 3 {
					want--
				}
				if n != want {
					t.Fatal("wrong destination capacity", gpu, n, want)
				}
			}
			validate := validateCopyWithRelease
			if cfg.selective {
				validate = validateSelectiveCopyWithRelease
			}
			validate(t, x.fixture, start, expected, func(e event) bool {
				return e.Type == "*vm.PageActionRsp" && e.Action == "send" && e.RspTo == native.Token.RequestID
			})
			// Fresh lines prove requester2 remains remote, selected GPU3 is local.
			read := func(gpu int, off uint64) {
				op := p3Issue(x.fixture, gpu, 0, x.u, off, x.now()+1)
				op.Expected = append([]byte(nil), expected[off:off+64]...)
				x.run()
				x.verifyOp(op)
			}
			before := len(x.r.Events)
			read(2, 1024)
			if len(x.events(before, isRemote)) != 1 {
				t.Fatal("requester incorrectly local")
			}
			before = len(x.r.Events)
			read(3, 1536)
			if len(x.events(before, isRemote)) != 0 {
				t.Fatal("selected destination not local")
			}
			read(1, 1600)
			read(4, 1664)
			x.fixture.readPage(3, expected)
			x.finish()
		})
	}
}
