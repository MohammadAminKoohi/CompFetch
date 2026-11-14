package vm

import "testing"

// Controlled predicates test the authority only. Native evidence must separately
// prove them using real accepted parents, write acknowledgments and copy data.
func TestP10KSelectiveCertificateRequiresPageLifetime(t *testing.T) {
	for _, broken := range []bool{false, true} {
		t.Run(map[bool]string{false: "valid", true: "broken"}[broken], func(t *testing.T) {
			_, m := epochAuthority(t, 8)
			idle, clean, protected, copyDone := false, false, true, false
			if m.EnablePhysicalQuiescence(func() bool { return false }) != nil || m.EnableLifecycle(func(MigrationToken) bool { return copyDone }) != nil || m.EnablePageSelective(func(MigrationToken) bool { return idle }, func(MigrationToken) bool { return clean }, func(MigrationToken) bool { return protected }) != nil {
				t.Fatal("cold setup")
			}
			k, e := m.Begin(1, 4096, 2, "page-native", 0)
			if e != nil {
				t.Fatal(e)
			}
			if m.BindProtocol(k, "protocol-root") != nil {
				t.Fatal("root")
			}
			p := epochPage(1)
			p.DeviceID, p.PAddr = 2, 50*4096
			if m.Reserve(k, p, 1) != nil || m.StartSynchronization(k) != nil || m.Advance(k, "drained", 2, 0) != nil || m.Advance(k, "invalidated", 3, 0) != nil {
				t.Fatal("ordering")
			}
			if m.CertifySourceIsolation(k, 3) == nil {
				t.Fatal("accepted outstanding A")
			}
			idle = true
			if m.CertifySourceIsolation(k, 3) == nil {
				t.Fatal("accepted dirty A")
			}
			clean = true
			bad := k
			bad.Mapping++
			if m.CertifySourceIsolation(bad, 3) == nil {
				t.Fatal("wrong generation")
			}
			if e = m.CertifySourceIsolation(k, 4); e != nil {
				t.Fatal(e)
			}
			if m.Advance(k, "copy_started", 5, 0) != nil {
				t.Fatal("copy")
			}
			if broken {
				protected = false
				if m.Advance(k, "copy_complete", 6, 4096) == nil {
					t.Fatal("broken fence")
				}
				protected = true
				if m.Advance(k, "copy_complete", 7, 4096) == nil {
					t.Fatal("repaired broken certificate")
				}
				return
			}
			if m.Advance(k, "copy_complete", 6, 4032) == nil || m.Advance(k, "copy_complete", 6, 4096) != nil {
				t.Fatal("copy bytes")
			}
			if m.RetireSource(k, 6) == nil {
				t.Fatal("outstanding source pulls")
			}
			copyDone = true
			idle = false
			if m.RetireSource(k, 6) == nil {
				t.Fatal("late physical A")
			}
			idle = true
			if m.RetireSource(k, 7) != nil {
				t.Fatal("retire")
			}
			if _, e = m.Commit(k, 8); e != nil {
				t.Fatal(e)
			}
			n := 0
			if m.ReleaseSource(k, 8, func() { n++ }) != nil || m.ReleaseSource(k, 8, func() { n++ }) == nil || n != 1 {
				t.Fatal("release")
			}
			s, e := m.Finish(k, 9)
			if e != nil || s.ValidateEvidence(9) != nil || !s.PageSelective || s.EarlyRestart {
				t.Fatal("evidence", e, s.ValidateEvidence(9))
			}
		})
	}
}
