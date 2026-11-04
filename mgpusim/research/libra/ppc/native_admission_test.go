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
