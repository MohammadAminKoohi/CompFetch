package vm

import (
	"encoding/json"
	"testing"
)

func unifiedVisibility(t *testing.T) (PageTable, *DemandVisibility, *MigrationEpochs) {
	t.Helper()
	pt := NewPageTable(12)
	pt.Insert(Page{PID: 1, VAddr: 4096, PAddr: 1<<32 + 4096, PageSize: 4096, DeviceID: 1, Valid: true, Unified: true})
	cfg := DefaultDemandVisibilityConfig(2)
	// Failing-first capability assertion also compiles before the opt-in field.
	if err := json.Unmarshal([]byte(`{"UnifiedEpochs":true}`), &cfg); err != nil {
		t.Fatal(err)
	}
	v, err := NewDemandVisibility(pt, cfg)
	if err != nil {
		t.Fatal(err)
	}
	m, err := NewMigrationEpochs(pt, DefaultMigrationConfig(2))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = v.RegisterPage(1, 4096, true); err != nil {
		t.Fatalf("unified opt-in registration unavailable: %v", err)
	}
	return pt, v, m
}

func finishUnifiedUnit(t *testing.T, m *MigrationEpochs, token MigrationToken) MigrationSnapshot {
	t.Helper()
	if err := m.BindProtocol(token, "actual-unit-parent"); err != nil {
		t.Fatal(err)
	}
	if err := m.Reserve(token, Page{PID: 1, VAddr: 4096, PAddr: 2<<32 + 4096, PageSize: 4096, DeviceID: 2, Unified: true, Valid: true}, 2); err != nil {
		t.Fatal(err)
	}
	if err := m.StartSynchronization(token); err != nil {
		t.Fatal(err)
	}
	for i, s := range []string{"drained", "invalidated", "copy_started", "copy_complete", "gpu_restarted", "rdma_restarted"} {
		n := uint64(0)
		if s == "copy_complete" {
			n = 4096
		}
		if err := m.Advance(token, s, float64(i+3), n); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := m.Commit(token, 9); err != nil {
		t.Fatal(err)
	}
	s, err := m.Finish(token, 10)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestP8SUnifiedVisibilityClosesAndReopens(t *testing.T) {
	pt, v, m := unifiedVisibility(t)
	q := &TranslationReq{PID: 1, VAddr: 4096, DeviceID: 2}
	q.ID = "first"
	state, proof := v.Admit(q)
	if state != "pending" || proof == nil {
		t.Fatal(state, proof)
	}
	for i := 0; i < 32; i++ {
		v.Tick()
	}
	_, grant, _ := v.Next()
	if !v.Validate(q, grant.Token) {
		t.Fatal("Ready grant missing")
	}
	old := *grant.Token
	token, err := m.Begin(1, 4096, 2, "move", 1)
	if err != nil {
		t.Fatal(err)
	}
	if v.Validate(q, &old) {
		t.Fatal("old Ready remains usable during migration")
	}
	second := *q
	second.ID = "wait-during-copy"
	state, _ = v.Admit(&second)
	if state != "pending" {
		t.Fatal("waiter not retained", state)
	}
	for i := 0; i < 40; i++ {
		v.Tick()
	}
	if req, _, _ := v.Next(); req != nil {
		t.Fatal("grant escaped before copy/commit")
	}
	finishUnifiedUnit(t, m, token)
	for i := 0; i < 32; i++ {
		v.Tick()
	}
	req, next, _ := v.Next()
	if req == nil || req.ID != second.ID || !v.Validate(&second, next.Token) || v.Validate(q, &old) {
		t.Fatal("bad reopened grant", req, next)
	}
	p, b, _ := LookupPageBinding(pt, 1, 4096)
	if p.DeviceID != 2 || !p.IsPinned || p.IsMigrating || b.Version != 2 {
		t.Fatal(p, b)
	}
	if req, _, _ := v.Next(); req != nil {
		t.Fatal("duplicate waiter completion")
	}
}

func TestP8SPendingGrantAndAbort(t *testing.T) {
	_, v, m := unifiedVisibility(t)
	q := &TranslationReq{PID: 1, VAddr: 4096, DeviceID: 2}
	q.ID = "pending-before-admission"
	v.Admit(q)
	token, err := m.Begin(1, 4096, 2, "reject-before-controls", 1)
	if err != nil {
		t.Fatal(err)
	}
	if err = m.Abort(token, "preflight rejection", 2); err != nil {
		t.Fatal(err)
	}
	if _, err = m.Finish(token, 3); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 32; i++ {
		v.Tick()
	}
	req, p, _ := v.Next()
	if req == nil || req.ID != q.ID || p.Token.Owner != 1 || !v.Validate(q, p.Token) {
		t.Fatal("abort lost original source/waiter", req, p)
	}
}

func TestP8SPendingDemandMapAndStaleGrant(t *testing.T) {
	_, v, m := unifiedVisibility(t)
	q := &TranslationReq{PID: 1, VAddr: 4096, DeviceID: 2}
	q.ID = "demand-before"
	_, oldFault := v.Admit(q)
	mapReq := *q
	mapReq.ID = "proactive-before"
	mapReq.PolicyAction = mapReq.ID
	v.Admit(&mapReq)
	token, err := m.Begin(1, 4096, 2, "native-move", 1)
	if err != nil {
		t.Fatal(err)
	}
	other := *q
	other.ID = "another-waiter"
	v.Admit(&other)
	wrong := other
	wrong.PID = 2
	wrong.ID = "wrong-process"
	if state, _ := v.Admit(&wrong); state != "failure" {
		t.Fatal("wrong process queued")
	}
	finishUnifiedUnit(t, m, token)
	for i := 0; i < 32; i++ {
		v.Tick()
	}
	req, p, first := v.Next()
	if req == nil || req.ID != q.ID || !first || p.Previous == nil || *p.Previous != *oldFault.Token || p.ValidateEpochEvidence(10) != nil || !v.Validate(q, p.Token) {
		t.Fatal("pending demand failed epoch bridge", req, p)
	}
	if v.Validate(q, oldFault.Token) {
		t.Fatal("late old grant accepted")
	}
	req, p, _ = v.Next()
	if req == nil || req.ID != mapReq.ID || p.Status != "stale_pending_proactive_mapping" || p.Token != nil {
		t.Fatal("stale proactive request falsely succeeded", req, p)
	}
	req, p, _ = v.Next()
	if req == nil || req.ID != other.ID || !v.Validate(&other, p.Token) {
		t.Fatal("second waiter lost", req, p)
	}
	if q, _, _ := v.Next(); q != nil || v.Snapshot().Waiters != 0 {
		t.Fatal("duplicate/missing completions")
	}
}

func TestP8SPIDAndColdAllocationReuse(t *testing.T) {
	pt, v, m := unifiedVisibility(t)
	old := v.Snapshot().Tokens[0]
	wrong := &TranslationReq{PID: 2, VAddr: 4096, DeviceID: 2}
	wrong.ID = "wrong-process"
	if state, _ := v.Admit(wrong); state != "failure" {
		t.Fatal("PID collision granted")
	}
	// A fresh cold instance is needed: admitting any request seals the service.
	pt, v, m = unifiedVisibility(t)
	old = v.Snapshot().Tokens[0]
	if err := v.ResetProcess(1); err != nil {
		t.Fatal(err)
	}
	p, _, _ := LookupPageBinding(pt, 1, 4096)
	pt.Remove(1, 4096)
	pt.Insert(p)
	next, err := v.RegisterPage(1, 4096, true)
	if err != nil {
		t.Fatal(err)
	}
	if next.Allocation == old.Allocation || next.Generation == old.Generation || next.Incarnation == old.Incarnation {
		t.Fatal("cold ABA identity reused")
	}
	if v.Validate(&TranslationReq{PID: 1, VAddr: 4096, DeviceID: 1}, &old) {
		t.Fatal("old lifetime granted")
	}
	if _, err = m.Finish(MigrationToken{PID: 1, VAddr: 4096, Allocation: old.Allocation}, 1); err == nil {
		t.Fatal("stale old completion accepted")
	}
}

// A policy request admitted AFTER ownership commit carries the current lifetime,
// even if it joins an older demand's retained/restarted native PTE service.
func TestP10PPostCommitProactiveJoinKeepsOwnLifetime(t *testing.T) {
	_, v, m := unifiedVisibility(t)
	token, err := m.Begin(1, 4096, 2, "move-before-join", 1)
	if err != nil {
		t.Fatal(err)
	}
	demand := &TranslationReq{PID: 1, VAddr: 4096, DeviceID: 1}
	demand.ID = "old-owner-demand-during-copy"
	if state, _ := v.Admit(demand); state != "pending" {
		t.Fatal(state)
	}
	finishUnifiedUnit(t, m, token)
	post := &TranslationReq{PID: 1, VAddr: 4096, DeviceID: 1, PolicyAction: "post-commit-policy"}
	post.ID = post.PolicyAction
	before := v.ProactiveServices
	if state, _ := v.Admit(post); state != "pending" {
		t.Fatal("post-commit join", state)
	}
	if v.ProactiveServices != before {
		t.Fatal("demand join fabricated new PTE service")
	}
	for i := 0; i < 32; i++ {
		v.Tick()
	}
	q, p, _ := v.Next()
	if q != demand || !v.Validate(demand, p.Token) {
		t.Fatal("real pending demand lost current mapping", q, p)
	}
	q, p, _ = v.Next()
	if q != post || p.Status != "ready_grant" || p.Token == nil || p.Token.Mapping != 2 || p.Token.Owner != 2 || !v.Validate(post, p.Token) || p.ValidateEpochEvidence(10) != nil {
		t.Fatal("valid new-generation PTE inherited old demand lifetime", q, p)
	}
	if q, _, _ := v.Next(); q != nil || v.Snapshot().Waiters != 0 {
		t.Fatal("join duplicate or missing completion")
	}
}

func TestP10PMixedPTEGenerationsShareOnlyTimedService(t *testing.T) {
	pt := NewPageTable(12)
	pt.Insert(Page{PID: 1, VAddr: 4096, PAddr: 1<<32 + 4096, PageSize: 4096, DeviceID: 1, Valid: true, Unified: true})
	cfg := DefaultDemandVisibilityConfig(4)
	cfg.UnifiedEpochs = true
	v, err := NewDemandVisibility(pt, cfg)
	if err != nil {
		t.Fatal(err)
	}
	m, err := NewMigrationEpochs(pt, DefaultMigrationConfig(4))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = v.RegisterPage(1, 4096, true); err != nil {
		t.Fatal(err)
	}
	demand := &TranslationReq{PID: 1, VAddr: 4096, DeviceID: 3}
	demand.ID = "original-demand"
	old := *demand
	old.ID = "old-lifetime-PTE"
	old.PolicyAction = old.ID
	if state, _ := v.Admit(demand); state != "pending" {
		t.Fatal(state)
	}
	if state, _ := v.Admit(&old); state != "pending" {
		t.Fatal(state)
	}
	token, err := m.Begin(1, 4096, 2, "real-unit-epoch", 1)
	if err != nil {
		t.Fatal(err)
	}
	finishUnifiedUnit(t, m, token)
	next := old
	next.ID = "new-lifetime-PTE"
	next.PolicyAction = next.ID
	if state, _ := v.Admit(&next); state != "pending" {
		t.Fatal(state)
	}
	if state, _ := v.Admit(&next); state != "pending" {
		t.Fatal("duplicate changed state", state)
	}
	// Inherit actual shared-service progress; joining does not reset or erase it.
	for i := 0; i < 31; i++ {
		v.Tick()
	}
	if q, _, _ := v.Next(); q != nil {
		t.Fatal("joined service completed prematurely")
	}
	v.Tick()
	q, p, _ := v.Next()
	if q != demand || !v.Validate(demand, p.Token) {
		t.Fatal("demand not preserved", q, p)
	}
	q, p, _ = v.Next()
	if q != &old || p.Status != "stale_pending_proactive_mapping" || p.Token != nil {
		t.Fatal("old-generation PTE incorrectly revived", q, p)
	}
	q, p, _ = v.Next()
	if q != &next || p.Status != "ready_grant" || p.Token == nil || p.Token.Mapping != 2 || !v.Validate(&next, p.Token) || p.ValidateEpochEvidence(10) != nil {
		t.Fatal("new-generation join rejected", q, p)
	}
	if q, _, _ := v.Next(); q != nil || v.Snapshot().Waiters != 0 || v.Completed != 3 || v.Failures != 1 || v.ProactiveServices != 0 {
		t.Fatal("logical completion/service accounting", q, v.Snapshot())
	}
}
