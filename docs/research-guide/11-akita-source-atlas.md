# 11. Local Akita v3 source atlas

[Guide index](README.md)

Inventory: **340 Go files**, **189 non-test Go files**, **151 test/mock Go files**, in **49 source directories**.

Package explanations are curated. Per-file declarations and source comments are extracted with the Go parser; short comment excerpts describe author intent and are not independent validation. Every non-test Go file has an entry. Test/mock files are listed separately by package. Symbols shown are selected entry points, not an exhaustive API signature reference.

This atlas includes alternate executables, examples, tooling, and acceptance programs. Presence in the tree does not imply use in the default GPU/platform. Non-Go kernel binaries, datasets, frontends, docs, and build configuration are covered in the support-artifact notes at the end.

Regenerate from the workspace root using the commands documented in [scripts/generate_atlas.py](scripts/generate_atlas.py).

## Source directories

- [analysis](#pkg-analysis)
- [daisen](#pkg-daisen)
- [daisen/static](#pkg-daisen-static)
- [mem/acceptancetests](#pkg-mem-acceptancetests)
- [mem/acceptancetests/dram](#pkg-mem-acceptancetests-dram)
- [mem/acceptancetests/idealmemcontroller](#pkg-mem-acceptancetests-idealmemcontroller)
- [mem/acceptancetests/writearoundcache](#pkg-mem-acceptancetests-writearoundcache)
- [mem/acceptancetests/writebackcache](#pkg-mem-acceptancetests-writebackcache)
- [mem/acceptancetests/writeevictcache](#pkg-mem-acceptancetests-writeevictcache)
- [mem/acceptancetests/writethroughcache](#pkg-mem-acceptancetests-writethroughcache)
- [mem/cache](#pkg-mem-cache)
- [mem/cache/writearound](#pkg-mem-cache-writearound)
- [mem/cache/writeback](#pkg-mem-cache-writeback)
- [mem/cache/writeevict](#pkg-mem-cache-writeevict)
- [mem/cache/writethrough](#pkg-mem-cache-writethrough)
- [mem/dram](#pkg-mem-dram)
- [mem/dram/internal/addressmapping](#pkg-mem-dram-internal-addressmapping)
- [mem/dram/internal/cmdq](#pkg-mem-dram-internal-cmdq)
- [mem/dram/internal/org](#pkg-mem-dram-internal-org)
- [mem/dram/internal/signal](#pkg-mem-dram-internal-signal)
- [mem/dram/internal/trans](#pkg-mem-dram-internal-trans)
- [mem/idealmemcontroller](#pkg-mem-idealmemcontroller)
- [mem/mem](#pkg-mem-mem)
- [mem/trace](#pkg-mem-trace)
- [mem/vm](#pkg-mem-vm)
- [mem/vm/addresstranslator](#pkg-mem-vm-addresstranslator)
- [mem/vm/mmu](#pkg-mem-vm-mmu)
- [mem/vm/tlb](#pkg-mem-vm-tlb)
- [mem/vm/tlb/internal](#pkg-mem-vm-tlb-internal)
- [monitoring](#pkg-monitoring)
- [monitoring/web](#pkg-monitoring-web)
- [noc/acceptance](#pkg-noc-acceptance)
- [noc/acceptance/dgx_single_p2p](#pkg-noc-acceptance-dgx-single-p2p)
- [noc/acceptance/dgx_single_random](#pkg-noc-acceptance-dgx-single-random)
- [noc/acceptance/pcie_p2p](#pkg-noc-acceptance-pcie-p2p)
- [noc/acceptance/pcie_random](#pkg-noc-acceptance-pcie-random)
- [noc/messaging](#pkg-noc-messaging)
- [noc/networking/arbitration](#pkg-noc-networking-arbitration)
- [noc/networking/mesh](#pkg-noc-networking-mesh)
- [noc/networking/networkconnector](#pkg-noc-networking-networkconnector)
- [noc/networking/noctracing](#pkg-noc-networking-noctracing)
- [noc/networking/nvlink](#pkg-noc-networking-nvlink)
- [noc/networking/pcie](#pkg-noc-networking-pcie)
- [noc/networking/routing](#pkg-noc-networking-routing)
- [noc/networking/switching](#pkg-noc-networking-switching)
- [noc/standalone](#pkg-noc-standalone)
- [pipelining](#pkg-pipelining)
- [sim](#pkg-sim)
- [tracing](#pkg-tracing)

<a id="pkg-analysis"></a>

## `analysis`

Sampled component/port/buffer analysis and performance recording.

[Open source directory](../../akita/analysis)

- [buffer_analyzer.go](../../akita/analysis/buffer_analyzer.go) — Source comment: BufferAnalyzer can periodically record the buffer level of a buffer.
  types: `BufferAnalyzer`, `BufferAnalyzerBuilder`; entry points: `Func`, `summarize`, `summarizePeriod`, `resetPeriod`, `periodStartTime`, `periodEndTime`; 7 additional declarations in source.
- [doc.go](../../akita/analysis/doc.go) — Package analysis provides a set of functions to analyze the bottleneck of the system under simulation.
- [perf_analyzer.go](../../akita/analysis/perf_analyzer.go) — Source comment: PerfAnalyzerEntry is a single entry in the performance database.
  types: `PerfAnalyzerEntry`, `PerfLogger`, `PerfAnalyzer`, `PerfAnalyzerBuilder`; entry points: `RegisterEngine`, `RegisterComponent`, `registerComponentBuffers`, `registerComponentOrPortBuffers`, `RegisterBuffer`, `registerComponentPorts`; 9 additional declarations in source.
- [perf_analyzer_backend.go](../../akita/analysis/perf_analyzer_backend.go) — Source comment: PerfAnalyzerBackend is the interface that provides the service that can record performance data entries.
  types: `PerfAnalyzerBackend`, `CSVBackend`, `SQLiteBackend`; entry points: `NewCSVPerfAnalyzerBackend`, `AddDataEntry`, `Flush`, `NewSQLitePerfAnalyzerBackend`, `AddDataEntry`, `Flush`; 3 additional declarations in source.
- [port_analyzer.go](../../akita/analysis/port_analyzer.go) — Source comment: PortAnalyzer is a hook for the amount of traffic that passes through a Port.
  types: `PortAnalyzer`, `PortAnalyzerBuilder`; entry points: `Func`, `summarize`, `periodStartTime`, `periodEndTime`, `MakePortAnalyzerBuilder`, `Build`; 4 additional declarations in source.

Tests and fixtures: [analysis_suite_test.go](../../akita/analysis/analysis_suite_test.go); [buffer_analyzer_test.go](../../akita/analysis/buffer_analyzer_test.go); [mock_analysis_test.go](../../akita/analysis/mock_analysis_test.go); [mock_sim_test.go](../../akita/analysis/mock_sim_test.go); [port_analyzer_test.go](../../akita/analysis/port_analyzer_test.go).

<a id="pkg-daisen"></a>

## `daisen`

Matching v3 post-simulation trace visualization server, trace queries and component information.

[Open source directory](../../akita/daisen)

- [componentinfo.go](../../akita/daisen/componentinfo.go) — Executable entry point/setup; inspect main and its called builders/workload.
  types: `TimeValue`, `ComponentInfo`, `timestamp`, `timestamps`, `taskFilter`; entry points: `httpComponentNames`, `httpComponentInfo`, `taskIsReqIn`, `calculateReqIn`, `calculateReqComplete`, `calculateAvgLatency`; 10 additional declarations in source.
- [server.go](../../akita/daisen/server.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`, `parseArgs`, `mustBeOneAndOnlyOneSource`, `startServer`, `connectToDB`, `startAPIServer`; 2 additional declarations in source.
- [trace.go](../../akita/daisen/trace.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `httpTrace`.

<a id="pkg-daisen-static"></a>

## `daisen/static`

Visualization frontend/embedded assets; inspect source under static/src for frontend changes.

[Open source directory](../../akita/daisen/static)

- [web.go](../../akita/daisen/static/web.go) — Package static includes the static web pages for Daisen.
  entry points: `GetAssets`.

Tests and fixtures: [web_suite_test.go](../../akita/daisen/static/web_suite_test.go).

<a id="pkg-mem-acceptancetests"></a>

## `mem/acceptancetests`

Memory acceptance agents and setup support, not a default hardware component.

[Open source directory](../../akita/mem/acceptancetests)

- [memoryagent.go](../../akita/mem/acceptancetests/memoryagent.go) — Package acceptancetests provides utility data structure definitions for writing memory system acceptance tests.
  types: `MemAccessAgent`; entry points: `checkReadResult`, `Tick`, `processMsgRsp`, `shouldRead`, `doRead`, `randomReadAddress`; 8 additional declarations in source.

<a id="pkg-mem-acceptancetests-dram"></a>

## `mem/acceptancetests/dram`

Integration/acceptance or determinism workload/test scaffolding. Use to exercise system behavior; this is not a default hardware stage.

[Open source directory](../../akita/mem/acceptancetests/dram)

- [test.go](../../akita/mem/acceptancetests/dram/test.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-mem-acceptancetests-idealmemcontroller"></a>

## `mem/acceptancetests/idealmemcontroller`

Integration/acceptance or determinism workload/test scaffolding. Use to exercise system behavior; this is not a default hardware stage.

[Open source directory](../../akita/mem/acceptancetests/idealmemcontroller)

- [test.go](../../akita/mem/acceptancetests/idealmemcontroller/test.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`.

<a id="pkg-mem-acceptancetests-writearoundcache"></a>

## `mem/acceptancetests/writearoundcache`

Integration/acceptance or determinism workload/test scaffolding. Use to exercise system behavior; this is not a default hardware stage.

[Open source directory](../../akita/mem/acceptancetests/writearoundcache)

- [test.go](../../akita/mem/acceptancetests/writearoundcache/test.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`, `initSeed`, `buildEnvironment`, `runSimulation`, `allMsgsMustBeSent`.

<a id="pkg-mem-acceptancetests-writebackcache"></a>

## `mem/acceptancetests/writebackcache`

Integration/acceptance or determinism workload/test scaffolding. Use to exercise system behavior; this is not a default hardware stage.

[Open source directory](../../akita/mem/acceptancetests/writebackcache)

- [test.go](../../akita/mem/acceptancetests/writebackcache/test.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`, `initSeed`, `buildEnvironment`, `runSimulation`, `allMsgsMustBeSent`.

<a id="pkg-mem-acceptancetests-writeevictcache"></a>

## `mem/acceptancetests/writeevictcache`

Integration/acceptance or determinism workload/test scaffolding. Use to exercise system behavior; this is not a default hardware stage.

[Open source directory](../../akita/mem/acceptancetests/writeevictcache)

- [test.go](../../akita/mem/acceptancetests/writeevictcache/test.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`, `initSeed`, `buildEnvironment`, `runSimulation`, `allMsgsMustBeSent`.

<a id="pkg-mem-acceptancetests-writethroughcache"></a>

## `mem/acceptancetests/writethroughcache`

Integration/acceptance or determinism workload/test scaffolding. Use to exercise system behavior; this is not a default hardware stage.

[Open source directory](../../akita/mem/acceptancetests/writethroughcache)

- [test.go](../../akita/mem/acceptancetests/writethroughcache/test.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`, `initSeed`, `buildEnvironment`, `runSimulation`, `allMsgsMustBeSent`.

<a id="pkg-mem-cache"></a>

## `mem/cache`

Shared cache directory, block metadata, MSHRs, victim selection, and control contracts. A tag directory is not automatically an inter-GPU coherence directory.

[Open source directory](../../akita/mem/cache)

- [directory.go](../../akita/mem/cache/directory.go) — Source comment: A Block of a cache is the information that is associated with a cache line
  types: `Block`, `Set`, `Directory`, `DirectoryImpl`; entry points: `NewDirectory`, `TotalSize`, `getSet`, `Lookup`, `FindVictim`, `Visit`; 3 additional declarations in source.
- [doc.go](../../akita/mem/cache/doc.go) — Package cache provides the basic commonly used utility data structures for cache implementation.
- [mshr.go](../../akita/mem/cache/mshr.go) — Source comment: MSHREntry is an entry in MSHR
  types: `MSHREntry`, `MSHR`, `mshrImpl`; entry points: `NewMSHREntry`, `NewMSHR`, `Add`, `Query`, `Remove`, `AllEntries`; 2 additional declarations in source.
- [protocol.go](../../akita/mem/cache/protocol.go) — Source comment: FlushReq is the request send to a cache unit to request it to flush all the cache lines.
  types: `FlushReq`, `FlushReqBuilder`, `FlushRsp`, `FlushRspBuilder`, `RestartReq`; entry points: `Meta`, `InvalidateAllCacheLines`, `DiscardInflight`, `PauseAfterFlushing`, `Build`, `Meta`; 22 additional declarations in source.
- [victimfinder.go](../../akita/mem/cache/victimfinder.go) — Source comment: A VictimFinder decides with block should be evicted
  types: `VictimFinder`, `LRUVictimFinder`; entry points: `NewLRUVictimFinder`, `FindVictim`.

Tests and fixtures: [cache_suite_test.go](../../akita/mem/cache/cache_suite_test.go); [directory_test.go](../../akita/mem/cache/directory_test.go); [mock_cache_test.go](../../akita/mem/cache/mock_cache_test.go); [mshr_test.go](../../akita/mem/cache/mshr_test.go).

<a id="pkg-mem-cache-writearound"></a>

## `mem/cache/writearound`

Baseline vector L1 policy: staged admission, directory/miss merge, coalescing, banks, fills, response and control. Read allocation/partial-write behavior before modifying.

[Open source directory](../../akita/mem/cache/writearound)

- [bankstage.go](../../akita/mem/cache/writearound/bankstage.go) — Defines bankTransaction, bankStage, TaskID, Reset.
  types: `bankTransaction`, `bankStage`; entry points: `TaskID`, `Reset`, `Tick`, `extractFromBuf`, `finalizeTrans`, `finalizeReadHitTrans`; 3 additional declarations in source.
- [bottomparser.go](../../akita/mem/cache/writearound/bottomparser.go) — Defines bottomParser, Tick, processDoneRsp, processDataReady.
  types: `bottomParser`; entry points: `Tick`, `processDoneRsp`, `processDataReady`, `mergeMSHRData`, `finalizeMSHRTrans`, `findTransactionByWriteToBottomID`; 3 additional declarations in source.
- [builder.go](../../akita/mem/cache/writearound/builder.go) — Source comment: A Builder can build an writearound cache
  types: `Builder`; entry points: `NewBuilder`, `Build`, `buildStages`, `buildDirStage`, `buildBankStages`, `assertAllRequiredInformationIsAvailable`; 13 additional declarations in source.
- [cache.go](../../akita/mem/cache/writearound/cache.go) — Source comment: A Cache is a customized L1 cache the for R9nano GPUs.
  types: `Cache`; entry points: `SetLowModuleFinder`, `Tick`, `runPipeline`, `tickRespondStage`, `tickParseBottomStage`, `tickBankStage`; 2 additional declarations in source.
- [coalescer.go](../../akita/mem/cache/writearound/coalescer.go) — Defines coalescer, Reset, Tick, processReq.
  types: `coalescer`; entry points: `Reset`, `Tick`, `processReq`, `processGL0InvalidateReq`, `processReqCoalescable`, `processReqNoncoalescable`; 8 additional declarations in source.
- [controlstage.go](../../akita/mem/cache/writearound/controlstage.go) — Defines controlStage, Tick, processCurrentFlush, hardResetCache.
  types: `controlStage`; entry points: `Tick`, `processCurrentFlush`, `hardResetCache`, `flushPort`, `flushBuffer`, `processNewRequest`; 3 additional declarations in source.
- [directory.go](../../akita/mem/cache/writearound/directory.go) — Defines dirPipelineItem, directory, TaskID, Tick.
  types: `dirPipelineItem`, `directory`; entry points: `TaskID`, `Tick`, `processRead`, `processMSHRHit`, `processReadHit`, `processReadMiss`; 6 additional declarations in source.
- [doc.go](../../akita/mem/cache/writearound/doc.go) — Package writearound provides a GCN3 GPU L1 cache implementation.
- [respondstage.go](../../akita/mem/cache/writearound/respondstage.go) — Defines respondStage, Tick, respondReadTrans, respondWriteTrans.
  types: `respondStage`; entry points: `Tick`, `respondReadTrans`, `respondWriteTrans`, `removeTransaction`.
- [transaction.go](../../akita/mem/cache/writearound/transaction.go) — Defines bankActionType, transaction, Address, PID.
  types: `bankActionType`, `transaction`; entry points: `Address`, `PID`.

Tests and fixtures: [bankstage_test.go](../../akita/mem/cache/writearound/bankstage_test.go); [bottomparser_test.go](../../akita/mem/cache/writearound/bottomparser_test.go); [cache_test.go](../../akita/mem/cache/writearound/cache_test.go); [coalescer_test.go](../../akita/mem/cache/writearound/coalescer_test.go); [controlstage_test.go](../../akita/mem/cache/writearound/controlstage_test.go); [directory_test.go](../../akita/mem/cache/writearound/directory_test.go); [mock_cache_test.go](../../akita/mem/cache/writearound/mock_cache_test.go); [mock_mem_test.go](../../akita/mem/cache/writearound/mock_mem_test.go); [mock_pipelinging_test.go](../../akita/mem/cache/writearound/mock_pipelinging_test.go); [mock_sim_test.go](../../akita/mem/cache/writearound/mock_sim_test.go); [respondstage_test.go](../../akita/mem/cache/writearound/respondstage_test.go); [writearound_suite_test.go](../../akita/mem/cache/writearound/writearound_suite_test.go).

<a id="pkg-mem-cache-writeback"></a>

## `mem/cache/writeback`

Baseline L2: top parser, directory, bank, MSHR replay, fetch/dirty eviction/write buffer, and flush state machine.

[Open source directory](../../akita/mem/cache/writeback)

- [bankstage.go](../../akita/mem/cache/writeback/bankstage.go) — Defines bankStage, bufferImpl, bankPipelineElem, Name.
  types: `bankStage`, `bufferImpl`, `bankPipelineElem`; entry points: `Name`, `CanPush`, `Push`, `Pop`, `Peek`, `Capacity`; 15 additional declarations in source.
- [builder.go](../../akita/mem/cache/writeback/builder.go) — Source comment: A Builder can build writeback caches
  types: `Builder`; entry points: `MakeBuilder`, `Build`, `configureCache`, `createPorts`, `createPortSenders`, `createInternalStages`; 17 additional declarations in source.
- [directorystage.go](../../akita/mem/cache/writeback/directorystage.go) — Defines dirPipelineItem, directoryStage, TaskID, Tick.
  types: `dirPipelineItem`, `directoryStage`; entry points: `TaskID`, `Tick`, `processTransaction`, `acceptNewTransaction`, `Reset`, `doRead`; 18 additional declarations in source.
- [doc.go](../../akita/mem/cache/writeback/doc.go) — Package writeback implements a writeback cache.
- [flusher.go](../../akita/mem/cache/writeback/flusher.go) — Defines flusher, Tick, processPreFlushing, existInflightTransaction.
  types: `flusher`; entry points: `Tick`, `processPreFlushing`, `existInflightTransaction`, `prepareBlockToFlushList`, `processFlush`, `extractFromPort`; 4 additional declarations in source.
- [mshrstage.go](../../akita/mem/cache/writeback/mshrstage.go) — Defines mshrStage, Tick, Reset, processOneReq.
  types: `mshrStage`; entry points: `Tick`, `Reset`, `processOneReq`, `respondRead`, `respondWrite`, `removeTransaction`; 1 additional declarations in source.
- [topparser.go](../../akita/mem/cache/writeback/topparser.go) — Defines topParser, Tick.
  types: `topParser`; entry points: `Tick`.
- [transaction.go](../../akita/mem/cache/writeback/transaction.go) — Defines action, transaction, accessReq, req.
  types: `action`, `transaction`; entry points: `accessReq`, `req`.
- [util.go](../../akita/mem/cache/writeback/util.go) — Defines getCacheLineID, bankID, clearPort.
  entry points: `getCacheLineID`, `bankID`, `clearPort`.
- [writebackcache.go](../../akita/mem/cache/writeback/writebackcache.go) — Source comment: A Cache in the writeback package is a cache that performs the write-back policy.
  types: `cacheState`, `Cache`; entry points: `SetLowModuleFinder`, `Tick`, `runPipeline`, `runStage`, `discardInflightTransactions`.
- [writebufferstage.go](../../akita/mem/cache/writeback/writebufferstage.go) — Defines writeBufferStage, Tick, processNewTransaction, processWriteBufferFetch.
  types: `writeBufferStage`; entry points: `Tick`, `processNewTransaction`, `processWriteBufferFetch`, `findDataLocally`, `sendFetchedDataToBank`, `fetchFromBottom`; 14 additional declarations in source.

Tests and fixtures: [bankstage_test.go](../../akita/mem/cache/writeback/bankstage_test.go); [directorystage_test.go](../../akita/mem/cache/writeback/directorystage_test.go); [flusher_test.go](../../akita/mem/cache/writeback/flusher_test.go); [mock_cache_test.go](../../akita/mem/cache/writeback/mock_cache_test.go); [mock_mem_test.go](../../akita/mem/cache/writeback/mock_mem_test.go); [mock_pipelining_test.go](../../akita/mem/cache/writeback/mock_pipelining_test.go); [mock_sim_test.go](../../akita/mem/cache/writeback/mock_sim_test.go); [mshrstage_test.go](../../akita/mem/cache/writeback/mshrstage_test.go); [topparser_test.go](../../akita/mem/cache/writeback/topparser_test.go); [writebackcache_test.go](../../akita/mem/cache/writeback/writebackcache_test.go); [writebufferstage_test.go](../../akita/mem/cache/writeback/writebufferstage_test.go).

<a id="pkg-mem-cache-writeevict"></a>

## `mem/cache/writeevict`

Available write-evict cache policy. It is not selected by the default R9 Nano timing assembly.

[Open source directory](../../akita/mem/cache/writeevict)

- [bankstage.go](../../akita/mem/cache/writeevict/bankstage.go) — Defines bankTransaction, bankStage, TaskID, Reset.
  types: `bankTransaction`, `bankStage`; entry points: `TaskID`, `Reset`, `Tick`, `extractFromBuf`, `finalizeTrans`, `finalizeReadHitTrans`; 3 additional declarations in source.
- [bottomparser.go](../../akita/mem/cache/writeevict/bottomparser.go) — Defines bottomParser, Tick, processDoneRsp, processDataReady.
  types: `bottomParser`; entry points: `Tick`, `processDoneRsp`, `processDataReady`, `mergeMSHRData`, `finalizeMSHRTrans`, `findTransactionByWriteToBottomID`; 3 additional declarations in source.
- [builder.go](../../akita/mem/cache/writeevict/builder.go) — Source comment: A Builder can build an writearound cache
  types: `Builder`; entry points: `NewBuilder`, `Build`, `createPorts`, `buildStages`, `buildDirStage`, `buildBankStages`; 14 additional declarations in source.
- [cache.go](../../akita/mem/cache/writeevict/cache.go) — Source comment: A Cache is a customized L1 cache the for R9nano GPUs.
  types: `Cache`; entry points: `SetLowModuleFinder`, `Tick`, `runPipeline`, `tickRespondStage`, `tickParseBottomStage`, `tickBankStage`; 2 additional declarations in source.
- [coalescer.go](../../akita/mem/cache/writeevict/coalescer.go) — Defines coalescer, Reset, Tick, processReq.
  types: `coalescer`; entry points: `Reset`, `Tick`, `processReq`, `processReqCoalescable`, `processReqNoncoalescable`, `processReqLastInWaveCoalescable`; 7 additional declarations in source.
- [controlstage.go](../../akita/mem/cache/writeevict/controlstage.go) — Defines controlStage, Tick, processCurrentFlush, hardResetCache.
  types: `controlStage`; entry points: `Tick`, `processCurrentFlush`, `hardResetCache`, `flushPort`, `flushBuffer`, `processNewRequest`; 3 additional declarations in source.
- [directory.go](../../akita/mem/cache/writeevict/directory.go) — Defines dirPipelineItem, directory, TaskID, Tick.
  types: `dirPipelineItem`, `directory`; entry points: `TaskID`, `Tick`, `processRead`, `processMSHRHit`, `processReadHit`, `processReadMiss`; 6 additional declarations in source.
- [doc.go](../../akita/mem/cache/writeevict/doc.go) — Package writeevict provides a RDNA GPU L1 cache implementation.
- [respondstage.go](../../akita/mem/cache/writeevict/respondstage.go) — Defines respondStage, Tick, respondReadTrans, respondWriteTrans.
  types: `respondStage`; entry points: `Tick`, `respondReadTrans`, `respondWriteTrans`, `removeTransaction`.
- [transaction.go](../../akita/mem/cache/writeevict/transaction.go) — Defines bankActionType, transaction, Address, PID.
  types: `bankActionType`, `transaction`; entry points: `Address`, `PID`.

Tests and fixtures: [bankstage_test.go](../../akita/mem/cache/writeevict/bankstage_test.go); [bottomparser_test.go](../../akita/mem/cache/writeevict/bottomparser_test.go); [cache_test.go](../../akita/mem/cache/writeevict/cache_test.go); [coalescer_test.go](../../akita/mem/cache/writeevict/coalescer_test.go); [controlstage_test.go](../../akita/mem/cache/writeevict/controlstage_test.go); [directory_test.go](../../akita/mem/cache/writeevict/directory_test.go); [mock_cache_test.go](../../akita/mem/cache/writeevict/mock_cache_test.go); [mock_mem_test.go](../../akita/mem/cache/writeevict/mock_mem_test.go); [mock_pipelinging_test.go](../../akita/mem/cache/writeevict/mock_pipelinging_test.go); [mock_sim_test.go](../../akita/mem/cache/writeevict/mock_sim_test.go); [respondstage_test.go](../../akita/mem/cache/writeevict/respondstage_test.go); [writeevict_suite_test.go](../../akita/mem/cache/writeevict/writeevict_suite_test.go).

<a id="pkg-mem-cache-writethrough"></a>

## `mem/cache/writethrough`

Baseline scalar/instruction L1 policy, with staged directory/bank/fill/response and control behavior.

[Open source directory](../../akita/mem/cache/writethrough)

- [bankstage.go](../../akita/mem/cache/writethrough/bankstage.go) — Defines bankTransaction, bankStage, TaskID, Reset.
  types: `bankTransaction`, `bankStage`; entry points: `TaskID`, `Reset`, `Tick`, `extractFromBuf`, `finalizeTrans`, `finalizeReadHitTrans`; 3 additional declarations in source.
- [bottomparser.go](../../akita/mem/cache/writethrough/bottomparser.go) — Defines bottomParser, Tick, processDoneRsp, processDataReady.
  types: `bottomParser`; entry points: `Tick`, `processDoneRsp`, `processDataReady`, `mergeMSHRData`, `finalizeMSHRTrans`, `findTransactionByWriteToBottomID`; 3 additional declarations in source.
- [builder.go](../../akita/mem/cache/writethrough/builder.go) — Source comment: A Builder can build an writethrough cache
  types: `Builder`; entry points: `NewBuilder`, `Build`, `buildStages`, `buildDirStage`, `buildBankStages`, `assertAllRequiredInformationIsAvailable`; 13 additional declarations in source.
- [cache.go](../../akita/mem/cache/writethrough/cache.go) — Source comment: A Cache is a customized L1 cache the for R9nano GPUs.
  types: `Cache`; entry points: `SetLowModuleFinder`, `Tick`, `runPipeline`, `tickRespondStage`, `tickParseBottomStage`, `tickBankStage`; 2 additional declarations in source.
- [coalescer.go](../../akita/mem/cache/writethrough/coalescer.go) — Defines coalescer, Reset, Tick, processReq.
  types: `coalescer`; entry points: `Reset`, `Tick`, `processReq`, `processGL0InvalidateReq`, `processReqCoalescable`, `processReqNoncoalescable`; 8 additional declarations in source.
- [controlstage.go](../../akita/mem/cache/writethrough/controlstage.go) — Defines controlStage, Tick, processCurrentFlush, hardResetCache.
  types: `controlStage`; entry points: `Tick`, `processCurrentFlush`, `hardResetCache`, `flushPort`, `flushBuffer`, `processNewRequest`; 3 additional declarations in source.
- [directory.go](../../akita/mem/cache/writethrough/directory.go) — Defines dirPipelineItem, directory, TaskID, Tick.
  types: `dirPipelineItem`, `directory`; entry points: `TaskID`, `Tick`, `processRead`, `processMSHRHit`, `processReadHit`, `processReadMiss`; 8 additional declarations in source.
- [doc.go](../../akita/mem/cache/writethrough/doc.go) — Package writethrough provides a GCN3 GPU L1 cache implementation.
- [respondstage.go](../../akita/mem/cache/writethrough/respondstage.go) — Defines respondStage, Tick, respondReadTrans, respondWriteTrans.
  types: `respondStage`; entry points: `Tick`, `respondReadTrans`, `respondWriteTrans`, `removeTransaction`.
- [transaction.go](../../akita/mem/cache/writethrough/transaction.go) — Defines bankActionType, transaction, Address, PID.
  types: `bankActionType`, `transaction`; entry points: `Address`, `PID`.

Tests and fixtures: [bankstage_test.go](../../akita/mem/cache/writethrough/bankstage_test.go); [bottomparser_test.go](../../akita/mem/cache/writethrough/bottomparser_test.go); [cache_test.go](../../akita/mem/cache/writethrough/cache_test.go); [coalescer_test.go](../../akita/mem/cache/writethrough/coalescer_test.go); [controlstage_test.go](../../akita/mem/cache/writethrough/controlstage_test.go); [directory_test.go](../../akita/mem/cache/writethrough/directory_test.go); [mock_cache_test.go](../../akita/mem/cache/writethrough/mock_cache_test.go); [mock_mem_test.go](../../akita/mem/cache/writethrough/mock_mem_test.go); [mock_pipelinging_test.go](../../akita/mem/cache/writethrough/mock_pipelinging_test.go); [mock_sim_test.go](../../akita/mem/cache/writethrough/mock_sim_test.go); [respondstage_test.go](../../akita/mem/cache/writethrough/respondstage_test.go); [writethrough_suite_test.go](../../akita/mem/cache/writethrough/writethrough_suite_test.go).

<a id="pkg-mem-dram"></a>

## `mem/dram`

Command-level DRAM/HBM controller and builder, transaction admission/splitting, channel/queue advancement, issue and response.

[Open source directory](../../akita/mem/dram)

- [builder.go](../../akita/mem/dram/builder.go) — Source comment: Builder can build new memory controllers.
  types: `Builder`; entry points: `MakeBuilder`, `Build`, `attachTracers`, `buildChannel`, `generateTiming`, `calculateBurstCycle`; 41 additional declarations in source.
- [doc.go](../../akita/mem/dram/doc.go) — Package dram defines detailed DRAM modeling.
- [memcontroller.go](../../akita/mem/dram/memcontroller.go) — Source comment: Protocol defines the category of the memory controller.
  types: `Protocol`, `MemController`; entry points: `isGDDR`, `isHBM`, `Tick`, `parseTop`, `assignTransInternalAddress`, `issue`; 4 additional declarations in source.

Tests and fixtures: [dram_suite_test.go](../../akita/mem/dram/dram_suite_test.go); [memcontroller_test.go](../../akita/mem/dram/memcontroller_test.go); [mock_addressmapping_test.go](../../akita/mem/dram/mock_addressmapping_test.go); [mock_cmdq_test.go](../../akita/mem/dram/mock_cmdq_test.go); [mock_mem_test.go](../../akita/mem/dram/mock_mem_test.go); [mock_org_test.go](../../akita/mem/dram/mock_org_test.go); [mock_sim_test.go](../../akita/mem/dram/mock_sim_test.go); [mock_trans_test.go](../../akita/mem/dram/mock_trans_test.go).

<a id="pkg-mem-dram-internal-addressmapping"></a>

## `mem/dram/internal/addressmapping`

Controller address mapping into channel/rank/bank/row/column location.

[Open source directory](../../akita/mem/dram/internal/addressmapping)

- [builder.go](../../akita/mem/dram/internal/addressmapping/builder.go) — Source comment: Builder can build default address mappers.
  types: `Builder`; entry points: `MakeBuilder`, `Build`, `calculateBits`, `log2`; 8 additional declarations in source.
- [defaultmapper.go](../../akita/mem/dram/internal/addressmapping/defaultmapper.go) — Source comment: DefaultMapper implements the default address mapping scheme.
  types: `DefaultMapper`; entry points: `Map`.
- [location.go](../../akita/mem/dram/internal/addressmapping/location.go) — Source comment: An LocationItem is a field of the location.
  types: `LocationItem`, `Location`.
- [mapper.go](../../akita/mem/dram/internal/addressmapping/mapper.go) — Package addressmapping defines how to maps an address to a localtion.
  types: `Mapper`.

Tests and fixtures: [addressmapping_suite_test.go](../../akita/mem/dram/internal/addressmapping/addressmapping_suite_test.go); [defaultmapper_test.go](../../akita/mem/dram/internal/addressmapping/defaultmapper_test.go).

<a id="pkg-mem-dram-internal-cmdq"></a>

## `mem/dram/internal/cmdq`

DRAM command queue/eligibility interface and implementation.

[Open source directory](../../akita/mem/dram/internal/cmdq)

- [commandqueue.go](../../akita/mem/dram/internal/cmdq/commandqueue.go) — Package cmdq provides command queue implementations
  types: `CommandQueue`.
- [commandqueueimpl.go](../../akita/mem/dram/internal/cmdq/commandqueueimpl.go) — Source comment: A Queue is a list of commands that needs to be executed by either a bank or a rank.
  types: `Queue`, `CommandQueueImpl`; entry points: `GetCommandToIssue`, `getNextQueue`, `getFirstReadyInQueue`, `CanAccept`, `Accept`, `getQueueIndex`.

Tests and fixtures: [cmdq_suite_test.go](../../akita/mem/dram/internal/cmdq/cmdq_suite_test.go); [commandqueueimpl_test.go](../../akita/mem/dram/internal/cmdq/commandqueueimpl_test.go); [mock_org_test.go](../../akita/mem/dram/internal/cmdq/mock_org_test.go).

<a id="pkg-mem-dram-internal-org"></a>

## `mem/dram/internal/org`

DRAM channel/bank state and timing constraints; changes here affect command legality and modeled service.

[Open source directory](../../akita/mem/dram/internal/org)

- [bank.go](../../akita/mem/dram/internal/org/bank.go) — Source comment: A Bank is a DRAM Bank. It contains a number of rows and columns.
  types: `Bank`.
- [bankimpl.go](../../akita/mem/dram/internal/org/bankimpl.go) — Source comment: BankState represents the current state of a bank.
  types: `BankState`, `BankImpl`, `cmdKindTableKey`, `requiredCmdKindFunc`, `updateStateFunc`; entry points: `NewBankImpl`, `Name`, `Tick`, `countDownTiming`, `countDownCurrentCmd`, `completeCurrentCmd`; 10 additional declarations in source.
- [channel.go](../../akita/mem/dram/internal/org/channel.go) — Source comment: Banks is indexed by rank, bank-group, bank.
  types: `Banks`, `Channel`, `ChannelImpl`; entry points: `GetSize`, `GetBank`, `MakeBanks`, `Tick`, `GetReadyCommand`, `StartCommand`; 3 additional declarations in source.
- [doc.go](../../akita/mem/dram/internal/org/doc.go) — Package org defines the DRAM organization related sub-component definitions, such as Channels and Banks.
- [timing.go](../../akita/mem/dram/internal/org/timing.go) — Source comment: TimeTable is a table that records the minimum number of cycles between any two types of DRAM commands.
  types: `TimeTable`, `TimeTableEntry`, `Timing`; entry points: `MakeTimeTable`.

Tests and fixtures: [bankimpl_test.go](../../akita/mem/dram/internal/org/bankimpl_test.go); [channel_test.go](../../akita/mem/dram/internal/org/channel_test.go); [mock_bank_test.go](../../akita/mem/dram/internal/org/mock_bank_test.go); [org_suite_test.go](../../akita/mem/dram/internal/org/org_suite_test.go).

<a id="pkg-mem-dram-internal-signal"></a>

## `mem/dram/internal/signal`

Internal transaction, subtransaction and command structures linking DRAM pipeline stages.

[Open source directory](../../akita/mem/dram/internal/signal)

- [command.go](../../akita/mem/dram/internal/signal/command.go) — Source comment: CommandKind represents the kind of the command.
  types: `CommandKind`, `Command`; entry points: `String`, `Clone`, `IsRead`, `IsWrite`, `IsReadOrWrite`.
- [doc.go](../../akita/mem/dram/internal/signal/doc.go) — Package signal defines the common data structures used in the dram system, including transactions, sub-transactions, and commands.
- [subtransaction.go](../../akita/mem/dram/internal/signal/subtransaction.go) — Source comment: SubTransaction is the read and write to a single bank.
  types: `SubTransaction`; entry points: `IsRead`.
- [transaction.go](../../akita/mem/dram/internal/signal/transaction.go) — Source comment: Transaction is the state associated with the processing of a read or write request.
  types: `Transaction`; entry points: `GlobalAddress`, `AccessByteSize`, `IsRead`, `IsWrite`, `IsCompleted`.

<a id="pkg-mem-dram-internal-trans"></a>

## `mem/dram/internal/trans`

Subtransaction splitting and queueing, FCFS ordering, close-page command creation, and policy interfaces.

[Open source directory](../../akita/mem/dram/internal/trans)

- [closepagecommandcreator.go](../../akita/mem/dram/internal/trans/closepagecommandcreator.go) — Source comment: ClosePageCommandCreator always creates precharge commands as precharge commands will be the last command in a row.
  types: `ClosePageCommandCreator`; entry points: `Create`.
- [commandcreator.go](../../akita/mem/dram/internal/trans/commandcreator.go) — Source comment: A CommandCreator can convert a subtransaction to a command.
  types: `CommandCreator`.
- [doc.go](../../akita/mem/dram/internal/trans/doc.go) — Package trans defines concepts related to DRAM transactions and subtransactions.
- [fcfssubtransactionqueue.go](../../akita/mem/dram/internal/trans/fcfssubtransactionqueue.go) — Source comment: A FCFSSubTransactionQueue returns sub-transactions in a first-come-first-serve way.
  types: `FCFSSubTransactionQueue`; entry points: `CanPush`, `Push`, `Tick`.
- [splitter.go](../../akita/mem/dram/internal/trans/splitter.go) — Source comment: A SubTransSplitter can split transactions into sub-transactions.
  types: `SubTransSplitter`, `defaultSubTransSplitter`; entry points: `NewSubTransSplitter`, `Split`, `align`.
- [subtransqueue.go](../../akita/mem/dram/internal/trans/subtransqueue.go) — Source comment: A SubTransactionQueue is a queue for subtransactions.
  types: `SubTransactionQueue`.

Tests and fixtures: [FCFSSubTransactionQueue_test.go](../../akita/mem/dram/internal/trans/FCFSSubTransactionQueue_test.go); [closepagecommandcreator_test.go](../../akita/mem/dram/internal/trans/closepagecommandcreator_test.go); [defaultsubtranssplitter_test.go](../../akita/mem/dram/internal/trans/defaultsubtranssplitter_test.go); [mock_addressmapping_test.go](../../akita/mem/dram/internal/trans/mock_addressmapping_test.go); [mock_cmdq_test.go](../../akita/mem/dram/internal/trans/mock_cmdq_test.go); [mock_commandcreator_test.go](../../akita/mem/dram/internal/trans/mock_commandcreator_test.go); [trans_suite_test.go](../../akita/mem/dram/internal/trans/trans_suite_test.go).

<a id="pkg-mem-idealmemcontroller"></a>

## `mem/idealmemcontroller`

Simpler fixed-latency storage service used by emulation and isolated tests, rather than stock timing HBM.

[Open source directory](../../akita/mem/idealmemcontroller)

- [builder.go](../../akita/mem/idealmemcontroller/builder.go) — Source comment: MakeBuilder returns a new Builder
  types: `Builder`; entry points: `MakeBuilder`, `Build`; 9 additional declarations in source.
- [comp.go](../../akita/mem/idealmemcontroller/comp.go) — Source comment: An Comp is an ideal memory controller that can perform read and write Ideal memory controller always respond to the request in a fixed number of cycles. There is no limitation on the concurrency of this unit.
  types: `readRespondEvent`, `writeRespondEvent`, `Comp`; entry points: `newReadRespondEvent`, `newWriteRespondEvent`, `Handle`, `Tick`, `updateMemCtrl`, `handleReadReq`; 3 additional declarations in source.
- [doc.go](../../akita/mem/idealmemcontroller/doc.go) — Package idealmemcontroller provides an implementation of an ideal memory controller, which has a fix latency and unlimited concurrency.

Tests and fixtures: [idealmemcontroller_suite_test.go](../../akita/mem/idealmemcontroller/idealmemcontroller_suite_test.go); [idealmemcontroller_test.go](../../akita/mem/idealmemcontroller/idealmemcontroller_test.go); [mock_sim_test.go](../../akita/mem/idealmemcontroller/mock_sim_test.go).

<a id="pkg-mem-mem"></a>

## `mem/mem`

Backing byte storage, read/write/control message builders, physical-address converters and low-module finders. Direct storage operations bypass timed component paths.

[Open source directory](../../akita/mem/mem)

- [addressconverter.go](../../akita/mem/mem/addressconverter.go) — Source comment: AddressConverter can translate the address between two domains
  types: `AddressConverter`, `InterleavingConverter`; entry points: `ConvertExternalToInternal`, `ConvertInternalToExternal`.
- [doc.go](../../akita/mem/mem/doc.go) — Package mem and its subpackages provide definitions for memoy systems.
- [lowmodulefinder.go](../../akita/mem/mem/lowmodulefinder.go) — Source comment: LowModuleFinder helps a cache unit or a akita to find the low module that should hold the data at a certain address
  types: `LowModuleFinder`, `SingleLowModuleFinder`, `InterleavedLowModuleFinder`, `BankedLowModuleFinder`; entry points: `Find`, `Find`, `NewInterleavedLowModuleFinder`, `Find`, `NewBankedLowModuleFinder`.
- [protocol.go](../../akita/mem/mem/protocol.go) — Source comment: AccessReq abstracts read and write requests that are sent to the cache modules or memory controllers.
  types: `AccessReq`, `AccessRsp`, `ReadReq`, `ReadReqBuilder`, `WriteReq`; entry points: `Meta`, `GetByteSize`, `GetAddress`, `GetPID`, `CanWaitForCoalesce`, `Build`; 76 additional declarations in source.
- [storage.go](../../akita/mem/mem/storage.go) — Source comment: A Storage keeps the data of the guest system. A storage is an abstraction of all different type of storage including registers, main memory, and hard drives. The storage implementation manages the storage in…
  types: `Storage`, `storageUnit`; entry points: `newStorageUnit`, `NewStorage`, `NewStorageWithUnitSize`, `createOrGetStorageUnit`, `parseAddress`, `Read`; 1 additional declarations in source.

Tests and fixtures: [addressconverter_test.go](../../akita/mem/mem/addressconverter_test.go); [lowmodulefinder_test.go](../../akita/mem/mem/lowmodulefinder_test.go); [mem_test.go](../../akita/mem/mem/mem_test.go); [storage_test.go](../../akita/mem/mem/storage_test.go).

<a id="pkg-mem-trace"></a>

## `mem/trace`

Memory request trace observation; file handling here is host tooling, not simulated compression.

[Open source directory](../../akita/mem/trace)

- [tracer.go](../../akita/mem/trace/tracer.go) — Package trace provides a tracer that can trace memory system tasks.
  types: `tracer`; entry points: `StartTask`, `StepTask`, `EndTask`, `NewTracer`.

<a id="pkg-mem-vm"></a>

## `mem/vm`

Page table, PID/page state, translation/migration messages and translation tracing.

[Open source directory](../../akita/mem/vm)

- [pagetable.go](../../akita/mem/vm/pagetable.go) — Source comment: PID stands for Process ID.
  types: `PID`, `Page`, `PageTable`, `pageTableImpl`, `processTable`; entry points: `NewPageTable`, `getTable`, `alignToPage`, `Insert`, `Remove`, `Find`; 7 additional declarations in source.
- [protocol.go](../../akita/mem/vm/protocol.go) — Package vm provides the models for address translations
  types: `TranslationReq`, `TranslationReqBuilder`, `TranslationRsp`, `TranslationRspBuilder`, `PageMigrationInfo`; entry points: `Meta`, `Build`, `Meta`, `GetRspTo`, `Build`, `Meta`; 16 additional declarations in source.
- [tlbtracer.go](../../akita/mem/vm/tlbtracer.go) — Source comment: A TLBTracer write logs for what happened in a TLB
  types: `TLBTracer`; entry points: `NewTLBTracer`, `Func`.

Tests and fixtures: [pagetable_test.go](../../akita/mem/vm/pagetable_test.go); [vm_test.go](../../akita/mem/vm/vm_test.go).

<a id="pkg-mem-vm-addresstranslator"></a>

## `mem/vm/addresstranslator`

Converts upper virtual accesses via a translation provider into physical requests, retains correlation, and handles control.

[Open source directory](../../akita/mem/vm/addresstranslator)

- [addresstranslator.go](../../akita/mem/vm/addresstranslator/addresstranslator.go) — Source comment: AddressTranslator is a component that forwards the read/write requests with the address translated from virtual to physical.
  types: `transaction`, `reqToBottom`, `AddressTranslator`; entry points: `SetTranslationProvider`, `SetLowModuleFinder`, `Tick`, `runPipeline`, `doGL0Invalidate`, `translate`; 15 additional declarations in source.
- [builder.go](../../akita/mem/vm/addresstranslator/builder.go) — Source comment: A Builder can create address translators
  types: `Builder`; entry points: `MakeBuilder`, `Build`, `createPorts`; 8 additional declarations in source.
- [doc.go](../../akita/mem/vm/addresstranslator/doc.go) — Package addresstranslator implements a component that can forward the translated read and write request to the bottom memory unit.

Tests and fixtures: [addresstranslator_suite_test.go](../../akita/mem/vm/addresstranslator/addresstranslator_suite_test.go); [addresstranslator_test.go](../../akita/mem/vm/addresstranslator/addresstranslator_test.go); [mock_mem_test.go](../../akita/mem/vm/addresstranslator/mock_mem_test.go); [mock_sim_test.go](../../akita/mem/vm/addresstranslator/mock_sim_test.go).

<a id="pkg-mem-vm-mmu"></a>

## `mem/vm/mmu`

Page-table query/walk latency, translation concurrency and migration decisions/requests to the driver.

[Open source directory](../../akita/mem/vm/mmu)

- [builder.go](../../akita/mem/vm/mmu/builder.go) — Source comment: A Builder can build MMU component
  types: `Builder`; entry points: `MakeBuilder`, `Build`, `configureInternalStates`, `createPageTable`, `createPorts`; 7 additional declarations in source.
- [doc.go](../../akita/mem/vm/mmu/doc.go) — Package mmu provides a Memory Management Unit implementation.
- [mmu.go](../../akita/mem/vm/mmu/mmu.go) — Source comment: MMU is the default mmu implementation. It is also an akita Component.
  types: `transaction`, `MMU`; entry points: `Tick`, `walkPageTable`, `finalizePageWalk`, `addTransactionToMigrationQueue`, `pageNeedMigrate`, `doPageWalkHit`; 8 additional declarations in source.

Tests and fixtures: [mmu_suite_test.go](../../akita/mem/vm/mmu/mmu_suite_test.go); [mmu_test.go](../../akita/mem/vm/mmu/mmu_test.go); [mock_mem_test.go](../../akita/mem/vm/mmu/mock_mem_test.go); [mock_sim_test.go](../../akita/mem/vm/mmu/mock_sim_test.go); [mock_vm_test.go](../../akita/mem/vm/mmu/mock_vm_test.go).

<a id="pkg-mem-vm-tlb"></a>

## `mem/vm/tlb`

Translation cache, MSHR merging, replacement/hit/miss, responses and flush/restart.

[Open source directory](../../akita/mem/vm/tlb)

- [builder.go](../../akita/mem/vm/tlb/builder.go) — Source comment: A Builder can build TLBs
  types: `Builder`; entry points: `MakeBuilder`, `Build`, `createPorts`; 8 additional declarations in source.
- [doc.go](../../akita/mem/vm/tlb/doc.go) — Package tlb provides a TLB component implementation.
- [tlb.go](../../akita/mem/vm/tlb/tlb.go) — Source comment: A TLB is a cache that maintains some page information.
  types: `TLB`; entry points: `reset`, `Tick`, `respondMSHREntry`, `lookup`, `handleTranslationHit`, `handleTranslationMiss`; 9 additional declarations in source.
- [tlbmshr.go](../../akita/mem/vm/tlb/tlbmshr.go) — Source comment: mshr is an interface that controls MSHR entries
  types: `mshrEntry`, `mshr`, `mshrImpl`; entry points: `newMSHREntry`, `newMSHR`, `Add`, `Query`, `Remove`, `AllEntries`; 4 additional declarations in source.
- [tlbprotocol.go](../../akita/mem/vm/tlb/tlbprotocol.go) — Source comment: A FlushReq asks the TLB to invalidate certain entries. It will also not block all incoming and outgoing ports
  types: `FlushReq`, `FlushReqBuilder`, `FlushRsp`, `FlushRspBuilder`, `RestartReq`; entry points: `Meta`, `Build`, `Meta`, `Build`, `Meta`, `Build`; 19 additional declarations in source.

Tests and fixtures: [mock_internal_test.go](../../akita/mem/vm/tlb/mock_internal_test.go); [mock_mem_test.go](../../akita/mem/vm/tlb/mock_mem_test.go); [mock_sim_test.go](../../akita/mem/vm/tlb/mock_sim_test.go); [tlb_suite_test.go](../../akita/mem/vm/tlb/tlb_suite_test.go); [tlb_test.go](../../akita/mem/vm/tlb/tlb_test.go).

<a id="pkg-mem-vm-tlb-internal"></a>

## `mem/vm/tlb/internal`

TLB set/replacement structures used by the selected translation cache.

[Open source directory](../../akita/mem/vm/tlb/internal)

- [set.go](../../akita/mem/vm/tlb/internal/set.go) — Package internal provides the definition required for defining TLB.
  types: `Set`, `block`, `setImpl`; entry points: `NewSet`, `Less`, `keyString`, `Lookup`, `Update`, `Evict`; 2 additional declarations in source.

<a id="pkg-monitoring"></a>

## `monitoring`

Live HTTP monitor, state/buffer inspection, engine control, progress and profiling.

[Open source directory](../../akita/monitoring)

- [doc.go](../../akita/monitoring/doc.go) — Package monitoring provides a solution that allows monitoring simulation externally.
- [monitor.go](../../akita/monitoring/monitor.go) — Source comment: Monitor can turn a simulation into a server and allows external monitoring controlling of the simulation.
  types: `Monitor`, `tickingComponent`, `fieldReq`, `fieldFormatError`, `resourceRsp`; entry points: `NewMonitor`, `RegisterEngine`, `RegisterComponent`, `registerBuffers`, `registerComponentOrPortBuffers`, `CreateProgressBar`; 22 additional declarations in source.
- [progress.go](../../akita/monitoring/progress.go) — Source comment: A ProgressBar is a tracker of the progress
  types: `ProgressBar`; entry points: `IncrementInProgress`, `IncrementFinished`, `MoveInProgressToFinished`.

Tests and fixtures: [monitor_internal_test.go](../../akita/monitoring/monitor_internal_test.go); [monitoring_suite_test.go](../../akita/monitoring/monitoring_suite_test.go).

<a id="pkg-monitoring-web"></a>

## `monitoring/web`

Embedded live-monitor frontend assets and tests; not hardware timing logic.

[Open source directory](../../akita/monitoring/web)

- [web.go](../../akita/monitoring/web/web.go) — Package web includes the static web pages for the monitoring tool.
  entry points: `GetAssets`, `isDevelopmentMode`.

Tests and fixtures: [web_suite_test.go](../../akita/monitoring/web/web_suite_test.go).

<a id="pkg-noc-acceptance"></a>

## `noc/acceptance`

System-level traffic test scaffolding; presence does not imply default platform activation.

[Open source directory](../../akita/noc/acceptance)

- [agent.go](../../akita/noc/acceptance/agent.go) — Source comment: Agent can send and receive request.
  types: `Agent`; entry points: `NewAgent`, `Tick`, `send`, `recv`, `Ports`.
- [doc.go](../../akita/noc/acceptance/doc.go) — Package acceptance provides infrascturctures for acceptance testing networks implementations.
- [test.go](../../akita/noc/acceptance/test.go) — Source comment: Test is a test case.
  types: `trafficMsg`, `Test`; entry points: `Meta`, `NewTest`, `RegisterAgent`, `GenerateMsgs`, `registerMsg`, `receiveMsg`; 4 additional declarations in source.

<a id="pkg-noc-acceptance-dgx-single-p2p"></a>

## `noc/acceptance/dgx_single_p2p`

Integration/acceptance or determinism workload/test scaffolding. Use to exercise system behavior; this is not a default hardware stage.

[Open source directory](../../akita/noc/acceptance/dgx_single_p2p)

- [main.go](../../akita/noc/acceptance/dgx_single_p2p/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`, `createNetwork`.

<a id="pkg-noc-acceptance-dgx-single-random"></a>

## `noc/acceptance/dgx_single_random`

Integration/acceptance or determinism workload/test scaffolding. Use to exercise system behavior; this is not a default hardware stage.

[Open source directory](../../akita/noc/acceptance/dgx_single_random)

- [main.go](../../akita/noc/acceptance/dgx_single_random/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `startProfilingServer`, `main`, `createNetwork`, `createAgents`, `createPCIeNetwork`, `createNVLinkNetwork`.

<a id="pkg-noc-acceptance-pcie-p2p"></a>

## `noc/acceptance/pcie_p2p`

Integration/acceptance or determinism workload/test scaffolding. Use to exercise system behavior; this is not a default hardware stage.

[Open source directory](../../akita/noc/acceptance/pcie_p2p)

- [main.go](../../akita/noc/acceptance/pcie_p2p/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`, `createNetwork`.

<a id="pkg-noc-acceptance-pcie-random"></a>

## `noc/acceptance/pcie_random`

Integration/acceptance or determinism workload/test scaffolding. Use to exercise system behavior; this is not a default hardware stage.

[Open source directory](../../akita/noc/acceptance/pcie_random)

- [main.go](../../akita/noc/acceptance/pcie_random/main.go) — Executable entry point/setup; inspect main and its called builders/workload.
  entry points: `main`, `createNetwork`.

<a id="pkg-noc-messaging"></a>

## `noc/messaging`

Network flits, channels, transfer events, request buffers and traffic counts.

[Open source directory](../../akita/noc/messaging)

- [channel.go](../../akita/noc/messaging/channel.go) — Source comment: Channel connects two ports and can deliver messages with configurable latencies.
  types: `channelEnd`, `Channel`, `msgPipeTask`, `ChannelBuilder`; entry points: `PlugIn`, `Unplug`, `NotifyAvailable`, `CanSend`, `Send`, `Tick`; 18 additional declarations in source.
- [doc.go](../../akita/noc/messaging/doc.go) — Package messaging and its subpackages provides infrastructures to simulate interconnects.
- [flit.go](../../akita/noc/messaging/flit.go) — Source comment: Flit is the smallest trasferring unit on a network.
  types: `Flit`, `FlitBuilder`; entry points: `Meta`, `Build`; 6 additional declarations in source.
- [requestbuffer.go](../../akita/noc/messaging/requestbuffer.go) — Source comment: MsgBuffer is a buffer that can hold requests
  types: `MsgBuffer`.
- [trafficcounter.go](../../akita/noc/messaging/trafficcounter.go) — Source comment: A TrafficCounter counts number of bytes transferred over a connection
  types: `TrafficCounter`; entry points: `Func`.
- [transferevent.go](../../akita/noc/messaging/transferevent.go) — Source comment: A TransferEvent is an event that marks that a message completes transfer.
  types: `TransferEvent`; entry points: `NewTransferEvent`.

Tests and fixtures: [channel_test.go](../../akita/noc/messaging/channel_test.go); [mock_pipelining_test.go](../../akita/noc/messaging/mock_pipelining_test.go); [mock_sim_test.go](../../akita/noc/messaging/mock_sim_test.go); [noc_test.go](../../akita/noc/messaging/noc_test.go).

<a id="pkg-noc-networking-arbitration"></a>

## `noc/networking/arbitration`

Network resource/output arbitration among competing traffic.

[Open source directory](../../akita/noc/networking/arbitration)

- [arbiter.go](../../akita/noc/networking/arbitration/arbiter.go) — Source comment: Arbiter can determine which buffer can send a message out
  types: `Arbiter`.
- [doc.go](../../akita/noc/networking/arbitration/doc.go) — Package arbitration provides implementations for different arbitation algorithms.
- [xbar.go](../../akita/noc/networking/arbitration/xbar.go) — Source comment: NewXBarArbiter creates a new XBar arbiter.
  types: `xbarArbiter`; entry points: `NewXBarArbiter`, `AddBuffer`, `Arbitrate`.

Tests and fixtures: [arbitration_suite_test.go](../../akita/noc/networking/arbitration/arbitration_suite_test.go); [mock_sim_test.go](../../akita/noc/networking/arbitration/mock_sim_test.go); [xbar_test.go](../../akita/noc/networking/arbitration/xbar_test.go).

<a id="pkg-noc-networking-mesh"></a>

## `noc/networking/mesh`

Mesh topology construction.

[Open source directory](../../akita/noc/networking/mesh)

- [mesh.go](../../akita/noc/networking/mesh/mesh.go) — Package mesh provides a connector implementation for the mesh.
  types: `tile`, `Connector`; entry points: `NewConnector`, `CreateNetwork`, `AddTile`, `mergePorts`, `resizeGridToHold`, `updateSize`; 17 additional declarations in source.
- [mesh_router.go](../../akita/noc/networking/mesh/mesh_router.go) — Package constants/variables, registrations, or embedded assets; inspect linked source.
- [mesh_routing_table.go](../../akita/noc/networking/mesh/mesh_routing_table.go) — Source comment: meshRoutingTable is a routing table that can find the next-hop port according to the coordinate of the final destination.
  types: `meshRoutingTable`; entry points: `FindPort`, `DefineRoute`, `DefineDefaultRoute`.

Tests and fixtures: [connector_test.go](../../akita/noc/networking/mesh/connector_test.go); [mesh_suite_test.go](../../akita/noc/networking/mesh/mesh_suite_test.go); [mesh_test.go](../../akita/noc/networking/mesh/mesh_test.go).

<a id="pkg-noc-networking-networkconnector"></a>

## `noc/networking/networkconnector`

Topology wiring, endpoint/switch/link construction, flit-size settings, and route establishment.

[Open source directory](../../akita/noc/networking/networkconnector)

- [bandwidth_first_routing.go](../../akita/noc/networking/networkconnector/bandwidth_first_routing.go) — Source comment: BandwidthFirstRouter is a simple router that always establish route that involves the least number of hops.
  types: `BandwidthFirstRouter`, `bfRouteInfo`; entry points: `EstablishRoute`, `floydWarshallInit`, `floydWarshall`, `tableToRoute`, `min`.
- [connector.go](../../akita/noc/networking/networkconnector/connector.go) — Source comment: LinkEndSwitchParameter defines the parameter that associated with an end of a link that is connected to a switch.
  types: `LinkEndSwitchParameter`, `LinkEndDeviceParameter`, `LinkParameter`, `DeviceToSwitchLinkParameter`, `SwitchToSwitchLinkParameter`; entry points: `MakeConnector`, `GetFlitSize`, `NewNetwork`, `AddSwitch`, `AddSwitchWithNameAndRoutingTable`, `AddSwitchWithName`; 21 additional declarations in source.
- [doc.go](../../akita/noc/networking/networkconnector/doc.go) — Package networkconnector defines a connector that is flexible to build any network topologies.
- [floydwarshall.go](../../akita/noc/networking/networkconnector/floydwarshall.go) — Source comment: FloydWarshallRouter is a simple router that always establish route that involves the least number of hops.
  types: `FloydWarshallRouter`, `routeInfo`; entry points: `EstablishRoute`, `floydWarshallInit`, `floydWarshall`, `tableToRoute`, `findRemote`.
- [routing.go](../../akita/noc/networking/networkconnector/routing.go) — Source comment: Remote records the link between two nodes.
  types: `Remote`, `Node`, `switchNode`, `deviceNode`, `Router`; entry points: `Bandwidth`, `ListRemotes`, `Name`, `Table`, `ListRemotes`, `Name`; 1 additional declarations in source.

Tests and fixtures: [networkconnector_suite_test.go](../../akita/noc/networking/networkconnector/networkconnector_suite_test.go).

<a id="pkg-noc-networking-noctracing"></a>

## `noc/networking/noctracing`

Network information and trace support for topology visualization.

[Open source directory](../../akita/noc/networking/noctracing)

- [meshnetworkinfo.go](../../akita/noc/networking/noctracing/meshnetworkinfo.go) — Source comment: MeshNodeInfo is used to store mesh node info.
  types: `MeshNodeInfo`, `MeshEdgeInfo`, `MeshMetaInfo`, `TwoDimMapForEdgeInfo`, `MeshInfo`; entry points: `initNodes`, `initEdgePool`, `refreshMeshInfoWithTimeRange`, `padBlankFrameAfterTimeEnd`, `dumpEdgesToFiles`, `calcTimelineMaxFlits`; 7 additional declarations in source.
- [meshnetworktracer.go](../../akita/noc/networking/noctracing/meshnetworktracer.go) — Package noctracing provides a speficied tracer implementation for the mesh.
  types: `TaskWorkers`, `MeshNetworkTracer`, `MeshTraceRecord`; entry points: `Init`, `StartTask`, `StepTask`, `EndTask`, `DiscretizeVTimeInSecToSlicedTimeInUint`, `AppendRecord`; 7 additional declarations in source.

<a id="pkg-noc-networking-nvlink"></a>

## `noc/networking/nvlink`

Alternate NVLink/PCIe-style fabric connector; not selected by the default platform.

[Open source directory](../../akita/noc/networking/nvlink)

- [connector.go](../../akita/noc/networking/nvlink/connector.go) — Package nvlink provides a connector that can create a network that includes PCIe, NVLink, and ethernet network.
  types: `deviceNode`, `Connector`; entry points: `NewConnector`, `CreateNetwork`, `AddRootComplex`, `AddPCIeSwitch`, `ConnectSwitchesWithPCIeLink`, `PlugInDevice`; 19 additional declarations in source.

<a id="pkg-noc-networking-pcie"></a>

## `noc/networking/pcie`

Stock PCIe-style wrapper/topology settings. Verify bandwidth propagation into the generic connector before a sweep.

[Open source directory](../../akita/noc/networking/pcie)

- [pcie.go](../../akita/noc/networking/pcie/pcie.go) — Package pcie provides a Connector and establishes a PCIe connection.
  types: `Connector`; entry points: `NewConnector`, `CreateNetwork`, `AddRootComplex`, `AddSwitch`, `PlugInDevice`, `EstablishRoute`; 7 additional declarations in source.

<a id="pkg-noc-networking-routing"></a>

## `noc/networking/routing`

Route tables and lookup support.

[Open source directory](../../akita/noc/networking/routing)

- [doc.go](../../akita/noc/networking/routing/doc.go) — Package routing provides implementations for routing table and routing algorithms.
- [routingtable.go](../../akita/noc/networking/routing/routingtable.go) — Source comment: Table is a routing table that can find the next-hop port according to the final destination.
  types: `Table`, `table`; entry points: `NewTable`, `FindPort`, `DefineRoute`, `DefineDefaultRoute`.

<a id="pkg-noc-networking-switching"></a>

## `noc/networking/switching`

Endpoint message packetization/reassembly, switch routing/forwarding, and timed/buffered network service.

[Open source directory](../../akita/noc/networking/switching)

- [doc.go](../../akita/noc/networking/switching/doc.go) — Package switching provides implementations of EndPoints and Switches.
- [endpoint.go](../../akita/noc/networking/switching/endpoint.go) — Source comment: EndPoint is an akita component that delegates sending and receiving actions of a few ports.
  types: `msgToAssemble`, `EndPoint`, `EndPointBuilder`; entry points: `CanSend`, `Send`, `PlugIn`, `NotifyAvailable`, `Unplug`, `Tick`; 25 additional declarations in source.
- [switch.go](../../akita/noc/networking/switching/switch.go) — Source comment: A portComplex is the infrastructure related to a port.
  types: `flitPipelineItem`, `portComplex`, `Switch`, `SwitchBuilder`, `SwitchPortAdder`; entry points: `TaskID`, `addPort`, `GetRoutingTable`, `Tick`, `flitParentTaskID`, `flitTaskID`; 21 additional declarations in source.

Tests and fixtures: [endpoint_test.go](../../akita/noc/networking/switching/endpoint_test.go); [mock_arbitration_test.go](../../akita/noc/networking/switching/mock_arbitration_test.go); [mock_pipelining_test.go](../../akita/noc/networking/switching/mock_pipelining_test.go); [mock_routing_test.go](../../akita/noc/networking/switching/mock_routing_test.go); [mock_sim_test.go](../../akita/noc/networking/switching/mock_sim_test.go); [switching_suite_test.go](../../akita/noc/networking/switching/switching_suite_test.go); [swtich_test.go](../../akita/noc/networking/switching/swtich_test.go).

<a id="pkg-noc-standalone"></a>

## `noc/standalone`

Standalone traffic agents/injectors for network modeling and calibration.

[Open source directory](../../akita/noc/standalone)

- [agent.go](../../akita/noc/standalone/agent.go) — Source comment: TrafficMsg is a type of msg that only used in standalone network test. It has a byte size, but we do not care about the information it carries.
  types: `TrafficMsg`, `StartSendEvent`, `Agent`; entry points: `Meta`, `NewTrafficMsg`, `NewStartSendEvent`, `NotifyRecv`, `Handle`, `handleStartSendEvent`; 3 additional declarations in source.
- [doc.go](../../akita/noc/standalone/doc.go) — Package standalone provides infrastructures to write network simulations without simulating compute cores and memory systems.
- [trafficinjector.go](../../akita/noc/standalone/trafficinjector.go) — Source comment: A TrafficInjector can inject traffic to a network.
  types: `TrafficInjector`, `GreedyTrafficInjector`; entry points: `NewGreedyTrafficInjector`, `RegisterAgent`, `InjectTraffic`.

<a id="pkg-pipelining"></a>

## `pipelining`

Bounded staged pipeline model used by timing CU/cache units. Depth, width, and service advancement determine modeled latency and throughput.

[Open source directory](../../akita/pipelining)

- [builder.go](../../akita/pipelining/builder.go) — Source comment: A Builder can build pipelines.
  types: `Builder`; entry points: `MakeBuilder`, `Build`; 4 additional declarations in source.
- [pipeline.go](../../akita/pipelining/pipeline.go) — Package pipelining provides a pipeline definition.
  types: `PipelineItem`, `Pipeline`, `pipelineStageInfo`, `pipelineImpl`; entry points: `NewPipeline`, `Name`, `Clear`, `Tick`, `tryMoveToPostPipelineBuffer`, `tryMoveToNextStage`; 2 additional declarations in source.

Tests and fixtures: [mock_sim_test.go](../../akita/pipelining/mock_sim_test.go); [pipeline_test.go](../../akita/pipelining/pipeline_test.go); [pipelining_suite_test.go](../../akita/pipelining/pipelining_suite_test.go).

<a id="pkg-sim"></a>

## `sim`

Core v3 simulation contracts: floating-point seconds, events/handlers, engines, ticks, ports/messages, direct connections, buffering, naming, hooks, and IDs. This is the infrastructure actually linked into MGPUSim.

[Open source directory](../../akita/sim)

- [buffer.go](../../akita/sim/buffer.go) — Source comment: A Buffer is a fifo queue for anything
  types: `Buffer`, `bufferImpl`; entry points: `NewBuffer`, `Name`, `CanPush`, `Push`, `Pop`, `Peek`; 3 additional declarations in source.
- [bufferedsender.go](../../akita/sim/bufferedsender.go) — Source comment: BufferedSender can delegate the sending process. The most common usage of BufferedSender is to be used as the send stage of an Akita Component. It is common that multiple sub-component in a component need to…
  types: `BufferedSender`, `bufferedSenderImpl`; entry points: `NewBufferedSender`, `CanSend`, `Send`, `Clear`, `Tick`.
- [component.go](../../akita/sim/component.go) — Source comment: A Named object is an object that has a name.
  types: `Named`, `Component`, `ComponentBase`; entry points: `NewComponentBase`, `Name`.
- [connection.go](../../akita/sim/connection.go) — Source comment: SendError marks a failure send or receive
  types: `SendError`, `Connection`; entry points: `NewSendError`.
- [directconnection.go](../../akita/sim/directconnection.go) — Source comment: DirectConnection connects two components without latency
  types: `directConnectionEnd`, `DirectConnection`; entry points: `PlugIn`, `Unplug`, `NotifyAvailable`, `CanSend`, `Send`, `msgMustBeValid`; 6 additional declarations in source.
- [doc.go](../../akita/sim/doc.go) — Package sim is a package that provides basic functionalities to build discrete event simulator.
- [domain.go](../../akita/sim/domain.go) — Source comment: Domain is a group of components that are closely connected.
  types: `Domain`; entry points: `NewDomain`, `Name`.
- [engine.go](../../akita/sim/engine.go) — Source comment: TimeTeller can be used to get the current time.
  types: `TimeTeller`, `EventScheduler`, `SimulationEndHandler`, `Engine`.
- [event.go](../../akita/sim/event.go) — Source comment: VTimeInSec defines the time in the simulated space in the unit of second
  types: `VTimeInSec`, `Event`, `EventBase`, `Handler`; entry points: `NewEventBase`, `Time`, `SetHandler`, `Handler`, `IsSecondary`.
- [eventlogger.go](../../akita/sim/eventlogger.go) — Source comment: EventLogger is an hook that prints the event information
  types: `EventLogger`; entry points: `NewEventLogger`, `Func`.
- [eventqueue.go](../../akita/sim/eventqueue.go) — Source comment: EventQueue are a queue of event ordered by the time of events
  types: `EventQueue`, `EventQueueImpl`, `eventHeap`, `InsertionQueue`; entry points: `NewEventQueue`, `Push`, `Pop`, `Len`, `Peek`, `Len`; 9 additional declarations in source.
- [freq.go](../../akita/sim/freq.go) — Source comment: Freq defines the type of frequency
  types: `Freq`; entry points: `Period`, `Cycle`, `ThisTick`, `NextTick`, `NCyclesLater`, `NoEarlierThan`; 1 additional declarations in source.
- [hook.go](../../akita/sim/hook.go) — Source comment: HookPos defines the enum of possible hooking positions.
  types: `HookPos`, `HookCtx`, `Hookable`, `Hook`, `HookableBase`; entry points: `NewHookableBase`, `NumHooks`, `Hooks`, `AcceptHook`, `mustNotHaveDuplicatedHook`, `InvokeHook`.
- [idgenerator.go](../../akita/sim/idgenerator.go) — Source comment: IDGenerator can generate IDs
  types: `IDGenerator`, `sequentialIDGenerator`, `parallelIDGenerator`; entry points: `UseSequentialIDGenerator`, `UseParallelIDGenerator`, `GetIDGenerator`, `Generate`, `Generate`.
- [loghook.go](../../akita/sim/loghook.go) — Source comment: A LogHook is a hook that is resonsible for recording information from the simulation
  types: `LogHook`, `LogHookBase`.
- [msg.go](../../akita/sim/msg.go) — Source comment: A Msg is a piece of information that is transferred between components.
  types: `Msg`, `MsgMeta`, `Rsp`, `GeneralRsp`, `GeneralRspBuilder`; entry points: `Meta`, `GetRspTo`, `Build`, `Meta`, `Build`; 17 additional declarations in source.
- [parallelengine.go](../../akita/sim/parallelengine.go) — Source comment: A ParallelEngine is an event engine that is capable for scheduling event in a parallel fashion
  types: `ParallelEngine`; entry points: `NewParallelEngine`, `readNow`, `writeNow`, `Schedule`, `Run`, `determineWhatToRun`; 14 additional declarations in source.
- [port.go](../../akita/sim/port.go) — Source comment: A Port is owned by a component and is used to plugin connections
  types: `Port`, `LimitNumMsgPort`; entry points: `SetConnection`, `Component`, `Name`, `CanSend`, `Send`, `Recv`; 5 additional declarations in source.
- [portmsglogger.go](../../akita/sim/portmsglogger.go) — Source comment: PortMsgLogger is a hook for logging messages as they go across a Port
  types: `PortMsgLogger`; entry points: `NewPortMsgLogger`, `Func`.
- [portowner.go](../../akita/sim/portowner.go) — Source comment: A PortOwner is an element that can communicate with others through ports.
  types: `PortOwner`, `PortOwnerBase`; entry points: `NewPortOwnerBase`, `AddPort`, `GetPortByName`, `Ports`.
- [serialengine.go](../../akita/sim/serialengine.go) — Source comment: A SerialEngine is an Engine that always run events one after another.
  types: `SerialEngine`; entry points: `NewSerialEngine`, `Schedule`, `readNow`, `writeNow`, `Run`, `noMoreEvent`; 6 additional declarations in source.
- [ticker.go](../../akita/sim/ticker.go) — Source comment: TickEvent is a generic event that almost all the component can use to update their status.
  types: `TickEvent`, `Ticker`, `TickScheduler`, `TickingComponent`; entry points: `MakeTickEvent`, `NewTickScheduler`, `NewSecondaryTickScheduler`, `TickNow`, `TickLater`, `NotifyPortFree`; 4 additional declarations in source.
- [tokenizedname.go](../../akita/sim/tokenizedname.go) — Source comment: A Name is a hierarchical name that includes a series of tokens separated by dots.
  types: `Name`, `NameToken`; entry points: `ParseName`, `parseNameToken`, `bracketMustMatch`, `NameMustBeValid`, `tokenMustBeValid`, `BuildName`; 2 additional declarations in source.

Tests and fixtures: [buffer_test.go](../../akita/sim/buffer_test.go); [bufferedsender_test.go](../../akita/sim/bufferedsender_test.go); [component_test.go](../../akita/sim/component_test.go); [directconnection_test.go](../../akita/sim/directconnection_test.go); [event_test.go](../../akita/sim/event_test.go); [eventqueue_test.go](../../akita/sim/eventqueue_test.go); [freq_test.go](../../akita/sim/freq_test.go); [mock_sim_test.go](../../akita/sim/mock_sim_test.go); [parallelengine_test.go](../../akita/sim/parallelengine_test.go); [ping_test.go](../../akita/sim/ping_test.go); [port_test.go](../../akita/sim/port_test.go); [portowner_test.go](../../akita/sim/portowner_test.go); [serialengine_test.go](../../akita/sim/serialengine_test.go); [sim_suite_test.go](../../akita/sim/sim_suite_test.go); [ticker_test.go](../../akita/sim/ticker_test.go); [ticking_ping_test.go](../../akita/sim/ticking_ping_test.go); [tokeniedname_internal_test.go](../../akita/sim/tokeniedname_internal_test.go).

<a id="pkg-tracing"></a>

## `tracing`

Task/request lifecycle hooks, step/count/busy/latency tracers and SQLite/MySQL/CSV backends. Filters define measured populations.

[Open source directory](../../akita/tracing)

- [api.go](../../akita/tracing/api.go) — Source comment: NamedHookable represent something both have a name and can be hooked
  types: `NamedHookable`; entry points: `StartTask`, `allRequiredFieldsMustBeNotEmpty`, `domainMustHaveName`, `StartTaskWithSpecificLocation`, `AddTaskStep`, `EndTask`; 5 additional declarations in source.
- [averagetimetracer.go](../../akita/tracing/averagetimetracer.go) — Source comment: AverageTimeTracer can collect the total time of executing a certain type of task. If the execution of two tasks overlaps, this tracer will simply add the two task processing time together.
  types: `AverageTimeTracer`; entry points: `NewAverageTimeTracer`, `AverageTime`, `TotalCount`, `StartTask`, `StepTask`, `EndTask`.
- [busytimetracer.go](../../akita/tracing/busytimetracer.go) — Source comment: BusyTimeTracer traces the that a domain is processing a kind of task. If the task processing time overlaps, this tracer only consider one instance of the overlapped time.
  types: `taskTimeStartEnd`, `BusyTimeTracer`; entry points: `NewBusyTimeTracer`, `BusyTime`, `TerminateAllTasks`, `extendTaskTime`, `StartTask`, `StepTask`; 5 additional declarations in source.
- [csv.go](../../akita/tracing/csv.go) — Source comment: CSVTraceWriter is a task tracer that can store the tasks into a CSV file.
  types: `CSVTraceWriter`, `CSVTraceReader`; entry points: `NewCSVTraceWriter`, `Init`, `Write`, `Flush`, `NewCSVTraceReader`, `ListComponents`; 9 additional declarations in source.
- [dbtracer.go](../../akita/tracing/dbtracer.go) — Source comment: TracerBackend is a backend that can store tasks.
  types: `TracerBackend`, `DBTracer`; entry points: `StartTask`, `startingTaskMustBeValid`, `StepTask`, `EndTask`, `Terminate`, `NewDBTracer`; 1 additional declarations in source.
- [doc.go](../../akita/tracing/doc.go) — Package tracing help simulator users to trace what is happening in the simulation.
- [mysql.go](../../akita/tracing/mysql.go) — Source comment: MySQLTraceWriter is a task tracer that can store the tasks into a MySQL database.
  types: `MySQLTraceWriter`, `MySQLTraceReader`, `dbConnection`; entry points: `NewMySQLTraceWriter`, `Init`, `createDatabase`, `createTable`, `Write`, `Flush`; 10 additional declarations in source.
- [sqlite.go](../../akita/tracing/sqlite.go) — Source comment: SQLiteTraceWriter is a writer that writes trace data to a SQLite database.
  types: `SQLiteTraceWriter`, `SQLiteTraceReader`; entry points: `NewSQLiteTraceWriter`, `Init`, `Write`, `Flush`, `createDatabase`, `createTable`; 8 additional declarations in source.
- [stepcounttracer.go](../../akita/tracing/stepcounttracer.go) — Source comment: StepCountTracer can collect the total time of a certain step is triggerred.
  types: `StepCountTracer`; entry points: `NewStepCountTracer`, `GetStepNames`, `GetStepCount`, `GetTaskCount`, `StartTask`, `StepTask`; 4 additional declarations in source.
- [task.go](../../akita/tracing/task.go) — Source comment: A TaskStep represents a milestone in the processing of task
  types: `TaskStep`, `Task`, `TaskFilter`.
- [totaltimetracer.go](../../akita/tracing/totaltimetracer.go) — Source comment: TotalTimeTracer can collect the total time of executing a certain type of task. If the execution of two tasks overlaps, this tracer will simply add the two task processing time together.
  types: `TotalTimeTracer`; entry points: `NewTotalTimeTracer`, `TotalTime`, `StartTask`, `StepTask`, `EndTask`.
- [tracehook.go](../../akita/tracing/tracehook.go) — Source comment: A traceHook is a hook that traces tasks
  types: `traceHook`; entry points: `CollectTrace`, `Func`.
- [tracer.go](../../akita/tracing/tracer.go) — Source comment: A Tracer can collect task traces
  types: `Tracer`.
- [tracereader.go](../../akita/tracing/tracereader.go) — Source comment: TaskQuery is used to define the tasks to be queried. Not all the field has to be set. If the fields are empty, the criteria is ignored.
  types: `TaskQuery`, `TraceReader`.

Tests and fixtures: [api_test.go](../../akita/tracing/api_test.go); [busytimetracer_test.go](../../akita/tracing/busytimetracer_test.go); [example_tracer_test.go](../../akita/tracing/example_tracer_test.go); [mock_sim_test.go](../../akita/tracing/mock_sim_test.go); [mock_tracing_test.go](../../akita/tracing/mock_tracing_test.go); [tracing_suite_test.go](../../akita/tracing/tracing_suite_test.go).

## Support artifacts beyond Go

- [go.mod](../../akita/go.mod) and [go.sum](../../akita/go.sum): dependencies/toolchain and checksums. This v3.0.0-alpha.31 checkout declares Go 1.20.
- [doc](../../akita/doc): event/component/connection/hook/testing tutorials; older import spellings must be checked against the v3 module.
- [daisen/README.md](../../akita/daisen/README.md) and [daisen/static](../../akita/daisen/static): matching visualizer usage and frontend assets.
- [monitoring/api.md](../../akita/monitoring/api.md) and [monitoring/web](../../akita/monitoring/web): live-monitor APIs and frontend.
- [mem/cache/writeback/readme.md](../../akita/mem/cache/writeback/readme.md): staged L2 transaction lifecycle and flush behavior.
- [analysis/README.md](../../akita/analysis/README.md): optional sampled performance analysis.
- [.github](../../akita/.github): CI/build/test workflows. [.vscode](../../akita/.vscode): editor configuration.
