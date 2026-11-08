package driver

import (
	"github.com/sarchlab/akita/v3/sim"
	"testing"
)

// E: existing driver/epoch/allocator authority with passive control peers.
// These ACK fixtures do not claim real data copying or reference retirement;
// the native four-GPU integration diagnostic supplies the physical evidence.
func TestP9HWrongAndDuplicateACKsCannotReleaseSource(t *testing.T) {
	d, token := restartBarrierFixtureGPUs(t, 4, true)
	free, known := d.AvailablePages(1)
	if !known {
		t.Fatal("source capacity")
	}
	wrong := func(stage, id string, now sim.VTimeInSec) {
		t.Helper()
		n := len(d.epochState.expected[stage])
		rejected := d.RejectedMigrationACKs
		badEpoch := restartACK(d, token, stage, id, now)
		copy := token
		copy.Epoch++
		badEpoch.MigrationControlInfo().Migration = &copy
		d.processEpochACK(now, stage, badEpoch)
		badSource := restartACK(d, token, stage, id, now)
		p := d.GPUs[0]
		if p == badSource.Meta().Src {
			p = d.GPUs[1]
		}
		badSource.Meta().Src = p
		d.processEpochACK(now, stage, badSource)
		if len(d.epochState.expected[stage]) != n || d.RejectedMigrationACKs != rejected+2 {
			t.Fatal("wrong epoch/source consumed native ACK", stage)
		}
		if n, _ := d.AvailablePages(1); n != free {
			t.Fatal("invalid ACK freed source")
		}
	}
	for i, stage := range []string{"drain", "shootdown"} {
		ids := restartIDs(d, stage)
		if len(ids) != 4 {
			t.Fatal("participant set", stage)
		}
		wrong(stage, ids[0], sim.VTimeInSec(i+1))
		first := restartACK(d, token, stage, ids[0], sim.VTimeInSec(i+1))
		d.processEpochACK(sim.VTimeInSec(i+1), stage, first)
		left := len(d.epochState.expected[stage])
		d.processEpochACK(sim.VTimeInSec(i+1), stage, first)
		if len(d.epochState.expected[stage]) != left {
			t.Fatal("duplicate satisfied another participant")
		}
		for _, id := range ids[1:] {
			d.processEpochACK(sim.VTimeInSec(i+1), stage, restartACK(d, token, stage, id, sim.VTimeInSec(i+1)))
		}
	}
	d.epochCopyIssued(3, d.migrationReqToSendToCP[0])
	id := restartIDs(d, "copy")[0]
	wrong("copy", id, 4)
	short := restartACK(d, token, "copy", id, 4)
	short.MigrationControlInfo().Bytes = 4032
	d.processEpochACK(4, "copy", short)
	if d.MigrationEpochs.Active().Stage != "copy_started" {
		t.Fatal("incomplete copy advanced")
	}
	d.processEpochACK(5, "copy", restartACK(d, token, "copy", id, 5))
	gpu := restartIDs(d, "gpu_restart")
	wrong("gpu_restart", gpu[3], 6)
	for _, id := range gpu[:3] {
		d.processEpochACK(6, "gpu_restart", restartACK(d, token, "gpu_restart", id, 6))
	}
	rdma := restartIDs(d, "rdma_restart")
	wrong("rdma_restart", rdma[0], 7)
	for _, id := range rdma {
		d.processEpochACK(7, "rdma_restart", restartACK(d, token, "rdma_restart", id, 7))
	}
	p, _, _ := d.MigrationEpochs.Lookup(token.PID, token.VAddr)
	if p.DeviceID != 1 || d.toSendToMMU != nil {
		t.Fatal("omitted delayed fourth GPU restart")
	}
	last := restartACK(d, token, "gpu_restart", gpu[3], 8)
	d.processEpochACK(8, "gpu_restart", last)
	p, _, _ = d.MigrationEpochs.Lookup(token.PID, token.VAddr)
	if p.DeviceID != 2 || !p.IsPinned || d.MigrationEpochs.Active().Stage != "committed" || !d.MigrationEpochs.Active().SourceRetained {
		t.Fatal("native commit or retention")
	}
	d.processEpochACK(9, "gpu_restart", last)
	if n, _ := d.AvailablePages(1); n != free {
		t.Fatal("duplicate terminal ACK double-freed source")
	}
	t.Logf("existing native ACK matching PASS: wrong epoch/source, short copy, duplicate, delayed fourth and stale terminal ACK; source free pages=%d unchanged. ACK completion is NOT reference retirement.", free)
}
