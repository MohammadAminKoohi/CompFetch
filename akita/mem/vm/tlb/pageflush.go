package tlb

import (
	"fmt"

	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
)

// A page-local (or 64 KiB-fragment batch) invalidation is not a
// physical-retirement ACK. The existing native authority and actual-send fence
// must still close the target binding(s).
func (t *TLB) handlePageFlush(now sim.VTimeInSec, q *FlushReq) bool {
	r := FlushRspBuilder{}.WithSrc(t.controlPort).WithDst(q.Src).WithSendTime(now).Build()
	r.RespondTo = q.ID
	valid := t.Epochs != nil && q.Correlate && q.PageScope != nil && q.PageScope.Validate() == nil && q.PID == q.PageScope.PID && len(q.VAddr) == q.PageScope.PageCount()
	if valid {
		seen := make(map[uint64]bool, len(q.VAddr))
		for _, va := range q.VAddr {
			if seen[va] || !q.PageScope.ContainsVAddr(va) {
				valid = false
				break
			}
			seen[va] = true
		}
	}
	if valid {
		a := t.Epochs.ActiveForToken(*q.PageScope)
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
	t.pageFlushToken = &k
	if t.pageFlushTokens == nil {
		t.pageFlushTokens = map[string]vm.MigrationToken{}
	}
	for _, va := range q.VAddr {
		key := fmt.Sprintf("%d:%d", k.PID, va)
		t.pageFlushTokens[key] = k
		delete(t.epochMappings, key)
		delete(t.visibilityTokens, key)
		for slot, value := range t.epochWayKeys {
			if value == key {
				delete(t.epochWayKeys, slot)
			}
		}
		set := t.Sets[t.vAddrToSetID(va)]
		if way, page, found := set.Lookup(k.PID, va); found {
			page.Valid = false
			set.Update(way, page)
		}
	}
	return true
}

func (t *TLB) scopedPage(pid vm.PID, va uint64) bool {
	// Delayed replies can outlive several successive page controls. The
	// native-bound selective protocol retains logical attempts for every page;
	// a last-VA marker alone cannot identify all older pending lifetimes.
	if t.Epochs == nil {
		return false
	}
	if t.Epochs.PageSelectiveEnabled() {
		return true
	}
	if t.pageFlushToken != nil && t.pageFlushToken.PID == pid && t.pageFlushToken.ContainsVAddr(va) {
		return true
	}
	if t.pageFlushTokens != nil {
		_, ok := t.pageFlushTokens[fmt.Sprintf("%d:%d", pid, va)]
		return ok
	}
	return false
}
