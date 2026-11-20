package libra

import "testing"

// Controlled native lifetime tests, not policy-generated prefetch metrics.
func TestP10KNativePageSelectiveMovement(t *testing.T) {
	for _, dirty := range []bool{false, true} {
		name := "clean"
		if dirty {
			name = "dirty"
		}
		t.Run(name, func(t *testing.T) { p9jMoves(t, dirty, false, true, true, false, true) })
	}
}
func TestP10KNativePageSelectiveReuse(t *testing.T) { p9jMoves(t, true, true, true, true, false, true) }

func validateSelectiveCopyWithRelease(t *testing.T, x *fixture, from int, expected []byte, isRelease func(event) bool) {
	t.Helper()
	validateCopyPayload(t, x, from, expected)
	h := x.p.MigrationEpochs.History()
	if len(h) == 0 || !h[len(h)-1].PageSelective {
		t.Fatal("wrong native mode")
	}
	s := h[len(h)-1]
	for _, g := range x.p.GPUs {
		firstCache, lastTLB, lastCache := -1., -1., -1.
		for _, e := range x.r.Events[from:] {
			if e.Action == "send" && e.Type == "*cache.FlushReq" && e.Port == g.CommandProcessor.ToCaches.Name() && firstCache < 0 {
				firstCache = e.NS
			}
			if e.Action == "retrieve" && e.Type == "*tlb.FlushRsp" && e.Port == g.CommandProcessor.ToTLBs.Name() {
				lastTLB = e.NS
			}
			if e.Action == "retrieve" && e.Type == "*cache.FlushRsp" && e.Port == g.CommandProcessor.ToCaches.Name() {
				lastCache = e.NS
			}
			if e.Action == "send" && (e.Type == "*protocol.CUPipelineFlushReq" || e.Type == "*cache.RestartReq" || e.Type == "*protocol.CUPipelineRestartReq") {
				t.Fatal("selective operation issued whole-component pause/reset", e)
			}
		}
		if lastTLB < 0 || firstCache <= lastTLB || lastCache < firstCache || s.Times["isolated"]*1e9 < lastCache {
			t.Fatal("page close/drain/cache join ordering")
		}
	}
	release := -1.
	for _, e := range x.r.Events[from:] {
		if isRelease(e) {
			release = e.NS
			break
		}
	}
	if release <= s.Times["copy_complete"]*1e9 || s.Bytes != 4096 || !s.SourceRetired || !s.SourceReleased {
		t.Fatal("native source release before full copy", release, s)
	}
}
