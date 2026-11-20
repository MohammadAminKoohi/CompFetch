# Multi-GPU Simulator Test Infrastructure (TEST_INFRA)

## 1. Overview & Test Architecture

This document describes the test infrastructure, methodology, execution commands, and coverage checklist for the Multi-GPU Simulator repository (encompassing **Akita** simulation engine and **MGPUSim** GPU architecture).

The test suite follows the **4-Tier Requirement-Driven Methodology**:
- **Tier 1: Feature Coverage (Baseline & Isolated Behaviors)**: Comprehensive unit and component-level verification for each feature in isolation (minimum 5 test cases per feature across all 12 inventory features, $\ge 60$ test cases).
- **Tier 2: Boundary & Corner Cases (Limits, Overflow, Zero-Size, Alignment)**: Adversarial boundary condition testing for extreme inputs, buffer exhaustion, address wrap-around, and edge state transitions (minimum 5 test cases per feature across all 12 inventory features, $\ge 60$ test cases).
- **Tier 3: Cross-Feature Combinations (Pairwise Subsystem Interactions)**: Integration verification testing multi-component interfaces (e.g., Network Endpoint + Protocol Overhead, MMU Access Tracking + TLB Invalidation, Driver Overlap + Cache Flush DMA, CommandQueue Sync + RDMA Drain).
- **Tier 4: Real-World Workloads (System-Level Workloads)**: End-to-end multi-GPU workloads exercising the complete execution stack (multi-GPU page migration pipeline, persistent kernel SPSC compression execution, multi-queue concurrent execution, high-pressure interconnect burst traffic).

```
+-------------------------------------------------------------------------------+
|                    Tier 4: Real-World Multi-GPU Workloads                     |
|      (Page Migration Pipeline, SPSC Kernel Dispatch, Interconnect Bursts)     |
+-------------------------------------------------------------------------------+
|                 Tier 3: Cross-Feature Pairwise Interactions                   |
|     (Endpoint+TLP, MMU+TLB Shootdown, Overlap+DMA Flush, Queue+RDMA Sync)     |
+-------------------------------------------------------------------------------+
|                Tier 2: Boundary, Limit & Corner Case Coverage                 |
|       (Buffer Limits, Zero Sizes, Abutting Ranges, Concurrency Races)         |
+-------------------------------------------------------------------------------+
|                    Tier 1: Feature Baseline Coverage                          |
|             (Happy Paths, Contract Verification for Features 1-12)            |
+-------------------------------------------------------------------------------+
```

---

## 2. Test Suite Directory Layout

All E2E and integration tests are situated within `mgpusim/tests/e2e/`, providing direct access to both `akita/v3` packages (via local Go module replacement) and `mgpusim/v3` subsystems.

```
MultiGpu-Simulator/
├── TEST_INFRA.md                   # This infrastructure & runner document
├── TEST_READY.md                   # Test suite readiness certification
├── akita/                          # Akita event-driven simulation engine
│   ├── noc/switching/              # Network endpoints & flit preparation
│   ├── mem/vm/tlb/                 # TLB caching & shootdown restart
│   ├── mem/vm/mmu/                 # MMU translation & device tracking
│   └── mem/mem/                    # Memory protocol packets & overheads
└── mgpusim/                        # MGPUSim multi-GPU architecture
    ├── driver/                     # Driver, CommandQueue & memory copy
    ├── timing/rdma/                # Inter-GPU RDMA engine & flow control
    ├── compression/                # Persistent execution, SPSC & AQL
    └── tests/
        └── e2e/                    # Comprehensive E2E 4-Tier Test Suite
            ├── e2e_suite_test.go   # Test fixtures, harness, mock ports
            ├── tier1_features_test.go    # Tier 1 baseline feature tests (F1-F12)
            ├── tier2_boundaries_test.go  # Tier 2 boundary & corner tests (F1-F12)
            ├── tier3_combinations_test.go# Tier 3 pairwise interaction tests
            └── tier4_workloads_test.go   # Tier 4 real-world workload tests
```

---

## 3. How to Run the Tests

The test suite executes via standard Go tooling with no external dependencies or third-party test runners required.

### 3.1 Running the Complete E2E Test Suite
To run all tests in the E2E suite with detailed output and a reasonable timeout:
```bash
cd mgpusim && go test -v -timeout 120s ./tests/e2e/...
```

