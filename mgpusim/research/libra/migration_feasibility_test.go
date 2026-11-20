package libra

import (
	"bytes"
	"testing"

	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
)

// This diagnostic uses actual CU/translation/cache/driver/PMC execution. It
// verifies the current safety boundary, NOT a passing moving-visibility feature.
func TestP8RVisibilityMigrationBoundary(t *testing.T) {
	x := p8New(t, "both")
	before, binding, ok := x.p.Driver.InspectBinding(x.pid, uint64(x.u))
	if !ok || !before.Unified || before.DeviceID != 1 {
		t.Fatal("missing native unified source")
	}
	if _, err := x.p.DemandVisibility.RegisterPage(x.pid, uint64(x.u), true); err == nil {
		t.Fatal("unsupported moving visibility registration silently accepted")
	} else {
		t.Log("BLOCKED unified visibility admission:", err)
	}
	faults := x.p.DemandVisibility.Snapshot().Faults
	x.read(2, 0, x.u, 0) // Real stock demand migration, never a LIBRA action.
	after, next, ok := x.p.Driver.InspectBinding(x.pid, uint64(x.u))
	if !ok || after.DeviceID != 2 || !after.IsPinned || next.Allocation != binding.Allocation || next.Version != binding.Version+1 || after.PAddr == before.PAddr {
		t.Fatal("native one-shot migration regressed", after, next)
	}
	if x.p.DemandVisibility.Snapshot().Faults != faults || len(x.p.MigrationEpochs.History()) != 1 {
		t.Fatal("unified demand mislabeled as visibility fault")
	}
	history := x.p.MigrationEpochs.History()[0]
	if !history.SourceRetained || history.Bytes != 4096 {
		t.Fatal("lost retention or actual copy accounting", history)
	}
	x.read(2, 0, x.target, 0) // Separate real stationary visibility fault.
	if x.p.DemandVisibility.Snapshot().Faults != faults+1 {
		t.Fatal("stationary demand did not invoke actual visibility service")
	}
	if err := x.p.DemandVisibility.CheckMutation(x.pid, uint64(x.target)); err == nil {
		t.Fatal("Ready stationary registration permits unsafe owner change")
	}
	p, _, _ := x.p.Driver.InspectBinding(x.pid, uint64(x.target))
	if p.DeviceID != 1 || p.Unified || len(x.p.MigrationEpochs.History()) != 1 || x.executor.Stats().Issued != 0 {
		t.Fatal("diagnostic or shadow caused an extra physical migration")
	}
	var trigger, visibility int
	if err := lt.Read(bytes.NewReader(x.trace.Bytes()), func(r lt.Record) error {
		if r.Type == "migration_trigger" && r.VPN == uint64(x.u)/4096 {
			trigger++
		}
		if r.Type == "visibility_fault" && r.VPN == uint64(x.target)/4096 {
			visibility++
			if r.GPU != 2 || r.CU != 0 || r.PID != uint32(x.pid) {
				t.Fatal("authentic source identity lost")
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if trigger != 1 || visibility != 1 {
		t.Fatal("fault classes were conflated", trigger, visibility)
	}
	// Native birth/version is not an old-frame retirement certificate.
	if history.Token.SourcePA != before.PAddr || history.Committed.DeviceID != 2 {
		t.Fatal("epoch changed source or committed owner")
	}
	x.finish()
	t.Log("PASS diagnostic: real stock migration and stationary visibility remain disjoint; moving integration BLOCKED")
}

func TestP8RRemoteReuseIsCached(t *testing.T) {
	x := p8New(t, "map")
	before, binding, found := x.p.Driver.InspectBinding(x.pid, uint64(x.target))
	if !found || before.DeviceID != 1 || before.Unified {
		t.Fatal("invalid stationary remote source")
	}
	x.read(2, 0, x.target, 0)
	cold := len(x.events(0, isRemote))
	if cold != 1 {
		t.Fatal("cold same-line read did not produce one actual RDMA request", cold)
	}
	for i := 0; i < 8; i++ {
		x.read(2, 0, x.target, 0)
	}
	after, next, found := x.p.Driver.InspectBinding(x.pid, uint64(x.target))
	if len(x.events(0, isRemote)) != cold || !found || before != after || binding != next || x.executor.Stats().Issued != 0 {
		t.Fatal("unexpected remote reuse traffic/ownership/policy action")
	}
	x.finish()
	t.Log("cold remote RDMA=1; eight correct same-line remote-owner CU reads add RDMA=0; no migration")
}
