# P7C changed files relative to reviewed P7B checkpoint

| File | Kind | Purpose |
|---|---|---|
| `akita/mem/cache/protocol.go` | production | Conditional control-message correlation/backpressure on the existing path; no new timing or architecture. |
| `akita/mem/cache/writearound/controlstage.go` | production | Conditional control-message correlation/backpressure on the existing path; no new timing or architecture. |
| `akita/mem/cache/writearound/migrationepoch_test.go` | test | Focused state, correlation, data, lifetime, failure, counter or integration assertions; earlier tests preserved. |
| `akita/mem/cache/writeevict/controlstage.go` | production | Conditional control-message correlation/backpressure on the existing path; no new timing or architecture. |
| `akita/mem/cache/writeevict/migrationepoch_test.go` | test | Focused state, correlation, data, lifetime, failure, counter or integration assertions; earlier tests preserved. |
| `akita/mem/cache/writethrough/controlstage.go` | production | Conditional control-message correlation/backpressure on the existing path; no new timing or architecture. |
| `akita/mem/cache/writethrough/migrationepoch_test.go` | test | Focused state, correlation, data, lifetime, failure, counter or integration assertions; earlier tests preserved. |
| `akita/mem/mem/protocol.go` | production | Conditional control-message correlation/backpressure on the existing path; no new timing or architecture. |
| `akita/mem/vm/addresstranslator/addresstranslator.go` | production | Conditional control-message correlation/backpressure on the existing path; no new timing or architecture. |
| `akita/mem/vm/migrationepoch.go` | production | Opt-in native migration authority/protocol correlation or binding to existing components; default OFF. |
| `akita/mem/vm/migrationepoch_test.go` | test | Focused state, correlation, data, lifetime, failure, counter or integration assertions; earlier tests preserved. |
| `akita/mem/vm/migrationobservation.go` | production | Opt-in native migration authority/protocol correlation or binding to existing components; default OFF. |
| `akita/mem/vm/mmu/migrationepoch.go` | production | Opt-in native migration authority/protocol correlation or binding to existing components; default OFF. |
| `akita/mem/vm/mmu/migrationepoch_test.go` | test | Focused state, correlation, data, lifetime, failure, counter or integration assertions; earlier tests preserved. |
| `akita/mem/vm/mmu/mmu.go` | production | Opt-in native migration dispatch, translation waiters and visibility routing; original MMU retained. |
| `akita/mem/vm/observation.go` | production | Conditional control-message correlation/backpressure on the existing path; no new timing or architecture. |
| `akita/mem/vm/pagetable.go` | production | Bind optional epoch authority to existing native page table; no replacement table. |
| `akita/mem/vm/protocol.go` | production | Conditional control-message correlation/backpressure on the existing path; no new timing or architecture. |
| `akita/mem/vm/tlb/migrationepoch_test.go` | test | Focused state, correlation, data, lifetime, failure, counter or integration assertions; earlier tests preserved. |
| `akita/mem/vm/tlb/tlb.go` | production | Validate allocation/version on existing TLB fill/use; bounded resident proof metadata; no replacement-policy change. |
| `akita/mem/vm/tlb/tlbmshr.go` | production | Validate allocation/version on existing TLB fill/use; bounded resident proof metadata; no replacement-policy change. |
| `akita/mem/vm/tlb/tlbprotocol.go` | production | Conditional control-message correlation/backpressure on the existing path; no new timing or architecture. |
| `docs/libra/07C-migration-contract.md` | documentation | P7C design, validation, current gate and remaining prerequisites. |
| `docs/libra/07C-migration-validation.md` | documentation | P7C design, validation, current gate and remaining prerequisites. |
| `docs/libra/08-entry-gate.md` | documentation | P7C design, validation, current gate and remaining prerequisites. |
| `docs/libra/STATUS.md` | documentation | P7C design, validation, current gate and remaining prerequisites. |
| `mgpusim/driver/driver.go` | production | Branch native migration handlers/checks into opt-in correlation/barrier path; original OFF handlers retained. |
| `mgpusim/driver/internal/memoryallocator.go` | production | Add separate pending-reservation bookkeeping to existing process-safe allocator. |
| `mgpusim/driver/internal/migrationreservation.go` | production | Private PID/generation-bound destination reserve/commit/pre-control abort; source retained. |
| `mgpusim/driver/internal/migrationreservation_test.go` | test | Focused state, correlation, data, lifetime, failure, counter or integration assertions; earlier tests preserved. |
| `mgpusim/driver/migrationepoch.go` | production | Opt-in native migration authority/protocol correlation or binding to existing components; default OFF. |
| `mgpusim/driver/migrationepoch_test.go` | test | Focused state, correlation, data, lifetime, failure, counter or integration assertions; earlier tests preserved. |
| `mgpusim/protocol/cuprotocol.go` | production | Conditional control-message correlation/backpressure on the existing path; no new timing or architecture. |
| `mgpusim/protocol/driverprotocol.go` | production | Conditional control-message correlation/backpressure on the existing path; no new timing or architecture. |
| `mgpusim/protocol/migrationepoch.go` | production | Opt-in native migration authority/protocol correlation or binding to existing components; default OFF. |
| `mgpusim/research/libra/migration_epoch_adversarial_test.go` | test | Focused state, correlation, data, lifetime, failure, counter or integration assertions; earlier tests preserved. |
| `mgpusim/research/libra/migration_epoch_failure_test.go` | test | Focused state, correlation, data, lifetime, failure, counter or integration assertions; earlier tests preserved. |
| `mgpusim/research/libra/migration_epoch_test.go` | test | Focused state, correlation, data, lifetime, failure, counter or integration assertions; earlier tests preserved. |
| `mgpusim/research/libra/migration_epoch_timing_test.go` | test | Focused state, correlation, data, lifetime, failure, counter or integration assertions; earlier tests preserved. |
| `mgpusim/research/libra/migration_epoch_trace_test.go` | test | Focused state, correlation, data, lifetime, failure, counter or integration assertions; earlier tests preserved. |
| `mgpusim/research/libra/migration_epoch_validation_test.go` | test | Focused state, correlation, data, lifetime, failure, counter or integration assertions; earlier tests preserved. |
| `mgpusim/research/libra/mmp/predictor.go` | production | Preserve native epoch/identity proof through existing trace, original prediction, estimator/PPC pipeline and replay. |
| `mgpusim/research/libra/mmp/traceadapter/adapter.go` | production | Preserve native epoch/identity proof through existing trace, original prediction, estimator/PPC pipeline and replay. |
| `mgpusim/research/libra/pipeline/nativebinding.go` | production | Causal native allocation/version ledger and existing policy-only reset on allocation change. |
| `mgpusim/research/libra/pipeline/nativebinding_test.go` | test | Focused state, correlation, data, lifetime, failure, counter or integration assertions; earlier tests preserved. |
| `mgpusim/research/libra/pipeline/pipeline.go` | production | Preserve native epoch/identity proof through existing trace, original prediction, estimator/PPC pipeline and replay. |
| `mgpusim/research/libra/ppc/coordinator.go` | production | Preserve native epoch/identity proof through existing trace, original prediction, estimator/PPC pipeline and replay. |
| `mgpusim/research/libra/replay/shadow.go` | production | Preserve native epoch/identity proof through existing trace, original prediction, estimator/PPC pipeline and replay. |
| `mgpusim/research/libra/trace/collector.go` | production | Preserve native epoch/identity proof through existing trace, original prediction, estimator/PPC pipeline and replay. |
| `mgpusim/research/libra/trace/migration.go` | production | Preserve native epoch/identity proof through existing trace, original prediction, estimator/PPC pipeline and replay. |
| `mgpusim/research/libra/trace/migration_test.go` | test | Focused state, correlation, data, lifetime, failure, counter or integration assertions; earlier tests preserved. |
| `mgpusim/research/libra/trace/schema.go` | production | Preserve native epoch/identity proof through existing trace, original prediction, estimator/PPC pipeline and replay. |
| `mgpusim/samples/runner/migrationepoch.go` | production | Opt-in native migration authority/protocol correlation or binding to existing components; default OFF. |
| `mgpusim/samples/runner/platform.go` | production | Explicit cold/default-OFF serial-platform epoch setup. |
| `mgpusim/timing/cp/commandprocessor.go` | production | Correlate actual driver/child drain, shootdown, copy and restart controls against expected ACKs. |
| `mgpusim/timing/cp/migrationepoch.go` | production | Opt-in native migration authority/protocol correlation or binding to existing components; default OFF. |
| `mgpusim/timing/cp/migrationepoch_test.go` | test | Focused state, correlation, data, lifetime, failure, counter or integration assertions; earlier tests preserved. |
| `mgpusim/timing/cu/computeunit.go` | production | Conditional control-message correlation/backpressure on the existing path; no new timing or architecture. |
| `mgpusim/timing/pagemigrationcontroller/migrationepoch.go` | production | Opt-in native migration authority/protocol correlation or binding to existing components; default OFF. |
| `mgpusim/timing/pagemigrationcontroller/pmc.go` | production | Track actual unique sent copy pulls/writes and matched acknowledgements before completion. |
| `mgpusim/timing/pagemigrationcontroller/pmcprotocol.go` | production | Track actual unique sent copy pulls/writes and matched acknowledgements before completion. |
| `mgpusim/timing/rdma/comp.go` | production | Conditional control-message correlation/backpressure on the existing path; no new timing or architecture. |
| `mgpusim/timing/rdma/rdmaprotocol.go` | production | Conditional control-message correlation/backpressure on the existing path; no new timing or architecture. |
| `mgpusim/timing/rob/rob.go` | production | Conditional control-message correlation/backpressure on the existing path; no new timing or architecture. |
| `scripts/libra-phase7c-report.py` | script | Fresh reproducible validation/evidence reconciliation; never executes policy actions. |
| `scripts/libra-phase7c.py` | script | Fresh reproducible validation/evidence reconciliation; never executes policy actions. |
