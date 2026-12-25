// Real ISA application evaluation; this is not the paper's matched architecture.
// All policy code is the original P3/P4/P5/P6/P7/P8 implementation.
package main

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/mem/vm/mmu"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/benchmarks/heteromark/fir"
	"github.com/sarchlab/mgpusim/v3/driver"
	"github.com/sarchlab/mgpusim/v3/kernels"
	"github.com/sarchlab/mgpusim/v3/protocol"
	"github.com/sarchlab/mgpusim/v3/research/libra/active"
	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp/traceadapter"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"github.com/sarchlab/mgpusim/v3/samples/runner"
	"github.com/sarchlab/mgpusim/v3/timing/cu"
	pmc "github.com/sarchlab/mgpusim/v3/timing/pagemigrationcontroller"
)

type hook struct{ f func(sim.HookCtx) }

func (h *hook) Func(c sim.HookCtx) { h.f(c) }
func must(e error) {
	if e != nil {
		panic(e)
	}
}
func require(b bool, s string) {
	if !b {
		panic(s)
	}
}

type request struct {
	CU                string
	Write             bool
	OwnerAtCompletion uint64
	StartNS           float64
	GPU               int
	VA                uint64
	Bytes             uint64
	Path              string
	Completions       int
	EndNS             float64
	Owner             uint64
	Replaces          string
	ReplayedAs        string
	UnsentAncestor    string // retained vector child flushed before its first CU-port send
}
type boundary struct {
	ID      string
	GPU     int
	BeginNS float64
	EndNS   float64
}
type metrics struct {
	PerGPU                                                          map[int]map[string]uint64
	RDMAWireBytes, PMCWireBytes, PMCNetworkPackets                  uint64
	DiscardedCUResponses                                            uint64
	Requests                                                        map[string]*request
	Kernels                                                         []boundary
	EngineEvents, RemoteRequests, RemoteBytes, CopyPulls, CopyBytes uint64
	NetworkPackets, NetworkBytes                                    uint64
}

func watch(p *runner.Platform, pid vm.PID) *metrics {
	m := &metrics{Requests: map[string]*request{}, PerGPU: map[int]map[string]uint64{}}
	for gpu := 1; gpu <= len(p.GPUs); gpu++ {
		m.PerGPU[gpu] = map[string]uint64{}
	}
	// CU migration flush/restart retains a logical access with a fresh immutable
	// send attempt. Preserve its explicit RetryOf ancestry (and legacy fixtures);
	// a superseded ID is not an independently completed logical access.
	lastSend := map[mem.AccessReq]string{}
	now := func() float64 { return float64(p.Engine.CurrentTime()) * 1e9 }
	p.Engine.AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosBeforeEvent {
			m.EngineEvents++
		}
	}})
	for gi, g := range p.GPUs {
		gpu := gi + 1
		for _, unit := range g.CUs {
			u := unit.(*cu.ComputeUnit)
			for path, port := range map[string]sim.Port{"vector": u.ToVectorMem, "scalar": u.ToScalarMem, "instruction": u.ToInstMem} {
				kind := path
				port.AcceptHook(&hook{func(h sim.HookCtx) {
					if h.Pos == sim.HookPosPortMsgSend {
						if q, ok := h.Item.(mem.AccessReq); ok {
							require(q.GetPID() == pid, "unexpected CU process")
							require(m.Requests[q.Meta().ID] == nil, "duplicate CU issue")
							page, _, found := p.Driver.InspectBinding(q.GetPID(), q.GetAddress()/4096*4096)
							require(found, "CU request has no native mapping")
							_, isWrite := q.(*mem.WriteReq)
							m.Requests[q.Meta().ID] = &request{CU: u.Name(), Write: isWrite, Owner: page.DeviceID, StartNS: now(), GPU: gpu, VA: q.GetAddress(), Bytes: q.GetByteSize(), Path: kind}
							oldID := mem.RetryOf(q)
							if oldID == "" {
								oldID = lastSend[q]
							} // legacy diagnostic compatibility
							if oldID != "" {
								old := m.Requests[oldID]
								if old == nil {
									// Vector children enter the CU in-flight list before the
									// transaction pipeline sends them. A flush retains those
									// too; this is their first observed native send, not a
									// completion/reissue of an earlier observed demand.
									m.Requests[q.Meta().ID].UnsentAncestor = oldID
								} else {
									require(old.Completions == 0 && old.ReplayedAs == "", "reissue of completed or already superseded access")
									old.ReplayedAs = q.Meta().ID
									m.Requests[q.Meta().ID].Replaces = oldID
									mustIdentity := old.GPU == gpu && old.VA == q.GetAddress() && old.Bytes == q.GetByteSize() && old.Path == kind
									require(mustIdentity, "CU reissue changed logical access")
								}
							}
							lastSend[q] = q.Meta().ID
						}
					}
					if h.Pos == sim.HookPosPortMsgRetrieve {
						if r, ok := h.Item.(mem.AccessRsp); ok {
							q := m.Requests[r.GetRspTo()]
							require(q != nil, "uncorrelated CU response")
							if !lt.CUAcceptsResponse(u, kind, r) {
								m.DiscardedCUResponses++
								return
							}
							if q.ReplayedAs != "" {
								// The native CU rejects this superseded ID. It is an old transport
								// receipt, not completion of the reissued logical demand.
								m.DiscardedCUResponses++
								return
							}
							q.Completions++
							q.EndNS = now()
							page, _, ok := p.Driver.InspectBinding(pid, q.VA/4096*4096)
							require(ok, "completion lost native page binding")
							q.OwnerAtCompletion = page.DeviceID
							require(q.Completions == 1, "duplicate CU completion")
						}
					}
				}})
			}
		}
		g.RDMAEngine.ToOutside.AcceptHook(&hook{func(h sim.HookCtx) {
			if h.Pos == sim.HookPosPortMsgSend {
				q := h.Item.(sim.Msg)
				m.NetworkPackets++
				m.NetworkBytes += uint64(q.Meta().TrafficBytes)
				m.RDMAWireBytes += wireBytes(q.Meta().TrafficBytes)
				m.PerGPU[gpu]["rdma_packets"]++
				m.PerGPU[gpu]["rdma_wire_bytes"] += wireBytes(q.Meta().TrafficBytes)
				if r, ok := q.(mem.AccessReq); ok {
					m.RemoteRequests++
					m.RemoteBytes += r.GetByteSize()
					m.PerGPU[gpu]["remote_requests"]++
					m.PerGPU[gpu]["remote_payload_bytes"] += r.GetByteSize()
				}
			}
		}})
		g.PMC.GetPortByName("Remote").AcceptHook(&hook{func(h sim.HookCtx) {
			if h.Pos == sim.HookPosPortMsgSend {
				q := h.Item.(sim.Msg)
				m.PMCNetworkPackets++
				m.PMCWireBytes += wireBytes(q.Meta().TrafficBytes)
				m.PerGPU[gpu]["pmc_packets"]++
				m.PerGPU[gpu]["pmc_wire_bytes"] += wireBytes(q.Meta().TrafficBytes)
				if _, ok := h.Item.(*pmc.DataPullReq); ok {
					m.CopyPulls++
				}
				if r, ok := h.Item.(*pmc.DataPullRsp); ok {
					m.CopyBytes += uint64(len(r.Data))
					m.PerGPU[gpu]["copy_payload_bytes_sent"] += uint64(len(r.Data))
				}
			}
		}})
	}
	p.Driver.GetPortByName("GPU").AcceptHook(&hook{func(h sim.HookCtx) {
		if h.Pos == sim.HookPosPortMsgSend {
			if q, ok := h.Item.(*protocol.LaunchKernelReq); ok {
				require(q.PID == pid, "kernel process differs from native context")
				gpu := 0
				for i, g := range p.GPUs {
					if g.CommandProcessor.ToDriver == q.Dst {
						gpu = i + 1
					}
				}
				require(gpu > 0, "unknown kernel destination")
				m.Kernels = append(m.Kernels, boundary{ID: q.ID, GPU: gpu, BeginNS: now()})
			}
		}
		if h.Pos == sim.HookPosPortMsgRetrieve {
			if r, ok := h.Item.(*protocol.LaunchKernelRsp); ok {
				found := false
				for i := range m.Kernels {
					if m.Kernels[i].ID == r.RspTo {
						require(m.Kernels[i].EndNS == 0, "duplicate kernel completion")
						m.Kernels[i].EndNS = now()
						found = true
					}
				}
				require(found, "uncorrelated kernel completion")
			}
		}
	}})
	return m
}

type compressed struct {
	f *os.File
	z *gzip.Writer
}

func output(dir, name string) *compressed {
	f, e := os.Create(filepath.Join(dir, name+".jsonl.gz"))
	must(e)
	return &compressed{f, gzip.NewWriter(f)}
}
func (o *compressed) close() {
	if o.z == nil {
		return
	}
	must(o.z.Close())
	must(o.f.Close())
	o.z = nil
}
func write(dir, name string, v interface{}) {
	b, e := json.MarshalIndent(v, "", "  ")
	must(e)
	must(os.WriteFile(filepath.Join(dir, name), append(b, '\n'), 0644))
}
func commands(q *driver.CommandQueue) []driver.Command {
	var a []driver.Command
	for q.NumCommand() > 0 {
		a = append(a, q.Dequeue())
	}
	return a
}

