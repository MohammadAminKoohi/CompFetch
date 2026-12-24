package trace

import (
	"testing"

	"github.com/sarchlab/akita/v3/mem/vm"
)

func makeEpochRecord(epoch, pid uint64, va, srcGPU, dstGPU uint64, participants []uint64, reqID, rootID string, stage string) Record {
	tok := vm.MigrationToken{
		PID:            vm.PID(pid),
		VAddr:          va,
		Allocation:     epoch,
		Mapping:        1,
		Epoch:          epoch,
		SourceGPU:      srcGPU,
		SourcePA:       0x100000 + epoch*4096,
		DestinationGPU: dstGPU,
		PageBytes:      4096,
		RequestID:      reqID,
	}
	src := vm.Page{PID: vm.PID(pid), VAddr: va, PAddr: tok.SourcePA, PageSize: 4096, Valid: true, Unified: true, DeviceID: srcGPU}
	snap := &vm.MigrationSnapshot{
		ActionID:          "act-" + reqID,
		ProtocolRequestID: "proto-" + reqID,
		Token:             tok,
		Stage:             stage,
		Source:            src,
		Committed:         src,
		Times:             map[string]float64{"admitted": float64(epoch)},
		SourceRetained:    true,
		Participants:      participants,
	}
	return Record{
		SchemaVersion: 3,
		Type:          "migration_epoch",
		Class:         "policy_single_migration_epoch",
		RootID:        rootID,
		RequestID:     reqID,
		PID:           uint32(pid),
		VA:            va,
		Migration:     snap,
	}
}

func TestValidatorAcceptsTwoDisjointConcurrentEpochsAndRejectsOverlap(t *testing.T) {
	v := NewConcurrentValidator(2)
	r1 := makeEpochRecord(1, 1, 0x10000, 1, 3, []uint64{1, 3}, "req-1", "root-1", "admitted")
	if err := v.processEpoch(r1); err != nil {
		t.Fatalf("expected epoch 1 admitted: %v", err)
	}
	// Overlapping participant GPU must be rejected.
	overlapGPU := makeEpochRecord(2, 1, 0x20000, 1, 4, []uint64{1, 4}, "req-gpu", "root-gpu", "admitted")
	if err := v.processEpoch(overlapGPU); err == nil {
		t.Fatal("expected rejection for overlapping participant GPU")
	}
	// Overlapping (PID, VAddr) must be rejected.
	overlapVA := makeEpochRecord(2, 1, 0x10000, 2, 4, []uint64{2, 4}, "req-va", "root-va", "admitted")
	if err := v.processEpoch(overlapVA); err == nil {
		t.Fatal("expected rejection for overlapping (PID, VAddr)")
	}
	// Disjoint pair GPU2 -> GPU4 must be accepted concurrently!
	r2 := makeEpochRecord(2, 1, 0x20000, 2, 4, []uint64{2, 4}, "req-2", "root-2", "admitted")
	if err := v.processEpoch(r2); err != nil {
		t.Fatalf("expected disjoint epoch 2 admitted: %v", err)
	}
	// 3rd concurrent epoch must be rejected.
	r3 := makeEpochRecord(3, 1, 0x30000, 5, 6, []uint64{5, 6}, "req-3", "root-3", "admitted")
	if err := v.processEpoch(r3); err == nil {
		t.Fatal("expected rejection for 3rd concurrent epoch")
	}
	if len(v.epochs) != 2 {
		t.Fatalf("expected 2 tracked active epochs, got %d", len(v.epochs))
	}
}
