package rdma

import "github.com/sarchlab/akita/v3/sim"

func (c *Comp) drainPage(now sim.VTimeInSec) bool {
	q := c.currentDrainReq
	a := c.PageEpochs
	r := DrainRspBuilder{}.WithSendTime(now).WithSrc(c.CtrlPort).WithDst(q.Src).Build()
	r.RespondTo = q.ID
	valid := a != nil && a.PageSelectiveEnabled() && q.Correlate && q.Migration != nil
	if valid {
		s := a.ActiveForToken(*q.Migration)
		valid = s != nil && s.Token == *q.Migration && s.Stage == "reserved"
	}
	if !valid {
		r.Failure = "invalid_page_scope"
	} else {
		if c.PageIdle == nil || !c.PageIdle(*q.Migration) {
			return true
		}
		v := *q.Migration
		r.PageScope = &v
	}
	if c.CtrlPort.Send(r) != nil {
		return false
	}
	c.isDraining = false
	c.pauseIncomingReqsFromL1 = false
	c.currentDrainReq = nil
	return true
}