func wireBytes(n int) uint64 {
	if n < 1 {
		return 64
	}
	return uint64((n + 63) / 64 * 64)
}
func main() {
	bankBranches := flag.Int("fir-bank", 0, "P10J four useful frontend FIR signals;1 peer cascade or2 distinct peer analysis filters; 16384 or explicit P10O65536")
	dmaOrdering := flag.Bool("dma-ordering", false, "P10I cold opt-in: producer retirement, real flush ACK join and generation-bound empty-cache certificate")
	cascade := flag.Bool("fir-cascade", false, "P10I original16-tap FIR two-stage cascade on independent1->2 and3->4 GPU pairs")
	numGPUs := flag.Int("num-gpus", 2, "2 original profile or4 verified application/shared profiles; no8-GPU activation")
	changing := flag.Bool("changing-handoff", false, "P9J fixed sequential GPU2/3/4 shared-demand phases; original FIR ISA and work")
	serialActions := flag.Bool("serial-actions", false, "P10O compatibility: serialize independent native mapping completions")
	legacyMigration := flag.Bool("legacy-migration", false, "explicit retained/pinned pre-P9J compatibility diagnostic; not supported active lifecycle")
	coordination := flag.Bool("shared-coordination", false, "P9G fixed GPU1 producer and GPU2/3/4 consumers of the same unified32-page region")
	partitionedFIR := flag.Bool("fir-partitioned", false, "P10A original Hetero-Mark FIR distributed allocation and global-offset GPU partition")
	convWidth := flag.Int("convolution-width", 0, "P10A original AMD APP SDK3x3 convolution, square62 or126")
	distributedTranspose := flag.Bool("transpose-distributed-unified", false, "P10C fresh balanced contiguous unified page blocks across four GPUs; requires unified Transpose")
	transposeWidth := flag.Int("transpose-width", 0, "original AMD APP SDK Matrix Transpose, width128/256/512; four GPUs require256+;0 retains FIR")
	stageSubmit := flag.Bool("stage-submit", false, "P9B separate controlled experiment: FIFO kernel/output copies, RunChecked at each original phase boundary; default OFF")
	pairSubmit := flag.Bool("pair-rounds", false, "P10H opt-in independent-pair kernel rounds; verify both outputs after both kernels finish; default OFF")
	physicalQuiescence := flag.Bool("physical-quiescence", false, "P9I global producer closure and physical drain; default OFF; source retained")
	pageSelective := flag.Bool("page-selective", false, "P10K explicit native page isolation; preserves unrelated cache, TLB and GPU traffic")
	gpuCounters := flag.Bool("gpu-page-counters", false, "P10N opt-in native GPU-page accepted local lookup registers and MMAT report fanout")
	remoteUncacheable := flag.Bool("libra-remote-uncacheable", false, "P10M no requester retention of remote scalar/vector data; owner L2 unchanged")
	earlyRestart := flag.Bool("early-restart", false, "P10G opt-in certified global cut, fenced A, early restart and real copy/computation overlap")
	restartOverlap := flag.Bool("restart-overlap", false, "P9B post-copy GPU/RDMA restart overlap; all barriers retained; default OFF")
	causal := flag.Bool("causal-audit", false, "P9A bounded read-only control timing audit; disabled by default")
	memoryProfile := flag.Bool("memory-profile", false, "P10H read-only accepted DRAM/remote service histograms; default OFF")
	counterLookups := flag.Bool("counter-lookups", false, "P8V opt-in completed local L1 hit/miss/merge lookup evidence; default retains hit-only")
	mode := flag.String("mode", "off", "off, trace, shadow, visibility, native, proxy-shadow, proxy-pte, count-shadow, count-pte, counter-disabled, prediction-disabled")
	shared := flag.Bool("shared-handoff", false, "P8U fixed real shared unified-page kernel profile")
	ownerContinues := flag.Bool("owner-continues", false, "P8U fixed owner-dominant negative control")
	quota := flag.Uint64("gpu-quota-bytes", 0, "allocatable capacity:0 original or33554432; physical4GiB geometry unchanged")
	linkCycles := flag.Int("link-cycles", 0, "PCIe flit service:0 original ideal or4 calibrated reduced")
	epochVisibility := flag.Bool("epoch-visibility", false, "P8S opt-in epoch-aware unified visibility; does not convert stationary allocations")
	maintenanceNS := flag.Uint64("maintenance-ns", 0, "experimental PPC maintenance period in ns;0 disables; not specified by paper")
	maintenanceScope := flag.String("maintenance-scope", "ppc", "ppc preserves MMAT; coupled is the existing MMAT-aging diagnostic")
	streaming := flag.Bool("stream", false, "fixed P8Q streaming FIR:65536 floats,1024-float tiles, striped initial input placement")
	capture := flag.Bool("capture", true, "write full representative traces/ledgers; false retains assertions, action audit and metrics")
	out := flag.String("out", "", "fresh result directory")
	size := flag.Int("length", 4096, "FIR float count, multiple of256; fixed before experiments")
	remote := flag.Uint64("remote-ns", 370, "separately calibrated raw remote service cost")
	migration := flag.Uint64("migration-ns", 4648, "separately calibrated full migration cost")
	unified := flag.Bool("unified", false, "separate diagnostic: unified GPU1 input; no stationary registration")
	compressionEnabled := flag.Bool("compression", false, "CompFetch compression on page migrations")
	compressionCodec := flag.String("compression-codec", "adaptive", "CompFetch compression codec: adaptive, bdi, zero, lz4")
	codecLatencyNS := flag.Float64("codec-latency-ns", 15, "CompFetch hardware codec pipeline latency per chunk in ns")
	codecThroughputGBps := flag.Float64("codec-throughput-gbps", 32, "CompFetch hardware codec sustained throughput in GB/s (0=unlimited)")
	chargeFallback := flag.Bool("charge-fallback-latency", true, "Charge compressor pipeline latency and throughput on incompressible fallback chunks")
	transferBlockBytes := flag.Uint64("transfer-block-bytes", 64, "PMC compression/transfer block granularity in bytes (64, 128, 256, 512, 1024, 4096)")
	flitAwareGate := flag.Bool("flit-aware-gate", false, "Bypass compression unless compressed packet strictly saves >= 1 64B PCIe flit")
	admissionPolicy := flag.String("admission-policy", "always", "PMC compression admission policy: always or congestion-gated")
	congestionMinPages := flag.Int("congestion-min-pages", 4, "Sliding-window page threshold for congestion-gated compression")
	consumerPasses := flag.Int("consumer-passes", 4, "Number of consumer passes over shared unified region (1=light, 4=default, 16-32=heavy reuse)")
	crossRC := flag.Bool("cross-rc", false, "Map 4-GPU shared pairs across the PCIe Root Complex (GPU1->GPU3, GPU2->GPU4)")
	pcieVersion := flag.Int("pcie-version", 3, "PCIe version: 3 (Gen 3, 16 GB/s) or 4 (Gen 4, 32 GB/s)")
	dataProfile := flag.String("data-profile", "default", "data profile: default, sparse, block-sparse, gradient, structured, adversarial, sensitivity, bf16-kv, bf16-kv-sparse, fp32-kv, fp16-kv, stencil-field, mixed-oversub")
	compressibilityRatio := flag.Float64("compressibility-ratio", 0.5, "ratio for sensitivity data profile (0.0 to 1.0)")
	pteHintFeedback := flag.Bool("pte-hint-feedback", false, "Enable closed-loop 2-bit PTE/PDE compressibility feedback between PMC/RDMA, Estimator, and LIBRA PPC")
	pteHighScale := flag.Uint64("pte-high-scale", 25, "Migration cost percentage (out of 100) for HintHigh (11) compressible pages")
	pteModScale := flag.Uint64("pte-mod-scale", 50, "Migration cost percentage (out of 100) for HintModerate (10) compressible pages")
	pteIncompScale := flag.Uint64("pte-incomp-scale", 200, "Migration cost percentage (out of 100) for HintIncompressible (01) pages when RDMA-bypass is enabled")
	pteBypassIncomp := flag.Bool("pte-bypass-incomp", true, "Raise LIBRA migration threshold on HintIncompressible (01) pages to prefer Direct RDMA")
	gritFaultThreshold := flag.Uint64("grit-fault-threshold", 1, "GRIT (HPCA '24) reactive remote fault threshold")
	gritThrashLimit := flag.Uint64("grit-thrash-limit", 2, "GRIT (HPCA '24) ping-pong thrash limit before remote-map pinning")
	llmKV := flag.Bool("llm-kv", false, "MICRO 2027 multi-round LLM KV-cache prefill->decode full-tensor benchmark (2-GPU or 4-GPU Cross-RC)")
	phasedLLMKV := flag.Bool("phased-llm-kv", false, "O1 phase-shifting LLM KV-cache benchmark (hot window 0..63 -> 64..127 -> 0..63)")
	kvTaps := flag.Int("kv-taps", 1, "Per-decode-pass KV attention reuse taps (1..16, unit-filter bit-exact)")
	csrSpMV := flag.Bool("csr-spmv", false, "MICRO 2027 multi-GPU iterative CSR-Sparse SpMV benchmark (SHOC spmv.hsaco)")
	spmvDim := flag.Int("spmv-dim", 4096, "Row dimension for -csr-spmv")
	spmvNNZPerRow := flag.Int("spmv-nnz-per-row", 8, "Non-zeros per row for -csr-spmv")
	stencil2D := flag.Bool("stencil-2d", false, "MICRO 2027 multi-GPU iterative 2D Stencil benchmark (SHOC stencil2d kernels.hsaco)")
	stencilRows := flag.Int("stencil-rows", 130, "Grid rows for -stencil-2d ((rows-2) divisible by 16)")
	stencilCols := flag.Int("stencil-cols", 258, "Grid cols for -stencil-2d ((cols-2) divisible by 64)")
	trainPasses := flag.Int("train-passes", 2, "Consumer local warmup passes for MMAT stride training in MICRO 2027 benchmarks")
	destFreePageCap := flag.Uint64("dest-free-pages", 0, "Optional native VRAM oversubscription cap on consumer GPU free pages (implemented via resident baseline buffer inside 32MiB quota; 0=unlimited)")
	compressedHBMPool := flag.Bool("compressed-hbm-pool", false, "Enable strict NoDup F=U+P Local HBM Compressed Victim Pool + Elastic Reclamation under strict Equal-Total-VRAM parity")
	pteCongestionGate := flag.Bool("pte-congestion-gate", false, "Couple 89-FF Congestion Gate (-congestion-min-pages, 100us window) to 2-bit PTE migration-cost lowering")
	poolStagingFrames := flag.Uint64("pool-staging-frames", 1, "Swap/unpack staging frame cap inside F*4096 B when compressed pool is active (<=1)")
	poolMinActive := flag.Uint64("pool-min-active", 16, "minimum uncompressed active frames U inside F (F=U+P)")
	poolEagerDemote := flag.Bool("pool-eager-demote", false, "let PPC victim hook trigger demotes even when avail > 1")
	poolMaxSlabs := flag.Uint64("pool-max-slabs", 0, "optional cap on compressed pool slab frames P inside F (0=unlimited)")
	batchEnabled := flag.Bool("batch-enabled", false, "Enable wire-budgeted 64 KiB-fragment migration batching (W_max=16 KiB)")
	batchUncompressedOnly := flag.Bool("batch-uncompressed-only", false, "Fair T2+Batch mode: cap batch size assuming 4096 B/pg (B<=4 at W_max=16 KiB)")
	batchMaxPages := flag.Int("batch-max-pages", 16, "Maximum pages per 64 KiB-fragment migration batch")
	batchWireBudget := flag.Uint64("batch-wire-budget", 16384, "Wire budget W_max in bytes for 64 KiB-fragment batching")
	concurrentEpochs := flag.Int("concurrent-epochs", 1, "Maximum disjoint concurrent migration epochs (1 or 2)")
	linkBWGate := flag.Bool("link-bw-gate", false, "Enable causal 48-FF effective link-BW break-even gate (T3+LinkPTE / T3-Unified)")
	evictionEnabled := flag.Bool("eviction", true, "Enable fair scan-resistant baseline eviction for T2 and GRIT")
	flag.Parse()
	flag.Visit(func(f *flag.Flag) {
		require(f.Name == "pool-min-active" || f.Name == "pool-eager-demote" || f.Name == "pool-max-slabs" || f.Name == "phased-llm-kv" || f.Name == "batch-enabled" || f.Name == "batch-uncompressed-only" || f.Name == "batch-max-pages" || f.Name == "batch-wire-budget" || f.Name == "concurrent-epochs" || f.Name == "link-bw-gate" || f.Name == "eviction" || f.Name == "kv-taps" || f.Name == "compressed-hbm-pool" || f.Name == "pte-congestion-gate" || f.Name == "pool-staging-frames" || f.Name == "dest-free-pages" || f.Name == "pte-hint-feedback" || f.Name == "pte-high-scale" || f.Name == "pte-mod-scale" || f.Name == "pte-incomp-scale" || f.Name == "pte-bypass-incomp" || f.Name == "grit-fault-threshold" || f.Name == "grit-thrash-limit" || f.Name == "llm-kv" || f.Name == "csr-spmv" || f.Name == "spmv-dim" || f.Name == "spmv-nnz-per-row" || f.Name == "stencil-2d" || f.Name == "stencil-rows" || f.Name == "stencil-cols" || f.Name == "train-passes" || f.Name == "transfer-block-bytes" || f.Name == "flit-aware-gate" || f.Name == "admission-policy" || f.Name == "congestion-min-pages" || f.Name == "consumer-passes" || f.Name == "cross-rc" || f.Name == "codec-latency-ns" || f.Name == "codec-throughput-gbps" || f.Name == "charge-fallback-latency" || f.Name == "pcie-version" || f.Name == "data-profile" || f.Name == "compressibility-ratio" || f.Name == "compression" || f.Name == "compression-codec" || f.Name == "serial-actions" || f.Name == "gpu-page-counters" || f.Name == "libra-remote-uncacheable" || f.Name == "page-selective" || f.Name == "fir-bank" || f.Name == "dma-ordering" || f.Name == "fir-cascade" || f.Name == "pair-rounds" || f.Name == "memory-profile" || f.Name == "transpose-distributed-unified" || f.Name == "fir-partitioned" || f.Name == "convolution-width" || f.Name == "changing-handoff" || f.Name == "legacy-migration" || f.Name == "early-restart" || f.Name == "physical-quiescence" || f.Name == "shared-coordination" || f.Name == "num-gpus" || f.Name == "transpose-width" || f.Name == "stage-submit" || f.Name == "restart-overlap" || f.Name == "causal-audit" || f.Name == "counter-lookups" || f.Name == "gpu-quota-bytes" || f.Name == "link-cycles" || f.Name == "shared-handoff" || f.Name == "owner-continues" || f.Name == "maintenance-ns" || f.Name == "maintenance-scope" || f.Name == "epoch-visibility" || f.Name == "capture" || f.Name == "stream" || f.Name == "mode" || f.Name == "out" || f.Name == "length" || f.Name == "remote-ns" || f.Name == "migration-ns" || f.Name == "unified", "this pilot always uses timing, verification and serial engine; unsupported flag: "+f.Name)
	})
	allowed := map[string]bool{"off": true, "trace": true, "shadow": true, "visibility": true, "native": true, "proxy-shadow": true, "proxy-pte": true, "grit": true}
	for _, name := range []string{"count-shadow", "count-pte", "counter-disabled", "prediction-disabled", "count-migrate", "count-combined"} {
		allowed[name] = true
	}
	isMicro27 := *llmKV || *phasedLLMKV || *csrSpMV || *stencil2D
	require(allowed[*mode] && *out != "", "invalid mode/output")
	require((*numGPUs == 2 || *numGPUs == 4) && (*numGPUs != 4 || !*stageSubmit && (*quota == 0 || isMicro27)), "four-GPU profiles require full capacity and dependency-preserving admission")
	require(*bankBranches >= 0 && *bankBranches <= 2, "invalid bank branch count")
	require(*bankBranches == 0 || *numGPUs == 4 && !*dmaOrdering && !*cascade && !*shared && !*partitionedFIR && !*streaming && *unified && *epochVisibility && *transposeWidth == 0 && *convWidth == 0 && !*stageSubmit && !*pairSubmit && (*size == 16384 || *size == 65536 && *bankBranches == 2), "invalid declared FIR bank profile")
	require(!*cascade || *numGPUs == 4 && !*shared && !*partitionedFIR && !*streaming && *unified && *epochVisibility && *transposeWidth == 0 && *convWidth == 0 && !*stageSubmit && !*pairSubmit && (*size == 16384 || *size == 32768), "invalid fixed FIR cascade")
	require(!*pairSubmit || *numGPUs == 4 && *shared && !*coordination && !*stageSubmit, "pair rounds require the four-GPU independent-pair profile")
	require(!*distributedTranspose || *numGPUs == 4 && *transposeWidth != 0 && *unified && *epochVisibility, "distributed-unified requires four-GPU unified epoch-aware Transpose")
	require(!*partitionedFIR || *numGPUs == 4 && !*shared && !*streaming && !*unified && *transposeWidth == 0 && *convWidth == 0 && *size%1024 == 0, "invalid original partitioned FIR profile")
	require(!*changing || *coordination, "changing profile requires four-GPU shared coordination")
	require(!*coordination || *numGPUs == 4 && *shared && *size == 32768 && !*ownerContinues, "invalid fixed four-GPU coordination profile")
	gpuIDs := make([]int, *numGPUs)
	for i := range gpuIDs {
		gpuIDs[i] = i + 1
	}
	counterLimit := 200000
	if *numGPUs == 4 {
		counterLimit = 800000
	}
	largeBank := *bankBranches == 2 && *size == 65536
	if largeBank {
		counterLimit *= 4 // host recording only; four times useful work
	}
	if *consumerPasses > 4 {
		scale := (*consumerPasses + 3) / 4
		counterLimit *= scale
	}
	if isMicro27 {
		if counterLimit < 4000000 {
			counterLimit = 4000000
		}
	}
	if counterLimit > 4000000 {
		counterLimit = 4000000
	}
	require(!*stageSubmit || *shared, "stage submission is only the separately labeled shared-kernel control")
	if isMicro27 {
		require(*unified && *epochVisibility, "MICRO 2027 workloads require -unified and -epoch-visibility")
	} else if *convWidth != 0 {
		require((*convWidth == 62 || *convWidth == 126) && *numGPUs == 4 && *transposeWidth == 0 && !*shared && !*streaming && (!*unified || *epochVisibility) && !*stageSubmit && !*ownerContinues, "invalid fixed convolution profile")
		*size = (*convWidth + 2) * (*convWidth + 2)
	} else if *transposeWidth != 0 {
		require((*transposeWidth == 128 || *transposeWidth == 256 || *transposeWidth == 512) && (*numGPUs != 4 || *transposeWidth >= 256) && !*shared && !*streaming && !*stageSubmit && !*ownerContinues, "invalid fixed Transpose profile")
		*size = *transposeWidth * *transposeWidth
	} else if *shared {
		require((*size == 32768 || *numGPUs == 4 && *size == 65536) && *unified && *epochVisibility && !*streaming, "shared profile fixed parameters differ")
	} else if !*cascade && *bankBranches == 0 {
		require(!*ownerContinues && *size >= 256 && *size%256 == 0 && ((!*streaming && *size <= 4096) || (*streaming && *size == 65536 && !*unified)), "invalid pilot configuration")
	}
	require(*maintenanceScope == "ppc" || *maintenanceScope == "coupled", "invalid maintenance scope")
	_, e := os.Stat(*out)
	require(os.IsNotExist(e), "output must be fresh")
	must(os.MkdirAll(*out, 0755))
	must(os.WriteFile(filepath.Join(*out, "INCOMPLETE"), []byte("kernel/trace/physical completion not yet verified\n"), 0644))
	start := time.Now()
	p := runner.MakeR9NanoBuilder().
		WithNumGPU(*numGPUs).
		WithLog2PageSize(12).
		WithGPUAllocatableBytes(*quota).
		WithPCIeLinkCycles(*linkCycles).
		WithPCIeVersion(*pcieVersion).
		Build()
	if *compressionEnabled {
		p.EnablePMCCompressionWithConfig(*compressionCodec, *codecLatencyNS, *codecLatencyNS, *codecThroughputGBps, *chargeFallback)
	}
	p.ConfigurePMCAdvanced(*transferBlockBytes, *flitAwareGate, *admissionPolicy, *congestionMinPages)
	if *remoteUncacheable {
		must(p.EnableRemoteUncacheable())
	}
	if *dmaOrdering {
		must(p.EnableDMAOrdering())
	}
	d := p.Driver
	c := d.Init()
	pid := c.ProcessID()
	m := watch(p, pid)
	services := attachMemoryProfile(p, *memoryProfile)
	controlAudit := attachCausalAudit(p, *causal, *out)
	defaultFn := func(i int) float32 {
		val := float32(i%127 - 63)
		if *bankBranches > 0 || *partitionedFIR || *cascade {
			val = float32(i)
		}
		if *convWidth != 0 {
			val = math.Float32frombits(1)
		}
		if *transposeWidth != 0 {
			val = math.Float32frombits(uint32(i))
		}
		return val
	}
	input := GenerateDataProfile(DataProfileKind(*dataProfile), *size, *compressibilityRatio, defaultFn)
	var in driver.Ptr
	var queues []*driver.CommandQueue
	var parked [][]driver.Command
	var launchGPU, launchOffset []int
	var outs []driver.Ptr
	var maxVA uint64
	var sharedPlan sharedCommands
	var m27Plan micro27Plan
	coeff := make([]float32, 16)
	tileSize := *size
	tiles := 1
	if *phasedLLMKV {
		m27Plan = preparePhasedLLMKV(d, c, input, *numGPUs, *crossRC, *trainPasses, *consumerPasses, *kvTaps)
		in, queues, maxVA = m27Plan.Shared, m27Plan.Queues, m27Plan.MaxVA
		sharedPlan.Regions = m27Plan.Regions
		for s := range m27Plan.StageCmds {
			for k := range m27Plan.StageCmds[s] {
				parked = append(parked, m27Plan.StageCmds[s][k])
				launchGPU = append(launchGPU, m27Plan.StageGPUs[s][k])
			}
		}
	} else if *llmKV {
		m27Plan = prepareLLMKV(d, c, input, *numGPUs, *crossRC, *trainPasses, *consumerPasses, *kvTaps)
		in, queues, maxVA = m27Plan.Shared, m27Plan.Queues, m27Plan.MaxVA
		sharedPlan.Regions = m27Plan.Regions
		for s := range m27Plan.StageCmds {
			for k := range m27Plan.StageCmds[s] {
				parked = append(parked, m27Plan.StageCmds[s][k])
				launchGPU = append(launchGPU, m27Plan.StageGPUs[s][k])
			}
		}
	} else if *csrSpMV {
		m27Plan = prepareCSRSpMV(d, c, *spmvDim, *spmvNNZPerRow, DataProfileKind(*dataProfile), *numGPUs, *crossRC, *trainPasses, *consumerPasses)
		in, queues, maxVA = m27Plan.Shared, m27Plan.Queues, m27Plan.MaxVA
		sharedPlan.Regions = m27Plan.Regions
		for s := range m27Plan.StageCmds {
			for k := range m27Plan.StageCmds[s] {
				parked = append(parked, m27Plan.StageCmds[s][k])
				launchGPU = append(launchGPU, m27Plan.StageGPUs[s][k])
			}
		}
	} else if *stencil2D {
		m27Plan = prepareStencil2D(d, c, *stencilRows, *stencilCols, DataProfileKind(*dataProfile), *numGPUs, *crossRC, *trainPasses, *consumerPasses)
		in, queues, maxVA = m27Plan.Shared, m27Plan.Queues, m27Plan.MaxVA
		sharedPlan.Regions = m27Plan.Regions
		for s := range m27Plan.StageCmds {
			for k := range m27Plan.StageCmds[s] {
				parked = append(parked, m27Plan.StageCmds[s][k])
				launchGPU = append(launchGPU, m27Plan.StageGPUs[s][k])
			}
		}
	} else if *bankBranches > 0 {
		sharedPlan = prepareFilterBank(d, c, input, *bankBranches)
		in, queues, parked, launchGPU, launchOffset, maxVA = sharedPlan.Shared, sharedPlan.Queues, sharedPlan.Parked, sharedPlan.GPU, sharedPlan.Offset, sharedPlan.MaxVA
	} else if *cascade {
		sharedPlan = prepareCascade(d, c, input)
		in, queues, parked, launchGPU, launchOffset, maxVA = sharedPlan.Shared, sharedPlan.Queues, sharedPlan.Parked, sharedPlan.GPU, sharedPlan.Offset, sharedPlan.MaxVA
	} else if *transposeWidth != 0 {
		var dest driver.Ptr
		in, dest, queues, parked, maxVA = prepareTransposePlacement(d, c, input, *transposeWidth, *numGPUs, *unified, *distributedTranspose)
		outs = []driver.Ptr{dest}
		launchGPU = append([]int(nil), gpuIDs...)
	} else if *convWidth != 0 {
		var dest driver.Ptr
		in, dest, queues, parked, maxVA = prepareConvolution(d, c, input, *convWidth, *numGPUs, *unified)
		outs = []driver.Ptr{dest}
		launchGPU = append([]int(nil), gpuIDs...)
	} else if *partitionedFIR {
		var dest driver.Ptr
		in, dest, queues, parked, maxVA = preparePartitionedFIR(d, c, input, *numGPUs)
		outs = []driver.Ptr{dest}
		launchGPU = append([]int(nil), gpuIDs...)
	} else if *shared {
		if *coordination {
			sharedPlan = prepareSharedCoordination(d, c, input, *changing)
		} else if *numGPUs == 2 {
			sharedPlan = prepareShared(d, c, input, *ownerContinues, *consumerPasses)
		} else {
			sharedPlan = prepareSharedFour(d, c, input, *ownerContinues, *consumerPasses, *crossRC)
		}
		in, queues, parked, launchGPU, launchOffset, maxVA = sharedPlan.Shared, sharedPlan.Queues, sharedPlan.Parked, sharedPlan.GPU, sharedPlan.Offset, sharedPlan.MaxVA
		tileSize = 1024
		tiles = *size / tileSize
	} else {
		for i := range coeff {
			coeff[i] = float32(i%5 - 2)
		}
		tileSize = *size
		if *streaming {
			tileSize = 1024
		}
		tiles = *size / tileSize
		history := make([]float32, tiles*16)
		for tile := 0; tile < tiles; tile++ {
			for j := 0; j < 16; j++ {
				index := tile*tileSize - 16 + j
				if index >= 0 {
					history[tile*16+j] = input[index]
				}
			}
		}
		d.SelectGPU(c, 1)
		if *streaming {
			// Native initial allocation, never a remapped/moving visibility page.
			for tile := 0; tile < tiles; tile++ {
				d.SelectGPU(c, 1+tile%2)
				ptr := d.AllocateMemory(c, 4096)
				if tile == 0 {
					in = ptr
				}
				require(uint64(ptr) == uint64(in)+uint64(tile*4096), "stream input allocations are not contiguous")
			}
			d.SelectGPU(c, 1)
		} else if *unified {
			in = d.AllocateUnifiedMemory(c, uint64(*size*4))
		} else {
			in = d.AllocateMemory(c, uint64(*size*4))
		}
		hist := d.AllocateMemory(c, uint64(len(history)*4))
		init := d.CreateCommandQueue(c)
		if *streaming {
			for tile := 0; tile < tiles; tile++ {
				d.EnqueueMemCopyH2D(init, in+driver.Ptr(tile*4096), input[tile*tileSize:(tile+1)*tileSize])
			}
		} else {
			d.EnqueueMemCopyH2D(init, in, input)
		}
		d.EnqueueMemCopyH2D(init, hist, history)
		co := kernels.LoadProgram("benchmarks/heteromark/fir/kernels.hsaco", "FIR")
		require(co != nil, "missing original FIR kernel")
		for gpu := 1; gpu <= *numGPUs; gpu++ {
			d.SelectGPU(c, gpu)
			filter := d.AllocateMemory(c, 64)
			dest := d.AllocateMemory(c, uint64(tileSize*4))
			outs = append(outs, dest)
			q := d.CreateCommandQueue(c)
			d.EnqueueMemCopyH2D(q, filter, coeff)
			d.EnqueueMemCopyH2D(q, dest, make([]float32, tileSize))
			for tile := 0; tile < tiles; tile++ {
				args := fir.KernelArgs{Output: dest, Filter: filter, Input: in + driver.Ptr(tile*tileSize*4), History: hist + driver.Ptr(tile*16*4), NumTaps: 16}
				d.EnqueueLaunchKernel(q, co, [3]uint32{uint32(tileSize), 1, 1}, [3]uint16{256, 1, 1}, &args)
				cmds := commands(q)
				for _, cmd := range cmds {
					if k, ok := cmd.(*driver.LaunchKernelCommand); ok {
						if uint64(k.DPacket) > maxVA {
							maxVA = uint64(k.DPacket)
						}
					}
				}
				parked = append(parked, cmds)
				launchGPU = append(launchGPU, gpu)
				launchOffset = append(launchOffset, tile*tileSize)
			}
			queues = append(queues, q)
		}
	}
	gritMode := *mode == "grit"
	countMode := gritMode || *mode == "count-migrate" || *mode == "count-combined" || *mode == "count-shadow" || *mode == "count-pte" || *mode == "counter-disabled" || *mode == "prediction-disabled"
	countOn := countMode && *mode != "counter-disabled"
	require(!*counterLookups || countMode, "expanded evidence requires existing modeled-counter mode")
	visibility := countMode || *mode == "visibility" || *mode == "native" || *mode == "proxy-shadow" || *mode == "proxy-pte"
	policyOn := countMode || *mode == "shadow" || *mode == "native" || *mode == "proxy-shadow" || *mode == "proxy-pte"
	proxy := *mode == "proxy-shadow" || *mode == "proxy-pte"
	activeOn := gritMode || *mode == "count-migrate" || *mode == "count-combined" || *mode == "count-pte" || *mode == "counter-disabled" || *mode == "prediction-disabled" || *mode == "native" || *mode == "proxy-pte"
	var registrations []vm.VisibilityToken
	effConc := *concurrentEpochs
	if effConc > 2 {
		effConc = 2
	}
	if *numGPUs < 4 || effConc < 1 {
		effConc = 1
	}
	enableEpochs := func() {
		migCfg := vm.DefaultMigrationConfig(*numGPUs)
		if effConc > 1 {
			migCfg.MaxConcurrent = effConc
			must(p.EnableConcurrentMigrationEpochs(migCfg))
		} else {
			must(p.EnableMigrationEpochs(migCfg))
		}
	}
	if visibility {
		visibilityConfig := vm.DefaultDemandVisibilityConfig(*numGPUs)
		visibilityConfig.UnifiedEpochs = *epochVisibility
		if *streaming {
			visibilityConfig.MaxPages = 512
		}
		if isMicro27 || *bankBranches > 0 || *cascade || *shared || *partitionedFIR || *transposeWidth != 0 || *convWidth != 0 {
			visibilityConfig.MaxPages = 4096
		}
		must(p.EnableDemandVisibility(visibilityConfig))
		if *epochVisibility {
			enableEpochs()
		}
		for va := uint64(4096); va <= maxVA; va += 4096 {
			page, binding, ok := d.InspectBinding(pid, va)
			if ok && (!page.Unified || *epochVisibility) {
				var t vm.VisibilityToken
				var e error
				if (*partitionedFIR || *transposeWidth != 0 || *convWidth != 0) && binding.Version == 2 {
					t, e = p.DemandVisibility.RegisterFinalizedPage(page, binding, true)
				} else {
					t, e = p.DemandVisibility.RegisterPage(pid, va, true)
				}
				must(e)
				registrations = append(registrations, t)
			}
		}
	}
	// The separately named unified Transpose stock control must use the original
	// demand protocol, as the original shared OFF control does. Active modes still
	// install P9J through the existing executor; no legacy active fallback.
	if (visibility || *unified) && p.MigrationEpochs == nil && !((isMicro27 || *bankBranches > 0 || *cascade || *shared || *transposeWidth != 0 || *convWidth != 0) && *mode == "off") {
		enableEpochs()
	}
	if *physicalQuiescence {
		must(p.EnablePhysicalQuiescence())
	}
	if *pageSelective {
		require(!*earlyRestart && !*legacyMigration && *unified && *epochVisibility && (gritMode || *mode == "count-combined" || *mode == "count-migrate"), "page-selective requires supported active unified lifecycle")
		must(p.EnablePageSelective())
	}
	if *earlyRestart {
		require(!*legacyMigration && *unified && *epochVisibility && (*mode == "count-combined" || *mode == "count-migrate"), "early restart requires supported active unified native migration")
		must(p.EnableEarlyRestart())
	}
	var conn *pipeline.Connection
	if *restartOverlap {
		require(p.MigrationEpochs != nil, "restart overlap requires native epochs")
		must(p.MigrationEpochs.EnableRestartOverlap())
	}
	var executor *active.Executor
	var collector *lt.Collector
	var stream *traceadapter.Stream
	var counter *pipeline.LocalCounter
	var tr, pol, act *compressed
	var synthetic uint64
	var handoffs []pipeline.Handoff
	triggered := map[string]bool{}
	pageCompBytes := map[ppc.PageKey]int{}
	var poolMgr *localPoolManager
	require(!*gpuCounters || countMode && *counterLookups, "GPU page counter profile requires original native count mode and lookup observations")
	if policyOn {
		predictor, e := mmp.New(mmp.DefaultConfig())
		must(e)
		ec := estimator.DefaultConfig()
		ec.GPUs = gpuIDs
		if proxy {
			ec.Label = mmp.Tier1DemandProxy
		}
		if countMode {
			ec.Label = mmp.Tier1LocalTLB
			if *counterLookups {
				ec.Label = mmp.Tier1LocalLookups
			}
		}
		if *gpuCounters {
			ec.Label = mmp.NativeGPUPageLookups
		}
		pc := ppc.DefaultConfig()
		if largeBank || isMicro27 {
			pc = bankPPCRecordingConfig(65536)
		}
		if isMicro27 {
			pc.MaxRequests = 4000000
			pc.MaxActions = 4000000
		}
		pc.GPUs = gpuIDs
		pc.Costs = &ppc.Costs{Remote: ppc.Duration{Value: *remote, Unit: "ns"}, Migration: ppc.Duration{Value: *migration, Unit: "ns"}, Evidence: "p08p_separate_calibration; sensitivity_parameters_not_paper"}
		pc.Eviction = ppc.EvictionConfig{
			Enabled:     *evictionEnabled,
			EvictCostNS: *migration,
			ThrashLimit: *gritThrashLimit,
		}
		if *batchEnabled {
			maxB := *batchMaxPages
			if *batchUncompressedOnly && maxB > 4 {
				maxB = 4
			}
			pc.Batch = ppc.BatchConfig{
				Enabled:          true,
				WireBudgetBytes:  *batchWireBudget,
				MaxBatchPages:    maxB,
				UncompressedOnly: *batchUncompressedOnly,
			}
		}
		if gritMode {
			pc.Policy = "grit"
			pc.GRIT = ppc.GRITConfig{
				FaultThreshold:   *gritFaultThreshold,
				ThrashLimit:      *gritThrashLimit,
				PACacheEntries:   64,
				AllowDuplicateRO: true,
			}
		} else if *pteHintFeedback || *linkBWGate {
			pc.Compressibility = ppc.CompressibilityConfig{
				Enabled:                    *pteHintFeedback,
				HighScaleNum:               *pteHighScale,
				ModerateScaleNum:           *pteModScale,
				IncompressibleScaleNum:     *pteIncompScale,
				ScaleDen:                   100,
				BypassIncompressibleToRDMA: *pteBypassIncomp,
				CongestionGateEnabled:      *pteCongestionGate,
				CongestionMinPages:         uint64(*congestionMinPages),
				CongestionWindowS:          100e-6,
				LinkBWGateEnabled:          *linkBWGate,
				ReferenceLinkBWGBps:        16.0,
				BaseCtrlLatencyNS:          3000,
				BaseRTTNS:                  500,
				BaseLocalCopyNS:            250,
				ConcurrencyPairs:           effConc,
			}
		}
		if *compressedHBMPool && !gritMode {
			sf := *poolStagingFrames
			if sf == 0 {
				sf = 1
			}
			minAct := *poolMinActive
			if *destFreePageCap > 0 && *poolMaxSlabs > 0 && *destFreePageCap > *poolMaxSlabs+1 {
				if derived := *destFreePageCap - *poolMaxSlabs - 1; derived > minAct {
					minAct = derived
				}
			}
			if *destFreePageCap > 0 && minAct > *destFreePageCap-2 && *destFreePageCap > 2 {
				minAct = *destFreePageCap - 2
			}
			pc.CompressedPool = ppc.CompressedPoolConfig{
				Enabled:               true,
				NoDup:                 true,
				ExtentBytes:           512,
				ExtentsPerFrame:       8,
				MinCompressedExtents:  2,
				StagingFrames:         sf,
				MetadataBytesPerPage:  16,
				MinActiveFrames:       minAct,
				MaxPoolFrames:         *poolMaxSlabs,
				MaxSpeculativeUnpacks: 2,
			}
		}
		if isMicro27 {
			ec.MaxEvents = 16000000
		}
		var emitAudit func(pipeline.Audit) error
		if *capture {
			pol = output(*out, "pipeline")
			enc := json.NewEncoder(pol.z)
			emitAudit = func(a pipeline.Audit) error { return enc.Encode(a) }
		}
		conn, e = pipeline.New(predictor, pipeline.Config{Enabled: true, Monitoring: true, DemandProxy: proxy}, ec, pc, emitAudit)
		must(e)
		if *compressedHBMPool && !gritMode {
			poolMgr = newLocalPoolManager(p, c, conn, pid, *compressionCodec, pageCompBytes)
			poolMgr.maxSlabs = int(*poolMaxSlabs)
			d.SetLocalPoolHook(poolMgr)
			if p.DemandVisibility != nil {
				p.DemandVisibility.SetPoolPromoteHandler(func(pID vm.PID, va uint64, requesterGPU uint64) {
					poolMgr.requestPromote(int(requesterGPU), ppc.PageKey{PID: uint64(pID), VPN: va / 4096}, ppc.PromoteDemand)
				})
			}
			p.ConfigurePMCPageBytesCallback(func(pID vm.PID, vaddr uint64, compBytes int, compressed bool) {
				pk := ppc.PageKey{PID: uint64(pID), VPN: vaddr / 4096}
				if compressed && compBytes > 0 && compBytes < 4096 {
					pageCompBytes[pk] = compBytes
					conn.PPC.RecordFragmentExtents(pk, pmc.CompressedExtentCount(compBytes, 512, 2, 8))
				} else {
					pageCompBytes[pk] = 4096
					conn.PPC.RecordFragmentExtents(pk, 8)
				}
			})
			conn.PPC.SetVictimCompactionHook(func(gpu int, page ppc.PageKey, compBytes int) {
				if *poolEagerDemote {
					poolMgr.requestDemote(gpu, page, compBytes)
					return
				}
				// Demand-driven compaction: only compact U->P when free frames in F
				// are actually tight (avail <= 1) so U never shrinks below the active wave.
				if avail, ok := d.AvailablePages(gpu); ok && avail <= 1 {
					poolMgr.requestDemote(gpu, page, compBytes)
				}
			})
		}
		if *pteHintFeedback && !gritMode {
			p.ConfigurePMCPTEHintFeedback(
				true,
				func(pID vm.PID, vaddr uint64) uint8 {
					return conn.PageCompressibilityHint(ppc.PageKey{PID: uint64(pID), VPN: vaddr / 4096})
				},
				func(pID vm.PID, vaddr uint64, hint uint8, rawFlits, compFlits uint64) {
					conn.RecordCompressibilityHint(ppc.PageKey{PID: uint64(pID), VPN: vaddr / 4096}, hint)
				},
			)
		}
		counter, e = pipeline.NewLocalCounter(conn, pipeline.LocalCounterConfig{GPUPage: *gpuCounters, IncludeMissesAndMerges: *counterLookups, Enabled: countOn, MaxRequests: counterLimit, Inspect: d.InspectBinding, UnifiedBinding: p.DemandVisibility.CommittedBinding})
		must(e)
		if activeOn {
			act = output(*out, "actions")
			maxOrigins := 100000
			if *numGPUs == 4 && *transposeWidth == 512 && *unified {
				// The genuine unified512 capture exceeds100k distinct native IDs.
				// Reuse the existing bounded counter-recording budget; no native
				// queues, policy state or modeled hardware capacity is enlarged.
				maxOrigins = counterLimit
			}
			if *bankBranches > 0 || *cascade || *streaming || *shared {
				maxOrigins = 750000
				if *numGPUs == 4 {
					maxOrigins = 1000000
				}
			}
			// P10M remote no-retention produces more distinct physical-response
			// attribution IDs. Host recording only; no native queue/action or
			// policy capacity changes. Use the same bound in both bank profiles.
			if *bankBranches > 0 && *numGPUs == 4 {
				maxOrigins = 2000000
				if largeBank {
					maxOrigins *= 4
				}
			}
			if isMicro27 || (gritMode && *transposeWidth == 512 && *unified) {
				maxOrigins = 8000000
			}
			actionLimit := 128 * (*numGPUs / 2)
			if isMicro27 || *bankBranches > 0 || *partitionedFIR || *transposeWidth != 0 || *convWidth != 0 {
				actionLimit = vm.MaxPageActionHistory
			}
			activeCfg := active.Config{
				SerialActions:   *serialActions,
				LegacyProtocol:  *legacyMigration,
				Enabled:         true,
				AllowMigration:  gritMode || *mode == "count-migrate" || *mode == "count-combined",
				MigrationOnly:   *mode == "count-migrate",
				PID:             pid,
				MaxActions:      actionLimit,
				MaxObservations: maxOrigins,
				Audit:           act.z,
				EnableBatching:  *batchEnabled,
				WireBudgetBytes: *batchWireBudget,
			}
			if *compressedHBMPool && !gritMode {
				activeCfg.LookupPageCompBytes = func(pID vm.PID, vaddr uint64) int {
					return pageCompBytes[ppc.PageKey{PID: uint64(pID), VPN: vaddr / 4096}]
				}
				activeCfg.OnLocalPoolOp = func(dec ppc.Decision) error {
					switch dec.Action {
					case ppc.PromoteLocalPool:
						if dec.DemoteVictim != nil {
							poolMgr.requestDemote(dec.To, *dec.DemoteVictim, pageCompBytes[*dec.DemoteVictim])
						}
						poolMgr.requestPromote(dec.To, dec.Request.Page, dec.PromoteKind)
					case ppc.DemoteLocalPool:
						poolMgr.requestDemote(dec.To, dec.Request.Page, dec.CompressedBytes)
					}
					return nil
				}
				activeCfg.EnsureDestFrame = func(destGPU uint64, incoming ppc.PageKey, demoteVictim *ppc.PageKey, needed uint64, wake func()) bool {
					return poolMgr.ensureDestFrame(int(destGPU), incoming, demoteVictim, needed, wake)
				}
			}
			executor, e = active.Attach(p, conn, activeCfg)
			must(e)
			if poolMgr != nil {
				poolMgr.executor = executor
			}
		}
		for gpu := 1; gpu <= *numGPUs; gpu++ {
			n, known := d.AvailablePages(gpu)
			require(known, "unknown allocator capacity")
			isConsumerGPU := (gpu == 2 && *numGPUs == 2) || (gpu >= 3 && *numGPUs == 4)
			capPages := n
			// Strict Equal-Total-VRAM parity (ZERO phantom DRAM!):
			// Every tier (T1, GRIT, T2, T2+Batch, T3-WireSuper, T3+LinkPTE, T3-Unified)
			// receives the EXACT same *destFreePageCap physical HBM frames in d.memAllocator
			// (no 4x backingSlots, no unread stagingPAddr).
			if *destFreePageCap > 0 && isConsumerGPU && n > *destFreePageCap {
				d.SelectGPU(c, gpu)
				fillerBytes := (n - *destFreePageCap) * 4096
				_ = d.AllocateMemory(c, fillerBytes)
				n, known = d.AvailablePages(gpu)
				require(known, "unknown post-filler allocator capacity")
				capPages = n
			}
			// Pre-seed 1 real 4 KiB slab frame STRICTLY INSIDE F (ZERO extra DRAM!) so
			// the very first victim compaction U->P always has real mem.Storage sub-extents.
			if *compressedHBMPool && !gritMode && isConsumerGPU && poolMgr != nil && capPages > 2 {
				poolMgr.mu.Lock()
				if pa, err := poolMgr.allocSlabFrame(gpu); err == nil {
					if poolMgr.slabUsed[gpu] == nil {
						poolMgr.slabUsed[gpu] = map[uint64]int{}
					}
					poolMgr.slabUsed[gpu][pa] = 0
					for s := 0; s < 8; s++ {
						poolMgr.freeExt[gpu] = append(poolMgr.freeExt[gpu], poolExtentSlot{framePA: pa, slot: s})
					}
				}
				poolMgr.mu.Unlock()
			}
			can := visibility
			must(conn.Capacity(ppc.Capacity{GPU: gpu, FreePages: &capPages, CanMap: &can, Cause: mmp.Cause{ID: fmt.Sprintf("setup_capacity_%d", gpu), Sequence: 1}, Evidence: "actual_cold_allocator_snapshot"}))
		}
		cfg := traceadapter.DefaultConfig()
		cfg.Selection = traceadapter.Vector
		cfg.TriggerMode = traceadapter.VisibilityAndStock
		cfg.MaxRecords = 100000
		if countMode || *streaming {
			cfg.MaxRecords = uint64(1000000 * (*numGPUs / 2))
		}
		if largeBank {
			cfg.MaxRecords *= 4
		}
		if *consumerPasses > 4 {
			cfg.MaxRecords *= uint64((*consumerPasses + 3) / 4)
		}
		if isMicro27 && cfg.MaxRecords < 32000000 {
			cfg.MaxRecords = 32000000
		}
		if gritMode && *transposeWidth == 512 && *unified {
			cfg.MaxRecords = 16000000
		}
		if *mode == "prediction-disabled" {
			cfg.TriggerMode = traceadapter.NoTriggers
		}
		options := pipeline.TraceOptions{}
		if counter != nil {
			options.BeforeRecord = func(r lt.Record) error {
				if *linkBWGate && !gritMode {
					for _, gID := range gpuIDs {
						if bw := p.GPUs[gID-1].PMC.ObservedEffectiveBWGBps(); bw > 0 {
							conn.SetObservedLinkBW(gID, bw)
						}
					}
				}
				if err := conn.MaintenanceAtObservation(r, *maintenanceNS, *maintenanceScope == "coupled"); err != nil {
					return err
				}
				return counter.Process(r)
			}
		}
		if executor != nil {
			options.HoldObservedPage = executor.HoldObservedPage
		}
		if proxy {
			options.AfterRecord = func(r lt.Record) error {
				// Explicit synthetic trigger diagnostic on a real cached local hit.
				// Counts remain actual owner-verified local-send proxies, never seeded.
				if r.Type != "tlb_hit" || r.Level == nil || *r.Level != "L1" || r.Path != "vector" {
					return nil
				}
				page, known := conn.PPC.Snapshot(ppc.PageKey{PID: uint64(r.PID), VPN: r.VPN})
				if !known || page.Owner == nil || *page.Owner != r.GPU {
					return nil
				}
				source := mmp.Source{GPU: r.GPU, CU: r.CU, PID: uint64(r.PID)}
				state, _ := conn.MMP.Snapshot(source)
				countKnown := false
				for _, way := range state.Ways {
					countKnown = countKnown || way.AccessKnown
				}
				if !countKnown {
					return nil
				}
				key := fmt.Sprintf("%d:%d:%d", r.PID, r.GPU, r.VPN)
				if triggered[key] {
					return nil
				}
				triggered[key] = true
				synthetic++
				h, e := conn.Trigger(mmp.FaultTrigger{Kind: mmp.Synthetic, Event: mmp.Event{Source: source, Sequence: r.EventID, TimeS: r.Time, RequestID: r.RequestID, VPN: r.VPN}}, "")
				if e == nil {
					handoffs = append(handoffs, h)
				}
				return e
			}
		}
		stream, e = conn.NewTraceStream(cfg, options, func(h pipeline.Handoff) error { handoffs = append(handoffs, h); return nil })
		must(e)
	}
	if policyOn || visibility || *mode == "trace" {
		var writer io.Writer = io.Discard
		if *capture {
			tr = output(*out, "trace")
			writer = tr.z
		}
		maxRecords := uint64(100000)
		if countMode || visibility || *streaming || *numGPUs == 4 {
			maxRecords = uint64(1000000 * (*numGPUs / 2))
		}
		if largeBank {
			maxRecords *= 4
		}
		if *consumerPasses > 4 {
			maxRecords *= uint64((*consumerPasses + 3) / 4)
		}
		if isMicro27 && maxRecords < 32000000 {
			maxRecords = 32000000
		}
		if gritMode && *transposeWidth == 512 && *unified {
			maxRecords = 16000000
		}
		liveValidator := lt.NewValidator()
		maxLinks := uint64(3000000)
		if *numGPUs == 4 {
			maxLinks = 6000000
		} // finite ancestry budget for the declared64-page/two-pair input.
		if largeBank {
			maxLinks *= 4
		}
		if *consumerPasses > 4 {
			maxLinks *= uint64((*consumerPasses + 3) / 4)
		}
		if isMicro27 && maxLinks < 48000000 {
			maxLinks = 48000000
		}
		if gritMode && *transposeWidth == 512 && *unified {
			maxLinks = 32000000
		}
		collector, e = lt.Attach(p, lt.Config{Enabled: true, DemandCompletions: countMode, PolicyEpochs: *epochVisibility, MaxRecords: maxRecords, MaxLinks: maxLinks, Writer: writer, OnRecord: func(r lt.Record) error {
			if err := liveValidator.Process(r); err != nil {
				return err
			}
			if executor != nil {
				if e := executor.Observe(r); e != nil {
					return e
				}
			}
			if stream != nil {
				return stream.Process(r)
			}
			return nil
		}})
		must(e)
	}
	type pageMapping struct {
		Page    vm.Page
		Binding vm.MappingIdentity
	}
	var initial []pageMapping
	pfnToVPN := map[uint64]uint64{}
	for va := uint64(4096); va <= maxVA; va += 4096 {
		page, b, ok := d.InspectBinding(pid, va)
		if ok {
			require(page.PAddr/(4*1024*1024*1024) == page.DeviceID, "initial allocation routes outside physical owner aperture")
			initial = append(initial, pageMapping{page, b})
			pfnToVPN[page.PAddr/4096] = page.VAddr / 4096
			if countMode {
				must(conn.RecordNativePage(page, b, mmp.Cause{ID: fmt.Sprintf("cold_page_%d", va), Sequence: 1}))
			}
		}
	}
	// Passive 0-SRAM RDMA egress tap for causal 2-bit PTE/PDE compressibility probing:
	// observes real coherent 64B DataReadyRsp lines returning across PCIe RDMA links
	// with 0 extra packets, 0 latency, and 0 SRAM, updating Untested (00) pages.
	if policyOn && *pteHintFeedback && !gritMode && conn != nil {
		type fragSample struct {
			sumBytes int
			count    int
		}
		rdmaPendingPFN := map[string]uint64{}
		fragSamples := map[uint64]*fragSample{}
		p.Driver.AcceptHook(&hook{func(h sim.HookCtx) {
			if h.Pos == vm.HookMigrationEpoch {
				if s, ok := h.Item.(vm.MigrationSnapshot); ok && s.Stage == "complete" && s.Committed.Valid {
					pfnToVPN[s.Committed.PAddr/4096] = s.Committed.VAddr / 4096
				}
			}
		}})
		for _, g := range p.GPUs {
			g.RDMAEngine.ToOutside.AcceptHook(&hook{func(h sim.HookCtx) {
				if h.Pos != sim.HookPosPortMsgSend {
					return
				}
				switch msg := h.Item.(type) {
				case *mem.ReadReq:
					rdmaPendingPFN[msg.ID] = msg.Address / 4096
				case *mem.DataReadyRsp:
					pfn, ok := rdmaPendingPFN[msg.RespondTo]
					if !ok {
						return
					}
					delete(rdmaPendingPFN, msg.RespondTo)
					vpn, known := pfnToVPN[pfn]
					if !known || len(msg.Data) != 64 {
						return
					}
					frag := vpn >> 4
					fs := fragSamples[frag]
					if fs == nil {
						fs = &fragSample{}
						fragSamples[frag] = fs
					}
					// Average the first 2 returning 64B cache lines (128B window) per 64KiB
					// PTE fragment so alternating sparse/dense lines classify accurately
					// without inflating incompressible noise.
					if fs.count < 2 {
						fs.sumBytes += pmc.ProbeLineCompressedBytes(msg.Data, *compressionCodec)
						fs.count++
						if fs.count == 2 {
							avgLineBytes := fs.sumBytes / 2
							key := ppc.PageKey{PID: uint64(pid), VPN: vpn}
							hint := pmc.ClassifyProbedBytes(avgLineBytes)
							conn.RecordCompressibilityHint(key, hint)
							if *compressedHBMPool {
								estPageBytes := avgLineBytes * 64
								conn.PPC.RecordFragmentExtents(key, pmc.CompressedExtentCount(estPageBytes, 512, 2, 8))
							}
						}
					}
				}
			}})
		}
	}
	if *numGPUs == 4 {
		physical := map[uint64]bool{}
		for _, x := range initial {
			require(!physical[x.Page.PAddr], "initial allocations alias a physical frame")
			physical[x.Page.PAddr] = true
		}
		for _, region := range sharedPlan.Regions {
			for va := uint64(region.Address); va < uint64(region.Address)+region.Bytes; va += 4096 {
				page, binding, ok := d.InspectBinding(pid, va)
				require(ok && page.Unified && page.DeviceID == uint64(region.Producer) && !page.IsPinned && !page.IsMigrating && binding.Version == 1, "shared pair initial native ownership/lifetime invalid")
			}
		}
	}
	initialFree := map[int]uint64{}
	for _, gpu := range gpuIDs {
		n, ok := d.AvailablePages(gpu)
		require(ok, "unknown cold capacity")
		initialFree[gpu] = n
	}
	taps := 16
	if *shared {
		taps = 1
	}
	write(*out, "config.json", map[string]interface{}{"serial_actions": *serialActions, "gpu_page_counters": *gpuCounters, "remote_uncacheable": *remoteUncacheable, "page_selective": *pageSelective, "fir_bank_branches": *bankBranches, "early_restart": *earlyRestart, "transpose_distributed_unified": *distributedTranspose, "fir_partitioned": *partitionedFIR, "convolution_width": *convWidth, "transpose_width": *transposeWidth, "stage_submit": *stageSubmit, "physical_quiescence": p.MigrationEpochs != nil && p.MigrationEpochs.PhysicalQuiescenceEnabled(), "migration_lifecycle": p.MigrationEpochs != nil && p.MigrationEpochs.LifecycleEnabled(), "legacy_migration": *legacyMigration, "changing_handoff": *changing, "restart_overlap": *restartOverlap, "causal_audit": *causal, "counter_lookups": *counterLookups, "gpu_quota_bytes": *quota, "pcie_link_cycles": *linkCycles, "shared_coordination": *coordination, "fir_cascade": *cascade, "dma_ordering": *dmaOrdering, "shared_handoff": *shared, "owner_continues": *ownerContinues, "launch_phases": sharedPlan.Phase, "maintenance_period_ns": *maintenanceNS, "maintenance_scope": *maintenanceScope, "epoch_visibility": *epochVisibility, "mode": *mode, "length": *size, "taps": taps, "shared_regions": sharedPlan.Regions, "gpu_ids": gpuIDs, "pid": pid, "page_bytes": 4096, "serial": true, "magic_copy": false, "visibility": visibility, "epochs": p.MigrationEpochs != nil, "active": activeOn, "proxy_counts": proxy, "synthetic_hit_triggers": proxy, "remote_cost_ns": *remote, "migration_cost_ns": *migration, "unified_input": *unified, "registrations": registrations, "initial_mappings": initial})
	population := "completed_L1_vector_TLB_hit_representatives"
	if *counterLookups {
		population = "completed_local_L1_vector_TLB_hit_miss_merge_roots_v1"
	}
	if *gpuCounters {
		population = "registered_GPU_page_accepted_local_scalar_vector_lookup_roots_v1"
	}
	write(*out, "workload.json", map[string]interface{}{"fir_bank_branches": *bankBranches, "real_shared_kernel": *shared, "kernel_count": len(parked), "streaming": *streaming, "tiles_per_gpu": tiles, "tile_floats": tileSize, "count_enabled": countOn, "counter_population": population, "counter_interrupt_latency_modeled": false})
	write(*out, "admission.json", map[string]interface{}{"independent_pair_rounds": *pairSubmit, "output_flush_requires_all_kernels_complete": true})
	write(*out, "maintenance.json", map[string]interface{}{"period_ns": *maintenanceNS, "scope": *maintenanceScope, "delivery": "before actual P3 record at or after deadline", "simulated_control_latency": false, "paper_period_known": false})
	run := func() {
		d.TickLater(p.Engine.CurrentTime())
		if err := p.RunChecked(); err != nil {
			var activeEpochs []string
			if p.MigrationEpochs != nil {
				for _, s := range p.MigrationEpochs.ActiveEpochs() {
					activeEpochs = append(activeEpochs, fmt.Sprintf("e%d(s=%s,src=%d,dst=%d,parts=%v,va=%#x,mask=%#x)", s.Token.Epoch, s.Stage, s.Token.SourceGPU, s.Token.DestinationGPU, s.Participants, s.Token.VAddr, s.Token.PageMask))
				}
			}
			rej := make([]uint64, len(p.GPUs))
			for gi, g := range p.GPUs {
				rej[gi] = g.CommandProcessor.RejectedEpochControls
			}
			panic(fmt.Sprintf("%v | active=%v rejDriver=%d rejCP=%v", err, activeEpochs, d.RejectedMigrationACKs, rej))
		}
		if executor != nil {
			if err := executor.Check(); err != nil {
				var activeEpochs []vm.MigrationSnapshot
				if p.MigrationEpochs != nil {
					activeEpochs = p.MigrationEpochs.ActiveEpochs()
				}
				rej := make([]uint64, len(p.GPUs))
				for gi, g := range p.GPUs {
					rej[gi] = g.CommandProcessor.RejectedEpochControls
				}
				panic(fmt.Sprintf("%v | activeEpochs=%d rejDriver=%d rejCP=%v", err, len(activeEpochs), d.RejectedMigrationACKs, rej))
			}
		}
	}
	run() // Ordinary timed initialization; no CU event has occurred yet.
	initNS := float64(p.Engine.CurrentTime()) * 1e9
	sharedHash := sha256.New()
	verifiedFloats := 0
	verifiedByGPU := map[int]int{}
	verifyShared := func(i int, values []float32) {
		for j, v := range values {
			require(v == input[launchOffset[i]+j], fmt.Sprintf("shared kernel%d output%d incorrect", i, j))
			var b [4]byte
			binary.LittleEndian.PutUint32(b[:], math.Float32bits(v))
			sharedHash.Write(b[:])
			verifiedFloats++
			verifiedByGPU[launchGPU[i]]++
		}
	}
	// Bounded host destinations only. Every original D2H command stays directly
	// after its own kernel in the same queue, before a later kernel can overwrite
	// the shared scratch. RunChecked and reference verification remain at each
	// producer/training/consumer boundary. No GPU work or dependency is omitted.
	var staged [][]float32
	if *stageSubmit {
		staged = make([][]float32, len(parked))
	}
	stageStart := 0
	consumerStartNS := initNS
	streamResults := [][]float32{make([]float32, *size), make([]float32, *size)}
	if isMicro27 {
		// No stop-the-world synchronous pre-stage unpack barrier! All local pool
		// compact/unpack jobs run asynchronously through PMC's 4-entry 2-priority
		// localMemPort queue (Demand > Speculative, authentic mem.Storage + CRC32).
		for s := range m27Plan.StageCmds {
			if s == 1 {
				consumerStartNS = float64(p.Engine.CurrentTime()) * 1e9
			}
			for k, cmds := range m27Plan.StageCmds[s] {
				gpu := m27Plan.StageGPUs[s][k]
				for _, cmd := range cmds {
					queues[gpu-1].Enqueue(cmd)
				}
			}
			run()
			for qi, q := range queues {
				if q.NumCommand() != 0 {
					var exs active.Stats
					if executor != nil {
						exs = executor.Stats()
					}
					avail, _ := d.AvailablePages(qi + 1)
					var poolLog string
					if poolMgr != nil {
						poolMgr.mu.Lock()
						states := map[string]int{}
						for _, e := range poolMgr.entries {
							states[e.state]++
						}
						skips := map[string]int{}
						for pk, cb := range poolMgr.pageBytes {
							if cb <= 0 || cb >= 4096 {
								skips["incomp"]++
								continue
							}
							if poolMgr.incompTried[pk] {
								skips["tried"]++
								continue
							}
							if _, busy := poolMgr.entries[pk]; busy {
								skips["busy"]++
								continue
							}
							pg, _, ok := poolMgr.p.Driver.InspectBinding(vm.PID(pk.PID), pk.VPN*4096)
							if !ok || !pg.Valid || pg.IsMigrating || pg.IsPinned || pg.DeviceID != uint64(qi+1) {
								skips[fmt.Sprintf("pg(ok=%v,v=%v,m=%v,p=%v,g=%d)", ok, pg.Valid, pg.IsMigrating, pg.IsPinned, pg.DeviceID)]++
								continue
							}
							if poolMgr.p.DemandVisibility != nil && poolMgr.p.DemandVisibility.IsPoolHeld(vm.PID(pk.PID), pk.VPN*4096) {
								skips["held"]++
								continue
							}
							st, sok := poolMgr.conn.PPC.Snapshot(pk)
							if !sok || st.Pending != nil {
								skips[fmt.Sprintf("st(ok=%v,pr=%v,pend=%v)", sok, st.PoolResident, st.Pending != nil)]++
								continue
							}
							skips["CANDIDATE"]++
						}
						dvHeld := 0
						dvMismatch := 0
						for pk := range poolMgr.pageBytes {
							held := poolMgr.p.DemandVisibility != nil && poolMgr.p.DemandVisibility.IsPoolHeld(vm.PID(pk.PID), pk.VPN*4096)
							if held {
								dvHeld++
								if _, ok := poolMgr.entries[pk]; !ok {
									dvMismatch++
								}
							}
						}
						poolLog = fmt.Sprintf(" entries=%d(%v) dvHeld=%d dvMis=%d slabs=%d freeExt=%d demoting=%d promoting=%d wantProm=%d noSpace=%v wakes=%d skips=%v", len(poolMgr.entries), states, dvHeld, dvMismatch, poolMgr.slabCount[qi+1], len(poolMgr.freeExt[qi+1]), poolMgr.demotingGPU[qi+1], poolMgr.promotingGPU[qi+1], len(poolMgr.wantPromote), poolMgr.noSpaceGPU[qi+1], len(poolMgr.wakeFns[qi+1]), skips)
						poolMgr.mu.Unlock()
					}
					var actN int
					if p.MigrationEpochs != nil {
						actN = p.MigrationEpochs.ActiveCount()
					}
					var dvInfo string
					if p.DemandVisibility != nil {
						snap := p.DemandVisibility.Snapshot()
						var stuck []string
						for pk := range poolMgr.pageBytes {
							if st, ext, ok := p.DemandVisibility.PoolState(vm.PID(pk.PID), pk.VPN*4096); ok && st != "" && len(stuck) < 4 {
								_, inEnt := poolMgr.entries[pk]
								stuck = append(stuck, fmt.Sprintf("vpn%d(%s,ext=%d,inEnt=%v)", pk.VPN, st, ext, inEnt))
							}
						}
						dvInfo = fmt.Sprintf(" dv={Pages:%d Pending:%d Waiters:%d Req:%d Faults:%d Grants:%d Done:%d Fail:%d Retries:%d sample=%v stuck=%v}", snap.Pages, snap.Pending, snap.Waiters, snap.Requests, snap.Faults, snap.Grants, snap.Completed, snap.Failures, snap.Retries, snap.PendingSample, stuck)
					}
					pmcPending := p.GPUs[qi].PMC.LocalUnpackPending()
					pmcQ := p.GPUs[qi].PMC.LocalUnpackQueueLen()
					pmcA := p.GPUs[qi].PMC.LocalUnpackActiveLen()
					var cuInfo string
					totV, totS, totI, nonEmptyCUs := 0, 0, 0, 0
					for ci, unit := range p.GPUs[qi].CUs {
						if u, ok := unit.(*cu.ComputeUnit); ok {
							vi := len(u.InFlightVectorMemAccess)
							si := len(u.InFlightScalarMemAccess)
							ii := len(u.InFlightInstFetch)
							totV += vi
							totS += si
							totI += ii
							if vi > 0 || si > 0 || ii > 0 || u.MemoryFault != nil {
								nonEmptyCUs++
								if nonEmptyCUs <= 3 {
									cuInfo += fmt.Sprintf(" CU%d(v=%d,s=%d,i=%d,f=%v)", ci, vi, si, ii, u.MemoryFault)
								}
							}
						}
					}
					cuInfo = fmt.Sprintf(" CUs(busy=%d,v=%d,s=%d,i=%d)%s", nonEmptyCUs, totV, totS, totI, cuInfo)
					panic(fmt.Sprintf("micro27 stage kernel pending stage=%d gpu=%d numCmd=%d avail=%d actEpochs=%d migErr=%v ex=%+v pmcUnpk=%d pmcCmp=%d pmcErr=%d pmcQ=%d/%d(%v)%s%s%s", s, qi+1, q.NumCommand(), avail, actN, d.MigrationError, exs, p.GPUs[qi].PMC.TotalLocalUnpacks, p.GPUs[qi].PMC.TotalLocalCompactions, p.GPUs[qi].PMC.TotalLocalUnpackErrors, pmcQ, pmcA, pmcPending, poolLog, dvInfo, cuInfo))
				}
			}
		}
	}
	if *bankBranches > 0 {
		frontend := filterBankReference(input, false)
		refs := [][]float32{frontend, filterBankReference(frontend, false), filterBankReference(frontend, true)}
		results := make([][]float32, len(parked))
		if *bankBranches == 1 {
			for stage := 0; stage <= *bankBranches; stage++ {
				round := []int{stage * 4, stage*4 + 1, stage*4 + 2, stage*4 + 3}
				runPairRound(sharedPlan, round, run)
				for _, i := range round {
					results[i] = make([]float32, *size)
					d.EnqueueMemCopyD2H(queues[launchGPU[i]-1], results[i], sharedPlan.Output[i])
					run()
				}
			}
		} else {
			// Unique immutable outputs allow final verification. All original uploads
			// are cold, before any kernel. Branches reuse frontends on DISTINCT GPUs;
			// no artificial inter-kernel cache flush or training kernel is introduced.
			for i := 0; i < 4; i++ {
				for _, cmd := range parked[i] {
					queues[launchGPU[i]-1].Enqueue(cmd)
				}
			}
			run()
			for _, q := range queues {
				require(q.NumCommand() == 0, "bank frontend pending")
			}
			for i := 4; i < len(parked); i++ {
				for _, cmd := range parked[i] {
					queues[launchGPU[i]-1].Enqueue(cmd)
				}
			}
			run()
			for _, q := range queues {
				require(q.NumCommand() == 0, "bank analysis pending")
			}
			for i := range parked {
				results[i] = make([]float32, *size)
				d.EnqueueMemCopyD2H(queues[launchGPU[i]-1], results[i], sharedPlan.Output[i])
				run()
			}
		}

		for i, values := range results {
			for j, v := range values {
				expected := refs[i/4][j]
				closeEnough := v == expected || math.Abs(float64(v-expected)) < 1e-3 || (math.IsNaN(float64(v)) && math.IsNaN(float64(expected)))
				require(closeEnough, fmt.Sprintf("bank stage%d GPU%d[%d] expected%g got%g", i/4, launchGPU[i], j, expected, v))
				var b [4]byte
				binary.LittleEndian.PutUint32(b[:], math.Float32bits(v))
				sharedHash.Write(b[:])
				verifiedFloats++
				verifiedByGPU[launchGPU[i]]++
			}
		}
	}
	if *cascade {
		refs := [][]float32{cascadeReference(input), nil}
		refs[1] = cascadeReference(refs[0])
		results := make([][]float32, 4)
		for _, round := range [][]int{{0, 2}, {1, 3}} {
			runPairRound(sharedPlan, round, run)
			for _, i := range round {
				results[i] = make([]float32, *size)
				d.EnqueueMemCopyD2H(queues[launchGPU[i]-1], results[i], sharedPlan.Output[i])
				run()
			}
		}
		for i, values := range results {
			for j, v := range values {
				expected := refs[i%2][j]
				require(v == expected, fmt.Sprintf("cascade GPU%d[%d] expected%g got%g", launchGPU[i], j, expected, v))
				var b [4]byte
				binary.LittleEndian.PutUint32(b[:], math.Float32bits(v))
				sharedHash.Write(b[:])
				verifiedFloats++
				verifiedByGPU[launchGPU[i]]++
			}
		}
	}
	if *pairSubmit {
		// Keep original command/data identities and original hash order. Only
		// kernels on disjoint pairs overlap; every D2H/global flush runs idle.
		results := make([][]float32, len(parked))
		for _, round := range pairRounds(sharedPlan) {
			runPairRound(sharedPlan, round, run)
			for _, i := range round {
				results[i] = make([]float32, 1024)
				d.EnqueueMemCopyD2H(queues[launchGPU[i]-1], results[i], sharedPlan.Output[i])
				run()
			}
		}
		for i, values := range results {
			verifyShared(i, values)
		}
	}
	for i, cmds := range parked {
		if isMicro27 || *bankBranches > 0 || *pairSubmit || *cascade {
			break
		}
		q := queues[launchGPU[i]-1]
		for _, cmd := range cmds {
			q.Enqueue(cmd)
		}
		if *partitionedFIR || *transposeWidth != 0 || *convWidth != 0 {
			// Preserve the original benchmark's concurrent two-queue admission.
			if i+1 == len(parked) {
				run()
				for _, queue := range queues {
					require(queue.NumCommand() == 0, "Transpose kernel pending")
				}
			}
			continue
		}
		if !*stageSubmit {
			run()
			require(q.NumCommand() == 0, "kernel queue remains pending")
		}
		if *shared {
			values := make([]float32, 1024)
			d.EnqueueMemCopyD2H(q, values, sharedPlan.Output[i])
			if *stageSubmit {
				staged[i] = values
				if i+1 == len(parked) || sharedPlan.Phase[i+1] != sharedPlan.Phase[i] {
					run()
					require(q.NumCommand() == 0, "stage kernel/output queue remains pending")
					for j := stageStart; j <= i; j++ {
						verifyShared(j, staged[j])
						staged[j] = nil
					}
					stageStart = i + 1
				}
			} else {
				run()
				verifyShared(i, values)
			}
		} else if *streaming {
			gpu := launchGPU[i] - 1
			offset := launchOffset[i]
			d.EnqueueMemCopyD2H(q, streamResults[gpu][offset:offset+tileSize], outs[gpu])
			run()
			require(q.NumCommand() == 0, "stream output copy pending")
		}
	}
	workNS := float64(p.Engine.CurrentTime()) * 1e9
	require(len(m.Kernels) == len(parked), "real launch count differs from work")
	for _, k := range m.Kernels {
		require(k.EndNS > k.BeginNS, "kernel did not complete")
	}
	completedLocal, completedRemote := 0, 0
	for _, q := range m.Requests {
		if q.Completions == 1 && q.ReplayedAs == "" {
			m.PerGPU[q.GPU]["logical_"+q.Path+"_requests"]++
			m.PerGPU[q.GPU]["logical_"+q.Path+"_bytes"] += q.Bytes
			if q.Write {
				m.PerGPU[q.GPU]["logical_write_requests"]++
			}
		}
		if q.Path != "instruction" && q.Completions == 1 {
			if q.OwnerAtCompletion == uint64(q.GPU) {
				completedLocal++
			} else {
				completedRemote++
			}
		}
	}
	completed := len(m.Requests)
	var unfinished []string
	var replayed, terminal int
	for id, q := range m.Requests {
		if q.ReplayedAs != "" {
			replayed++
			require(q.Completions == 0 && m.Requests[q.ReplayedAs].Replaces == id, "invalid CU replay correlation")
		} else if q.Completions == 1 {
			terminal++
		} else {
			unfinished = append(unfinished, id)
		}
	}
	sort.Strings(unfinished)
	var hashes []string
	if *transposeWidth != 0 {
		result := make([]float32, *size)
		d.EnqueueMemCopyD2H(queues[len(queues)-1], result, outs[0])
		run()
		buf := make([]byte, *size*4)
		for row := 0; row < *transposeWidth; row++ {
			for col := 0; col < *transposeWidth; col++ {
				i := row**transposeWidth + col
				actual := math.Float32bits(result[i])
				expected := math.Float32bits(input[col**transposeWidth+row])
				require(actual == expected, fmt.Sprintf("Transpose[%d,%d] expected%d got%d", row, col, expected, actual))
				binary.LittleEndian.PutUint32(buf[i*4:], actual)
			}
		}
		hashes = append(hashes, fmt.Sprintf("%x", sha256.Sum256(buf)))
		for _, gpu := range gpuIDs {
			verifiedByGPU[gpu] = *size / *numGPUs
		}
		if !*unified {
			for _, entry := range initial {
				page, binding, ok := d.InspectBinding(pid, entry.Page.VAddr)
				require(ok && page == entry.Page && binding == entry.Binding, "stationary Transpose mapping/lifetime changed")
			}
		}
	}
	var convolutionInputFinal []pageMapping
	if *convWidth != 0 {
		result := make([]uint32, *convWidth**convWidth)
		d.EnqueueMemCopyD2H(queues[len(queues)-1], result, outs[0])
		run()
		expected := convolutionReference(input, *convWidth)
		buf := make([]byte, len(result)*4)
		for i, v := range result {
			require(v == expected[i], fmt.Sprintf("Convolution[%d] expected%d got%d", i, expected[i], v))
			binary.LittleEndian.PutUint32(buf[i*4:], v)
		}
		hashes = append(hashes, fmt.Sprintf("%x", sha256.Sum256(buf)))
		grid := len(input) / *numGPUs
		for i, gpu := range gpuIDs {
			end := (i + 1) * grid
			if end > len(result) {
				end = len(result)
			}
			verifiedByGPU[gpu] = end - i*grid
		}
		for _, entry := range initial {
			page, binding, ok := d.InspectBinding(pid, entry.Page.VAddr)
			if entry.Page.Unified {
				require(ok && page.Valid && page.Unified && !page.IsMigrating && binding.Allocation == entry.Binding.Allocation &&
					binding.Version >= entry.Binding.Version && page.PAddr/(4*1024*1024*1024) == page.DeviceID,
					"unified convolution input lost its native allocation or owner")
				convolutionInputFinal = append(convolutionInputFinal, pageMapping{page, binding})
				continue
			}
			require(ok && page == entry.Page && binding == entry.Binding, "stationary convolution mapping changed")
		}
	}
	if *partitionedFIR {
		result := make([]float32, *size)
		d.EnqueueMemCopyD2H(queues[len(queues)-1], result, outs[0])
		run()
		buf := make([]byte, *size*4)
		for i, v := range result {
			var expected float32
			for tap := 0; tap < 16; tap++ {
				if i >= tap {
					expected += float32(tap) * input[i-tap]
				}
			}
			require(v == expected, fmt.Sprintf("original FIR[%d] expected%g got%g", i, expected, v))
			binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(v))
		}
		hashes = append(hashes, fmt.Sprintf("%x", sha256.Sum256(buf)))
		for _, gpu := range gpuIDs {
			verifiedByGPU[gpu] = *size / *numGPUs
		}
	}
	for i, q := range queues {
		if isMicro27 || *bankBranches > 0 || *cascade || *partitionedFIR || *shared || *transposeWidth != 0 || *convWidth != 0 {
			continue
		}
		result := make([]float32, *size)
		if *streaming {
			result = streamResults[i]
		} else {
			d.EnqueueMemCopyD2H(q, result, outs[i])
			run()
		}
		require(q.NumCommand() == 0, "verification queue pending")
		for j, v := range result {
			var expected float32
			for tap := 0; tap < 16; tap++ {
				if j >= tap {
					expected += coeff[tap] * input[j-tap]
				}
			}
			require(v == expected, fmt.Sprintf("GPU%d output[%d] expected%g got%g", i+1, j, expected, v))
		}
		buf := make([]byte, len(result)*4)
		for j, v := range result {
			binary.LittleEndian.PutUint32(buf[j*4:], math.Float32bits(v))
		}
		hashes = append(hashes, fmt.Sprintf("%x", sha256.Sum256(buf)))
		verifiedByGPU[i+1] = len(result)
	}
	if isMicro27 {
		m27Hash := sha256.New()
		for idx, tgt := range m27Plan.VerifyOutputs {
			got := make([]float32, len(tgt.Expected))
			d.EnqueueMemCopyD2H(queues[tgt.GPU-1], got, tgt.Ptr)
			run()
			verifyMicro27Target(idx, got, tgt)
			for _, v := range got {
				var b [4]byte
				binary.LittleEndian.PutUint32(b[:], math.Float32bits(v))
				m27Hash.Write(b[:])
				verifiedFloats++
			}
			verifiedByGPU[tgt.GPU] += len(got)
		}
		for _, reg := range m27Plan.Regions {
			if verifiedByGPU[reg.Producer] == 0 {
				verifiedByGPU[reg.Producer] = int(reg.Bytes / 4)
			}
		}
		hashes = append(hashes, fmt.Sprintf("%x", m27Hash.Sum(nil)))
	}
	if *bankBranches > 0 {
		hashes = append(hashes, fmt.Sprintf("%x", sharedHash.Sum(nil)))
		require(verifiedFloats == len(parked)**size, "missing bank verification")
	}
	if *cascade {
		hashes = append(hashes, fmt.Sprintf("%x", sharedHash.Sum(nil)))
		require(verifiedFloats == 4**size, "missing cascade verification")
	}
	if *shared {
		hashes = append(hashes, fmt.Sprintf("%x", sharedHash.Sum(nil)))
		require(verifiedFloats == len(parked)*1024, "missing shared reference checks")
	}
	var pages []vm.Page
	if !isMicro27 {
		for va := uint64(in); va < uint64(in)+uint64(*size*4); va += 4096 {
			page, _, ok := d.InspectBinding(pid, va)
			require(ok && page.Valid, "missing input mapping")
			if !*unified && !*cascade {
				expected := uint64(1)
				if *streaming {
					expected = 1 + (va-uint64(in))/4096%2
				}
				if *partitionedFIR || *transposeWidth != 0 {
					expected = 1 + (va-uint64(in))/uint64(*size*4 / *numGPUs)
				}
				if *convWidth != 0 {
					expected = 1 + (va-uint64(in))/uint64(*size*4 / *numGPUs)
				}
				require(page.DeviceID == expected, "stationary input moved")
			}
			pages = append(pages, page)
		}
	}
	var summary lt.Summary
	if collector != nil {
		summary, e = collector.Finish()
		write(*out, "trace-summary.json", summary)
		must(e)
		if !summary.Complete {
			if *capture {
				tr.close()
			}
			require(false, fmt.Sprintf("incomplete P3 capture: %+v", summary))
		}
		require(summary.RecordedCounts["demand_access"] == uint64(completed), "CU/P3 demand count mismatch")
		// Native output and every CU attempt have already been checked. No more
		// GPU work is admitted below. Release read-only ancestry before building
		// the independent strict offline parser's identity ledger.
		require(len(unfinished) == 0, "cannot close recording with unfinished CU work")
		must(collector.Close())
		if *capture {
			tr.close()
			f, e := os.Open(filepath.Join(*out, "trace.jsonl.gz"))
			must(e)
			z, e := gzip.NewReader(f)
			must(e)
			must(lt.Read(z, nil))
			must(z.Close())
			must(f.Close())
		}
	}
	if pol != nil {
		pol.close()
	}
	if act != nil {
		act.close()
	}
	if !*unified {
		require(m.CopyPulls == 0 && m.CopyBytes == 0, "stationary experiment copied a page")
	}
	var operationUses []map[string]interface{}
	if executor != nil {
		f, err := os.Open(filepath.Join(*out, "actions.jsonl.gz"))
		must(err)
		z, err := gzip.NewReader(f)
		must(err)
		dec := json.NewDecoder(z)
		stages := map[string]map[string]float64{}
		for {
			// Audit contains live simulator Port interfaces. Decode only the
			// scalar causal receipt fields used by this descriptive report.
			var audit struct {
				Stage   string
				TimeS   float64
				Request *struct {
					ID, DecisionID, PredictionRequestID, Kind   string
					EventID, PID, VAddr, Requester, Destination uint64
					Expected                                    vm.MappingIdentity
				}
				Decision *ppc.Decision
				Response *struct{ Epoch *vm.MigrationSnapshot }
				Native   *struct{ Request *struct{ ID string } }
			}
			err = dec.Decode(&audit)
			if err == io.EOF {
				break
			}
			must(err)
			id := ""
			if audit.Request != nil {
				id = audit.Request.ID
			}
			if audit.Native != nil && audit.Native.Request != nil {
				id = audit.Native.Request.ID
			}
			if id != "" {
				if stages[id] == nil {
					stages[id] = map[string]float64{}
				}
				stages[id][audit.Stage] = audit.TimeS * 1e9
			}
			if audit.Stage != "confirmed" {
				continue
			}
			q := audit.Request
			physical, found := stages[q.ID]["native_completed"]
			require(found, "confirmation lacks physical completion")
			first := -1.0
			later := 0
			for _, request := range m.Requests {
				if request.GPU == int(q.Requester) && request.VA/4096 == q.VAddr/4096 && request.Path != "instruction" {
					if first < 0 || request.StartNS < first {
						first = request.StartNS
					}
					if request.StartNS >= physical {
						later++
					}
				}
			}
			// Local-data benefit follows the selected physical owner, not the
			// initiating CU. Preserve legacy requester fields for old reports.
			dataComplete := physical
			if audit.Response != nil && audit.Response.Epoch != nil {
				dataComplete = audit.Response.Epoch.Times["complete"] * 1e9
			}
			destFirst, destLater := -1.0, 0
			for _, r := range m.Requests {
				if r.ReplayedAs != "" || r.Completions != 1 || r.GPU != int(q.Destination) || r.VA/4096 != q.VAddr/4096 || r.Path == "instruction" {
					continue
				}
				root := r
				for root.Replaces != "" {
					root = m.Requests[root.Replaces]
				}
				if destFirst < 0 || root.StartNS < destFirst {
					destFirst = root.StartNS
				}
				if root.StartNS > dataComplete {
					destLater++
				}
			}
			operationUses = append(operationUses, map[string]interface{}{"native_request_id": q.ID, "decision_id": q.DecisionID, "prediction_request_id": q.PredictionRequestID, "event_id": q.EventID, "kind": q.Kind, "pid": q.PID, "requester": q.Requester, "destination": q.Destination, "data_complete_ns": dataComplete, "destination_first_data_demand_ns": destFirst, "destination_later_logical_data_demands": destLater, "destination_timely_before_first_demand": destFirst >= 0 && dataComplete < destFirst, "vpn": q.VAddr / 4096, "native_binding": q.Expected, "stages_ns": stages[q.ID], "native_complete_ns": physical, "confirmed_ns": audit.TimeS * 1e9, "first_data_demand_ns": first, "later_data_demands": later, "timely_before_first_demand": first >= 0 && physical < first, "speculative": audit.Decision.Request.Speculative})
		}
		must(z.Close())
		must(f.Close())
	}
	if *capture { // Compact logical-request ledger is retained when capture is enabled.
		requests := output(*out, "requests")
		enc := json.NewEncoder(requests.z)
		ids := make([]string, 0, len(m.Requests))
		for id := range m.Requests {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			must(enc.Encode(struct {
				ID string
				*request
			}{id, m.Requests[id]}))
		}
		requests.close()
	}
	m.Requests = nil
	lastKernel := m.Kernels[len(m.Kernels)-1]
	report := map[string]interface{}{"fir_bank_branches": *bankBranches, "fir_cascade": *cascade, "dma_ordering": *dmaOrdering, "dma_ordering_stats": d.DMAOrderingStats(), "transpose_distributed_unified": *distributedTranspose, "fir_partitioned": *partitionedFIR, "convolution_width": *convWidth, "transpose_width": *transposeWidth, "verified_transpose_values": func() int {
		if *transposeWidth != 0 {
			return *size
		}
		return 0
	}(), "completed_local_owner_data_demands": completedLocal, "completed_remote_owner_data_demands": completedRemote, "completion_locality_definition": "committed physical page owner at CU completion, including cache hits; not DRAM locality", "verified_shared_floats": verifiedFloats, "shared_coordination": *coordination, "shared_handoff": *shared, "correct": true, "complete": len(unfinished) == 0, "cu_requests": completed, "unfinished_cu_requests": unfinished, "mode": *mode, "workload_end_ns": workNS, "initialization_end_ns": initNS, "kernel_span_ns": lastKernel.EndNS - m.Kernels[0].BeginNS, "total_end_to_end_ns": float64(p.Engine.CurrentTime()) * 1e9, "wall_seconds": time.Since(start).Seconds(), "output_sha256": hashes, "metrics": m, "input_pages": pages, "trace": summary, "synthetic_triggers": synthetic, "handoffs": handoffs, "genuine_paper_far_faults_available": false, "hardware_counter_evidence_available": false}
	if counter != nil {
		report["modeled_counter"] = counter.Snapshot()
	}
	resident := map[uint64]uint64{}
	for _, x := range initial {
		resident[x.Page.DeviceID] += x.Page.PageSize
	}
	free := map[int]uint64{}
	for _, gpu := range gpuIDs {
		n, ok := d.AvailablePages(gpu)
		require(ok, "capacity unknown")
		free[gpu] = n
	}
	releasedFrames := 0
	if p.MigrationEpochs != nil {
		for _, s := range p.MigrationEpochs.History() {
			if s.SourceReleased {
				releasedFrames++
			}
		}
	}
	report["dram_capacity"] = map[string]interface{}{"per_gpu_bytes": uint64(4) * 1024 * 1024 * 1024, "initial_allocated_bytes_by_gpu": resident, "final_available_pages": free, "source_frames_reclaimed": releasedFrames > 0, "source_frames_reclaimed_count": releasedFrames, "capacity_changed": *quota != 0, "allocatable_quota_bytes": *quota, "physical_aperture_bytes": uint64(4) * 1024 * 1024 * 1024, "hbm_geometry_changed": false, "tlb_reach_changed": false}
	if len(convolutionInputFinal) > 0 {
		report["convolution_input_final"] = convolutionInputFinal
	}
	report["verified_convolution_values"] = *convWidth * *convWidth
	report["cu_replayed_attempts"] = replayed
	if *numGPUs == 4 {
		work := map[int]map[string]int{}
		for _, gpu := range gpuIDs {
			work[gpu] = map[string]int{"verified_output_values": verifiedByGPU[gpu]}
		}
		for _, k := range m.Kernels {
			work[k.GPU]["kernels"]++
		}
		for _, gpu := range gpuIDs {
			require(work[gpu]["kernels"] > 0 && work[gpu]["verified_output_values"] > 0, "configured GPU did no useful verified work")
		}
		var finalRegions []driver.MemoryInspection
		physical := map[uint64]bool{}
		for _, region := range sharedPlan.Regions {
			for va := uint64(region.Address); va < uint64(region.Address)+region.Bytes; va += 4096 {
				page, b, ok := d.InspectBinding(pid, va)
				require(ok && page.Valid && !page.IsMigrating && (region.allowsOwner(page.DeviceID) || *bankBranches > 0 && page.DeviceID >= 1 && page.DeviceID <= 4), "shared page escaped its producer/consumer pair")
				poolHeld := poolMgr != nil && p.DemandVisibility != nil && p.DemandVisibility.IsPoolHeld(pid, va)
				if !poolHeld {
					require(!physical[page.PAddr], "final shared allocations alias a physical frame")
					physical[page.PAddr] = true
				}
				var old vm.MappingIdentity
				for _, entry := range initial {
					if entry.Page.VAddr == va {
						old = entry.Binding
						break
					}
				}
				if p.MigrationEpochs != nil {
					expectedVersion := old.Version
					for _, s := range p.MigrationEpochs.History() {
						if s.Stage == "complete" && s.Token.PID == pid && s.Token.ContainsVAddr(va) && (s.Token.IsBatch() || s.Token.Allocation == old.Allocation) {
							expectedVersion++
						}
					}
					if poolMgr != nil {
						poolMgr.mu.Lock()
						expectedVersion += poolMgr.promoteCount[ppc.PageKey{PID: uint64(pid), VPN: va / 4096}]
						poolMgr.mu.Unlock()
					}
					require(old.Allocation == b.Allocation && b.Version == expectedVersion, "shared allocation birth/native migration versions disagree")
				} else {
					require(old.Allocation == b.Allocation && (b.Version == old.Version || b.Version == old.Version+1), "shared allocation birth/mapping changed unexpectedly")
				}
				finalRegions = append(finalRegions, d.InspectMemory(c, driver.Ptr(va)))
			}
		}
		report["per_gpu_work"] = work
		report["shared_region_final"] = finalRegions
	}
	report["initial_native_available_pages"] = initialFree
	report["operation_uses"] = operationUses
	report["full_trace_saved"] = *capture
	report["cu_completed_logical_requests"] = terminal
	if stream != nil {
		report["stream"] = stream.Summary()
		report["estimator"] = conn.Estimator.Snapshot()
		report["ppc"] = conn.PPC.SnapshotStats()
		var states []mmp.CUState
		for gpu := 1; gpu <= *numGPUs; gpu++ {
			for cu := 0; cu < 64; cu++ {
				if state, ok := conn.MMP.Snapshot(mmp.Source{GPU: gpu, CU: cu, PID: uint64(pid)}); ok {
					states = append(states, state)
				}
			}
		}
		report["mmat_state"] = states
		keys := map[ppc.PageKey]bool{}
		for _, v := range initial {
			keys[ppc.PageKey{PID: uint64(pid), VPN: v.Page.VAddr / 4096}] = true
		}
		for _, h := range handoffs {
			if h.Batch != nil {
				for _, d := range h.Batch.Entries {
					keys[d.Request.Page] = true
				}
			}
		}
		var ordered []ppc.PageKey
		for k := range keys {
			ordered = append(ordered, k)
		}
		sort.Slice(ordered, func(i, j int) bool {
			return ordered[i].PID < ordered[j].PID || ordered[i].PID == ordered[j].PID && ordered[i].VPN < ordered[j].VPN
		})
		var pageStates []ppc.PageState
		for _, k := range ordered {
			if state, ok := conn.PPC.Snapshot(k); ok {
				pageStates = append(pageStates, state)
			}
		}
		report["ppc_page_state"] = pageStates
	}
	if executor != nil {
		report["executor"] = executor.Stats()
	}
	if p.DemandVisibility != nil {
		report["visibility"] = p.DemandVisibility.Snapshot()
		report["proactive_services"] = p.DemandVisibility.ProactiveServices
	}
	if p.MigrationEpochs != nil {
		report["migration_history"] = p.MigrationEpochs.History()
	}
	if controlAudit != nil {
		report["causal_audit"] = controlAudit.finish()
	}
	if services != nil {
		for _, s := range services {
			s.update(float64(p.Engine.CurrentTime()) * 1e9)
			require(len(s.Pending) == 0, "unfinished profiled physical requests")
		}
		write(*out, "memory-profile.json", services)
	}
	var pmcCompressedChunks, pmcUncompressedChunks, pmcCompressedBytes, pmcUncompressedBytes, pmcWireTrafficBytes uint64
	var pmcWireFlits, pmcGatedBypass, pmcFlitBypass, pmcPTEHintBypass, pmcFPShuffleChunks, pmcRemoteStalls uint64
	var pmcLocalUnpacks, pmcLocalCompactions, pmcLocalUnpackHBMBytes uint64
	var pmcMultiPageMig, pmcPagesMig, pmcPeakWireBytes, pmcWireThrottles uint64
	var pmcLocalErrors, pmcLocalCRCErrors, pmcLocalPreempts, pmcLocalRejected uint64
	var pmcCodecQueueWaitNS, pmcCodecServiceNS, pmcTotalTransferNS, pmcLocalUnpackNS float64
	observedBWByGPU := map[int]float64{}
	for gi, g := range p.GPUs {
		if g.PMC != nil {
			pmcCompressedChunks += g.PMC.TotalCompressedChunks
			pmcUncompressedChunks += g.PMC.TotalUncompressedChunks
			pmcCompressedBytes += g.PMC.TotalCompressedBytes
			pmcUncompressedBytes += g.PMC.TotalUncompressedBytes
			pmcWireTrafficBytes += g.PMC.TotalWireTrafficBytes
			pmcWireFlits += g.PMC.TotalWireFlitsSent
			pmcGatedBypass += g.PMC.TotalGatedBypassBlocks
			pmcFlitBypass += g.PMC.TotalFlitBypassBlocks
			pmcPTEHintBypass += g.PMC.TotalPTEHintBypassBlocks
			pmcFPShuffleChunks += g.PMC.TotalFPShuffleChunks
			pmcRemoteStalls += g.PMC.TotalRemotePortStalls
			pmcLocalUnpacks += g.PMC.TotalLocalUnpacks
			pmcLocalCompactions += g.PMC.TotalLocalCompactions
			pmcLocalUnpackHBMBytes += g.PMC.TotalLocalUnpackHBMBytes
			pmcMultiPageMig += g.PMC.TotalMultiPageMigrations
			pmcPagesMig += g.PMC.TotalPagesMigrated
			if g.PMC.PeakInFlightWireBytes > pmcPeakWireBytes {
				pmcPeakWireBytes = g.PMC.PeakInFlightWireBytes
			}
			pmcWireThrottles += g.PMC.TotalWireBudgetThrottles
			pmcLocalErrors += g.PMC.TotalLocalUnpackErrors
			pmcLocalCRCErrors += g.PMC.TotalLocalUnpackCRCErrors
			pmcLocalPreempts += g.PMC.TotalLocalUnpackPreemptions
			pmcLocalRejected += g.PMC.TotalLocalUnpackRejected
			pmcCodecQueueWaitNS += float64(g.PMC.TotalCodecQueueWaitTime) * 1e9
			pmcCodecServiceNS += float64(g.PMC.TotalCodecServiceTime) * 1e9
			pmcTotalTransferNS += float64(g.PMC.TotalDataTransferTime) * 1e9
			pmcLocalUnpackNS += float64(g.PMC.TotalLocalUnpackTime) * 1e9
			observedBWByGPU[gi+1] = g.PMC.ObservedEffectiveBWGBps()
		}
	}
	report["pmc_compressed_chunks"] = pmcCompressedChunks
	report["pmc_uncompressed_chunks"] = pmcUncompressedChunks
	report["pmc_compressed_bytes"] = pmcCompressedBytes
	report["pmc_uncompressed_bytes"] = pmcUncompressedBytes
	report["pmc_wire_traffic_bytes"] = pmcWireTrafficBytes
	report["pmc_wire_flits_sent"] = pmcWireFlits
	report["pmc_gated_bypass_blocks"] = pmcGatedBypass
	report["pmc_flit_bypass_blocks"] = pmcFlitBypass
	report["pmc_pte_hint_bypass_blocks"] = pmcPTEHintBypass
	report["pmc_fpshuffle_chunks"] = pmcFPShuffleChunks
	report["pmc_remote_port_stalls"] = pmcRemoteStalls
	report["pmc_codec_queue_wait_ns"] = pmcCodecQueueWaitNS
	report["pmc_codec_service_ns"] = pmcCodecServiceNS
	report["pmc_total_data_transfer_ns"] = pmcTotalTransferNS
	report["pmc_local_unpacks"] = pmcLocalUnpacks
	report["pmc_local_compactions"] = pmcLocalCompactions
	report["pmc_local_unpack_hbm_bytes"] = pmcLocalUnpackHBMBytes
	report["pmc_local_unpack_ns"] = pmcLocalUnpackNS
	report["pmc_total_multi_page_migrations"] = pmcMultiPageMig
	report["pmc_total_pages_migrated"] = pmcPagesMig
	report["pmc_peak_inflight_wire_bytes"] = pmcPeakWireBytes
	report["pmc_wire_budget_throttles"] = pmcWireThrottles
	report["pmc_local_unpack_errors"] = pmcLocalErrors
	report["pmc_local_unpack_crc_errors"] = pmcLocalCRCErrors
	report["pmc_local_unpack_preemptions"] = pmcLocalPreempts
	report["pmc_local_unpack_rejected"] = pmcLocalRejected
	report["observed_link_bw_gbps"] = observedBWByGPU
	report["consumer_phase_ns"] = workNS - consumerStartNS
	report["pte_hint_feedback"] = *pteHintFeedback
	report["pte_congestion_gate"] = *pteCongestionGate
	report["compressed_hbm_pool"] = *compressedHBMPool
	report["batch_enabled"] = *batchEnabled
	report["batch_uncompressed_only"] = *batchUncompressedOnly
	report["batch_max_pages"] = *batchMaxPages
	report["batch_wire_budget"] = *batchWireBudget
	report["concurrent_epochs"] = effConc
	report["link_bw_gate"] = *linkBWGate
	report["eviction_enabled"] = *evictionEnabled
	report["backing_slots_functional_only"] = false
	report["backing_slots_pages"] = uint64(0)
	report["staging_frames_unread"] = false
	report["llm_kv"] = *llmKV
	report["phased_llm_kv"] = *phasedLLMKV
	report["csr_spmv"] = *csrSpMV
	report["stencil_2d"] = *stencil2D
	if conn != nil && conn.Estimator != nil {
		report["estimator_compressibility"] = conn.Estimator.CompressibilitySnapshot()
	}
	if conn != nil && conn.PPC != nil {
		ps := conn.PPC.SnapshotStats()
		report["ppc_hint_unlocked_migrations"] = ps.HintUnlockedMigrations
		report["ppc_incompressible_rdma_bypass"] = ps.IncompressibleRDMABypass
		report["ppc_pte_cost_gate_bypassed"] = ps.PTECostGateBypassed
		report["ppc_grit_reactive_migrations"] = ps.GRITReactiveMigrations
		report["ppc_grit_duplicate_decisions"] = ps.GRITDuplicateDecisions
		report["ppc_grit_remote_map_thrash"] = ps.GRITRemoteMapThrash
		report["ppc_pool_victims_compacted"] = ps.PoolVictimsCompacted
		report["ppc_pool_elastic_uncomp_fallbacks"] = ps.PoolElasticUncompFallbacks
		report["ppc_pool_promotions_demand"] = ps.PoolPromotionsDemand
		report["ppc_pool_promotions_speculative"] = ps.PoolPromotionsSpeculative
		report["ppc_pool_speculative_capped"] = ps.PoolSpeculativeCapped
		report["ppc_pool_demotions"] = ps.PoolDemotions
		report["ppc_t2_evictions"] = ps.T2Evictions
		report["ppc_grit_evictions"] = ps.GRITEvictions
		var poolCompressedPages, poolUncompPages, poolPeakDataBytes, poolPeakMetaBytes, poolPeakStagingBytes, poolPeakTotalBytes, poolBudgetBytes uint64
		var poolPeakActiveFrames, poolPeakPoolFrames, poolPeakCombinedFrames uint64
		for _, gpu := range gpuIDs {
			isConsumerGPU := (gpu == 2 && *numGPUs == 2) || (gpu >= 3 && *numGPUs == 4)
			if snap, ok := conn.PPC.PoolSnapshot(gpu); ok && isConsumerGPU {
				if *destFreePageCap > 0 {
					require(snap.PeakTotalExtents <= *destFreePageCap*8, fmt.Sprintf("Equal-Total-VRAM violation on GPU%d: peak=%d > budget=%d extents", gpu, snap.PeakTotalExtents, *destFreePageCap*8))
					require(snap.PeakCombinedFrames <= *destFreePageCap, fmt.Sprintf("F=U+P violation on GPU%d: peak_combined=%d > budget=%d frames", gpu, snap.PeakCombinedFrames, *destFreePageCap))
				}
				poolCompressedPages += snap.CompressedPages
				poolUncompPages += snap.UncompressedPages
				poolPeakDataBytes += snap.PeakDataExtents * snap.ExtentBytes
				poolPeakMetaBytes += snap.PeakMetaExtents * snap.ExtentBytes
				poolPeakStagingBytes += snap.PeakStagingExtents * snap.ExtentBytes
				poolPeakTotalBytes += snap.PeakTotalBytes
				poolBudgetBytes += snap.BudgetBytes
				if snap.PeakActiveFrames > poolPeakActiveFrames {
					poolPeakActiveFrames = snap.PeakActiveFrames
				}
				if snap.PeakPoolFrames > poolPeakPoolFrames {
					poolPeakPoolFrames = snap.PeakPoolFrames
				}
				if snap.PeakCombinedFrames > poolPeakCombinedFrames {
					poolPeakCombinedFrames = snap.PeakCombinedFrames
				}
			}
		}
		report["ppc_pool_compressed_pages"] = poolCompressedPages
		report["ppc_pool_uncompressed_pages"] = poolUncompPages
		report["ppc_pool_peak_data_bytes"] = poolPeakDataBytes
		report["ppc_pool_peak_meta_bytes"] = poolPeakMetaBytes
		report["ppc_pool_peak_staging_bytes"] = poolPeakStagingBytes
		report["ppc_pool_peak_total_bytes"] = poolPeakTotalBytes
		report["ppc_pool_budget_bytes"] = poolBudgetBytes
		report["ppc_pool_peak_active_frames"] = poolPeakActiveFrames
		report["ppc_pool_peak_pool_frames"] = poolPeakPoolFrames
		report["ppc_pool_peak_combined_frames"] = poolPeakCombinedFrames
	}
	report["codec_latency_ns"] = *codecLatencyNS
	report["codec_throughput_gbps"] = *codecThroughputGBps
	report["charge_fallback_latency"] = *chargeFallback
	report["transfer_block_bytes"] = *transferBlockBytes
	report["flit_aware_gate"] = *flitAwareGate
	report["admission_policy"] = *admissionPolicy
	report["congestion_min_pages"] = *congestionMinPages
	report["consumer_passes"] = *consumerPasses
	report["cross_rc"] = *crossRC
	write(*out, "run.json", report)
	require(len(unfinished) == 0, "missing CU completion; inspect unfinished IDs and epoch in run.json")
	must(os.Remove(filepath.Join(*out, "INCOMPLETE")))
	fmt.Printf("Passed real GPU kernels mode=%s work_ns=%.0f kernel_span_ns=%.0f synthetic_triggers=%d pmc_compressed_chunks=%d pmc_remote_port_stalls=%d\n", *mode, workNS, lastKernel.EndNS-m.Kernels[0].BeginNS, synthetic, pmcCompressedChunks, pmcRemoteStalls)
}

