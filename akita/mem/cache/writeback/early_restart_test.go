package writeback

import "testing"

func TestP10GCleanCutPreventsVictimReturn(t *testing.T) {
	for _, write := range []bool{false, true} {
		t.Run(map[bool]string{false: "B_read", true: "B_write"}[write], func(t *testing.T) { p10fUnrelatedVictim(t, write, true) })
	}
}
