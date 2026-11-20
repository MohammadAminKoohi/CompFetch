package active

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/sarchlab/akita/v3/mem/vm"
	"github.com/sarchlab/akita/v3/sim"
	"github.com/sarchlab/mgpusim/v3/research/libra/estimator"
	"github.com/sarchlab/mgpusim/v3/research/libra/mmp"
	"testing"
)

// Native timed PTE services are already independent in DemandVisibility. Two
// original PPC proposals must not wait for unrelated PTE round-trip completion.
// Controlled predictor inputs here are protocol stimuli, never application data.
func TestP10PIndependentNativeMappingsShareServiceWindow(t *testing.T) {
	f := deferredFixture(t, true)
	f.trigger(2, f.pages[0])
	f.trigger(2, f.pages[1])
	f.run()
	var a struct {
		Stage string
		TimeS float64
	}
	dec := json.NewDecoder(&f.audit)
	firstFinish, secondIssue := -1.0, -1.0
	issues, completions := 0, 0
	for dec.More() {
		if err := dec.Decode(&a); err != nil {
			t.Fatal(err)
		}
		if a.Stage == "issued" {
			issues++
			if issues == 2 {
				secondIssue = a.TimeS
			}
		}
		if a.Stage == "confirmed" {
			completions++
			if firstFinish < 0 {
				firstFinish = a.TimeS
			}
		}
	}
	if issues != 2 || completions != 2 || !(secondIssue < firstFinish) {
		t.Fatalf("independent native PTE services serialized: issued=%d completed=%d secondIssue=%.0fns firstFinish=%.0fns", issues, completions, secondIssue*1e9, firstFinish*1e9)
	}
	if f.x.Stats().MapCompleted != 2 || f.c.PPC.SnapshotStats().Pending != 0 {
		t.Fatal("native completion accounting", f.x.Stats())
	}
}

func TestP10PMappingWindowBoundAndSerialCompatibility(t *testing.T) {
	for _, serial := range []bool{false, true} {
		t.Run(fmt.Sprint(serial), func(t *testing.T) {
			f := deferredFixture(t, true)
			f.x.cfg.SerialActions = serial
			for i := len(f.pages); i < 24; i++ {
				a := f.p.Driver.AllocateUnifiedMemory(f.ctx, 4096)
				f.pages = append(f.pages, a)
				_, err := f.p.DemandVisibility.RegisterPage(f.ctx.ProcessID(), uint64(a), true)
				f.check(err)
				p, b, _ := f.p.Driver.InspectBinding(f.ctx.ProcessID(), uint64(a))
				f.check(f.c.RecordNativePage(p, b, f.cause()))
				f.trigger(1, a)
			}
			for _, a := range f.pages {
				f.trigger(2, a)
			}
			f.run()
			dec := json.NewDecoder(&f.audit)
			pending := map[string]bool{}
			peak := 0
			issues := []string{}
			done := 0
			for dec.More() {
				var a struct {
					Stage   string
					Request *struct{ ID string }
				}
				if err := dec.Decode(&a); err != nil {
					t.Fatal(err)
				}
				if a.Stage == "issued" {
					pending[a.Request.ID] = true
					issues = append(issues, a.Request.ID)
					if len(pending) > peak {
						peak = len(pending)
					}
				}
				if a.Stage == "confirmed" {
					if !pending[a.Request.ID] {
						t.Fatal("unmatched native ACK")
					}
					delete(pending, a.Request.ID)
					done++
				}
			}
			want := 16
			if serial {
				want = 1
			}
			if peak != want || done != 24 || len(pending) != 0 || f.x.Stats().MapCompleted != 24 {
				t.Fatalf("peak=%d want=%d completed=%d", peak, want, done)
			}
			if f.c.PPC.SnapshotStats().Pending != 0 || f.c.PPC.SnapshotStats().Waiting != 0 {
				t.Fatal("stranded PPC work")
			}
		})
	}
}