// localPoolManager manages authentic mem.Storage compact/unpack operations inside
// each consumer GPU's strict F-frame physical HBM budget (ZERO extra backing slots,
// ZERO unread staging frames). Every compressed 512 B sub-extent lives inside real
// 4 KiB slab frames allocated from driver's LocalPoolAllocator free list.
type poolExtentSlot struct {
	framePA uint64
	slot    int // 0..7 (512 B each)
}

func (s poolExtentSlot) paddr() uint64 { return s.framePA + uint64(s.slot*512) }

type localPoolEntry struct {
	page      ppc.PageKey
	gpu       int
	extents   []poolExtentSlot
	compBytes int
	isRaw     bool
	checksum  uint32
	prio      pmc.LocalUnpackPriority
	kind      ppc.PromoteKind
	state     string // "demoting", "pool_resident", "promoting"
}

type deferredPoolPromote struct {
	gpu      uint64
	pid      vm.PID
	va       uint64
	extent   uint64
	dstPAddr uint64
	done     func(err error)
}

type localPoolManager struct {
	mu               sync.Mutex
	p                *runner.Platform
	ctx              *driver.Context
	conn             *pipeline.Connection
	pid              vm.PID
	codec            string
	pageBytes        map[ppc.PageKey]int
	entries          map[ppc.PageKey]*localPoolEntry
	wantPromote      map[ppc.PageKey]ppc.PromoteKind // deduped pending promote requests per page
	deferredPromotes []deferredPoolPromote
	freeExt          map[int][]poolExtentSlot
	slabUsed         map[int]map[uint64]int // framePA -> occupied slot count (0..8)
	slabPtrs         map[int]map[uint64]driver.Ptr
	slabCount        map[int]int
	wakeFns          map[int][]func()
	demotingGPU      map[int]int // active in-flight demotions per GPU
	promotingGPU     map[int]int // active in-flight promotions per GPU (each reserves 1 free frame in F)
	incompTried      map[ppc.PageKey]bool
	noSpaceGPU       map[int]bool // set when slab cannot grow inside F until a promote frees extents
	promoteSeq       uint64
	lastPromotedAt   map[ppc.PageKey]uint64
	promoteCount     map[ppc.PageKey]uint64
	maxSlabs         int
	executor         *active.Executor
}

