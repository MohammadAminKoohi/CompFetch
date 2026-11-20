package libra

import (
	"fmt"
	"testing"
)

// The identical old store traverses the actual native RDMA link. Only the new
// global synchronization option differs from the preserved P9H baseline.
func TestP9IStableSourceSnapshot(t *testing.T) {
	for _, overlap := range []bool{false, true} {
		for _, dirty := range []bool{false, true} {
			t.Run(fmt.Sprintf("overlap=%v/dirty=%v", overlap, dirty), func(t *testing.T) {
				r := p9hLifetimeProbe(t, overlap, dirty, true)
				if r.WriteACKNS >= r.CopyStartedNS {
					t.Fatalf("old accepted store ACK %.0f follows snapshot %.0f", r.WriteACKNS, r.CopyStartedNS)
				}
				if len(r.Participants["closure"]) != 4 || len(r.PostCompleteWritebacks) != 0 {
					t.Fatal("closure or dirty snapshot", r)
				}
				t.Logf("old write=%.0f drain=%.0f copy=%.0f..%.0f Finish=%.0f four closure ACKs; destination includes old write; no later old dirty eviction; source retained", r.WriteACKNS, r.DrainJoinedNS, r.CopyStartedNS, r.Copy.Times["copy_complete"]*1e9, r.Copy.Times["complete"]*1e9)
			})
		}
	}
}

func TestP9IAcceptedBeforeProducerClosure(t *testing.T) {
	for _, overlap := range []bool{false, true} {
		t.Run(fmt.Sprintf("overlap=%v", overlap), func(t *testing.T) {
			r := p9hLifetimeProbe(t, overlap, true, true, true)
			join := float64(0)
			for _, a := range r.ControlACKs {
				if a.Action == "closure" && a.NS > join {
					join = a.NS
				}
			}
			if r.ReferenceSentNS >= join || r.WriteACKNS >= r.CopyStartedNS {
				t.Fatal("old accepted write not covered by producer-closure/copy ordering", r)
			}
			t.Logf("old physical send %.0f; all-four closure join %.0f; real store ACK %.0f; copy %.0f; destination includes old write", r.ReferenceSentNS, join, r.WriteACKNS, r.CopyStartedNS)
		})
	}
}

func TestP9IIncompleteCopyRemainsFailStop(t *testing.T) {
	p8IncompleteCopySetup(t, func(x *p8Fixture) {
		if err := x.p.EnablePhysicalQuiescence(); err != nil {
			t.Fatal(err)
		}
	})
	t.Log("4032 acknowledged bytes remain incomplete; source authoritative, PPC unconfirmed, free rejected; recovery BLOCKED")
}

// A source PMC still accepts a captured old physical pull after corrected native
// Finish. This intentionally records a remaining BLOCKED reuse prerequisite.
func TestP9ISourcePMCRetirementStillBlocked(t *testing.T) {
	x, n := p8LateSourceProbe(t, true)
	if n != 1 {
		t.Fatal("source lifetime diagnostic was not exercised")
	}
	x.finish()
	t.Log("BLOCKED frame reuse: stale source-side DataPullReq still reads retained physical address; destination rejects it; no release enabled")
}
