package libra

import (
	"bytes"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"testing"
)

// Controlled real CU accesses and original MMP/PPC/native execution. These
// synthetic trigger inputs are mechanism tests, never real-kernel speedups.
func TestP8TMaintenanceHandoffAndDominantOwner(t *testing.T) {
	for _, mode := range []string{"no_maintenance", "paper_handoff", "paper_owner_continues", "coupled_diagnostic"} {
		t.Run(mode, func(t *testing.T) {
			x := p8New(t, "epoch-counter")
			x.train(1, 0, x.u, 128, false)
			x.train(2, 0, x.q, 96, false)
			x.read(2, 0, x.stridePage, 0)
			var last lt.Record
			if err := lt.Read(bytes.NewReader(x.trace.Bytes()), func(r lt.Record) error { last = r; return nil }); err != nil {
				t.Fatal(err)
			}
			key := ppc.PageKey{PID: uint64(x.pid), VPN: uint64(x.u) / 4096}
			s, _ := x.c.PPC.Snapshot(key)
			if s.Demands[1].Value == nil || *s.Demands[1].Value != 128 {
				t.Fatal("source evidence not causal128", s)
			}
			if mode != "no_maintenance" {
				cause := mmp.Cause{ID: "controlled-maintenance", Sequence: last.EventID, TimeS: last.Time}
				var err error
				if mode == "coupled_diagnostic" {
					err = x.c.Maintenance(1, cause, false, true)
				} else {
					err = x.c.PPCMaintenance(1, cause, true)
				}
				if err != nil {
					t.Fatal(err)
				}
				s, _ = x.c.PPC.Snapshot(key)
				if *s.Demands[1].Value != 64 {
					t.Fatal("source not decayed", s)
				}
			}
			if mode == "paper_owner_continues" {
				x.read(1, 0, x.u, 256)
			}
			x.armed = true
			x.armGPU = 2
			x.armCU = 0
			x.armVA = uint64(x.stridePage)
			x.read(2, 0, x.stridePage, 64)
			want := uint64(0)
			if mode == "paper_handoff" {
				want = 1
			}
			if x.executor.Stats().Migrations != want {
				t.Fatal("wrong original policy response", mode, x.executor.Stats())
			}
			if want == 1 {
				h := x.p.MigrationEpochs.History()[0]
				if h.Bytes != 4096 || !h.SourceRetained || !h.Committed.IsPinned || h.Committed.DeviceID != 2 || x.c.PPC.SnapshotStats().Confirmed != 1 {
					t.Fatal("not native physical completion", h)
				}
				remote := len(x.events(0, isRemote))
				x.read(2, 1, x.u, 128)
				if len(x.events(0, isRemote)) != remote {
					t.Fatal("later data not local")
				}
			}
			x.finish()
			assertUnifiedReplay(t, x)
		})
	}
}

func TestP8TSaturatedWayHandoff(t *testing.T) {
	x := p8New(t, "epoch-counter")
	x.train(1, 0, x.u, 260, false)
	x.train(2, 0, x.q, 192, false)
	x.read(2, 0, x.stridePage, 0)
	source := mmp.Source{GPU: 1, CU: 0, PID: uint64(x.pid)}
	count, proof := x.c.MMP.ReadAccessEstimate(source, 0)
	if count == nil || *count != 255 || proof == nil || x.c.Estimator.Snapshot().SaturationLost == 0 {
		t.Fatal("saturation evidence absent")
	}
	var last lt.Record
	if err := lt.Read(bytes.NewReader(x.trace.Bytes()), func(r lt.Record) error { last = r; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := x.c.PPCMaintenance(1, mmp.Cause{ID: "saturated-owner-aging", Sequence: last.EventID, TimeS: last.Time}, true); err != nil {
		t.Fatal(err)
	}
	state, _ := x.c.PPC.Snapshot(ppc.PageKey{PID: uint64(x.pid), VPN: uint64(x.u) / 4096})
	if *state.Demands[1].Value != 127 || !x.c.MMP.MonitorValid(proof.Token) {
		t.Fatal("aging changed generation or wrong saturated estimate", state)
	}
	x.armed = true
	x.armGPU = 2
	x.armCU = 0
	x.armVA = uint64(x.stridePage)
	x.read(2, 0, x.stridePage, 64)
	if x.executor.Stats().Migrations != 1 || x.executor.Stats().MigrationBytes != 4096 {
		t.Fatal("decayed saturated estimate failed causal handoff", x.executor.Stats())
	}
	x.read(2, 1, x.u, 128)
	x.finish()
	assertUnifiedReplay(t, x)
}
