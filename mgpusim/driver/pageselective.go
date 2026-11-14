package driver

import (
	"fmt"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/protocol"
)

func (d *Driver) queuePageControls(now sim.VTimeInSec, close bool) {
	stage := "page_flush"
	if close {
		stage = "page_close"
	}
	for _, port := range d.GPUs {
		q := protocol.NewShootdownCommand(now, d.gpuPort, port, []uint64{d.epochState.token.VAddr}, d.epochState.token.PID)
		q.ProducerClosure = close
		d.expectEpoch(stage, q, port)
		d.requestsToSend = append(d.requestsToSend, q)
	}
}
func (d *Driver) processPageACK(now sim.VTimeInSec, stage string, r epochControl) bool {
	// Separate page-specific joins. No restart ACK is invented: producers and
	// receivers were never globally paused in this protocol.
	if stage == "closure" {
		stage = "page_close"
	}
	if stage == "shootdown" {
		stage = "page_flush"
	}
	if stage == "drain" {
		stage = "page_drain"
	}
	s, v := d.epochState, r.MigrationControlInfo()
	if d.MigrationError != nil || s == nil || v.Migration == nil || *v.Migration != s.token || !v.PageSelective || v.BeforeCopy || v.RestartPart != "" || v.RespondTo == "" || s.expected[stage][v.RespondTo] == nil || s.expected[stage][v.RespondTo] != r.Meta().Src {
		d.RejectedMigrationACKs++
		return true
	}
	if v.Failure != "" || stage == "copy" && v.Bytes != s.token.PageBytes {
		d.MigrationError = fmt.Errorf("page migration %s failed: %s (%d bytes); source retained", stage, v.Failure, v.Bytes)
		return true
	}
	delete(s.expected[stage], v.RespondTo)
	switch stage {
	case "copy":
		d.numPagesMigratingACK = uint64(len(s.expected[stage]))
	case "page_drain":
		d.numRDMADrainACK = uint64(len(s.expected[stage]))
	case "page_flush":
		d.numShootDownACK = uint64(len(s.expected[stage]))
	}
	if len(s.expected[stage]) != 0 {
		return true
	}
	fail := func(e error) bool {
		if e != nil {
			d.MigrationError = e
			return true
		}
		return false
	}
	switch stage {
	case "page_close":
		for _, port := range d.GPUs {
			q := protocol.NewRDMADrainCmdFromDriver(now, d.gpuPort, port)
			d.expectEpoch("page_drain", q, port)
			d.requestsToSend = append(d.requestsToSend, q)
		}
	case "page_drain":
		// This join retires the initially observed physical work, not the
		// final source snapshot. Until the selective flush locks/removes A,
		// an unrelated B miss can still create a tracked dirty A victim.
		// The final isolation certificate below rechecks all page traffic
		// after actual cache writeback ACKs and source-data removal.
		if fail(d.MigrationEpochs.Advance(s.token, "drained", float64(now), 0)) {
			return true
		}
		d.observeEpoch()
		d.queuePageControls(now, false)
	case "page_flush":
		if fail(d.MigrationEpochs.Advance(s.token, "invalidated", float64(now), 0)) {
			return true
		}
		d.observeEpoch()
		if fail(d.MigrationEpochs.CertifySourceIsolation(s.token, float64(now))) {
			return true
		}
		d.observeEpoch()
		d.queueEpochCopy(now)
	case "copy":
		d.isCurrentlyMigratingOnePage = false
		if fail(d.MigrationEpochs.Advance(s.token, "copy_complete", float64(now), v.Bytes)) {
			return true
		}
		if fail(d.MigrationEpochs.RetireSource(s.token, float64(now))) {
			return true
		}
		d.observeEpoch()
		_, e := d.epochAllocator().CommitMigration(s.token, float64(now))
		if fail(e) {
			return true
		}
		d.observeEpoch()
		d.queueEpochTerminal(now)
	default:
		d.MigrationError = fmt.Errorf("unexpected page control stage %s", stage)
	}
	return true
}
