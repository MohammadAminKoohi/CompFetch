package driver

import (
	"github.com/sarchlab/mgpusim/v3/protocol"
	"testing"
)

func TestP10GUnknownACKWithNilSourceCannotAdvance(t *testing.T) {
	d, token := restartBarrierFixtureGPUs(t, 4, false, true)
	q := protocol.NewGPURestartRsp(1, nil, d.gpuPort)
	q.Migration, q.RespondTo = &token, "unknown-parent"
	n := d.RejectedMigrationACKs
	d.processEpochACK(1, "gpu_restart", q)
	if d.RejectedMigrationACKs != n+1 || d.MigrationError != nil || d.MigrationEpochs.Active().Stage != "reserved" {
		t.Fatal("unknown/nil-source ACK reached native transition")
	}
}

func TestP10GFourParticipantEarlyRestartJoin(t *testing.T) {
	d, token := restartBarrierFixtureGPUs(t, 4, false, true, true)
	for _, stage := range []string{"closure", "drain", "shootdown"} {
		for _, id := range restartIDs(d, stage) {
			d.processEpochACK(1, stage, restartACK(d, token, stage, id, 1))
		}
	}
	if d.MigrationError != nil || d.MigrationEpochs.Active().Stage != "isolated" || len(d.migrationReqToSendToCP) != 0 {
		t.Fatal("invalid cut/restart admission", d.MigrationError)
	}
	for _, stage := range []string{"early_receivers", "early_rdma_restart"} {
		ids := restartIDs(d, stage)
		if len(ids) != 4 {
			t.Fatal("missing native restart participants")
		}
		for _, corruption := range []string{"epoch", "source", "flag", "ID"} {
			bad := restartACK(d, token, stage, ids[0], 2)
			switch corruption {
			case "epoch":
				k := token
				k.Epoch++
				bad.MigrationControlInfo().Migration = &k
			case "source":
				bad.Meta().Src = nil
			case "flag":
				bad.MigrationControlInfo().BeforeCopy = false
			case "ID":
				bad.MigrationControlInfo().RespondTo = "unknown"
			}
			d.processEpochACK(2, stage, bad)
		}
		if len(restartIDs(d, stage)) != 4 || d.MigrationError != nil {
			t.Fatal("invalid ACK consumed")
		}
		for _, id := range ids[:3] {
			d.processEpochACK(2, stage, restartACK(d, token, stage, id, 2))
		}
		d.processEpochACK(2, stage, restartACK(d, token, stage, ids[0], 2))
		if d.MigrationEpochs.Active().Stage != "isolated" || len(d.migrationReqToSendToCP) != 0 {
			t.Fatal("missing fourth ACK bypassed")
		}
	}
	for _, stage := range []string{"early_receivers", "early_rdma_restart"} {
		id := restartIDs(d, stage)[0]
		d.processEpochACK(3, stage, restartACK(d, token, stage, id, 3))
		late := protocol.NewGPURestartRsp(4, nil, d.gpuPort)
		late.Migration, late.RespondTo, late.BeforeCopy = &token, id, true
		d.processEpochACK(4, stage, late)
	}
	if d.MigrationError != nil || d.MigrationEpochs.Active().Stage != "isolated" || d.MigrationEpochs.Active().Times["early_receivers_ready"] != 3 || len(d.migrationReqToSendToCP) != 1 || d.numRestartACK != 4 || d.numRDMARestartACK != 0 {
		t.Fatal("incorrect receiver readiness join or duplicate copy", d.MigrationError)
	}
	ids := restartIDs(d, "early_gpu_restart")
	for _, id := range ids[:3] {
		d.processEpochACK(4, "early_gpu_restart", restartACK(d, token, "early_gpu_restart", id, 4))
	}
	if _, ready := d.MigrationEpochs.Active().Times["early_restarted"]; ready {
		t.Fatal("missing final compute ACK bypassed")
	}
	d.processEpochACK(5, "early_gpu_restart", restartACK(d, token, "early_gpu_restart", ids[3], 5))
	if d.MigrationEpochs.Active().Times["early_restarted"] != 5 || d.MigrationEpochs.Active().Stage != "isolated" || d.numRestartACK != 0 {
		t.Fatal("compute join did not preserve independent copy completion")
	}
}

func TestP10GComputeWaitsForAllReceiverACKs(t *testing.T) {
	d, token := restartBarrierFixtureGPUs(t, 4, false, true, true)
	for _, stage := range []string{"closure", "drain", "shootdown"} {
		for _, id := range restartIDs(d, stage) {
			d.processEpochACK(1, stage, restartACK(d, token, stage, id, 1))
		}
	}
	if len(d.epochState.expected["early_gpu_restart"]) != 0 {
		t.Fatal("CU restart admitted before all remote cache/AT receivers are ready")
	}
}
