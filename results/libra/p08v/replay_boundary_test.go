package main

import (
	lt "github.com/sarchlab/mgpusim/v3/research/libra/trace"
	"testing"
)

// P10A's actual counterexample: native confirmation and later P3 ownership
// record68137 both occur at26065ns. The terminal cause precedes that record.
func TestP10ARecordedNativeTerminalOrder(t *testing.T) {
	for _, tc := range []struct {
		seq     uint64
		time    float64
		pending bool
	}{
		{68136, 0.000026065, true}, {68137, 0.000026065, false},
		{68138, 0.000026066, false}, {68135, 0.000026063, true},
		{68134, 0.000026028, false},
	} {
		r := lt.Record{EventID: tc.seq, Time: tc.time}
		if nativeActionPending(r, 0.000026030, 0.000026065, 0, 68136) != tc.pending {
			t.Fatal("incorrect native terminal boundary", tc)
		}
	}
	// Controlled tie at admission: record100 precedes issue,101 follows it.
	for _, seq := range []uint64{100, 101} {
		r := lt.Record{EventID: seq, Time: 0.000026030}
		if nativeActionPending(r, 0.000026030, 0.000026065, 100, 68136) != (seq == 101) {
			t.Fatal("incorrect admission cursor", seq)
		}
	}
}
