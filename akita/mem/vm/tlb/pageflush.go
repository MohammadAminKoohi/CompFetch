package tlb

import (
	"fmt"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

// A page-local invalidation is not a physical-retirement ACK. The existing
// native authority and actual-send fence must still close the target binding.
func (t *TLB) handlePageFlush(now sim.VTimeInSec, q *FlushReq) bool {
	r := FlushRspBuilder{}.WithSrc(t.controlPort).WithDst(q.Src).WithSendTime(now).Build()
	r.RespondTo = q.ID
	valid := t.Epochs != nil && q.Correlate && q.PageScope.Validate() == nil && q.PID == q.PageScope.PID && len(q.VAddr) == 1 && q.VAddr[0] == q.PageScope.VAddr
	if valid {
		a := t.Epochs.Active()
		valid = a != nil && a.Token == *q.PageScope && (a.Stage == "admitted" || a.Stage == "reserved" || a.Stage == "drained")
	}
	if !valid {
		r.Failure = "invalid_page_scope"
		return t.controlPort.Send(r) == nil
	}
	k := *q.PageScope
	r.PageScope = &k
	if t.controlPort.Send(r) != nil {
		return false
	}
	key := fmt.Sprintf("%d:%d", k.PID, k.VAddr)
	t.pageFlushToken = &k
	delete(t.epochMappings, key)
	delete(t.visibilityTokens, key)
	for slot, value := range t.epochWayKeys {
		if value == key {
			delete(t.epochWayKeys, slot)
		}
	}
	set := t.Sets[t.vAddrToSetID(k.VAddr)]
	if way, page, found := set.Lookup(k.PID, k.VAddr); found {
		page.Valid = false
		set.Update(way, page)
	}
	return true
}

func (t *TLB) scopedPage(pid vm.PID, va uint64) bool {
	// Delayed replies can outlive several successive page controls. The
	// native-bound selective protocol retains logical attempts for every page;
	// a last-VA marker alone cannot identify all older pending lifetimes.
	return t.Epochs != nil && (t.Epochs.PageSelectiveEnabled() || t.pageFlushToken != nil && t.pageFlushToken.PID == pid && t.pageFlushToken.VAddr == va)
}
