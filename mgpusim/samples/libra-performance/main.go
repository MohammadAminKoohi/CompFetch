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
	"time"

	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm"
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
	kvTaps := flag.Int("kv-taps", 1, "Per-decode-pass KV attention reuse taps (1..16, unit-filter bit-exact)")
	csrSpMV := flag.Bool("csr-spmv", false, "MICRO 2027 multi-GPU iterative CSR-Sparse SpMV benchmark (SHOC spmv.hsaco)")
	spmvDim := flag.Int("spmv-dim", 4096, "Row dimension for -csr-spmv")
	spmvNNZPerRow := flag.Int("spmv-nnz-per-row", 8, "Non-zeros per row for -csr-spmv")
	stencil2D := flag.Bool("stencil-2d", false, "MICRO 2027 multi-GPU iterative 2D Stencil benchmark (SHOC stencil2d kernels.hsaco)")
	stencilRows := flag.Int("stencil-rows", 130, "Grid rows for -stencil-2d ((rows-2) divisible by 16)")
	stencilCols := flag.Int("stencil-cols", 258, "Grid cols for -stencil-2d ((cols-2) divisible by 64)")
	trainPasses := flag.Int("train-passes", 2, "Consumer local warmup passes for MMAT stride training in MICRO 2027 benchmarks")
	destFreePageCap := flag.Uint64("dest-free-pages", 0, "Optional native VRAM oversubscription cap on consumer GPU free pages (implemented via resident baseline buffer inside 32MiB quota; 0=unlimited)")
	compressedHBMPool := flag.Bool("compressed-hbm-pool", false, "Enable Unified CompFetch-SDMA Local HBM Compressed Victim Pool + Elastic Reclamation under strict Equal-Total-VRAM parity")
	pteCongestionGate := flag.Bool("pte-congestion-gate", false, "Couple 89-FF Congestion Gate (-congestion-min-pages) to 2-bit PTE migration-cost lowering")
	poolStagingFrames := flag.Uint64("pool-staging-frames", 2, "Double-buffered HBM unpack staging frames deducted from GPU HBM quota when compressed pool is active")
	flag.Parse()
	flag.Visit(func(f *flag.Flag) {
		require(f.Name == "kv-taps" || f.Name == "compressed-hbm-pool" || f.Name == "pte-congestion-gate" || f.Name == "pool-staging-frames" || f.Name == "dest-free-pages" || f.Name == "pte-hint-feedback" || f.Name == "pte-high-scale" || f.Name == "pte-mod-scale" || f.Name == "pte-incomp-scale" || f.Name == "pte-bypass-incomp" || f.Name == "grit-fault-threshold" || f.Name == "grit-thrash-limit" || f.Name == "llm-kv" || f.Name == "csr-spmv" || f.Name == "spmv-dim" || f.Name == "spmv-nnz-per-row" || f.Name == "stencil-2d" || f.Name == "stencil-rows" || f.Name == "stencil-cols" || f.Name == "train-passes" || f.Name == "transfer-block-bytes" || f.Name == "flit-aware-gate" || f.Name == "admission-policy" || f.Name == "congestion-min-pages" || f.Name == "consumer-passes" || f.Name == "cross-rc" || f.Name == "codec-latency-ns" || f.Name == "codec-throughput-gbps" || f.Name == "charge-fallback-latency" || f.Name == "pcie-version" || f.Name == "data-profile" || f.Name == "compressibility-ratio" || f.Name == "compression" || f.Name == "compression-codec" || f.Name == "serial-actions" || f.Name == "gpu-page-counters" || f.Name == "libra-remote-uncacheable" || f.Name == "page-selective" || f.Name == "fir-bank" || f.Name == "dma-ordering" || f.Name == "fir-cascade" || f.Name == "pair-rounds" || f.Name == "memory-profile" || f.Name == "transpose-distributed-unified" || f.Name == "fir-partitioned" || f.Name == "convolution-width" || f.Name == "changing-handoff" || f.Name == "legacy-migration" || f.Name == "early-restart" || f.Name == "physical-quiescence" || f.Name == "shared-coordination" || f.Name == "num-gpus" || f.Name == "transpose-width" || f.Name == "stage-submit" || f.Name == "restart-overlap" || f.Name == "causal-audit" || f.Name == "counter-lookups" || f.Name == "gpu-quota-bytes" || f.Name == "link-cycles" || f.Name == "shared-handoff" || f.Name == "owner-continues" || f.Name == "maintenance-ns" || f.Name == "maintenance-scope" || f.Name == "epoch-visibility" || f.Name == "capture" || f.Name == "stream" || f.Name == "mode" || f.Name == "out" || f.Name == "length" || f.Name == "remote-ns" || f.Name == "migration-ns" || f.Name == "unified", "this pilot always uses timing, verification and serial engine; unsupported flag: "+f.Name)
	})
	allowed := map[string]bool{"off": true, "trace": true, "shadow": true, "visibility": true, "native": true, "proxy-shadow": true, "proxy-pte": true, "grit": true}
	for _, name := range []string{"count-shadow", "count-pte", "counter-disabled", "prediction-disabled", "count-migrate", "count-combined"} {
		allowed[name] = true
	}
	isMicro27 := *llmKV || *csrSpMV || *stencil2D
	require(allowed[*mode] && *out != "", "invalid mode/output")
	require((*numGPUs == 2 || *numGPUs == 4) && (*numGPUs != 4 || !*stageSubmit && (*quota == 0 || isMicro27)), "four-GPU profiles require full capacity and dependency-preserving admission")
	require(*bankBranches >= 0 && *bankBranches <= 2, "invalid bank branch count")
	require(*bankBranches == 0 || *numGPUs == 4 && !*dmaOrdering && !*cascade && !*shared && !*partitionedFIR && !*streaming && *unified && *epochVisibility && *transposeWidth == 0 && *convWidth == 0 && !*stageSubmit && !*pairSubmit && (*size == 16384 || *size == 65536 && *bankBranches == 2) && *maintenanceNS == 0, "invalid declared FIR bank profile")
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
		require((*convWidth == 62 || *convWidth == 126) && *numGPUs == 4 && *transposeWidth == 0 && !*shared && !*streaming && (!*unified || *epochVisibility) && !*stageSubmit && !*ownerContinues && *maintenanceNS == 0, "invalid fixed convolution profile")
		*size = (*convWidth + 2) * (*convWidth + 2)
	} else if *transposeWidth != 0 {
		require((*transposeWidth == 128 || *transposeWidth == 256 || *transposeWidth == 512) && (*numGPUs != 4 || *transposeWidth >= 256) && !*shared && !*streaming && !*stageSubmit && !*ownerContinues && *maintenanceNS == 0, "invalid fixed Transpose profile")
		*size = *transposeWidth * *transposeWidth
	} else if *shared {
		require((*size == 32768 || *numGPUs == 4 && *size == 65536) && *unified && *epochVisibility && !*streaming && *maintenanceNS == 0, "shared profile fixed parameters differ")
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
	if *llmKV {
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
			must(p.EnableMigrationEpochs(vm.DefaultMigrationConfig(*numGPUs)))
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
		must(p.EnableMigrationEpochs(vm.DefaultMigrationConfig(*numGPUs)))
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
	stagingPAddr := map[int][]uint64{}
	var backingSlotsPages uint64
	type pendingCompactItem struct {
		page      ppc.PageKey
		compBytes int
	}
	pendingCompactions := map[int][]pendingCompactItem{}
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
		if gritMode {
			pc.Policy = "grit"
			pc.GRIT = ppc.GRITConfig{
				FaultThreshold:   *gritFaultThreshold,
				ThrashLimit:      *gritThrashLimit,
				PACacheEntries:   64,
				AllowDuplicateRO: true,
			}
		} else if *pteHintFeedback {
			pc.Compressibility = ppc.CompressibilityConfig{
				Enabled:                    true,
				HighScaleNum:               *pteHighScale,
				ModerateScaleNum:           *pteModScale,
				IncompressibleScaleNum:     *pteIncompScale,
				ScaleDen:                   100,
				BypassIncompressibleToRDMA: *pteBypassIncomp,
				CongestionGateEnabled:      *pteCongestionGate,
				CongestionMinPages:         uint64(*congestionMinPages),
				CongestionWindowS:          1e-3,
			}
		}
		if *compressedHBMPool && !gritMode {
			pc.CompressedPool = ppc.CompressedPoolConfig{
				Enabled:              true,
				ExtentBytes:          512,
				ExtentsPerFrame:      8,
				MinCompressedExtents: 2,
				StagingFrames:        *poolStagingFrames,
				MetadataBytesPerPage: 16,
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
				pendingCompactions[gpu] = append(pendingCompactions[gpu], pendingCompactItem{page: page, compBytes: compBytes})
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
			activeCfg := active.Config{SerialActions: *serialActions, LegacyProtocol: *legacyMigration, Enabled: true, AllowMigration: gritMode || *mode == "count-migrate" || *mode == "count-combined", MigrationOnly: *mode == "count-migrate", PID: pid, MaxActions: actionLimit, MaxObservations: maxOrigins, Audit: act.z}
			if *compressedHBMPool && !gritMode {
				activeCfg.LookupPageCompBytes = func(pID vm.PID, vaddr uint64) int {
					return pageCompBytes[ppc.PageKey{PID: uint64(pID), VPN: vaddr / 4096}]
				}
			}
			executor, e = active.Attach(p, conn, activeCfg)
			must(e)
		}
		for gpu := 1; gpu <= *numGPUs; gpu++ {
			n, known := d.AvailablePages(gpu)
			require(known, "unknown allocator capacity")
			isConsumerGPU := (gpu == 2 && *numGPUs == 2) || (gpu >= 3 && *numGPUs == 4)
			capPages := n
			if *compressedHBMPool && !gritMode && isConsumerGPU {
				// Allocate the real double-buffered HBM unpack staging frames on this GPU
				// so LocalUnpack/LocalCompact issue authentic mem.WriteReq packets to local HBM.
				// These staging frames are unread by unmodified CUs (reported as
				// staging_frames_unread: true) and are strictly deducted inside PPC's
				// Equal-Total-VRAM budget (TotalExtents = capPages * 8).
				d.SelectGPU(c, gpu)
				sf := *poolStagingFrames
				if sf == 0 {
					sf = 2
				}
				stPtr := d.AllocateMemory(c, sf*4096)
				for k := uint64(0); k < sf; k++ {
					sp, _, ok := d.InspectBinding(pid, uint64(stPtr)+k*4096)
					require(ok, "missing staging frame physical address")
					stagingPAddr[gpu] = append(stagingPAddr[gpu], sp.PAddr)
				}
				n, known = d.AvailablePages(gpu)
				require(known, "unknown post-staging allocator capacity")
				capPages = n
			}
			// Native VRAM oversubscription cap: reserve resident model-weight pages on consumer
			// GPUs (GPU 2 on 2-GPU; GPU 3 & 4 on 4-GPU).
			// Under strict Equal-Total-VRAM parity, PPC receives the EXACT same *destFreePageCap
			// physical HBM quota for GRIT, T2 LIBRA, T3-WireOnly, T3+2BitPTE, AND T3-Unified.
			if *destFreePageCap > 0 && isConsumerGPU && n > *destFreePageCap {
				d.SelectGPU(c, gpu)
				if *compressedHBMPool && !gritMode {
					// Unmodified-CU functional-correctness backing artifact (NOT free extra DRAM):
					// unmodified CU/L1/L2/MMU/TLB address decompressed virtual pages directly, so
					// the simulator retains up to 4x backing slots for 4x-packed compressed pages.
					// PPC strictly enforces PeakDataBytes + PeakMetaBytes + PeakStagingBytes <=
					// *destFreePageCap * 4096; reported as backing_slots_functional_only: true.
					backingSlots := *destFreePageCap * 4
					if backingSlots > n {
						backingSlots = n
					}
					backingSlotsPages += backingSlots
					if n > backingSlots {
						_ = d.AllocateMemory(c, (n-backingSlots)*4096)
					}
					capPages = *destFreePageCap
				} else {
					fillerBytes := (n - *destFreePageCap) * 4096
					_ = d.AllocateMemory(c, fillerBytes)
					n, known = d.AvailablePages(gpu)
					require(known, "unknown post-filler allocator capacity")
					capPages = n
				}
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
		must(p.RunChecked())
		if executor != nil {
			must(executor.Check())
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
		drainPendingCompactions := func() {
			if !*compressedHBMPool || gritMode || conn == nil {
				return
			}
			any := false
			compactGPUs := make([]int, 0, len(pendingCompactions))
			for gpu := range pendingCompactions {
				compactGPUs = append(compactGPUs, gpu)
			}
			sort.Ints(compactGPUs)
			for _, gpu := range compactGPUs {
				items := pendingCompactions[gpu]
				if len(items) == 0 || len(stagingPAddr[gpu]) == 0 {
					continue
				}
				pmcCtrl := p.GPUs[gpu-1].PMC
				stAddrs := stagingPAddr[gpu]
				for idx, it := range items {
					pg, _, ok := d.InspectBinding(pid, it.page.VPN*4096)
					if !ok || pg.DeviceID != uint64(gpu) {
						continue
					}
					pmcCtrl.EnqueueLocalCompact(pg.PAddr, stAddrs[idx%len(stAddrs)], it.compBytes)
					any = true
				}
				pendingCompactions[gpu] = nil
				if pmcCtrl.LocalUnpackPending() {
					pmcCtrl.TickLater(p.Engine.CurrentTime())
				}
			}
			if any {
				run()
			}
		}
		for s := range m27Plan.StageCmds {
			if s == 1 {
				consumerStartNS = float64(p.Engine.CurrentTime()) * 1e9
			}
			// Real Modeled Local HBM Unpack Timing (ZERO free magic!):
			// On consumer passes s >= 2, every page residing in a GPU's Local HBM
			// Compressed Victim Pool must be unpacked through that GPU's PMC localMemPort
			// (real HBM DRAM reads + 15 ns / 32 GB/s inline 0-SRAM SDMA decompress +
			// real HBM staging writes, 0 PCIe bytes) on the critical path.
			if s >= 2 && *compressedHBMPool && !gritMode && conn != nil {
				seenGPU := map[int]bool{}
				anyUnpack := false
				for _, gpu := range m27Plan.StageGPUs[s] {
					if seenGPU[gpu] || len(stagingPAddr[gpu]) == 0 {
						continue
					}
					seenGPU[gpu] = true
					compPages := conn.PPC.CompressedPoolPages(gpu)
					if len(compPages) == 0 {
						continue
					}
					pmcCtrl := p.GPUs[gpu-1].PMC
					stAddrs := stagingPAddr[gpu]
					for idx, cpInfo := range compPages {
						pg, _, ok := d.InspectBinding(pid, cpInfo.Page.VPN*4096)
						if !ok || pg.DeviceID != uint64(gpu) {
							continue
						}
						pmcCtrl.EnqueueLocalUnpack(pg.PAddr, stAddrs[idx%len(stAddrs)], cpInfo.CompressedBytes)
						anyUnpack = true
					}
					if pmcCtrl.LocalUnpackPending() {
						pmcCtrl.TickLater(p.Engine.CurrentTime())
					}
				}
				if anyUnpack {
					run()
				}
			}
			for k, cmds := range m27Plan.StageCmds[s] {
				gpu := m27Plan.StageGPUs[s][k]
				for _, cmd := range cmds {
					queues[gpu-1].Enqueue(cmd)
				}
			}
			run()
			for _, q := range queues {
				require(q.NumCommand() == 0, "micro27 stage kernel pending")
			}
			drainPendingCompactions()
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
				require(!physical[page.PAddr], "final shared allocations alias a physical frame")
				physical[page.PAddr] = true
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
						if s.Stage == "complete" && s.Token.PID == pid && s.Token.VAddr == va && s.Token.Allocation == old.Allocation {
							expectedVersion++
						}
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
	var pmcCodecQueueWaitNS, pmcCodecServiceNS, pmcTotalTransferNS, pmcLocalUnpackNS float64
	for _, g := range p.GPUs {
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
			pmcCodecQueueWaitNS += float64(g.PMC.TotalCodecQueueWaitTime) * 1e9
			pmcCodecServiceNS += float64(g.PMC.TotalCodecServiceTime) * 1e9
			pmcTotalTransferNS += float64(g.PMC.TotalDataTransferTime) * 1e9
			pmcLocalUnpackNS += float64(g.PMC.TotalLocalUnpackTime) * 1e9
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
	report["consumer_phase_ns"] = workNS - consumerStartNS
	report["pte_hint_feedback"] = *pteHintFeedback
	report["pte_congestion_gate"] = *pteCongestionGate
	report["compressed_hbm_pool"] = *compressedHBMPool
	if *compressedHBMPool && !gritMode && *destFreePageCap > 0 {
		report["backing_slots_functional_only"] = true
		report["backing_slots_pages"] = backingSlotsPages
		report["staging_frames_unread"] = true
	}
	report["llm_kv"] = *llmKV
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
		var poolCompressedPages, poolUncompPages, poolPeakDataBytes, poolPeakMetaBytes, poolPeakStagingBytes, poolPeakTotalBytes, poolBudgetBytes uint64
		for _, gpu := range gpuIDs {
			isConsumerGPU := (gpu == 2 && *numGPUs == 2) || (gpu >= 3 && *numGPUs == 4)
			if snap, ok := conn.PPC.PoolSnapshot(gpu); ok && isConsumerGPU {
				if *destFreePageCap > 0 {
					require(snap.PeakTotalExtents <= *destFreePageCap*8, fmt.Sprintf("Equal-Total-VRAM violation on GPU%d: peak=%d > budget=%d extents", gpu, snap.PeakTotalExtents, *destFreePageCap*8))
				}
				poolCompressedPages += snap.CompressedPages
				poolUncompPages += snap.UncompressedPages
				poolPeakDataBytes += snap.PeakDataExtents * snap.ExtentBytes
				poolPeakMetaBytes += snap.PeakMetaExtents * snap.ExtentBytes
				poolPeakStagingBytes += snap.PeakStagingExtents * snap.ExtentBytes
				poolPeakTotalBytes += snap.PeakTotalBytes
				poolBudgetBytes += snap.BudgetBytes
			}
		}
		report["ppc_pool_compressed_pages"] = poolCompressedPages
		report["ppc_pool_uncompressed_pages"] = poolUncompPages
		report["ppc_pool_peak_data_bytes"] = poolPeakDataBytes
		report["ppc_pool_peak_meta_bytes"] = poolPeakMetaBytes
		report["ppc_pool_peak_staging_bytes"] = poolPeakStagingBytes
		report["ppc_pool_peak_total_bytes"] = poolPeakTotalBytes
		report["ppc_pool_budget_bytes"] = poolBudgetBytes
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
