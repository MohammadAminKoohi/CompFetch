package driver

import (
	"github.com/sarchlab/mgpusim/v3/protocol"
	"testing"
)

func TestP9IFourParticipantClosureACKs(t *testing.T) {
	d, token := restartBarrierFixtureGPUs(t, 4, false, true)
	ids := restartIDs(d, "closure")
	if len(ids) != 4 || len(d.epochState.expected["drain"]) != 0 {
		t.Fatal("drain before producer closure")
	}
	q := restartACK(d, token, "closure", ids[0], 1)
	wrong := token
	wrong.Epoch++
	q.MigrationControlInfo().Migration = &wrong
	d.processEpochACK(1, "closure", q)
	q = restartACK(d, token, "closure", ids[0], 1)
	q.Meta().Src = d.GPUs[1]
	if q.Meta().Src == d.epochState.expected["closure"][ids[0]] {
		q.Meta().Src = d.GPUs[2]
	}
	d.processEpochACK(1, "closure", q)
	if len(d.epochState.expected["closure"]) != 4 || d.RejectedMigrationACKs != 2 {
		t.Fatal("false closure ACK consumed")
	}
	for _, id := range ids[:3] {
		d.processEpochACK(2, "closure", restartACK(d, token, "closure", id, 2))
	}
	d.processEpochACK(2, "closure", restartACK(d, token, "closure", ids[0], 2))
	if len(d.epochState.expected["closure"]) != 1 || d.numRDMADrainACK != 0 || d.MigrationEpochs.Active().Stage != "reserved" {
		t.Fatal("missing fourth closure bypassed")
	}
	last := restartACK(d, token, "closure", ids[3], 3).(*protocol.ShootDownCompleteRsp)
	last.ProducerClosure = true
	d.processShootdownCompleteRsp(3, last)
	if len(d.epochState.expected["drain"]) != 4 || d.MigrationEpochs.Active().Stage != "reserved" {
		t.Fatal("drain not joined")
	}
	d.processEpochACK(4, "closure", last)
	if len(d.epochState.expected["drain"]) != 4 {
		t.Fatal("late closure reissued drain")
	}
}
