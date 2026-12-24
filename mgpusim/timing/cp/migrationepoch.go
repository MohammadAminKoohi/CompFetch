package cp

import (
	"github.com/sarchlab/akita/v3/mem/cache"
	"github.com/sarchlab/akita/v3/mem/mem"
	"github.com/sarchlab/akita/v3/mem/vm/tlb"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/protocol"
	"github.com/sarchlab/mgpusim/v3/timing/pagemigrationcontroller"
	"github.com/sarchlab/mgpusim/v3/timing/rdma"
)

type epochCommand interface {
	sim.Msg
	MigrationControlInfo() *protocol.MigrationControl
}
type expectedControl struct {
	kind   string
	source sim.Port
}

// beginEpochCommand validates real authority/stage before a control can mutate
// a GPU. Duplicate/stale commands do not repeat flush/restart/copy actions.
func (p *CommandProcessor) beginEpochCommand(now sim.VTimeInSec, stage string, q epochCommand) bool {
	if p.MigrationEpochs == nil {
		if stage == "closure" || stage == "early_receivers" || stage == "early_gpu_restart" || stage == "early_rdma_restart" {
			p.RejectedEpochControls++
			p.ToDriver.Retrieve(now)
			return false
		}
		return true
	}
	v := q.MigrationControlInfo()
	var aStage string
	var aTokenValid bool
	var aReady bool
	var aToken = p.epochToken
	if v.Migration != nil {
		if a := p.MigrationEpochs.ActiveForToken(*v.Migration); a != nil {
			aStage = a.Stage
			aTokenValid = true
			_, aReady = a.Times["early_receivers_ready"]
			tok := a.Token
			aToken = &tok
		}
	}
	want := map[string]string{"page_close": "reserved", "page_drain": "reserved", "page_flush": "drained", "closure": "reserved", "drain": "reserved", "shootdown": "drained", "copy": "copy_started", "gpu_restart": "copy_complete", "rdma_restart": "gpu_restarted", "early_receivers": "isolated", "early_gpu_restart": "isolated", "early_rdma_restart": "isolated"}[stage]
	stageOK := aTokenValid && aStage == want
	// P9B changes the allowed global stage, never the identity/phase checks
	// below and never the separate early-restart protocol.
	if stage == "rdma_restart" && !p.MigrationEpochs.EarlyRestartEnabled() && p.MigrationEpochs.RestartOverlapEnabled() && aTokenValid && aStage == "copy_complete" {
		stageOK = true
	}
	if stage == "early_gpu_restart" && aTokenValid {
		stageOK = aStage == "isolated" || aStage == "copy_started" || aStage == "copy_complete"
		if !aReady {
			stageOK = false
		}
	}
	if p.MigrationEpochs.EarlyRestartEnabled() && (stage == "gpu_restart" || stage == "rdma_restart") {
		stageOK = false
	}
	early := stage == "early_receivers" || stage == "early_gpu_restart" || stage == "early_rdma_restart"
	if early && (!p.MigrationEpochs.EarlyRestartEnabled() || !v.BeforeCopy) {
		stageOK = false
	}
	wantPart := ""
	if stage == "early_receivers" {
		wantPart = "receivers"
	}
	if stage == "early_gpu_restart" {
		wantPart = "compute"
	}
	if v.RestartPart != wantPart || v.BeforeCopy != early {
		stageOK = false
	}
	if p.MigrationEpochs.EarlyRestartEnabled() && (q.Meta().Src != p.Driver || q.Meta().Dst != p.ToDriver) {
		stageOK = false
	}
	if (stage == "gpu_restart" || stage == "rdma_restart") && v.BeforeCopy {
		stageOK = false
	}
	if stage == "closure" && !p.MigrationEpochs.PhysicalQuiescenceEnabled() {
		stageOK = false
	}
	if !p.MigrationEpochs.PageSelectiveEnabled() && p.MigrationEpochs.PhysicalQuiescenceEnabled() && (stage == "drain" || stage == "shootdown") && (!p.producerClosed || !aTokenValid || p.epochToken == nil || *p.epochToken != *aToken) {
		stageOK = false
	}

	selectiveStage := stage == "page_close" || stage == "page_drain" || stage == "page_flush"
	if v.PageSelective != p.MigrationEpochs.PageSelectiveEnabled() || selectiveStage != (v.PageSelective && stage != "copy") || v.PageSelective && (q.Meta().Src != p.Driver || q.Meta().Dst != p.ToDriver) {
		stageOK = false
	}
	if v.Migration == nil || !aTokenValid || *aToken != *v.Migration || !stageOK || q.Meta().ID == "" {
		p.RejectedEpochControls++
		p.ToDriver.Retrieve(now)
		return false
	}
	if p.epochToken == nil || *p.epochToken != *aToken {
		if len(p.epochExpected) > 0 {
			p.RejectedEpochControls++
			p.ToDriver.Retrieve(now)
			return false
		}
		p.producerClosed = false
		t := *aToken
		p.epochToken = &t
		p.epochParents = map[string]epochCommand{}
	}
	if p.epochParents[stage] != nil {
		p.RejectedEpochControls++
		p.ToDriver.Retrieve(now)
		return false
	}
	p.epochParents[stage] = q
	return true
}
func (p *CommandProcessor) trackEpochControl(q sim.Msg) {
	if p.MigrationEpochs == nil {
		return
	}
	kind := ""
	switch r := q.(type) {
	case *protocol.CUPipelineFlushReq:
		r.Correlate = true
		kind = "cu_flush"
	case *protocol.CUPipelineRestartReq:
		r.Correlate = true
		kind = "cu_restart"
	case *mem.ControlMsg:
		r.Correlate = true
		if r.Restart {
			kind = "at_restart"
		} else {
			kind = "at_flush"
		}
	case *tlb.FlushReq:
		r.Correlate = true
		kind = "tlb_flush"
		if r.PageScope != nil {
			kind = "page_tlb"
		}
	case *tlb.RestartReq:
		r.Correlate = true
		kind = "tlb_restart"
	case *cache.FlushReq:
		kind = "cache_flush"
		if r.PageScope != nil {
			kind = "page_cache"
		}
	case *cache.RestartReq:
		r.Correlate = true
		kind = "cache_restart"
	case *rdma.DrainReq:
		r.Correlate = true
		r.Migration = p.epochToken
		kind = "drain"
		if r.PageSelective {
			kind = "page_drain"
		}
	case *rdma.RestartReq:
		r.Correlate = true
		r.Migration = p.epochToken
		kind = "rdma_restart"
	case *pagemigrationcontroller.PageMigrationReqToPMC:
		r.Migration = p.epochToken
		kind = "copy"
	}
	if kind == "" {
		panic("unclassified migration control")
	}
	if p.epochExpected == nil {
		p.epochExpected = map[string]expectedControl{}
	}
	p.epochExpected[q.Meta().ID] = expectedControl{kind, q.Meta().Dst}
}
func (p *CommandProcessor) acceptEpochACK(now sim.VTimeInSec, kind string, q sim.Msg, port sim.Port) (ok, blocked bool) {
	if p.MigrationEpochs == nil {
		return true, false
	}
	id := ""
	switch r := q.(type) {
	case *protocol.CUPipelineFlushRsp:
		id = r.RespondTo
	case *protocol.CUPipelineRestartRsp:
		id = r.RespondTo
	case *tlb.FlushRsp:
		id = r.RespondTo
		if kind == "page_tlb" && (r.PageScope == nil || p.epochToken == nil || *r.PageScope != *p.epochToken || r.Failure != "") {
			p.RejectedEpochControls++
			port.Retrieve(now)
			return false, false
		}
	case *tlb.RestartRsp:
		id = r.RespondTo
	case *mem.ControlMsg:
		id = r.RespondTo
	case *cache.FlushRsp:
		id = r.RspTo
		if kind == "page_cache" && (r.PageScope == nil || p.epochToken == nil || *r.PageScope != *p.epochToken || r.Failure != "") {
			p.RejectedEpochControls++
			port.Retrieve(now)
			return false, false
		}
	case *cache.RestartRsp:
		id = r.RspTo
	case *rdma.DrainRsp:
		id = r.RespondTo
		if kind == "page_drain" && (r.PageScope == nil || p.epochToken == nil || *r.PageScope != *p.epochToken || r.Failure != "") {
			p.RejectedEpochControls++
			port.Retrieve(now)
			return false, false
		}
	case *rdma.RestartRsp:
		id = r.RespondTo
	case *pagemigrationcontroller.PageMigrationRspFromPMC:
		id = r.RespondTo
		if r.Migration == nil || p.epochToken == nil || *r.Migration != *p.epochToken || r.Failure != "" || r.Bytes != p.epochToken.PageBytes {
			p.RejectedEpochControls++
			port.Retrieve(now)
			return false, false
		}
	}
	expected, found := p.epochExpected[id]
	if !found || id == "" || expected.kind != kind || expected.source != q.Meta().Src {
		p.RejectedEpochControls++
		port.Retrieve(now)
		return false, false
	}
	// Preserve the final real child response until the parent sender has room.
	final := (kind == "at_flush" && p.currShootdownRequest != nil && p.currShootdownRequest.ProducerClosure && p.numAddrTranslationFlushAck == 1) || (kind == "at_restart" && p.MigrationEpochs.EarlyRestartEnabled() && p.numAddrTranslationRestartAck == 1) || kind == "drain" || kind == "rdma_restart" || kind == "copy" || (kind == "tlb_flush" && p.numTLBAck == 1) || (kind == "cu_restart" && p.numCUAck == 1)
	if (final || kind == "page_tlb" && p.numTLBAck == 1 || kind == "page_cache" && p.numCacheACK == 1 || kind == "page_drain") && !p.toDriverSender.CanSend(1) {
		return false, true
	}
	delete(p.epochExpected, id)
	return true, false
}
func (p *CommandProcessor) epochReply(stage string, r epochCommand) {
	if p.MigrationEpochs == nil {
		return
	}
	q := p.epochParents[stage]
	if q == nil {
		panic("missing correlated parent control")
	}
	v := r.MigrationControlInfo()
	token := *q.MigrationControlInfo().Migration
	v.PageSelective = q.MigrationControlInfo().PageSelective
	v.Migration = &token
	v.RespondTo = q.Meta().ID
	v.BeforeCopy = q.MigrationControlInfo().BeforeCopy
	v.RestartPart = q.MigrationControlInfo().RestartPart
}
