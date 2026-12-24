package ppc

import (
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"testing"
)

func TestP8SNativeAdmissionRetirementAndResolution(t *testing.T) {
	for _, status := range []string{"success", "failure", "timeout", "cancel"} {
		t.Run(status, func(t *testing.T) {
			c := configured(t)
			k := PageKey{7, 100}
			own(t, c, k, 1, 1)
			submit(t, c, prediction(1, 7, 100, ptr(uint64(4)), 2))
			d := submit(t, c, prediction(2, 7, 100, ptr(uint64(28)), 3))
			if d.Action != Migrate {
				t.Fatal(d)
			}
			token := mmp.MonitorToken{}
			r := c.pages[k]
			e := r.Demands[1]
			e.Monitor = &mmp.MonitorEvidence{Token: token}
			r.Demands[1] = e
			if err := c.RecordPhysicalAdmission(k, d.ID, "native:1", 1, 2, cause("admit", 4)); err != nil {
				t.Fatal(err)
			}
			if err := c.RecordPhysicalAdmission(k, d.ID, "native:1", 1, 2, cause("duplicate", 4)); err != nil {
				t.Fatal(err)
			}
			if err := c.RecordPhysicalAdmission(k, d.ID, "native:wrong", 1, 2, cause("conflict", 4)); err == nil {
				t.Fatal("conflict accepted")
			}
			if err := c.InvalidateMonitor(token, cause("retire", 5)); err != nil {
				t.Fatal(err)
			}
			s := state(t, c, k)
			if s.Pending == nil || s.Pending.ID != d.ID || s.PhysicalRequest != "native:1" || s.Demands[1].Value != nil || *s.Owner != 1 {
				t.Fatal("admission changed owner/lost active operation or retained stale estimate", s)
			}
			completed(t, c, d, 6, status)
			s = state(t, c, k)
			if s.Pending != nil || s.PhysicalRequest != "" {
				t.Fatal("native completion left pending hold", s)
			}
			conserved(t, c)
		})
	}
}

func TestInvalidateMonitorDeterministicAndInit0Recovery(t *testing.T) {
	c := configured(t)
	token := mmp.MonitorToken{Source: mmp.Source{GPU: 1, CU: 0, PID: 7}, Generation: 1, Allocation: 1, Mapping: 1}
	pages := []PageKey{{7, 300}, {7, 100}, {7, 200}}
	seq := uint64(1)
	var admittedID string
	for i, k := range pages {
		own(t, c, k, 1, seq)
		seq++
		submit(t, c, prediction(1, 7, k.VPN, ptr(uint64(4)), seq))
		seq++
		d := submit(t, c, prediction(2, 7, k.VPN, ptr(uint64(28)), seq))
		seq++
		if d.Action != Migrate {
			t.Fatalf("expected initial migrate for %v, got %+v", k, d)
		}
		r := c.pages[k]
		e := r.Demands[1]
		e.Monitor = &mmp.MonitorEvidence{Token: token}
		r.Demands[1] = e
		if i == 1 {
			admittedID = d.ID
			if err := c.RecordPhysicalAdmission(k, d.ID, "native:keep", 1, 2, cause("admit-keep", seq)); err != nil {
				t.Fatal(err)
			}
			seq++
		}
	}
	if err := c.InvalidateMonitor(token, cause("retire-multi", seq)); err != nil {
		t.Fatal(err)
	}
	seq++
	// Unissued proposals on VPN 200 and 300 must be cancelled cleanly; admitted VPN 100 survives.
	for _, k := range []PageKey{{7, 200}, {7, 300}} {
		s := state(t, c, k)
		if s.Pending != nil || s.Demands[1].Value != nil {
			t.Fatalf("expected cancelled pending and nil retired demand for %v, got %+v", k, s)
		}
		// Subsequent access MUST still migrate cleanly via init-0 fallback (not defer forever).
		d := submit(t, c, prediction(2, 7, k.VPN, ptr(uint64(28)), seq))
		seq++
		if d.Action != Migrate || d.Reason != "benefit_exceeds_cost" {
			t.Fatalf("expected init-0 fallback migration after monitor retirement for %v, got %+v", k, d)
		}
	}
	sAdmitted := state(t, c, PageKey{7, 100})
	if sAdmitted.Pending == nil || sAdmitted.Pending.ID != admittedID || sAdmitted.PhysicalRequest != "native:keep" {
		t.Fatalf("admitted native operation must survive monitor retirement, got %+v", sAdmitted)
	}
	conserved(t, c)
}