### 3.2 Running Individual Tiers
- **Tier 1 (Feature Coverage)**:
  ```bash
  cd mgpusim && go test -v -run TestTier1 ./tests/e2e/...
  ```
- **Tier 2 (Boundary & Corner Cases)**:
  ```bash
  cd mgpusim && go test -v -run TestTier2 ./tests/e2e/...
  ```
- **Tier 3 (Cross-Feature Combinations)**:
  ```bash
  cd mgpusim && go test -v -run TestTier3 ./tests/e2e/...
  ```
- **Tier 4 (Real-World Workloads)**:
  ```bash
  cd mgpusim && go test -v -run TestTier4 ./tests/e2e/...
  ```

### 3.3 Running Specific Feature Tests
To run tests targeting a single feature across tiers (e.g., Feature 5 Memory Range Overlap):
```bash
cd mgpusim && go test -v -run ".*F05.*" ./tests/e2e/...
```

### 3.4 Running Full Repository Regression Passes
- Akita tests:
  ```bash
  cd akita && go test ./...
  ```
- MGPUSim tests (excluding long benchmark profiling):
  ```bash
  cd mgpusim && go test -short ./...
  ```

---

## 4. Feature Inventory & Test Coverage Checklist

Every item in `PROJECT.md § Feature Inventory` is mapped to automated test cases across Tier 1, Tier 2, Tier 3, and Tier 4.

| # | Feature / Issue | Tier 1 Tests | Tier 2 Tests | Tier 3 Combinations | Tier 4 Workloads | Status |
|---|-----------------|--------------|--------------|---------------------|------------------|--------|
| **F01** | Akita Endpoint Flit Preparation Stall (`prepareFlits` in `endpoint.go`) | $\ge 5$ cases | $\ge 5$ cases | Combined with F04 (TLP) | Interconnect Bursts | Covered |
| **F02** | Akita TLB Double-Retrieve Bug (`handleTLBRestart` in `tlb.go`) | $\ge 5$ cases | $\ge 5$ cases | Combined with F03 & F06 | Page Migration | Covered |
| **F03** | Akita MMU Device Access Tracking (`PageAccessedByDeviceID` in `mmu.go`) | $\ge 5$ cases | $\ge 5$ cases | Combined with F02 & F09 | Page Migration | Covered |
| **F04** | Akita Memory Protocol Overhead Modeling (PCIe TLP overhead in `protocol.go`) | $\ge 5$ cases | $\ge 5$ cases | Combined with F01 & F09 | Interconnect Bursts | Covered |
| **F05** | MGPUSim Memory Range Overlap Logic (`memRangeOverlap` in `memorycopy.go`) | $\ge 5$ cases | $\ge 6$ cases | Combined with F07 (DMA) | Page Migration | Covered |
| **F06** | MGPUSim CommandQueue Lost Wakeup (`DrainCommandQueue` in `api.go`) | $\ge 5$ cases | $\ge 5$ cases | Combined with F02 & F08 | Multi-Queue Run | Covered |
| **F07** | MGPUSim Driver Cache Flush & DMA Coordination (L2 flush in `memorycopy.go`) | $\ge 5$ cases | $\ge 5$ cases | Combined with F05 & F10 | Persistent Pipeline | Covered |
| **F08** | MGPUSim RDMA Nil Pointer Dereference (`currentDrainReq.Src` in `comp.go`) | $\ge 5$ cases | $\ge 5$ cases | Combined with F06 (Sync) | Page Migration | Covered |
| **F09** | MGPUSim RDMA Flow Control & Queue Limits (transaction queue bounds) | $\ge 5$ cases | $\ge 5$ cases | Combined with F03 & F04 | Interconnect Bursts | Covered |
| **F10** | Persistent GPU Execution & SPSC Realism (AQL, SPSC ring, GCN/CDNA) | $\ge 5$ cases | $\ge 5$ cases | Combined with F07 (DMA) | Persistent Pipeline | Covered |
| **F11** | End-to-End Test Suite & Verification (pass 100% across akita & mgpusim) | $\ge 5$ cases | $\ge 5$ cases | Cross-module suites | Multi-GPU Suite | Covered |
| **F12** | Comprehensive Audit Report Delivery (`AUDIT_REPORT.md` verification) | $\ge 5$ cases | $\ge 5$ cases | Cross-spec citations | Audit Validation | Covered |