func newLocalPoolManager(p *runner.Platform, ctx *driver.Context, conn *pipeline.Connection, pid vm.PID, codec string, pageBytes map[ppc.PageKey]int) *localPoolManager {
	return &localPoolManager{
		p:              p,
		ctx:            ctx,
		conn:           conn,
		pid:            pid,
		codec:          codec,
		pageBytes:      pageBytes,
		entries:        map[ppc.PageKey]*localPoolEntry{},
		wantPromote:    map[ppc.PageKey]ppc.PromoteKind{},
		freeExt:        map[int][]poolExtentSlot{},
		slabUsed:       map[int]map[uint64]int{},
		slabPtrs:       map[int]map[uint64]driver.Ptr{},
		slabCount:      map[int]int{},
		wakeFns:        map[int][]func(){},
		demotingGPU:    map[int]int{},
		promotingGPU:   map[int]int{},
		incompTried:    map[ppc.PageKey]bool{},
		noSpaceGPU:     map[int]bool{},
		lastPromotedAt: map[ppc.PageKey]uint64{},
		promoteCount:   map[ppc.PageKey]uint64{},
	}
}

func (m *localPoolManager) notifyWake(gpu int) {
	m.mu.Lock()
	fns := m.wakeFns[gpu]
	m.wakeFns[gpu] = nil
	var pendingProms []struct {
		page ppc.PageKey
		kind ppc.PromoteKind
	}
	for pk, kind := range m.wantPromote {
		if ent := m.entries[pk]; ent != nil && ent.gpu == gpu && ent.state == "pool_resident" {
			pendingProms = append(pendingProms, struct {
				page ppc.PageKey
				kind ppc.PromoteKind
			}{pk, kind})
		}
	}
	var deferred []deferredPoolPromote
	if len(m.deferredPromotes) > 0 {
		remaining := m.deferredPromotes[:0]
		for _, dp := range m.deferredPromotes {
			if int(dp.gpu) == gpu {
				deferred = append(deferred, dp)
			} else {
				remaining = append(remaining, dp)
			}
		}
		m.deferredPromotes = remaining
	}
	m.mu.Unlock()
	sort.Slice(deferred, func(i, j int) bool {
		return deferred[i].va < deferred[j].va
	})
	for _, dp := range deferred {
		m.OnLocalPoolPromoteReady(dp.gpu, dp.pid, dp.va, dp.extent, dp.dstPAddr, dp.done)
	}
	// Prioritize Demand promotes before Speculative promotes, deterministic by VPN.
	sort.Slice(pendingProms, func(i, j int) bool {
		if pendingProms[i].kind != pendingProms[j].kind {
			return pendingProms[i].kind == ppc.PromoteDemand
		}
		return pendingProms[i].page.VPN < pendingProms[j].page.VPN
	})
	for _, pp := range pendingProms {
		m.requestPromote(gpu, pp.page, pp.kind)
	}
	for _, fn := range fns {
		if fn != nil {
			fn()
		}
	}
}

