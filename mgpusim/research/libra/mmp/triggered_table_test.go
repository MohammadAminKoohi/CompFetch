package mmp

import (
	"reflect"
	"testing"
)

func TestTriggeredTable(t *testing.T) {
	t.Run("first_duplicate_cross_CU", func(t *testing.T) {
		p := seeded(t, DefaultConfig(), 100, []int64{1}, []uint64{10})
		first := trigger(t, p, event(1, 100))
		if first.Suppressed || first.Initiating == nil || len(first.Candidates) != 4 {
			t.Fatal(first)
		}
		e := event(2, 100)
		e.CU = 1
		r := trigger(t, p, e)
		if !r.Suppressed || r.Initiating != nil || len(r.Candidates) != 0 {
			t.Fatal(r)
		}
	})
	for _, tc := range []struct {
		name string
		edit func(*Event)
	}{
		{"GPU", func(e *Event) { e.GPU = 2 }}, {"process", func(e *Event) { e.PID = 2 }},
	} {
		t.Run("independent_"+tc.name, func(t *testing.T) {
			p := model(t, DefaultConfig())
			trigger(t, p, event(1, 100))
			e := event(2, 100)
			tc.edit(&e)
			if trigger(t, p, e).Suppressed {
				t.Fatal("inappropriate suppression")
			}
		})
	}
	t.Run("explicit_clear_preserves_MMAT", func(t *testing.T) {
		p := seeded(t, DefaultConfig(), 100, []int64{1}, []uint64{10})
		before := snapshot(t, p, source)
		trigger(t, p, event(1, 100))
		if e := p.Maintenance(1, true); e != nil {
			t.Fatal(e)
		}
		if trigger(t, p, event(2, 100)).Suppressed {
			t.Fatal("clear ineffective")
		}
		if !reflect.DeepEqual(before, snapshot(t, p, source)) {
			t.Fatal("maintenance cleared MMAT")
		}
	})
	t.Run("configured_periodic_epoch", func(t *testing.T) {
		c := DefaultConfig()
		c.TriggerClearInterval = 10
		p := model(t, c)
		trigger(t, p, event(1, 100))
		if e := p.Maintenance(9, false); e != nil {
			t.Fatal(e)
		}
		if !trigger(t, p, event(2, 100)).Suppressed {
			t.Fatal("early clear")
		}
		if e := p.Maintenance(10, false); e != nil {
			t.Fatal(e)
		}
		if trigger(t, p, event(3, 100)).Suppressed {
			t.Fatal("period did not clear")
		}
		if p.Maintenance(9, false) == nil {
			t.Fatal("decreasing epoch")
		}
		if e := p.Maintenance(10, false); e != nil {
			t.Fatal(e)
		}
		if !trigger(t, p, event(4, 100)).Suppressed {
			t.Fatal("same epoch cleared twice")
		}
	})
	t.Run("bounded_FIFO", func(t *testing.T) {
		c := DefaultConfig()
		c.TriggerCapacity = 2
		p := model(t, c)
		trigger(t, p, event(1, 100))
		trigger(t, p, event(2, 101))
		r := trigger(t, p, event(3, 102))
		if !r.TriggerEvicted || len(p.tables[1].entries) != 2 {
			t.Fatal(r)
		}
		if trigger(t, p, event(4, 101)).Suppressed != true {
			t.Fatal("evicted recent rather than oldest")
		}
		if trigger(t, p, event(5, 100)).Suppressed {
			t.Fatal("oldest still present")
		}
	})
	t.Run("process_reset_clears_only_its_entries", func(t *testing.T) {
		p := model(t, DefaultConfig())
		trigger(t, p, event(1, 100))
		e := event(2, 100)
		e.PID = 2
		trigger(t, p, e)
		p.ResetProcess(1)
		e.Sequence = 3
		if !trigger(t, p, e).Suppressed {
			t.Fatal("other PID table cleared")
		}
		if trigger(t, p, event(4, 100)).Suppressed {
			t.Fatal("PID entry not cleared")
		}
	})
	t.Run("stock_trigger_is_proxy", func(t *testing.T) {
		p := model(t, DefaultConfig())
		r, e := p.TriggerPrediction(FaultTrigger{Event: event(1, 100), Kind: StockMigration})
		if e != nil || r.Kind != StockMigration || r.Suppressed {
			t.Fatal(r, e)
		}
	})
}

func TestDuplicateTriggerAfterMaintenance(t *testing.T) {
	p := seeded(t, DefaultConfig(), 100, []int64{1}, []uint64{10})
	e := event(1, 100)
	trigger(t, p, e)
	if err := p.Maintenance(1, true); err != nil {
		t.Fatal(err)
	}
	if retry := trigger(t, p, e); !retry.Suppressed || retry.Initiating != nil {
		t.Fatal("same ordered event predicted twice across maintenance", retry)
	}
	if next := trigger(t, p, event(2, 100)); next.Suppressed {
		t.Fatal("duplicate retry repopulated cleared Triggered Table")
	}
}
