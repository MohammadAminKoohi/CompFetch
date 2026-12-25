package active

import (
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"github.com/sarchlab/mgpusim/v3/research/libra/pipeline"
	"github.com/sarchlab/mgpusim/v3/research/libra/ppc"
	"sort"
)

// This ledger retains provenance only. PPC.Waiting is the sole FIFO/policy
// authority; the executor neither orders nor retries its deferred decisions.
type waitingKey struct {
	Event       mmp.Event
	Page        ppc.PageKey
	Kind        mmp.TriggerKind
	Speculative bool
}
type deferredOrigin struct {
	handoff pipeline.Handoff
	binding vm.MappingIdentity
}

func waiter(r ppc.Request) waitingKey { return waitingKey{r.Event, r.Page, r.Kind, r.Speculative} }
func (x *Executor) retain(h pipeline.Handoff, d ppc.Decision) error {
	k := waiter(d.Request)
	if _, exists := x.waiting[k]; exists {
		return fmt.Errorf("duplicate PPC waiting identity")
	}
	if len(x.waiting) >= x.cfg.MaxObservations {
		return fmt.Errorf("deferred provenance ledger full")
	}
	var b vm.MappingIdentity
	for _, n := range x.c.NativeBindings() {
		if n.Page == d.Request.Page {
			b = n.Identity
			break
		}
	}
	x.waiting[k] = deferredOrigin{h, b}
	x.stats.WaitingRetained++
	return nil
}
func (x *Executor) resumeReady() bool {
	if len(x.waiting) == 0 {
		return false
	}
	seen := map[ppc.PageKey]bool{}
	for k := range x.waiting {
		if seen[k.Page] {
			continue
		}
		seen[k.Page] = true
		if !x.c.PPC.HasPending(k.Page) {
			return true
		}
	}
	return false
}

// A committed native transition may update a version, never an allocation
// birth. Fresh inspection alone cannot authorize an old prediction after ABA.
func (x *Executor) validDeferredBinding(k ppc.PageKey, old, current vm.MappingIdentity) bool {
	if old.Allocation == 0 || old.Version == 0 || current.Allocation != old.Allocation || current.Version < old.Version {
		return false
	}
	version := old.Version
	for _, s := range x.p.MigrationEpochs.History() {
		if s.Stage == "complete" && uint64(s.Token.PID) == k.PID && s.Token.ContainsVAddr(k.VPN*4096) && s.Token.Allocation == old.Allocation && s.Token.Mapping == version {
			version++
		}
	}
	return version == current.Version
}
func (x *Executor) resumeWaiting() (bool, error) {
	pages := map[ppc.PageKey]bool{}
	for k := range x.waiting {
		pages[k.Page] = true
	}
	keys := make([]ppc.PageKey, 0, len(pages))
	for k := range pages {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].PID != keys[j].PID {
			return keys[i].PID < keys[j].PID
		}
		return keys[i].VPN < keys[j].VPN
	})
	changed := false
	for _, k := range keys {
		state, ok := x.c.PPC.Snapshot(k)
		live := map[waitingKey]bool{}
		for _, r := range state.Waiting {
			live[waiter(r)] = true
		}
		// ResetProcess explicitly retires PPC identities; their provenance follows.
		// Sort metadata retirement as well, for complete live/offline audit stability.
		stale := []waitingKey{}
		for id := range x.waiting {
			if id.Page == k && !live[id] {
				stale = append(stale, id)
			}
		}
		sort.Slice(stale, func(i, j int) bool {
			if stale[i].Event.Sequence != stale[j].Event.Sequence {
				return stale[i].Event.Sequence < stale[j].Event.Sequence
			}
			return stale[i].Event.RequestID < stale[j].Event.RequestID
		})
		for _, id := range stale {
			o := x.waiting[id]
			delete(x.waiting, id)
			x.stats.RetiredWaiters++
			changed = true
			x.log(Audit{Stage: "retired_waiter", Handoff: &o.handoff, Failure: "PPC lifetime/reset retired request"})
		}
		if !ok || state.Pending != nil || len(state.Waiting) == 0 || x.c.PPC.HasPending(k) {
			continue
		}
		cause := x.cause(fmt.Sprintf("resume:%d:%d:%d", k.PID, k.VPN, x.stats.Resumed))
		decisions, err := x.c.Resume(k, cause)
		if err != nil {
			return changed, err
		}
		for _, d := range decisions {
			id := waiter(d.Request)
			o, found := x.waiting[id]
			if !found {
				return changed, fmt.Errorf("PPC resumed identity lacks original provenance")
			}
			delete(x.waiting, id)
			x.stats.Resumed++
			changed = true
			if d.Request.Event != o.handoff.Prediction.Event {
				return changed, fmt.Errorf("resumed origin changed")
			}
			x.log(Audit{Stage: "resumed", Handoff: &o.handoff, Decision: &d})
			if err := x.accept(o.handoff, d, &o.binding); err != nil {
				return changed, err
			}
		}
	}
	return changed, x.err
}
