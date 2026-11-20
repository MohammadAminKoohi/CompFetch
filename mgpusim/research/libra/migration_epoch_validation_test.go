package libra

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
)

// The old single-source helper remains unchanged. P7C shoots down all GPUs;
// each real CP independently orders its own dirty flush before its TLB flush.
func p7cValidateCopy(t *testing.T, x *p7Fixture, from int, expected []byte) {
	validateCopyWithRelease(t, x.fixture, from, expected, func(e event) bool {
		return e.Type == "*vm.TranslationRsp" && e.Action == "send" && e.Port == "MMU.ToTop"
	})
}

// One physical copy validator, with the actual caller's correlated release
// endpoint. The P7C wrapper retains its original demand-response predicate.
func validateCopyWithRelease(t *testing.T, x *fixture, from int, expected []byte, isRelease func(event) bool) {
	t.Helper()
	validateCopyPayload(t, x, from, expected)
	for _, g := range x.p.GPUs {
		lastFlush := -1.0
		firstTLB := -1.0
		for _, e := range x.r.Events[from:] {
			if e.Type == "*cache.FlushRsp" && e.Action == "retrieve" && e.Port == g.CommandProcessor.ToCaches.Name() {
				if e.NS > lastFlush {
					lastFlush = e.NS
				}
			}
			if e.Type == "*tlb.FlushReq" && e.Action == "send" && e.Port == g.CommandProcessor.ToTLBs.Name() {
				if firstTLB < 0 || e.NS < firstTLB {
					firstTLB = e.NS
				}
			}
		}
		if lastFlush < 0 || firstTLB <= lastFlush {
			t.Fatalf("%s cache/TLB order: %.0f %.0f", g.Domain.Name(), lastFlush, firstTLB)
		}
	}
	lastShoot := -1.0
	firstCopy := -1.0
	lastRestart := -1.0
	firstMap := -1.0
	for _, e := range x.r.Events[from:] {
		if e.Type == "*protocol.ShootDownCompleteRsp" && e.Action == "retrieve" && e.NS > lastShoot {
			lastShoot = e.NS
		}
		if e.Type == "*protocol.PageMigrationReqToCP" && e.Action == "send" && firstCopy < 0 {
			firstCopy = e.NS
		}
		if e.Type == "*protocol.RDMARestartRspToDriver" && e.Action == "retrieve" && e.NS > lastRestart {
			lastRestart = e.NS
		}
		if isRelease(e) && firstMap < 0 {
			firstMap = e.NS
		}
	}
	if lastShoot < 0 || firstCopy <= lastShoot || lastRestart < 0 || firstMap <= lastRestart {
		t.Fatalf("global copy/release barriers: shoot%.0f copy%.0f restart%.0f map%.0f", lastShoot, firstCopy, lastRestart, firstMap)
	}
}
func isPMCName(name string) bool { return len(name) > 0 && strings.Contains(name, "PMC") }

// Physical copying assertions shared without changing the global protocol test.
func validateCopyPayload(t *testing.T, x *fixture, from int, expected []byte) {
	t.Helper()
	page := x.snapshot().Page
	pulls := x.events(from, isPull)
	if len(pulls) != 64 {
		t.Fatal("actual pull count", len(pulls))
	}
	ids := map[string]event{}
	addresses := map[uint64]bool{}
	bytes := uint64(0)
	for _, e := range pulls {
		if e.Bytes != 64 || addresses[e.Address] {
			t.Fatal("copy granularity/overlap")
		}
		ids[e.ID] = e
		addresses[e.Address] = true
		bytes += e.Bytes
	}
	payloads := x.events(from, func(e event) bool { return e.Type == "*pagemigrationcontroller.DataPullRsp" && e.Action == "send" })
	if len(payloads) != 64 || bytes != 4096 {
		t.Fatal("actual payload count/bytes")
	}
	for _, e := range payloads {
		q, ok := ids[e.ID]
		if !ok || q.Address < x.r.Initial.Page.PAddr || q.Address+e.Bytes > x.r.Initial.Page.PAddr+4096 {
			t.Fatal("pull correlation/source range")
		}
		off := q.Address - x.r.Initial.Page.PAddr
		if e.DataSHA256 != fmt.Sprintf("%x", sha256.Sum256(expected[off:off+e.Bytes])) {
			t.Fatal("latest dirty bytes not copied")
		}
	}
	writes := x.events(from, func(e event) bool { return e.Type == "*mem.WriteReq" && e.Action == "send" && isPMCName(e.Port) })
	if len(writes) != 64 {
		t.Fatal("actual write count", len(writes))
	}
	acks := map[string]int{}
	total := uint64(0)
	for _, e := range writes {
		if e.Address < page.PAddr || e.Address+e.Bytes > page.PAddr+4096 {
			t.Fatal("write outside destination")
		}
		acks[e.ID] = 0
		total += e.Bytes
	}
	for _, e := range x.r.Events[from:] {
		if e.Type == "*mem.WriteDoneRsp" && e.Action == "retrieve" && isPMCName(e.Port) {
			if _, ok := acks[e.RspTo]; !ok {
				t.Fatal("unmatched actual copy ACK")
			}
			acks[e.RspTo]++
		}
	}
	for _, n := range acks {
		if n != 1 {
			t.Fatal("copy write completion count", n)
		}
	}
	if total != 4096 {
		t.Fatal("actual writes bytes", total)
	}
}
