package compression

import (
	"fmt"
	"math"
	"strings"

	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/akita/v3/tracing"
	"github.com/sarchlab/mgpusim/v3/timing/cu"
	"github.com/sarchlab/mgpusim/v3/timing/wavefront"
)

// SIMTWaveStats contains observed instruction issue/retirement and actual
// coalescer admissions, not throughput-derived cycle estimates or host timings.
type SIMTWaveStats struct {
	DataProfile                string
	Kernel, CU, UID            string
	Wave, LocalSize            int
	FirstIssue, LastComplete   sim.VTimeInSec
	ResidentStart, ResidentEnd sim.VTimeInSec
	Cycles                     uint64
	Instructions               uint64
	InstructionCounts          map[string]uint64
	// Summed issue-to-retirement latency overlaps across instructions/waves;
	// this is diagnostic latency, not an additive critical-path cycle stack.
	InstructionLatencyCycles                                               map[string]uint64
	Dense256Reads, Dense256Writes, SampleLines, ContinuationLines          int
	ReadTransactions, WriteTransactions, ReadBytes, WriteBytes, DirtyBytes uint64
}

type SIMTObserver struct {
	// Foreground consumers may use ordinary temporal accesses.
	AllowTemporalMemory bool
	engine              sim.Engine
	frequencyHz         uint64
	waves               map[string]*SIMTWaveStats
	instructions        map[string]*SIMTWaveStats
	instructionStarts   map[string]sim.VTimeInSec
	instructionNames    map[string]string
	Errors              []string
}

func NewSIMTObserver(engine sim.Engine, frequencyHz uint64) *SIMTObserver {
	o := &SIMTObserver{engine: engine, frequencyHz: frequencyHz}
	o.Reset()
	return o
}

func (o *SIMTObserver) Reset() {
	o.waves = make(map[string]*SIMTWaveStats)
	o.instructions = make(map[string]*SIMTWaveStats)
	o.instructionStarts = make(map[string]sim.VTimeInSec)
	o.instructionNames = make(map[string]string)
	o.Errors = nil
}

func (o *SIMTObserver) stats(wf *wavefront.Wavefront, cuName string) *SIMTWaveStats {
	if s := o.waves[wf.UID]; s != nil {
		return s
	}
	s := &SIMTWaveStats{UID: wf.UID, Kernel: wf.CodeObject.Symbol.Name, CU: cuName, Wave: (wf.WG.IDX*wf.WG.SizeX + wf.FirstWiFlatID) / 64, LocalSize: wf.WG.SizeX, FirstIssue: o.engine.CurrentTime()}
	o.waves[wf.UID] = s
	s.InstructionCounts = map[string]uint64{}
	s.InstructionLatencyCycles = map[string]uint64{}
	return s
}
func (o *SIMTObserver) fail(format string, args ...interface{}) {
	if len(o.Errors) < 8 {
		o.Errors = append(o.Errors, fmt.Sprintf(format, args...))
	}
}

