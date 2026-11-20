package driver

import "testing"

// ACK isolation only, using the existing reservation/epoch fixture. Real PMC
// bytes and actual four-GPU acknowledgments are checked by the integration test.
func TestP9FFourParticipantACKs(t *testing.T) {
	d, token := restartBarrierFixtureGPUs(t, 4, true)
	ids := restartIDs(d, "drain")
	if len(ids) != 4 {
		t.Fatal("drain participant missing")
	}
	wrong := restartACK(d, token, "drain", ids[0], 1)
	wrong.Meta().Src = d.GPUs[0]
	if wrong.Meta().Src == d.epochState.expected["drain"][ids[0]] {
		wrong.Meta().Src = d.GPUs[1]
	}
	d.processEpochACK(1, "drain", wrong)
	stale := token
	stale.Epoch++
	d.processEpochACK(1, "drain", restartACK(d, stale, "drain", ids[0], 1))
	if len(d.epochState.expected["drain"]) != 4 || d.RejectedMigrationACKs != 2 {
		t.Fatal("wrong source/epoch consumed a barrier")
	}
	for _, id := range ids[:3] {
		d.processEpochACK(2, "drain", restartACK(d, token, "drain", id, 2))
	}
	duplicate := restartACK(d, token, "drain", ids[0], 3)
	d.processEpochACK(3, "drain", duplicate)
	if len(d.epochState.expected["drain"]) != 1 || d.MigrationEpochs.Active().Stage != "reserved" || d.numShootDownACK != 0 {
		t.Fatal("late participant omitted or duplicate advanced protocol")
	}
	d.processEpochACK(4, "drain", restartACK(d, token, "drain", ids[3], 4))
	if len(d.epochState.expected["shootdown"]) != 4 {
		t.Fatal("shootdown participant missing")
	}
	for _, id := range restartIDs(d, "shootdown") {
		d.processEpochACK(5, "shootdown", restartACK(d, token, "shootdown", id, 5))
	}
	d.epochCopyIssued(6, d.migrationReqToSendToCP[0])
	for _, id := range restartIDs(d, "copy") {
		d.processEpochACK(7, "copy", restartACK(d, token, "copy", id, 7))
	}
	ids = restartIDs(d, "gpu_restart")
	if len(ids) != 4 {
		t.Fatal("GPU restart participants")
	}
	for _, id := range ids[:3] {
		d.processEpochACK(8, "gpu_restart", restartACK(d, token, "gpu_restart", id, 8))
	}
	if len(d.epochState.expected["rdma_restart"]) != 4 {
		t.Fatal("RDMA restart participants")
	}
	for _, id := range restartIDs(d, "rdma_restart") {
		d.processEpochACK(9, "rdma_restart", restartACK(d, token, "rdma_restart", id, 9))
	}
	p, _, _ := d.MigrationEpochs.Lookup(token.PID, token.VAddr)
	if p.DeviceID != 1 || d.MigrationEpochs.Active().Stage != "copy_complete" || d.toSendToMMU != nil {
		t.Fatal("commit before delayed fourth GPU restart", p, d.MigrationEpochs.Active())
	}
	d.processEpochACK(10, "gpu_restart", restartACK(d, token, "gpu_restart", ids[3], 10))
	p, _, _ = d.MigrationEpochs.Lookup(token.PID, token.VAddr)
	if p.DeviceID != 2 || !p.IsPinned || d.MigrationEpochs.Active().Stage != "committed" || d.toSendToMMU == nil {
		t.Fatal("all four ACK join did not commit", p, d.MigrationEpochs.Active())
	}
}

func TestP9FFourParticipantFailureIsFailStop(t *testing.T) {
	d, token := restartBarrierFixtureGPUs(t, 4, true)
	restartCompletePrefix(t, d, token)
	ids := restartIDs(d, "gpu_restart")
	r := restartACK(d, token, "gpu_restart", ids[0], 4)
	r.MigrationControlInfo().Failure = "controlled_fourth_participant_failure"
	d.processEpochACK(4, "gpu_restart", r)
	for _, id := range ids {
		d.processEpochACK(5, "gpu_restart", restartACK(d, token, "gpu_restart", id, 5))
	}
	p, _, _ := d.MigrationEpochs.Lookup(token.PID, token.VAddr)
	if d.MigrationError == nil || p.DeviceID != 1 || d.toSendToMMU != nil || d.MigrationEpochs.Active().Stage != "copy_complete" || len(d.epochAllocator().MigrationReservations()) != 1 {
		t.Fatal("post-control failure revived or released unsafe state")
	}
}