func TestP10PWrongAndDuplicateResponsesKeepOriginalOperations(t *testing.T) {
	f := deferredFixture(t, true)
	f.trigger(2, f.pages[0])
	f.trigger(2, f.pages[1])
	f.x.Tick(0)
	f.x.Tick(0)
	if len(f.x.other) != 1 {
		t.Fatal("independent operations not admitted")
	}
	op := f.x.other[0]
	for _, bad := range []*vm.PageActionRsp{
		{MsgMeta: sim.MsgMeta{ID: "wrong-decision", Src: f.x.service, Dst: f.x.port}, RespondTo: op.request.ID, DecisionID: "wrong"},
		{MsgMeta: sim.MsgMeta{ID: "wrong-request", Src: f.x.service, Dst: f.x.port}, RespondTo: "never-issued", DecisionID: op.decision.ID},
	} {
		if err := f.x.port.Recv(bad); err != nil {
			t.Fatal(err)
		}
		f.x.Tick(0)
	}
	if f.x.stats.Completed != 0 || f.x.current == nil || len(f.x.other) != 1 {
		t.Fatal("wrong ACK advanced native barrier")
	}
	f.run()
	before := f.x.Stats()
	duplicate := &vm.PageActionRsp{MsgMeta: sim.MsgMeta{ID: "duplicate", Src: f.x.service, Dst: f.x.port}, RespondTo: op.request.ID, DecisionID: op.decision.ID}
	if err := f.x.port.Recv(duplicate); err != nil {
		t.Fatal(err)
	}
	f.x.Tick(f.p.Engine.CurrentTime())
	f.check(f.x.Check())
	if f.x.stats.Completed != before.Completed || f.x.stats.RejectedResponses != 3 {
		t.Fatal("duplicate completed an operation", f.x.stats)
	}
}

func TestP10PMissingResponseRemainsIncomplete(t *testing.T) {
	f := deferredFixture(t, true)
	f.trigger(2, f.pages[0])
	f.x.Tick(0)
	if f.x.Check() == nil || f.x.current == nil || f.x.stats.Completed != 0 {
		t.Fatal("unacknowledged request retired")
	}
	f.run()
}

