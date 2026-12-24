package estimator

import (
	"testing"

	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
)

func TestEstimator_TwoBitPTEAndPDEPriorFeedback(t *testing.T) {
	pred, err := mmp.New(mmp.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	est, err := New(DefaultConfig(), pred)
	if err != nil {
		t.Fatal(err)
	}

	// Untested page returns 00
	if got := est.PageCompressibilityHint(1, 0x100); got != CompressHintUntested {
		t.Fatalf("expected Untested (00), got %d", got)
	}

	// Record High (11) on VPN 0x100 -> updates PTE[0x100] and 64 KiB fragment (VPN >> 4) prior[0x100>>4]
	est.RecordPageCompressibilityHint(1, 0x100, CompressHintHigh)
	if got := est.PageCompressibilityHint(1, 0x100); got != CompressHintHigh {
		t.Fatalf("expected PTE High (11), got %d", got)
	}
	// Neighbor VPN 0x105 in the same 64 KiB fragment (VPN >> 4) inherits prior (11)
	if got := est.PageCompressibilityHint(1, 0x105); got != CompressHintHigh {
		t.Fatalf("expected PDE prior High (11) for neighbor VPN, got %d", got)
	}
	// Explicit per-page override on VPN 0x105 -> Incompressible (01) overrides PDE
	est.RecordPageCompressibilityHint(1, 0x105, CompressHintIncompressible)
	if got := est.PageCompressibilityHint(1, 0x105); got != CompressHintIncompressible {
		t.Fatalf("expected per-page PTE override (01), got %d", got)
	}
	// Another PID does not see PID 1's hints
	if got := est.PageCompressibilityHint(2, 0x100); got != CompressHintUntested {
		t.Fatalf("expected PID isolation (00), got %d", got)
	}

	snap := est.CompressibilitySnapshot()
	if snap.Updates != 2 || snap.PTEHits != 2 || snap.PDEPriorHits != 1 {
		t.Fatalf("unexpected compressibility stats: %+v", snap)
	}

	// ResetProcess clears PID 1 hints
	if err := est.ResetProcess(1, mmp.Cause{ID: "reset-p1", Sequence: 10, TimeS: 1e-6}); err != nil {
		t.Fatal(err)
	}
	if got := est.PageCompressibilityHint(1, 0x100); got != CompressHintUntested {
		t.Fatalf("expected Untested after ResetProcess, got %d", got)
	}
}