func (m *localPoolManager) unreservedIncomingFrames(gpu int) uint64 {
	if m.p.MigrationEpochs == nil {
		return 0
	}
	var sum uint64
	for _, s := range m.p.MigrationEpochs.ActiveEpochs() {
		if s.Token.DestinationGPU == uint64(gpu) && (s.Stage == "admitted" || s.Pending == nil) {
			sum += uint64(s.Token.PageCount())
		}
	}
	return sum
}

// ensureDestFrame ensures dest GPU has >= needed free 4 KiB frame(s) inside its
// strict F-frame physical HBM budget by asynchronously compacting a cold unpinned
// compressible victim U -> P through PMC.SubmitLocalJob(IsCompact: true) before
// issuing a migration into MMU. Returns false if a demotion is in progress.
func (m *localPoolManager) ensureDestFrame(gpu int, incoming ppc.PageKey, demoteVictim *ppc.PageKey, needed uint64, wake func()) bool {
	avail, ok := m.p.Driver.AvailablePages(gpu)
	m.mu.Lock()
	reservedForPromote := uint64(m.promotingGPU[gpu])
	inFlightDemotes := m.demotingGPU[gpu]
	noSpace := m.noSpaceGPU[gpu] && len(m.freeExt[gpu]) == 0
	isPromote := m.entries[incoming] != nil && m.entries[incoming].state == "pool_resident"
	exec := m.executor
	m.mu.Unlock()
	if ok && avail >= needed+reservedForPromote {
		return true
	}
	if reservedForPromote > 0 && ok && avail < needed+reservedForPromote {
		// Wait for in-flight promotion(s) to finish before consuming their reserved frame(s).
		if wake != nil {
			m.mu.Lock()
			m.wakeFns[gpu] = append(m.wakeFns[gpu], wake)
			m.mu.Unlock()
		}
		if inFlightDemotes > 0 {
			return false
		}
	}
	if noSpace && !isPromote && ok && avail <= 1 {
		// No pool slab space remains and final swap frame is reserved for promotions;
		// return true so executor.go fails this remote migration cleanly to RDMA
		// instead of stranding waitingForFrame forever.
		return true
	}
	if noSpace && !isPromote {
		return true
	}
	if noSpace && isPromote && ok && avail == 0 && inFlightDemotes == 0 && exec != nil {
		// All pool slab extents are full and no active frame is free: evict one cold
		// unpinned active U page (including incompressible pages) back to HomeOwner
		// via a real timed migration so this pool_resident promote can complete and
		// release its compressed extents (zero phantom DRAM).
		if m.evictColdActiveForPromote(gpu, incoming, exec) {
			return false
		}
	}
	if inFlightDemotes > 0 {
		if wake != nil {
			m.mu.Lock()
			m.wakeFns[gpu] = append(m.wakeFns[gpu], wake)
			m.mu.Unlock()
		}
		return false
	}
	var vic ppc.PageKey
	found := false
	if demoteVictim != nil && *demoteVictim != incoming {
		if cb := m.pageBytes[*demoteVictim]; cb > 0 && cb < 4096 {
			m.mu.Lock()
			_, busy := m.entries[*demoteVictim]
			skip := m.incompTried[*demoteVictim]
			m.mu.Unlock()
			if !busy && !skip {
				vic = *demoteVictim
				found = true
			}
		}
	}
	if !found {
		type cand struct {
			k        ppc.PageKey
			recent   bool
			demand   uint64
			promAt   uint64
			cb       int
		}
		var cands []cand
		var fitCands []cand
		var fallback []cand
		m.mu.Lock()
		freeExt := uint64(len(m.freeExt[gpu]))
		canGrowSlab := (m.maxSlabs == 0 || m.slabCount[gpu] < m.maxSlabs) && ok && avail > uint64(m.promotingGPU[gpu])+m.unreservedIncomingFrames(gpu)
		for pk, cb := range m.pageBytes {
			if pk == incoming || cb <= 0 || cb >= 4096 || m.incompTried[pk] {
				continue
			}
			if _, busy := m.entries[pk]; busy {
				continue
			}
			pg, _, ok := m.p.Driver.InspectBinding(vm.PID(pk.PID), pk.VPN*4096)
			if !ok || !pg.Valid || pg.IsMigrating || pg.IsPinned || pg.DeviceID != uint64(gpu) {
				continue
			}
			if m.p.DemandVisibility != nil && (m.p.DemandVisibility.IsPoolHeld(vm.PID(pk.PID), pk.VPN*4096) || m.p.DemandVisibility.HasPendingWaiter(vm.PID(pk.PID), pk.VPN*4096)) {
				continue
			}
			st, sok := m.conn.PPC.Snapshot(pk)
			if !sok {
				continue
			}
			var dem uint64
			if st.Demands[gpu].Value != nil {
				dem = *st.Demands[gpu].Value
			}
			extNeed := pmc.CompressedExtentCount(cb, 512, 2, 8)
			fits := freeExt >= extNeed
			c := cand{k: pk, recent: st.RecentUse, demand: dem, promAt: m.lastPromotedAt[pk], cb: cb}
			if st.Pending != nil {
				if avail == 0 && st.Pending.Action != ppc.Migrate && fits {
					fallback = append(fallback, c)
				}
				continue
			}
			if fits {
				fitCands = append(fitCands, c)
			}
			if canGrowSlab || fits {
				cands = append(cands, c)
			}
		}
		m.mu.Unlock()
		if len(fitCands) > 0 && !canGrowSlab {
			cands = fitCands
		}
		if len(cands) == 0 && len(fallback) > 0 {
			cands = fallback
		}
		if len(cands) > 0 {
			sort.Slice(cands, func(i, j int) bool {
				// Avoid ping-ponging a page that was just promoted back from P -> U.
				if (cands[i].promAt == 0) != (cands[j].promAt == 0) {
					return cands[i].promAt == 0
				}
				if cands[i].promAt != cands[j].promAt {
					return cands[i].promAt < cands[j].promAt
				}
				if cands[i].recent != cands[j].recent {
					return !cands[i].recent
				}
				if cands[i].demand != cands[j].demand {
					return cands[i].demand < cands[j].demand
				}
				return cands[i].k.VPN < cands[j].k.VPN
			})
			vic = cands[0].k
			found = true
		}
	}
	if !found {
		if isPromote && ok && avail == 0 && inFlightDemotes == 0 && exec != nil {
			if m.evictColdActiveForPromote(gpu, incoming, exec) {
				return false
			}
		}
		return true
	}
	if wake != nil {
		m.mu.Lock()
		m.wakeFns[gpu] = append(m.wakeFns[gpu], wake)
		m.mu.Unlock()
	}
	m.requestDemote(gpu, vic, m.pageBytes[vic])
	return false
}

