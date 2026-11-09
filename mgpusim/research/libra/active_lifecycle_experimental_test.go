//go:build libra_active_lifecycle_experimental

package libra

import "testing"

// Original strict requirements, now exercised through P9J's supported lifecycle.
// Recovery still deliberately fails; retirement/repeated assertions are retained.
func TestP8FRequireRetiredPhysicalReferences(t *testing.T) {
	x, old := p8CleanMove(t, true, true)
	start := len(x.r.Events)
	x.schedule(x.now()+1, func() {
		old.SendTime = x.p.Engine.CurrentTime()
		if e := old.Src.Send(old); e != nil {
			t.Fatal(e)
		}
	})
	x.run()
	replies := len(x.events(start, func(e event) bool {
		return e.Action == "send" && e.Type == "*pagemigrationcontroller.DataPullRsp" && e.ID == old.ID
	}))
	x.finish()
	if replies != 0 {
		t.Fatalf("BLOCKED: old physical reference still reaches retained source after commit: replies=%d; no safe reclamation proof", replies)
	}
}

func TestP8FRequireRepeatedMigration(t *testing.T) {
	x, _ := p8CleanMove(t, true, true)
	x.read(1, 0, x.u, 0)
	x.finish()
	if p := x.snapshot().Page; p.DeviceID != 1 || len(x.p.MigrationEpochs.History()) != 2 {
		t.Fatalf("BLOCKED: second movement unavailable: owner=%d pinned=%v migrations=%d; no unsafe unpinning", p.DeviceID, p.IsPinned, len(x.p.MigrationEpochs.History()))
	}
}

func TestP8FRequirePostControlRecovery(t *testing.T) {
	x := p8IncompleteCopySetup(t, nil, "lifecycle")
	if a := x.p.MigrationEpochs.Active(); a != nil {
		t.Fatalf("BLOCKED: no post-control recovery/cancellation: stage=%s PPC confirmations=%d pending=%d; retained resources, explicit incomplete result", a.Stage, x.c.PPC.SnapshotStats().Confirmed, x.c.PPC.SnapshotStats().Pending)
	}
}
