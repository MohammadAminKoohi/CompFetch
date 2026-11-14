package driver

import (
	"github.com/sarchlab/akita/v3/mem/vm"
	"testing"
)

func TestP10KPageJoinsRequireAllFourExactParticipants(t *testing.T) {
	d, k := restartBarrierFixtureGPUs(t, 4, false, true, false, true)
	for _, stage := range []string{"page_close", "page_drain", "page_flush"} {
		ids := restartIDs(d, stage)
		if len(ids) != 4 {
			t.Fatal("required participant omitted", stage)
		}
		for _, corrupt := range []string{"epoch", "source", "id", "mode"} {
			r := restartACK(d, k, stage, ids[0], 1)
			switch corrupt {
			case "epoch":
				b := k
				b.Epoch++
				r.MigrationControlInfo().Migration = &b
			case "source":
				r.Meta().Src = nil
			case "id":
				r.MigrationControlInfo().RespondTo = "wrong"
			case "mode":
				r.MigrationControlInfo().PageSelective = false
			}
			d.processEpochACK(1, stage, r)
		}
		if len(restartIDs(d, stage)) != 4 {
			t.Fatal("wrong ACK supplied credit")
		}
		for _, id := range ids[:3] {
			d.processEpochACK(2, stage, restartACK(d, k, stage, id, 2))
		}
		d.processEpochACK(2, stage, restartACK(d, k, stage, ids[0], 2))
		if len(restartIDs(d, stage)) != 1 || len(d.migrationReqToSendToCP) != 0 {
			t.Fatal("missing fourth ACK bypassed")
		}
		d.processEpochACK(3, stage, restartACK(d, k, stage, ids[3], 3))
		if d.MigrationError != nil {
			t.Fatal(d.MigrationError)
		}
	}
	if d.MigrationEpochs.Active().Stage != "isolated" || len(d.migrationReqToSendToCP) != 1 {
		t.Fatal("no real isolated copy admission")
	}
	d.epochCopyIssued(3, d.migrationReqToSendToCP[0])
	id := restartIDs(d, "copy")[0]
	d.processEpochACK(4, "copy", restartACK(d, k, "copy", id, 4)) // native bytes are supplied by fixture
	if d.MigrationError != nil {
		t.Fatal(d.MigrationError)
	}
	if d.MigrationEpochs.Active().Stage != "committed" {
		t.Fatal("copy join did not commit")
	}
}

// An initial physical-drain observation is not the final source isolation
// point. B can create an A victim until the selective dirty cache join.
// The native cache test separately exercises this with real bytes and ACKs.
func TestP10KDrainObservationDoesNotCertifyDirtyVictim(t *testing.T) {
	pageIdle := true
	d, k := restartBarrierFixtureGPUsInspect(t, 4, func(vm.MigrationToken) bool { return pageIdle }, false, true, false, true)
	for _, id := range restartIDs(d, "page_close") {
		d.processEpochACK(1, "page_close", restartACK(d, k, "page_close", id, 1))
	}
	ids := restartIDs(d, "page_drain")
	for _, id := range ids[:3] {
		d.processEpochACK(2, "page_drain", restartACK(d, k, "page_drain", id, 2))
	}
	pageIdle = false // controlled observation of a new dirty-victim descendant
	d.processEpochACK(3, "page_drain", restartACK(d, k, "page_drain", ids[3], 3))
	if d.MigrationError != nil || d.MigrationEpochs.Active().Stage != "drained" || len(restartIDs(d, "page_flush")) != 4 || len(d.migrationReqToSendToCP) != 0 || d.MigrationEpochs.Active().SourceRetired {
		t.Fatal("initial observation replaced final cache/retirement join", d.MigrationError)
	}
	// Even every cache ACK cannot certify while an A physical parent remains.
	for _, id := range restartIDs(d, "page_flush") {
		d.processEpochACK(4, "page_flush", restartACK(d, k, "page_flush", id, 4))
	}
	if d.MigrationError == nil || len(d.migrationReqToSendToCP) != 0 || d.MigrationEpochs.Active().SourceRetired {
		t.Fatal("final outstanding physical A was ignored")
	}
}