func (m *localPoolManager) evictColdActiveForPromote(gpu int, incoming ppc.PageKey, exec *active.Executor) bool {
	type evCand struct {
		k      ppc.PageKey
		home   uint64
		incomp bool
		recent bool
		demand uint64
		promAt uint64
	}
	var cands []evCand
	m.mu.Lock()
	for pk, cb := range m.pageBytes {
		if pk == incoming {
			continue
		}
		if _, busy := m.entries[pk]; busy {
			continue
		}
		pg, _, ok := m.p.Driver.InspectBinding(vm.PID(pk.PID), pk.VPN*4096)
		if !ok || !pg.Valid || !pg.Unified || pg.IsMigrating || pg.IsPinned || pg.DeviceID != uint64(gpu) {
			continue
		}
		if m.p.DemandVisibility != nil && (m.p.DemandVisibility.IsPoolHeld(vm.PID(pk.PID), pk.VPN*4096) || m.p.DemandVisibility.HasPendingWaiter(vm.PID(pk.PID), pk.VPN*4096)) {
			continue
		}
		st, sok := m.conn.PPC.Snapshot(pk)
		if !sok || st.Pending != nil || st.HomeOwner == nil || uint64(*st.HomeOwner) == uint64(gpu) {
			continue
		}
		var dem uint64
		if st.Demands[gpu].Value != nil {
			dem = *st.Demands[gpu].Value
		}
		incomp := cb <= 0 || cb >= 4096 || m.incompTried[pk]
		cands = append(cands, evCand{k: pk, home: uint64(*st.HomeOwner), incomp: incomp, recent: st.RecentUse, demand: dem, promAt: m.lastPromotedAt[pk]})
	}
	m.mu.Unlock()
	if len(cands) == 0 {
		return false
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].incomp != cands[j].incomp {
			return cands[i].incomp
		}
		if (cands[i].promAt == 0) != (cands[j].promAt == 0) {
			return cands[i].promAt == 0
		}
		if cands[i].promAt != cands[j].promAt {
			return cands[i].promAt < cands[j].promAt
		}
		if cands[i].recent != cands[j].recent {
			return !cands[i].recent
		}
		if cands[i].demand != cands[j].demand {
			return cands[i].demand < cands[j].demand
		}
		return cands[i].k.VPN < cands[j].k.VPN
	})
	return exec.RequestPoolEvict(uint64(gpu), cands[0].k, cands[0].home, func() {
		m.notifyWake(gpu)
	})
}

