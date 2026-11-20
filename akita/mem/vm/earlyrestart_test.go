package vm

import "testing"

// Authority tests supply controlled predicates. Full native integration must
// separately prove those predicates using real queues, cache data and ACKs.
func TestP10GIsolationRequiresCutAndSurvivesUnrelatedTraffic(t *testing.T) {
	for _, breakFence := range []bool{false, true} {
		t.Run(map[bool]string{false: "valid", true: "invalidated"}[breakFence], func(t *testing.T) {
			_, m := epochAuthority(t, 8)
			idle, clean, protected, sourceDone := false, false, true, false
			if m.EnablePhysicalQuiescence(func() bool { return idle }) != nil || m.EnableLifecycle(func(MigrationToken) bool { return sourceDone }) != nil ||
				m.EnableEarlyRestart(func(MigrationToken) bool { return clean }, func(MigrationToken) bool { return protected }) != nil {
				t.Fatal("cold setup")
			}
			k, err := m.Begin(1, 4096, 2, "controlled-early-native", 0)
			if err != nil {
				t.Fatal(err)
			}
			if m.BindProtocol(k, "actual-protocol-root") != nil {
				t.Fatal("protocol binding")
			}
			p := epochPage(1)
			p.DeviceID, p.PAddr = 2, 50*4096
			if m.Reserve(k, p, 1) != nil || m.StartSynchronization(k) != nil || m.Advance(k, "drained", 2, 0) != nil || m.Advance(k, "invalidated", 3, 0) != nil {
				t.Fatal("ordered pre-cut setup")
			}
			if m.CertifySourceIsolation(k, 3) == nil {
				t.Fatal("non-idle dirty cut certified")
			}
			idle = true
			if m.CertifySourceIsolation(k, 3) == nil {
				t.Fatal("dirty cut certified")
			}
			clean = true
			bad := k
			bad.Allocation++
			if m.CertifySourceIsolation(bad, 3) == nil || m.Advance(k, "isolated", 3, 0) == nil {
				t.Fatal("wrong lifetime or bypass accepted")
			}
			if err = m.CertifySourceIsolation(k, 4); err != nil {
				t.Fatal(err)
			}
			if m.CertifySourceIsolation(k, 4) == nil || m.JoinEarlyCopy(k, 4) == nil {
				t.Fatal("duplicate cut or incomplete early-copy join accepted")
			}
			idle = false // unrelated B traffic is now active; old-A fences remain installed
			if err = m.RecordEarlyReceiverJoin(k, 5); err != nil {
				t.Fatal(err)
			}
			if err = m.Advance(k, "copy_started", 6, 0); err != nil {
				t.Fatal(err)
			}
			if breakFence {
				protected = false
				if m.Advance(k, "copy_complete", 7, 4096) == nil {
					t.Fatal("broken isolation allowed copy completion")
				}
				protected = true
				if m.Advance(k, "copy_complete", 8, 4096) == nil || m.RetireSource(k, 8) == nil {
					t.Fatal("transient idle repaired a broken certificate")
				}
				return
			}
			if m.Advance(k, "copy_complete", 7, 4032) == nil {
				t.Fatal("short copy accepted")
			}
			if err = m.Advance(k, "copy_complete", 7, 4096); err != nil {
				t.Fatal(err)
			}
			if m.RetireSource(k, 7) == nil {
				t.Fatal("unreturned source pulls ignored")
			}
			sourceDone = true
			if err = m.RetireSource(k, 8); err != nil {
				t.Fatal(err)
			}
			if m.JoinEarlyCopy(k, 8) == nil {
				t.Fatal("missing restart ACK join bypassed")
			}
			if _, err = m.Commit(k, 8); err == nil {
				t.Fatal("commit before restart/copy join")
			}
			if err = m.RecordEarlyRestartJoin(k, 8); err != nil {
				t.Fatal(err)
			}
			if m.RecordEarlyRestartJoin(k, 8) == nil {
				t.Fatal("duplicate restart join")
			}
			if err = m.JoinEarlyCopy(k, 8); err != nil {
				t.Fatal(err)
			}
			if _, err = m.Commit(k, 9); err != nil {
				t.Fatal(err)
			}
			n := 0
			if err = m.ReleaseSource(k, 9, func() { n++ }); err != nil {
				t.Fatal(err)
			}
			if m.ReleaseSource(k, 9, func() { n++ }) == nil || n != 1 {
				t.Fatal("double release")
			}
			s, err := m.Finish(k, 10)
			if err != nil || s.ValidateEvidence(10) != nil || !s.EarlyRestart || s.Committed.IsPinned || !s.SourceReleased {
				t.Fatal("terminal evidence", err, s.ValidateEvidence(10))
			}
		})
	}
}