func TestP10PMappingsDuringRealCopyAndMigrationFIFOBarrier(t *testing.T) {
	f := deferredFixture(t, true)
	f.check(f.p.EnableMigrationLifecycle())
	f.check(f.p.EnablePageSelective())
	f.x.cfg.AllowMigration = true
	// Owner estimates remain the original eight units. Real data is initialized
	// through the driver DMA path before the controlled policy stimulus.
	image := make([]byte, 4096)
	for i := range image {
		image[i] = byte(i*37 + 11)
	}
	q := f.p.Driver.CreateCommandQueue(f.ctx)
	f.p.Driver.EnqueueMemCopyH2D(q, f.pages[0], image)
	f.p.Driver.TickLater(0)
	f.check(f.p.Engine.Run())
	if q.NumCommand() != 0 {
		t.Fatal("initial data DMA incomplete")
	}
	src := mmp.Source{GPU: 2, CU: 0, PID: uint64(f.ctx.ProcessID())}
	gpu := 2
	_, err := f.c.Observe(estimator.Observation{Page: estimator.Page{PID: src.PID, GPU: 2, VPN: uint64(f.train[1]) / 4096}, Origin: src, Cause: f.cause(), Delta: 64, Owner: &gpu, Label: mmp.SyntheticThreshold})
	f.check(err)
	f.trigger(2, f.pages[0])
	f.trigger(3, f.pages[1])
	f.trigger(4, f.pages[1]) // original waiter must resume while A remains active
	if len(f.x.queue) != 2 || f.x.queue[0].request.Kind != "migrate" || f.x.queue[1].request.Kind != "map" {
		t.Fatal("original PPC fixture did not propose migrate/map FIFO")
	}
	native := f.x.queue[0].request.ID
	mapping := f.x.queue[1].request.ID
	before1, _ := f.p.Driver.AvailablePages(1)
	before2, _ := f.p.Driver.AvailablePages(2)
	f.run()
	hist := f.p.MigrationEpochs.History()
	if len(hist) != 1 {
		t.Fatal("physical copies", len(hist))
	}
	h := hist[0]
	if h.Token.RequestID != native || h.Token.SourceGPU != 1 || h.Token.DestinationGPU != 2 || h.Stage != "complete" || h.Bytes != 4096 || !h.SourceReleased || !h.SourceRetired {
		t.Fatal("native identity/release", h)
	}
	after1, _ := f.p.Driver.AvailablePages(1)
	after2, _ := f.p.Driver.AvailablePages(2)
	if after1 != before1+1 || after2+1 != before2 {
		t.Fatal("physical capacity accounting")
	}
	dec := json.NewDecoder(&f.audit)
	mapDone := -1.0
	resumedBeforeCopyEnd := false
	for dec.More() {
		var a struct {
			Stage   string
			TimeS   float64
			Request *struct{ ID string }
		}
		if err := dec.Decode(&a); err != nil {
			t.Fatal(err)
		}
		if a.Stage == "resumed" && a.TimeS < h.Times["complete"] {
			resumedBeforeCopyEnd = true
		}
		if a.Stage == "confirmed" && a.Request.ID == mapping {
			mapDone = a.TimeS
		}
	}
	if !resumedBeforeCopyEnd || f.x.stats.Resumed != 1 {
		t.Fatal("page-local native outcome stranded original waiter", f.x.stats)
	}
	if !(mapDone >= 0 && mapDone < h.Times["complete"]) {
		t.Fatal("independent PTE blocked by physical copy", mapDone, h.Times)
	}
	out := make([]byte, 4096)
	f.p.Driver.EnqueueMemCopyD2H(q, out, f.pages[0])
	f.p.Driver.TickLater(f.p.Engine.CurrentTime())
	f.check(f.p.Engine.Run())
	if q.NumCommand() != 0 || !bytes.Equal(out, image) {
		t.Fatal("migrated physical image incorrect")
	}
	// A next migration is an actual admission barrier, not a queue bypass rule.
	a := &operation{request: &vm.PageActionReq{MsgMeta: sim.MsgMeta{ID: "test-map"}, Kind: "map"}}
	b := &operation{request: &vm.PageActionReq{MsgMeta: sim.MsgMeta{ID: "test-move"}, Kind: "migrate"}}
	f.x.current = a
	f.x.queue = []*operation{b}
	if !f.x.canIssue() {
		t.Fatal("independent older mapping blocks available migration resource")
	}
	f.x.current = b
	f.x.physical = b
	if f.x.canIssue() {
		t.Fatal("second physical migration bypassed original native outcome")
	}
	f.x.current = nil
	f.x.physical = nil
	f.x.queue = nil
	f.check(f.x.Check())
}

func TestP10PNativeBackpressureDoesNotPollWaiterPopulation(t *testing.T) {
	f := deferredFixture(t, true)
	for len(f.pages) < 24 {
		a := f.p.Driver.AllocateUnifiedMemory(f.ctx, 4096)
		f.pages = append(f.pages, a)
		_, err := f.p.DemandVisibility.RegisterPage(f.ctx.ProcessID(), uint64(a), true)
		f.check(err)
		p, b, _ := f.p.Driver.InspectBinding(f.ctx.ProcessID(), uint64(a))
		f.check(f.c.RecordNativePage(p, b, f.cause()))
		f.trigger(1, a)
	}
	for _, a := range f.pages {
		f.trigger(2, a)
		f.trigger(3, a)
	}
	for i := 0; i < 16; i++ {
		if !f.x.Tick(0) {
			t.Fatal("native admission fixture")
		}
	}
	if len(f.x.other) != 15 || len(f.x.waiting) != 24 {
		t.Fatal("fixture did not fill real native window and preserve waiting identities")
	}
	// No control response or logical cancellation occurs between these calls.
	// Backpressure is already known. Do not rebuild/search a global waiting set
	// for each unrelated engine event. Real response delivery will wake Tick.
	n := testing.AllocsPerRun(10, func() {
		if f.x.ready() {
			t.Fatal("blocked window scheduled unchanged work")
		}
	})
	if n != 0 {
		t.Fatalf("unchanged native backpressure polls/allocates waiting population: %.0f allocations/readiness check", n)
	}
	f.run()
	if f.x.stats.Resumed != 24 || f.x.stats.MapCompleted != 48 {
		t.Fatal("response-driven wake lost legitimate PPC waiting identities", f.x.stats)
	}
}

