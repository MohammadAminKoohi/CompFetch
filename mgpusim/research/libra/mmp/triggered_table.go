package mmp

import "fmt"

type pageKey struct{ PID, VPN uint64 }
type triggeredTable struct {
	entries map[pageKey]bool
	order   []pageKey
}

func (p *Predictor) triggered(gpu int, key pageKey) (duplicate, evicted bool) {
	t := p.tables[gpu]
	if t == nil {
		t = &triggeredTable{entries: map[pageKey]bool{}}
		p.tables[gpu] = t
	}
	if t.entries[key] {
		return true, false
	}
	if len(t.order) == p.cfg.TriggerCapacity {
		delete(t.entries, t.order[0])
		t.order = t.order[1:]
		evicted = true
	}
	t.order = append(t.order, key)
	t.entries[key] = true
	return false, evicted
}

// Maintenance clears only Triggered Tables. Epochs are caller-defined logical
// maintenance units, not invented GPU cycles. Force permits explicit test clears.
func (p *Predictor) Maintenance(epoch uint64, force bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if epoch < p.epoch {
		return fmt.Errorf("maintenance epoch decreases")
	}
	periodic := p.cfg.TriggerClearInterval > 0 && epoch/p.cfg.TriggerClearInterval > p.epoch/p.cfg.TriggerClearInterval
	if force || periodic {
		p.tables = map[int]*triggeredTable{}
	}
	p.epoch = epoch
	return nil
}

// ResetProcess discards a PID's MMAT, dedup ledger and Triggered Table entries.
// Global event time/order remains in force for other processes.
func (p *Predictor) ResetProcess(pid uint64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for s := range p.contexts {
		if s.PID == pid {
			delete(p.contexts, s)
		}
	}
	for k := range p.seen {
		if k.Source.PID == pid {
			delete(p.seen, k)
		}
	}
	for k := range p.monitors {
		if k.Source.PID == pid {
			delete(p.monitors, k)
		}
	}
	for id, u := range p.monitorUpdates {
		if u.Token.Source.PID == pid {
			delete(p.monitorUpdates, id)
		}
	}
	for gpu, t := range p.tables {
		kept := t.order[:0]
		for _, k := range t.order {
			if k.PID == pid {
				delete(t.entries, k)
			} else {
				kept = append(kept, k)
			}
		}
		t.order = kept
		if len(kept) == 0 {
			delete(p.tables, gpu)
		}
	}
}

// Reset starts a fresh workload, including event IDs, dedup and maintenance.
func (p *Predictor) Reset() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.contexts = map[Source][]Way{}
	p.tables = map[int]*triggeredTable{}
	p.seen = map[missKey]uint64{}
	p.last = nil
	p.epoch = 0
	p.lastStage = 0
	p.monitors = nil
	p.monitorUpdates = nil
	p.monitorWatermark = nil
	// Never reuse a token generation, even across workload resets.
}