func (m *localPoolManager) requestDemote(gpu int, page ppc.PageKey, compBytes int) {
	m.mu.Lock()
	if ent := m.entries[page]; ent != nil && ent.state != "" {
		m.mu.Unlock()
		return
	}
	ext := pmc.CompressedExtentCount(compBytes, 512, 2, 8)
	m.entries[page] = &localPoolEntry{page: page, gpu: gpu, compBytes: compBytes, state: "demoting"}
	m.demotingGPU[gpu]++
	m.mu.Unlock()

	now := m.p.Engine.CurrentTime()
	if err := m.p.Driver.StartLocalPoolDemote(now, uint64(gpu), m.pid, page.VPN*4096, ext); err != nil {
		m.mu.Lock()
		delete(m.entries, page)
		if m.demotingGPU[gpu] > 0 {
			m.demotingGPU[gpu]--
		}
		m.mu.Unlock()
		m.notifyWake(gpu)
		return
	}
	m.p.Driver.TickLater(now)
}

func (m *localPoolManager) requestPromote(gpu int, page ppc.PageKey, kind ppc.PromoteKind) {
	m.mu.Lock()
	ent := m.entries[page]
	if ent == nil {
		delete(m.wantPromote, page)
		m.mu.Unlock()
		return
	}
	// Always remember the highest-priority promote intent (Demand > Speculative)
	// so races against "demoting" or preemption never drop a DV waiter.
	if prev, ok := m.wantPromote[page]; !ok || kind == ppc.PromoteDemand {
		m.wantPromote[page] = kind
	} else {
		kind = prev
	}
	if ent.state != "pool_resident" {
		m.mu.Unlock()
		return
	}
	ent.state = "promoting"
	ent.kind = kind
	ent.prio = pmc.LocalUnpackPriorityDemand
	if kind == ppc.PromoteSpeculative {
		ent.prio = pmc.LocalUnpackPrioritySpeculative
	}
	extCount := uint64(len(ent.extents))
	inFlightPromotes := uint64(m.promotingGPU[gpu])
	m.mu.Unlock()

	// Reserve 1 real free active frame inside F per in-flight promote (plus any
	// admitted-but-not-yet-reserved remote migration frames) so AllocateLocalPoolFrame
	// can never OOM on concurrent promotes or fragment batches.
	avail, ok := m.p.Driver.AvailablePages(gpu)
	incoming := m.unreservedIncomingFrames(gpu)
	if !ok || avail <= inFlightPromotes+incoming {
		m.mu.Lock()
		ent.state = "pool_resident"
		m.mu.Unlock()
		m.ensureDestFrame(gpu, page, nil, inFlightPromotes+incoming+1, nil)
		return
	}
	m.mu.Lock()
	m.promotingGPU[gpu]++
	m.mu.Unlock()

	now := m.p.Engine.CurrentTime()
	pg, _, found := m.p.Driver.InspectBinding(m.pid, page.VPN*4096)
	if !found || pg.PAddr == 0 {
		m.mu.Lock()
		ent.state = "pool_resident"
		if m.promotingGPU[gpu] > 0 {
			m.promotingGPU[gpu]--
		}
		m.mu.Unlock()
		m.notifyWake(gpu)
		return
	}
	if err := m.p.Driver.StartLocalPoolPromote(now, uint64(gpu), m.pid, page.VPN*4096, extCount, pg.PAddr); err != nil {
		m.mu.Lock()
		ent.state = "pool_resident"
		if m.promotingGPU[gpu] > 0 {
			m.promotingGPU[gpu]--
		}
		m.mu.Unlock()
		m.notifyWake(gpu)
		return
	}
	m.p.Driver.TickLater(now)
}

