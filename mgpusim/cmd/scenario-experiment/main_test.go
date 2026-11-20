package main

import (
	experiment "github.com/sarchlab/mgpusim/v3/benchmarks/phase2"
	"reflect"
	"strings"
	"testing"
)

func TestStrideComparisonsAreMatched(t *testing.T) {
	groups := map[string][]experiment.ScenarioOptions{}
	for _, c := range cases() {
		if c.Group == "stride" {
			name := strings.TrimSuffix(c.Options.Name, "-off")
			name = strings.TrimSuffix(name, "-on")
			name = name[:strings.LastIndex(name, "-")]
			groups[name] = append(groups[name], c.Options)
		}
	}
	if len(groups) != 5 {
		t.Fatal("missing stride scenarios", len(groups))
	}
	for name, rows := range groups {
		if len(rows) != 4 {
			t.Fatal("incomplete four-way comparison", name)
		}
		combinations := map[string]bool{}
		for _, r := range rows {
			key := r.Mode + "-off"
			if r.StridePrefetch {
				key = r.Mode + "-on"
			}
			if combinations[key] {
				t.Fatal("duplicate case", name, key)
			}
			combinations[key] = true
			want := rows[0]
			want.Name = r.Name
			want.Mode = r.Mode
			want.StridePrefetch = r.StridePrefetch
			if !reflect.DeepEqual(want, r) {
				t.Fatal("unmatched case", name)
			}
			if r.Frames != 2 {
				t.Fatal("prefetch frame capacity changed")
			}
		}
	}
}

func TestLargeScenarioGeometryAndComparability(t *testing.T) {
	groups := map[string][]experiment.ScenarioOptions{}
	count := 0
	for _, c := range cases() {
		if c.Group != "large" {
			continue
		}
		o := c.Options
		count++
		name := strings.TrimSuffix(strings.TrimSuffix(o.Name, "-on"), "-off")
		name = name[:strings.LastIndex(name, "-")]
		groups[name] = append(groups[name], o)
		if len(o.Trace) < 32 || len(o.Trace) > 256 || o.WorkingPages < 32 || o.WorkingPages > 256 {
			t.Fatal("large stream bounds", o)
		}
		if o.Trace[0] != 0 || o.Trace[len(o.Trace)-1] >= uint32(o.WorkingPages) {
			t.Fatal("invalid generated trace")
		}
	}
	if count != 24 || len(groups) != 7 {
		t.Fatal("missing large cases", count, len(groups))
	}
	for name, rows := range groups {
		for _, o := range rows {
			want := rows[0]
			want.Name, want.Mode, want.StridePrefetch = o.Name, o.Mode, o.StridePrefetch
			if strings.Contains(name, "oversub") {
				if o.AvailableVRAM != 17*65536 || (o.Mode == "raw" && o.Frames != 10) || (o.Mode != "raw" && o.Frames != 2) {
					t.Fatal("unequal total-budget configuration")
				}
				want.Frames = o.Frames
			}
			if !reflect.DeepEqual(want, o) {
				t.Fatal("unmatched large comparison", name)
			}
		}
	}
}
