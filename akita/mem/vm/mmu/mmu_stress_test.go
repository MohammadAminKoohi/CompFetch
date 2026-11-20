package mmu

import (
	"testing"

	"github.com/golang/mock/gomock"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

// TestMMU_DeviceTracking_RemoteFault verifies that when GPU 1 faults on a page
// hosted by GPU 0, GPU 1 is recorded in PageAccessedByDeviceID and
// migrationReq.CurrAccessingGPUs, while host GPU 0 does NOT appear.
func TestMMU_DeviceTracking_RemoteFault(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	engine := NewMockEngine(ctrl)
	toTop := NewMockPort(ctrl)
	migrationPort := NewMockPort(ctrl)
	topSender := NewMockBufferedSender(ctrl)
	pageTable := vm.NewPageTable(12)

	builder := MakeBuilder().WithEngine(engine)
	mmu := builder.Build("MMU")
	mmu.topPort = toTop
	mmu.topSender = topSender
	mmu.migrationPort = migrationPort
	mmu.pageTable = pageTable

	// Page hosted on GPU 0
	page := vm.Page{
		PID:      1,
		VAddr:    0x1000,
		PAddr:    0x10000,
		PageSize: 4096,
		Valid:    true,
		DeviceID: 0, // Host GPU is GPU 0
		Unified:  true,
	}
	pageTable.Insert(page)

	// Remote access from GPU 1
	req := vm.TranslationReqBuilder{}.
		WithSendTime(10).
		WithDst(mmu.topPort).
		WithPID(1).
		WithVAddr(0x1000).
		WithDeviceID(1). // Faulting GPU is GPU 1
		Build()

	trans := transaction{
		req:       req,
		page:      page,
		cycleLeft: 0,
	}
	mmu.migrationQueue = append(mmu.migrationQueue, trans)

	var capturedReq *vm.PageMigrationReqToDriver
	migrationPort.EXPECT().
		Send(gomock.Any()).
		Do(func(req *vm.PageMigrationReqToDriver) {
			capturedReq = req
		}).
		Return(nil).
		Times(1)

	now := sim.VTimeInSec(10.0)
	madeProgress := mmu.sendMigrationToDriver(now)

	if !madeProgress {
		t.Fatalf("expected sendMigrationToDriver to make progress")
	}
	if capturedReq == nil {
		t.Fatalf("expected migration request to be sent to driver")
	}

	// 1. Verify host GPU is correctly identified
	if capturedReq.CurrPageHostGPU != 0 {
		t.Fatalf("expected CurrPageHostGPU to be 0, got %d", capturedReq.CurrPageHostGPU)
	}

	// 2. Verify requesting GPU 1 is in PageAccessedByDeviceID
	accessed := mmu.PageAccessedByDeviceID[0x1000]
	if len(accessed) != 1 || accessed[0] != 1 {
		t.Fatalf("expected PageAccessedByDeviceID[0x1000] to be [1], got %v", accessed)
	}

	// 3. Verify requesting GPU 1 is in CurrAccessingGPUs
	if len(capturedReq.CurrAccessingGPUs) != 1 || capturedReq.CurrAccessingGPUs[0] != 1 {
		t.Fatalf("expected CurrAccessingGPUs to be [1], got %v", capturedReq.CurrAccessingGPUs)
	}

	// 4. Verify host GPU 0 does NOT appear in CurrAccessingGPUs or PageAccessedByDeviceID
	for _, dev := range capturedReq.CurrAccessingGPUs {
		if dev == 0 {
			t.Fatalf("host GPU 0 mistakenly recorded in CurrAccessingGPUs: %v", capturedReq.CurrAccessingGPUs)
		}
	}
	for _, dev := range accessed {
		if dev == 0 {
			t.Fatalf("host GPU 0 mistakenly recorded in PageAccessedByDeviceID: %v", accessed)
		}
	}
}

// TestMMU_DeviceTracking_SubsequentFault_MultipleGPUs verifies that when GPU 1
// faults on a page hosted by GPU 0, and then GPU 2 subsequently faults on the
// same page, BOTH GPU 1 and GPU 2 are in PageAccessedByDeviceID and
// migrationReq.CurrAccessingGPUs, and host GPU 0 never appears.
func TestMMU_DeviceTracking_SubsequentFault_MultipleGPUs(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	engine := NewMockEngine(ctrl)
	toTop := NewMockPort(ctrl)
	migrationPort := NewMockPort(ctrl)
	topSender := NewMockBufferedSender(ctrl)
	pageTable := vm.NewPageTable(12)

	builder := MakeBuilder().WithEngine(engine)
	mmu := builder.Build("MMU")
	mmu.topPort = toTop
	mmu.topSender = topSender
	mmu.migrationPort = migrationPort
	mmu.pageTable = pageTable

	// Page hosted on GPU 0
	page := vm.Page{
		PID:      1,
		VAddr:    0x2000,
		PAddr:    0x20000,
		PageSize: 4096,
		Valid:    true,
		DeviceID: 0, // Host GPU is GPU 0
		Unified:  true,
	}
	pageTable.Insert(page)

	// Step 1: GPU 1 faults on 0x2000
	req1 := vm.TranslationReqBuilder{}.
		WithSendTime(10).
		WithDst(mmu.topPort).
		WithPID(1).
		WithVAddr(0x2000).
		WithDeviceID(1). // Faulting GPU 1
		Build()

	trans1 := transaction{
		req:       req1,
		page:      page,
		cycleLeft: 0,
	}
	mmu.migrationQueue = append(mmu.migrationQueue, trans1)

	var capturedReq1 *vm.PageMigrationReqToDriver
	migrationPort.EXPECT().
		Send(gomock.Any()).
		Do(func(req *vm.PageMigrationReqToDriver) {
			capturedReq1 = req
		}).
		Return(nil).
		Times(1)

	now := sim.VTimeInSec(10.0)
	mmu.sendMigrationToDriver(now)

	if capturedReq1 == nil || len(capturedReq1.CurrAccessingGPUs) != 1 || capturedReq1.CurrAccessingGPUs[0] != 1 {
		t.Fatalf("expected first migration to have CurrAccessingGPUs=[1], got %v", capturedReq1)
	}

	// Reset isDoingMigration so a second migration can be dispatched
	// (simulating unpinned subsequent migration or multi-fault handling)
	mmu.isDoingMigration = false

	// Update page in page table: still on GPU 0 (or not yet moved to GPU 2), unpinned
	page.IsPinned = false
	pageTable.Update(page)

	// Step 2: GPU 2 subsequently faults on the SAME page 0x2000
	req2 := vm.TranslationReqBuilder{}.
		WithSendTime(15).
		WithDst(mmu.topPort).
		WithPID(1).
		WithVAddr(0x2000).
		WithDeviceID(2). // Faulting GPU 2
		Build()

	trans2 := transaction{
		req:       req2,
		page:      page,
		cycleLeft: 0,
	}
	mmu.migrationQueue = append(mmu.migrationQueue, trans2)

	var capturedReq2 *vm.PageMigrationReqToDriver
	migrationPort.EXPECT().
		Send(gomock.Any()).
		Do(func(req *vm.PageMigrationReqToDriver) {
			capturedReq2 = req
		}).
		Return(nil).
		Times(1)

	mmu.sendMigrationToDriver(now + 5.0)

	if capturedReq2 == nil {
		t.Fatalf("expected second migration request to be sent to driver")
	}

	// Verify both GPU 1 and GPU 2 are in PageAccessedByDeviceID
	accessed := mmu.PageAccessedByDeviceID[0x2000]
	if len(accessed) != 2 || accessed[0] != 1 || accessed[1] != 2 {
		t.Fatalf("expected PageAccessedByDeviceID to contain [1, 2], got %v", accessed)
	}

	// Verify both GPU 1 and GPU 2 are in CurrAccessingGPUs
	if len(capturedReq2.CurrAccessingGPUs) != 2 {
		t.Fatalf("expected CurrAccessingGPUs to contain 2 GPUs, got %v", capturedReq2.CurrAccessingGPUs)
	}

	hasGPU1 := false
	hasGPU2 := false
	for _, dev := range capturedReq2.CurrAccessingGPUs {
		if dev == 1 {
			hasGPU1 = true
		}
		if dev == 2 {
			hasGPU2 = true
		}
		if dev == 0 {
			t.Fatalf("host GPU 0 mistakenly appeared in CurrAccessingGPUs: %v", capturedReq2.CurrAccessingGPUs)
		}
	}

	if !hasGPU1 || !hasGPU2 {
		t.Fatalf("expected CurrAccessingGPUs to contain both GPU 1 and GPU 2, got %v", capturedReq2.CurrAccessingGPUs)
	}

	// Verify CurrPageHostGPU is still host GPU 0
	if capturedReq2.CurrPageHostGPU != 0 {
		t.Fatalf("expected CurrPageHostGPU to be 0, got %d", capturedReq2.CurrPageHostGPU)
	}
}

// TestMMU_DeviceTracking_RepeatedAccesses_Deduplication verifies that repeated
// accesses from the same GPU (e.g. GPU 1, GPU 1, GPU 2, GPU 1, GPU 3)
// accumulate full history in PageAccessedByDeviceID while CurrAccessingGPUs
// contains strictly deduplicated elements without host GPU 0.
func TestMMU_DeviceTracking_RepeatedAccesses_Deduplication(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	engine := NewMockEngine(ctrl)
	toTop := NewMockPort(ctrl)
	migrationPort := NewMockPort(ctrl)
	topSender := NewMockBufferedSender(ctrl)
	pageTable := vm.NewPageTable(12)

	builder := MakeBuilder().WithEngine(engine)
	mmu := builder.Build("MMU")
	mmu.topPort = toTop
	mmu.topSender = topSender
	mmu.migrationPort = migrationPort
	mmu.pageTable = pageTable

	page := vm.Page{
		PID:      1,
		VAddr:    0x3000,
		PAddr:    0x30000,
		PageSize: 4096,
		Valid:    true,
		DeviceID: 0, // Host is GPU 0
		Unified:  true,
	}
	pageTable.Insert(page)

	accessingGPUs := []uint64{1, 1, 2, 1, 3}
	var lastCapturedReq *vm.PageMigrationReqToDriver

	for i, gpuID := range accessingGPUs {
		mmu.isDoingMigration = false
		page.IsPinned = false
		pageTable.Update(page)

		req := vm.TranslationReqBuilder{}.
			WithSendTime(sim.VTimeInSec(10 + i)).
			WithDst(mmu.topPort).
			WithPID(1).
			WithVAddr(0x3000).
			WithDeviceID(gpuID).
			Build()

		trans := transaction{
			req:       req,
			page:      page,
			cycleLeft: 0,
		}
		mmu.migrationQueue = append(mmu.migrationQueue, trans)

		migrationPort.EXPECT().
			Send(gomock.Any()).
			Do(func(r *vm.PageMigrationReqToDriver) {
				lastCapturedReq = r
			}).
			Return(nil).
			Times(1)

		mmu.sendMigrationToDriver(sim.VTimeInSec(10 + i))
	}

	// Verify raw history in PageAccessedByDeviceID has all 5 accesses
	accessed := mmu.PageAccessedByDeviceID[0x3000]
	if len(accessed) != 5 {
		t.Fatalf("expected 5 access records in PageAccessedByDeviceID, got %d: %v", len(accessed), accessed)
	}
	expectedHistory := []uint64{1, 1, 2, 1, 3}
	for i, v := range expectedHistory {
		if accessed[i] != v {
			t.Fatalf("history mismatch at index %d: expected %d, got %d", i, v, accessed[i])
		}
	}

	// Verify deduplicated CurrAccessingGPUs
	if len(lastCapturedReq.CurrAccessingGPUs) != 3 {
		t.Fatalf("expected 3 unique GPUs in CurrAccessingGPUs, got %d: %v",
			len(lastCapturedReq.CurrAccessingGPUs), lastCapturedReq.CurrAccessingGPUs)
	}

	expectedUnique := map[uint64]bool{1: true, 2: true, 3: true}
	for _, dev := range lastCapturedReq.CurrAccessingGPUs {
		if !expectedUnique[dev] {
			t.Fatalf("unexpected GPU %d in CurrAccessingGPUs", dev)
		}
		if dev == 0 {
			t.Fatalf("host GPU 0 must never be in CurrAccessingGPUs")
		}
	}
}

// TestMMU_DeviceTracking_MultiplePagesIsolation verifies that faults on
// different pages track device accesses independently without crosstalk.
func TestMMU_DeviceTracking_MultiplePagesIsolation(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	engine := NewMockEngine(ctrl)
	toTop := NewMockPort(ctrl)
	migrationPort := NewMockPort(ctrl)
	topSender := NewMockBufferedSender(ctrl)
	pageTable := vm.NewPageTable(12)

	builder := MakeBuilder().WithEngine(engine)
	mmu := builder.Build("MMU")
	mmu.topPort = toTop
	mmu.topSender = topSender
	mmu.migrationPort = migrationPort
	mmu.pageTable = pageTable

	// Page A hosted on GPU 0
	pageA := vm.Page{
		PID:      1,
		VAddr:    0x4000,
		PAddr:    0x40000,
		PageSize: 4096,
		Valid:    true,
		DeviceID: 0,
		Unified:  true,
	}
	pageTable.Insert(pageA)

	// Page B hosted on GPU 0
	pageB := vm.Page{
		PID:      1,
		VAddr:    0x8000,
		PAddr:    0x80000,
		PageSize: 4096,
		Valid:    true,
		DeviceID: 0,
		Unified:  true,
	}
	pageTable.Insert(pageB)

	// GPU 1 faults on Page A
	reqA := vm.TranslationReqBuilder{}.WithVAddr(0x4000).WithDeviceID(1).WithPID(1).Build()
	mmu.migrationQueue = append(mmu.migrationQueue, transaction{req: reqA, page: pageA})
	migrationPort.EXPECT().Send(gomock.Any()).Return(nil).Times(1)
	mmu.sendMigrationToDriver(1.0)
	mmu.isDoingMigration = false

	// GPU 2 faults on Page B
	reqB := vm.TranslationReqBuilder{}.WithVAddr(0x8000).WithDeviceID(2).WithPID(1).Build()
	mmu.migrationQueue = append(mmu.migrationQueue, transaction{req: reqB, page: pageB})
	migrationPort.EXPECT().Send(gomock.Any()).Return(nil).Times(1)
	mmu.sendMigrationToDriver(2.0)
	mmu.isDoingMigration = false

	// GPU 3 faults on Page A
	reqA2 := vm.TranslationReqBuilder{}.WithVAddr(0x4000).WithDeviceID(3).WithPID(1).Build()
	mmu.migrationQueue = append(mmu.migrationQueue, transaction{req: reqA2, page: pageA})
	migrationPort.EXPECT().Send(gomock.Any()).Return(nil).Times(1)
	mmu.sendMigrationToDriver(3.0)

	// Verify Page A has [1, 3]
	accessedA := mmu.PageAccessedByDeviceID[0x4000]
	if len(accessedA) != 2 || accessedA[0] != 1 || accessedA[1] != 3 {
		t.Fatalf("expected Page A to have [1, 3], got %v", accessedA)
	}

	// Verify Page B has [2]
	accessedB := mmu.PageAccessedByDeviceID[0x8000]
	if len(accessedB) != 1 || accessedB[0] != 2 {
		t.Fatalf("expected Page B to have [2], got %v", accessedB)
	}
}

// TestMMU_DeviceTracking_LocalAccessDoesNotRecord verifies that when host GPU 0
// accesses its own page, it is treated as a local hit, does not initiate migration,
// and does not contaminate PageAccessedByDeviceID.
func TestMMU_DeviceTracking_LocalAccessDoesNotRecord(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	engine := NewMockEngine(ctrl)
	toTop := NewMockPort(ctrl)
	migrationPort := NewMockPort(ctrl)
	topSender := NewMockBufferedSender(ctrl)
	pageTable := vm.NewPageTable(12)

	builder := MakeBuilder().WithEngine(engine)
	mmu := builder.Build("MMU")
	mmu.topPort = toTop
	mmu.topSender = topSender
	mmu.migrationPort = migrationPort
	mmu.pageTable = pageTable

	page := vm.Page{
		PID:      1,
		VAddr:    0x6000,
		PAddr:    0x60000,
		PageSize: 4096,
		Valid:    true,
		DeviceID: 0, // Host GPU 0
		Unified:  true,
	}
	pageTable.Insert(page)

	// Local access from GPU 0
	req := vm.TranslationReqBuilder{}.
		WithSendTime(1.0).
		WithDst(mmu.topPort).
		WithPID(1).
		WithVAddr(0x6000).
		WithDeviceID(0). // Requesting device is host GPU 0
		Build()

	mmu.walkingTranslations = append(mmu.walkingTranslations, transaction{
		req:       req,
		page:      page,
		cycleLeft: 0,
	})

	// Local hit: topSender.CanSend and Send must be invoked, migrationPort must NOT be invoked
	topSender.EXPECT().CanSend(1).Return(true).Times(1)
	topSender.EXPECT().Send(gomock.Any()).Times(1)
	migrationPort.EXPECT().Send(gomock.Any()).Times(0)

	mmu.walkPageTable(1.0)

	// PageAccessedByDeviceID must have NO entries for this address
	if len(mmu.PageAccessedByDeviceID[0x6000]) != 0 {
		t.Fatalf("expected no entries in PageAccessedByDeviceID for local access, got %v",
			mmu.PageAccessedByDeviceID[0x6000])
	}
}

// TestMMU_ConcurrentMultiGPU_PipelineFaults verifies pipeline behavior when
// GPU 1 and GPU 2 fault concurrently on the same page.
func TestMMU_ConcurrentMultiGPU_PipelineFaults(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	engine := NewMockEngine(ctrl)
	toTop := NewMockPort(ctrl)
	migrationPort := NewMockPort(ctrl)
	topSender := NewMockBufferedSender(ctrl)
	pageTable := vm.NewPageTable(12)

	builder := MakeBuilder().WithEngine(engine)
	mmu := builder.Build("MMU")
	mmu.topPort = toTop
	mmu.topSender = topSender
	mmu.migrationPort = migrationPort
	mmu.pageTable = pageTable

	page := vm.Page{
		PID:      1,
		VAddr:    0x7000,
		PAddr:    0x70000,
		PageSize: 4096,
		Valid:    true,
		DeviceID: 0, // Host GPU 0
		Unified:  true,
	}
	pageTable.Insert(page)

	req1 := vm.TranslationReqBuilder{}.WithVAddr(0x7000).WithDeviceID(1).WithPID(1).Build()
	req2 := vm.TranslationReqBuilder{}.WithVAddr(0x7000).WithDeviceID(2).WithPID(1).Build()

	// Both transactions present in walkingTranslations concurrently
	mmu.walkingTranslations = append(mmu.walkingTranslations,
		transaction{req: req1, cycleLeft: 0},
		transaction{req: req2, cycleLeft: 0},
	)

	// walkPageTable should finalize both walks into migrationQueue
	mmu.walkPageTable(1.0)

	if len(mmu.migrationQueue) != 2 {
		t.Fatalf("expected 2 transactions in migrationQueue, got %d", len(mmu.migrationQueue))
	}

	// First sendMigrationToDriver dispatches GPU 1
	var firstReq *vm.PageMigrationReqToDriver
	migrationPort.EXPECT().
		Send(gomock.Any()).
		Do(func(r *vm.PageMigrationReqToDriver) {
			firstReq = r
		}).
		Return(nil).
		Times(1)

	progress := mmu.sendMigrationToDriver(2.0)
	if !progress {
		t.Fatalf("expected progress on first migration dispatch")
	}
	if !mmu.isDoingMigration {
		t.Fatalf("expected mmu.isDoingMigration == true")
	}
	if firstReq.CurrAccessingGPUs[0] != 1 {
		t.Fatalf("expected first migration request to access GPU 1, got %v", firstReq.CurrAccessingGPUs)
	}

	// While migration is in flight, subsequent sendMigrationToDriver must NOT dispatch GPU 2
	progressBlocked := mmu.sendMigrationToDriver(3.0)
	if progressBlocked {
		t.Fatalf("expected sendMigrationToDriver to block while isDoingMigration is true")
	}
	if len(mmu.migrationQueue) != 1 {
		t.Fatalf("expected GPU 2 transaction to remain in migrationQueue, got len=%d", len(mmu.migrationQueue))
	}
}