func TestP10PBlockedMigrationDoesNotBlockIndependentNativePTE(t *testing.T) {
	f := deferredFixture(t, true)
	c := f.p.Driver.AllocateUnifiedMemory(f.ctx, 4096)
	_, err := f.p.DemandVisibility.RegisterPage(f.ctx.ProcessID(), uint64(c), true)
	f.check(err)
	page, binding, _ := f.p.Driver.InspectBinding(f.ctx.ProcessID(), uint64(c))
	f.check(f.c.RecordNativePage(page, binding, f.cause()))
	f.trigger(1, c)
	f.check(f.p.EnableMigrationLifecycle())
	f.check(f.p.EnablePageSelective())
	f.x.cfg.AllowMigration = true
	images := [][]byte{make([]byte, 4096), make([]byte, 4096)}
	q := f.p.Driver.CreateCommandQueue(f.ctx)
	for j, a := range f.pages {
		for i := range images[j] {
			images[j][i] = byte(i*37 + j*19 + 3)
		}
		f.p.Driver.EnqueueMemCopyH2D(q, a, images[j])
	}
	f.p.Driver.TickLater(0)
	f.check(f.p.Engine.Run())
	if q.NumCommand() != 0 {
		t.Fatal("real initialization incomplete")
	}
	src := mmp.Source{GPU: 2, CU: 0, PID: uint64(f.ctx.ProcessID())}
	gpu := 2
	_, err = f.c.Observe(estimator.Observation{Page: estimator.Page{PID: src.PID, GPU: 2, VPN: uint64(f.train[1]) / 4096}, Origin: src, Cause: f.cause(), Delta: 64, Owner: &gpu, Label: mmp.SyntheticThreshold})
	f.check(err)
	f.trigger(2, f.pages[0])
	f.trigger(2, f.pages[1])
	f.trigger(3, c)
	if len(f.x.queue) != 3 || f.x.queue[0].request.Kind != "migrate" || f.x.queue[1].request.Kind != "migrate" || f.x.queue[2].request.Kind != "map" {
		t.Fatal("original PPC fixture is not migration/migration/map")
	}
	ids := []string{f.x.queue[0].request.ID, f.x.queue[1].request.ID, f.x.queue[2].request.ID}
	f.run()
	h := f.p.MigrationEpochs.History()
	if len(h) != 2 {
		t.Fatal("real copy count", len(h))
	}
	if h[0].Token.RequestID != ids[0] || h[1].Token.RequestID != ids[1] || h[0].Times["complete"] > h[1].Times["admitted"] {
		t.Fatal("physical migrations reordered or overlapped", h)
	}
	mapDone := -1.0
	dec := json.NewDecoder(&f.audit)
	for dec.More() {
		var a struct {
			Stage   string
			TimeS   float64
			Request *struct{ ID string }
		}
		if err := dec.Decode(&a); err != nil {
			t.Fatal(err)
		}
		if a.Stage == "confirmed" && a.Request.ID == ids[2] {
			mapDone = a.TimeS
		}
	}
	if !(mapDone >= 0 && mapDone < h[0].Times["complete"]) {
		t.Fatalf("independent PTE held behind unadmittable migration: mapDone=%.0fns firstCopyFinish=%.0fns", mapDone*1e9, h[0].Times["complete"]*1e9)
	}
	for i, a := range f.pages {
		if h[i].Bytes != 4096 || !h[i].SourceReleased || !h[i].SourceRetired || h[i].Token.SourceGPU != 1 || h[i].Token.DestinationGPU != 2 {
			t.Fatal("native identity/release", h[i])
		}
		actual := make([]byte, 4096)
		f.p.Driver.EnqueueMemCopyD2H(q, actual, a)
		f.p.Driver.TickLater(f.p.Engine.CurrentTime())
		f.check(f.p.Engine.Run())
		if q.NumCommand() != 0 || !bytes.Equal(actual, images[i]) {
			t.Fatal("native image mismatch", i)
		}
	}
}