func (o *SIMTObserver) Func(ctx sim.HookCtx) {
	switch ctx.Pos {
	case tracing.HookPosTaskStart:
		task := ctx.Item.(tracing.Task)
		if task.Kind == "wavefront" {
			if wf, ok := task.Detail.(*wavefront.Wavefront); ok {
				s := o.stats(wf, ctx.Domain.(interface{ Name() string }).Name())
				s.ResidentStart = o.engine.CurrentTime()
			}
			return
		}
		if task.Kind != "inst" {
			return
		}
		detail, ok := task.Detail.(map[string]interface{})
		if !ok {
			return
		}
		wf, ok := detail["wf"].(*wavefront.Wavefront)
		if !ok {
			return
		}
		s := o.stats(wf, ctx.Domain.(interface{ Name() string }).Name())
		if s.Instructions == 0 {
			s.FirstIssue = o.engine.CurrentTime()
		}
		s.Instructions++
		o.instructions[task.ID] = s
		name := detail["inst"].(*wavefront.Inst).InstName
		s.InstructionCounts[name]++
		o.instructionNames[task.ID] = name
		o.instructionStarts[task.ID] = o.engine.CurrentTime()
	case tracing.HookPosTaskEnd:
		task := ctx.Item.(tracing.Task)
		if s := o.waves[task.ID]; s != nil {
			s.ResidentEnd = o.engine.CurrentTime()
		}
		if s := o.instructions[task.ID]; s != nil {
			name := o.instructionNames[task.ID]
			s.InstructionLatencyCycles[name] += uint64(math.Round(float64(o.engine.CurrentTime()-o.instructionStarts[task.ID])*float64(o.frequencyHz))) + 1
			delete(o.instructionNames, task.ID)
			delete(o.instructionStarts, task.ID)
			s.LastComplete = o.engine.CurrentTime()
			s.Cycles = uint64(math.Round(float64(s.LastComplete-s.FirstIssue)*float64(o.frequencyHz))) + 1
			delete(o.instructions, task.ID)
		}
	case cu.HookPosVectorCoalesced:
		event := ctx.Item.(cu.VectorCoalesced)
		wf := event.Wavefront
		s := o.stats(wf, ctx.Domain.(interface{ Name() string }).Name())
		inst := wf.Inst()
		for _, tr := range event.Transactions {
			var flags cu.FlatAccessFlags
			var ok bool
			if tr.Read != nil {
				flags, ok = tr.Read.Info.(cu.FlatAccessFlags)
				s.ReadTransactions++
				s.ReadBytes += tr.Read.AccessByteSize
			} else {
				flags, ok = tr.Write.Info.(cu.FlatAccessFlags)
				s.WriteTransactions++
				s.WriteBytes += uint64(len(tr.Write.Data))
				for _, dirty := range tr.Write.DirtyMask {
					if dirty {
						s.DirtyBytes++
					}
				}
			}
			if !ok || flags.GLC != inst.GlobalLevelCoherent || flags.SLC != inst.SystemLevelCoherent || (!o.AllowTemporalMemory && (!flags.GLC || !flags.SLC)) {
				o.fail("%s: missing glc/slc on %s", s.Kernel, inst.String(nil))
			}
		}
		sp := wf.Scratchpad().AsFlat()
		// Count only fully contiguous dword accesses. Encoded gather/scatter and
		// metadata traffic are recorded above but cannot be required to span 4 lines.
		active := sp.EXEC
		start, end := 0, 64
		if active == 0xffff {
			end = 16
		} else if active == 0xffffffffffff0000 {
			start = 16
		} else if active != ^uint64(0) {
			return
		}
		contiguous := true
		base := sp.ADDR[start] - uint64(start*4)
		for lane := start; lane < end; lane++ {
			if sp.ADDR[lane] != base+uint64(lane*4) {
				contiguous = false
				break
			}
		}
		if !contiguous || base%256 != 0 {
			return
		}
		isSource := (strings.HasSuffix(s.Kernel, "_compress") || s.Kernel == "tier2_sample") && inst.Opcode == 20
		isOutput := strings.HasSuffix(s.Kernel, "_decompress") && inst.Opcode == 28
		if !isSource && !isOutput {
			return
		}
		want := (end - start) / 16
		if len(event.Transactions) != want {
			o.fail("%s wave %d: %d contiguous bytes made %d transactions, want %d", s.Kernel, s.Wave, (end-start)*4, len(event.Transactions), want)
		}
		for _, tr := range event.Transactions {
			if tr.Read != nil {
				if tr.Read.AccessByteSize != 64 || tr.Read.Address%64 != 0 {
					o.fail("invalid read cache line")
				}
			} else if len(tr.Write.Data) != 64 || tr.Write.Address%64 != 0 {
				o.fail("invalid write cache line")
			}
		}
		if isSource {
			if active == 0xffff {
				s.SampleLines++
			} else if start == 16 {
				s.ContinuationLines += 3
			} else {
				s.Dense256Reads++
			}
		} else {
			s.Dense256Writes++
		}
	}
}

func (o *SIMTObserver) Snapshot() []SIMTWaveStats {
	var result []SIMTWaveStats
	for _, s := range o.waves {
		result = append(result, *s)
	}
	return result
}