func (m *localPoolManager) allocExtents(gpu int, count uint64) ([]poolExtentSlot, bool) {
	var out []poolExtentSlot
	for uint64(len(out)) < count {
		if len(m.freeExt[gpu]) == 0 {
			pa, err := m.allocSlabFrame(gpu)
			if err != nil {
				m.freeExtentsLocked(gpu, out)
				return nil, false
			}
			if m.slabUsed[gpu] == nil {
				m.slabUsed[gpu] = map[uint64]int{}
			}
			m.slabUsed[gpu][pa] = 0
			for s := 0; s < 8; s++ {
				m.freeExt[gpu] = append(m.freeExt[gpu], poolExtentSlot{framePA: pa, slot: s})
			}
		}
		last := len(m.freeExt[gpu]) - 1
		slot := m.freeExt[gpu][last]
		m.freeExt[gpu] = m.freeExt[gpu][:last]
		m.slabUsed[gpu][slot.framePA]++
		out = append(out, slot)
	}
	return out, true
}

func (m *localPoolManager) allocSlabFrame(gpu int) (uint64, error) {
	// Strictly inside the GPU's F-frame budget: allocate real 4 KiB HBM slab frame
	// from d.AllocateMemory ONLY if an unreserved free frame exists in F (never
	// steal a frame reserved for an in-flight local pool promotion!).
	if m.maxSlabs > 0 && m.slabCount[gpu] >= m.maxSlabs {
		return 0, fmt.Errorf("pool slab cap reached on GPU %d (slabs=%d max=%d)", gpu, m.slabCount[gpu], m.maxSlabs)
	}
	avail, ok := m.p.Driver.AvailablePages(gpu)
	if !ok || avail <= uint64(m.promotingGPU[gpu])+m.unreservedIncomingFrames(gpu) {
		return 0, fmt.Errorf("no unreserved free frame in F for pool slab on GPU %d (avail=%d promoting=%d)", gpu, avail, m.promotingGPU[gpu])
	}
	pa, err := m.p.Driver.AllocateLocalPoolFrame(gpu)
	if err != nil {
		return 0, err
	}
	if m.slabPtrs[gpu] == nil {
		m.slabPtrs[gpu] = map[uint64]driver.Ptr{}
	}
	m.slabPtrs[gpu][pa] = driver.Ptr(pa)
	m.slabCount[gpu]++
	return pa, nil
}

func (m *localPoolManager) freeExtentsLocked(gpu int, slots []poolExtentSlot) {
	touched := map[uint64]bool{}
	for _, s := range slots {
		m.freeExt[gpu] = append(m.freeExt[gpu], s)
		if m.slabUsed[gpu] != nil && m.slabUsed[gpu][s.framePA] > 0 {
			m.slabUsed[gpu][s.framePA]--
		}
		touched[s.framePA] = true
	}
	// Elastic Reclamation: release completely empty 4 KiB slab frames back to F
	// in deterministic ascending physical-address order.
	touchedList := make([]uint64, 0, len(touched))
	for pa := range touched {
		touchedList = append(touchedList, pa)
	}
	sort.Slice(touchedList, func(i, j int) bool { return touchedList[i] < touchedList[j] })
	for _, pa := range touchedList {
		if m.slabUsed[gpu] != nil && m.slabUsed[gpu][pa] == 0 {
			if _, ok := m.slabPtrs[gpu][pa]; ok {
				filtered := m.freeExt[gpu][:0]
				for _, s := range m.freeExt[gpu] {
					if s.framePA != pa {
						filtered = append(filtered, s)
					}
				}
				m.freeExt[gpu] = filtered
				delete(m.slabUsed[gpu], pa)
				delete(m.slabPtrs[gpu], pa)
				if m.slabCount[gpu] > 0 {
					m.slabCount[gpu]--
				}
				if err := m.p.Driver.ReleaseLocalPoolFrame(gpu, pa); err != nil {
					panic(fmt.Sprintf("failed to release empty slab frame %#x on GPU %d: %v", pa, gpu, err))
				}
			}
		}
	}
}

func (m *localPoolManager) OnLocalPoolDemoteFlushed(gpu uint64, pid vm.PID, va uint64, srcPAddr uint64, done func(extent uint64, err error)) {
	pk := ppc.PageKey{PID: uint64(pid), VPN: va / 4096}
	m.mu.Lock()
	ent := m.entries[pk]
	if ent == nil {
		m.mu.Unlock()
		return
	}
	extCount := pmc.CompressedExtentCount(ent.compBytes, 512, 2, 8)
	slots, ok := m.allocExtents(int(gpu), extCount)
	m.mu.Unlock()
	if !ok {
		m.mu.Lock()
		delete(m.entries, pk)
		m.noSpaceGPU[int(gpu)] = true
		if m.demotingGPU[int(gpu)] > 0 {
			m.demotingGPU[int(gpu)]--
		}
		m.mu.Unlock()
		if m.p.DemandVisibility != nil {
			_ = m.p.DemandVisibility.CancelPoolDemote(pid, va)
		}
		m.notifyWake(int(gpu))
		return
	}
	extAddrs := make([]uint64, len(slots))
	for i, s := range slots {
		extAddrs[i] = s.paddr()
	}
	pmcCtrl := m.p.GPUs[gpu-1].PMC
	err := pmcCtrl.SubmitLocalJob(pmc.LocalUnpackJobRequest{
		SrcPAddr:        srcPAddr,
		ExtentPAddrs:    extAddrs,
		CompressedBytes: ent.compBytes,
		IsCompact:       true,
		Codec:           m.codec,
		Priority:        pmc.LocalUnpackPriorityDemand,
		OnComplete: func(res pmc.LocalUnpackResult) {
			if res.Err != nil || res.Preempted || !res.Compressed || res.ExtentCount >= 8 {
				m.mu.Lock()
				m.freeExtentsLocked(int(gpu), slots)
				delete(m.entries, pk)
				if !res.Compressed || res.ExtentCount >= 8 {
					m.incompTried[pk] = true
					m.pageBytes[pk] = 4096
				}
				if m.demotingGPU[int(gpu)] > 0 {
					m.demotingGPU[int(gpu)]--
				}
				m.mu.Unlock()
				if m.p.DemandVisibility != nil {
					_ = m.p.DemandVisibility.CancelPoolDemote(pid, va)
				}
				m.notifyWake(int(gpu))
				return
			}
			m.mu.Lock()
			ent.extents = slots
			ent.compBytes = res.CompressedBytes
			ent.isRaw = !res.Compressed
			ent.checksum = res.Checksum
			ent.state = "pool_resident"
			m.noSpaceGPU[int(gpu)] = false
			if m.demotingGPU[int(gpu)] > 0 {
				m.demotingGPU[int(gpu)]--
			}
			m.mu.Unlock()
			m.conn.PPC.DemoteLocalPage(int(gpu), pk, res.CompressedBytes)
			done(res.ExtentCount, nil)
			if m.p.DemandVisibility != nil && m.p.DemandVisibility.HasPendingWaiter(pid, va) {
				// An MMU walk entered DemandVisibility before demotion completed;
				// immediately schedule a Demand promote instead of stranding it.
				m.requestPromote(int(gpu), pk, ppc.PromoteDemand)
			}
			m.notifyWake(int(gpu))
		},
	})
	if err != nil {
		m.mu.Lock()
		m.freeExtentsLocked(int(gpu), slots)
		delete(m.entries, pk)
		if m.demotingGPU[int(gpu)] > 0 {
			m.demotingGPU[int(gpu)]--
		}
		m.mu.Unlock()
		if m.p.DemandVisibility != nil {
			_ = m.p.DemandVisibility.CancelPoolDemote(pid, va)
		}
		m.notifyWake(int(gpu))
		return
	}
	pmcCtrl.TickLater(m.p.Engine.CurrentTime())
}

func (m *localPoolManager) OnLocalPoolPromoteReady(gpu uint64, pid vm.PID, va uint64, extent uint64, dstPAddr uint64, done func(err error)) {
	pk := ppc.PageKey{PID: uint64(pid), VPN: va / 4096}
	m.mu.Lock()
	ent := m.entries[pk]
	if ent == nil {
		if m.promotingGPU[int(gpu)] > 0 {
			m.promotingGPU[int(gpu)]--
		}
		m.mu.Unlock()
		done(nil)
		m.notifyWake(int(gpu))
		return
	}
	extAddrs := make([]uint64, len(ent.extents))
	for i, s := range ent.extents {
		extAddrs[i] = s.paddr()
	}
	compBytes := ent.compBytes
	isRaw := ent.isRaw
	checksum := ent.checksum
	prio := ent.prio
	pKind := ent.kind
	slots := ent.extents
	m.mu.Unlock()

	pmcCtrl := m.p.GPUs[gpu-1].PMC
	err := pmcCtrl.SubmitLocalJob(pmc.LocalUnpackJobRequest{
		DstPAddr:         dstPAddr,
		ExtentPAddrs:     extAddrs,
		CompressedBytes:  compBytes,
		IsCompact:        false,
		IsRaw:            isRaw,
		ExpectedChecksum: checksum,
		Priority:         prio,
		OnComplete: func(res pmc.LocalUnpackResult) {
			if res.Preempted {
				// Keep dstPAddr reserved and poolState="promoting" (no CancelPoolPromote
				// exists); re-submit deterministically once PMC queue space opens up.
				m.mu.Lock()
				ent.prio = pmc.LocalUnpackPriorityDemand
				ent.kind = ppc.PromoteDemand
				m.deferredPromotes = append(m.deferredPromotes, deferredPoolPromote{
					gpu:      gpu,
					pid:      pid,
					va:       va,
					extent:   extent,
					dstPAddr: dstPAddr,
					done:     done,
				})
				m.mu.Unlock()
				return
			}
			if res.Err != nil {
				m.mu.Lock()
				delete(m.wantPromote, pk)
				if m.promotingGPU[int(gpu)] > 0 {
					m.promotingGPU[int(gpu)]--
				}
				m.mu.Unlock()
				if dstPAddr != 0 {
					_ = m.p.Driver.ReleaseLocalPoolFrame(int(gpu), dstPAddr)
				}
				done(res.Err)
				m.notifyWake(int(gpu))
				return
			}
			m.mu.Lock()
			m.freeExtentsLocked(int(gpu), slots)
			m.noSpaceGPU[int(gpu)] = false
			delete(m.entries, pk)
			delete(m.wantPromote, pk)
			m.promoteSeq++
			m.lastPromotedAt[pk] = m.promoteSeq
			m.promoteCount[pk]++
			if m.promotingGPU[int(gpu)] > 0 {
				m.promotingGPU[int(gpu)]--
			}
			hasResident := false
			for _, e := range m.entries {
				if e.gpu == int(gpu) && e.state == "pool_resident" {
					hasResident = true
					break
				}
			}
			m.mu.Unlock()
			m.conn.PPC.PromoteLocalPage(int(gpu), pk, pKind)
			done(nil)
			// Ensure the shared MMU wakes to tick any queued DemandVisibility
			// or retried walkingTranslation for this promoted page.
			if len(m.p.GPUs) > 0 && len(m.p.GPUs[0].L2TLBs) > 0 {
				if l2, ok := m.p.GPUs[0].L2TLBs[0].(*tlb.TLB); ok {
					if mm, ok := l2.LowModule.Component().(*mmu.MMU); ok {
						mm.TickLater(m.p.Engine.CurrentTime())
					}
				}
			}
			if hasResident {
				if avail, ok := m.p.Driver.AvailablePages(int(gpu)); ok && avail == 0 {
					// Immediately restore the 1 swap frame inside F using freed extents
					// so subsequent DV promote demands never deadlock on avail=0.
					m.ensureDestFrame(int(gpu), pk, nil, 1, nil)
				}
			}
			m.notifyWake(int(gpu))
		},
	})
	if err != nil {
		m.mu.Lock()
		if m.promotingGPU[int(gpu)] > 0 {
			m.promotingGPU[int(gpu)]--
		}
		m.mu.Unlock()
		if dstPAddr != 0 {
			_ = m.p.Driver.ReleaseLocalPoolFrame(int(gpu), dstPAddr)
		}
		done(err)
		m.notifyWake(int(gpu))
		return
	}
	pmcCtrl.TickLater(m.p.Engine.CurrentTime())
}