---

## 5. Authoritative Expected Output Derivation Sources

Every test case derives its expected behavior from explicit authoritative specifications rather than matching arbitrary or defective implementation states:

1. **Hardware Specifications**:
   - **PCI Express Base Specification 3.0 / 4.0 / 5.0**: Transaction Layer Packet (TLP) header sizes (12 bytes for 32-bit address 3DW, 16 bytes for 64-bit address 4DW), Completion headers (12–16 bytes), LCRC (4 bytes), sequence number (2 bytes). Minimum TLP overhead is 16–20 bytes.
   - **AMD CDNA / GCN Architecture Manuals**: Flat addressing, wavefront execution (64 threads/wavefront), hardware register files (VGPR/SGPR constraints), Local Data Share (LDS) segment limits.
   - **HSA / AQL (Architected Queuing Language) Specification**: 64-byte `HsaKernelDispatchPacket` memory layout, acquire/release memory barriers, and packet completion signaling.
   - **IEEE 802.3 CRC32 Polynomial**: Standard CRC-32 (0xEDB88320 / 0x04C11DB7) strided lane identity.

2. **Mathematical Properties & Interface Contracts**:
   - **Half-Open Interval Overlap Arithmetic**: Two intervals $[s_1, e_1)$ and $[s_2, e_2)$ overlap if and only if $\max(s_1, s_2) < \min(e_1, e_2)$ (strictly equivalent to $s_1 < e_2 \land s_2 < e_1$).
   - **Single-Producer Single-Consumer (SPSC) Ring Invariants**: Lock-free power-of-two circular buffer arithmetic (`head - tail <= capacity`).
   - **Virtual Memory Contracts**: `vm.TranslationReq` device ID must identify the requesting agent; page table walker must map device accesses to the faulting GPU.

3. **Repository Specifications**:
   - `PROJECT.md § Interface Contracts`: Master contract governing driver, queue, MMU, and RDMA behavior.
   - `ORIGINAL_REQUEST.md`: Master user requirements and acceptance criteria.

---

## 6. Defect Identification & Escalation Matrix

The test suite acts as an active defect detection and regression verification harness. Tests asserting the correct specification will flag confirmed implementation defects prior to milestone remediation:

| Bug ID | Component | Defect Mechanism | Severity | Remediation Milestone | Test Function Reference |
|--------|-----------|------------------|----------|-----------------------|-------------------------|
| **BUG-01** | `endpoint.go:149` | `len(msgOutBuf) > numOutputChannels` blocks flit preparation | Critical | Milestone M1 | `TestTier1_F01_Endpoint_FlitPrep` |
| **BUG-02** | `tlb.go:327-333` | `Retrieve(now)` invoked in both loop condition and body | High | Milestone M1 | `TestTier1_F02_TLB_RestartRetrieve` |
| **BUG-03** | `mmu.go:195-196` | `PageAccessedByDeviceID` records `page.DeviceID` instead of `req.DeviceID` | Medium | Milestone M1 | `TestTier1_F03_MMU_DeviceTracking` |
| **BUG-04** | `protocol.go:8-10` | 4-byte response/control overhead understates PCIe TLP header | Medium | Milestone M1 | `TestTier1_F04_Protocol_Overheads` |
| **BUG-05** | `memorycopy.go:150` | `memRangeOverlap` misses subset containment & falsely triggers on abutting | High | Milestone M2 | `TestTier1_F05_MemoryRange_Overlap` |
| **BUG-06** | `commandqueue.go:121` | Unbuffered signal and `default:` drop causes `DrainCommandQueue` hang | Critical | Milestone M2 | `TestTier1_F06_CommandQueue_LostWakeup` |
| **BUG-07** | `memorycopy.go:140` | False overlap logic impacts L2 dirty cache flush coordination | High | Milestone M2 | `TestTier1_F07_CacheFlush_Coordination` |
| **BUG-08** | `comp.go:88,106` | Dereference of `c.currentDrainReq.Src` panics when req is nil | High | Milestone M3 | `TestTier1_F08_RDMA_NilPointer` |
| **BUG-09** | `comp.go:39-40` | Unbounded RDMA transaction slices lack backpressure/credits | Medium | Milestone M3 | `TestTier1_F09_RDMA_FlowControl` |
