//go:build libra_retirement_experimental

package libra

import "testing"

// These assertions evaluate the CURRENT candidate boundary (native Finish and
// all-four control ACKs), not an implemented retirement certificate. They must
// fail until an actual later, source-linked retirement/release proof exists.
// Normal diagnostic PASS is never reported as new reclamation capability PASS.
func TestP9HRequireReferenceRetirement(t *testing.T) {
	r := p9hLifetimeProbe(t, false)
	t.Run("B_delayed_physical_write", func(t *testing.T) {
		if r.WriteACKNS > r.Copy.Times["complete"]*1e9 {
			t.Fatalf("BLOCKED: all native ACKs/Finish do not retire old write %s: ACK %.0fns > Finish %.0fns", r.PhysicalWriteID, r.WriteACKNS, r.Copy.Times["complete"]*1e9)
		}
	})
	t.Run("C_post_flush_dirty_writeback", func(t *testing.T) {
		if len(r.PostCompleteWritebacks) != 0 {
			t.Fatalf("BLOCKED: old-frame dirty writeback reaches DRAM at%.0fns after native Finish%.0fns; cannot release/reuse using this boundary", r.PostCompleteWritebacks[0].NS, r.Copy.Times["complete"]*1e9)
		}
	})
	t.Run("D_four_holders", func(t *testing.T) {
		if len(r.Participants["rdma_restart"]) != 4 {
			t.Fatal("native participants missing")
		}
		if r.Copy.SourceRetained || len(r.PostCompleteWritebacks) != 0 {
			t.Fatal("BLOCKED: all four participants ACK, but old physical reference survives; no retirement certificate")
		}
	})
	t.Run("F_exact_source_release", func(t *testing.T) {
		if r.Copy.SourceRetained || r.FreeAfterFirst[1] != r.FreeBefore[1]+1 {
			t.Fatalf("BLOCKED: source retained; source free pages before=%d after=%d; no safe single-frame release or duplicate-release API", r.FreeBefore[1], r.FreeAfterFirst[1])
		}
	})
	t.Run("G_reuse_after_retirement", func(t *testing.T) {
		if r.Copy.SourceRetained {
			t.Fatalf("BLOCKED: safe source-release prerequisite absent; actual fresh frame=%#x birth=%d, retained old=%#x. No unsafe forced alias/reuse performed", r.ReusePA, r.ReuseBirth, r.SourcePA)
		}
		if r.ReusePA != r.SourcePA {
			t.Fatal("actual old-frame reuse not demonstrated")
		}
	})
}