func TestP10PIndependentMappingDoesNotBlockMigrationAdmission(t *testing.T) {
	f := deferredFixture(t, true)
	f.check(f.p.EnableMigrationLifecycle())
	f.check(f.p.EnablePageSelective())
	f.x.cfg.AllowMigration = true
	image := make([]byte, 4096)
	for i := range image {
		image[i] = byte(i*11 + 17)
	}
	q := f.p.Driver.CreateCommandQueue(f.ctx)
	f.p.Driver.EnqueueMemCopyH2D(q, f.pages[0], image)
	f.p.Driver.TickLater(0)
	f.check(f.p.Engine.Run())
	src := mmp.Source{GPU: 2, CU: 0, PID: uint64(f.ctx.ProcessID())}
	gpu := 2
	_, err := f.c.Observe(estimator.Observation{Page: estimator.Page{PID: src.PID, GPU: 2, VPN: uint64(f.train[1]) / 4096}, Origin: src, Cause: f.cause(), Delta: 64, Owner: &gpu, Label: mmp.SyntheticThreshold})
	f.check(err)
	f.trigger(3, f.pages[1])
	f.trigger(2, f.pages[0])
	if len(f.x.queue) != 2 || f.x.queue[0].request.Kind != "map" || f.x.queue[1].request.Kind != "migrate" {
		t.Fatal("original PPC proposal fixture")
	}
	mapID, moveID := f.x.queue[0].request.ID, f.x.queue[1].request.ID
	f.run()
	dec := json.NewDecoder(&f.audit)
	mapDone, moveIssued := -1.0, -1.0
	for dec.More() {
		var a struct {
			Stage   string
			TimeS   float64
			Request *struct{ ID string }
		}
		if err := dec.Decode(&a); err != nil {
			t.Fatal(err)
		}
		if a.Stage == "confirmed" && a.Request.ID == mapID {
			mapDone = a.TimeS
		}
		if a.Stage == "issued" && a.Request.ID == moveID {
			moveIssued = a.TimeS
		}
	}
	if !(moveIssued >= 0 && moveIssued < mapDone) {
		t.Fatal("native migration admission held for unrelated PTE ACK", moveIssued, mapDone)
	}
	h := f.p.MigrationEpochs.History()
	if len(h) != 1 || h[0].Token.RequestID != moveID || h[0].Bytes != 4096 || !h[0].SourceRetired || !h[0].SourceReleased {
		t.Fatal("real native copy/release proof", h)
	}
	out := make([]byte, 4096)
	f.p.Driver.EnqueueMemCopyD2H(q, out, f.pages[0])
	f.p.Driver.TickLater(f.p.Engine.CurrentTime())
	f.check(f.p.Engine.Run())
	if q.NumCommand() != 0 || !bytes.Equal(out, image) {
		t.Fatal("native destination image")
	}
	if f.x.queuedMaps != 0 || f.x.physical != nil {
		t.Fatal("native admission correlation not retired")
	}
}
