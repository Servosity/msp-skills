// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"acronis-pp-cli/internal/store"
)

// Issue #783: a large partner's sync never finished cleanly, so every rollup
// refused. These pin the four causes.

type fake783 struct {
	get   func(path string, params map[string]string) (json.RawMessage, error)
	calls []map[string]string
}

func (f *fake783) RateLimit() float64 { return 0 }
func (f *fake783) Get(_ context.Context, path string, params map[string]string) (json.RawMessage, error) {
	cp := map[string]string{"_path": path}
	for k, v := range params {
		cp[k] = v
	}
	f.calls = append(f.calls, cp)
	return f.get(path, params)
}

func open783(t *testing.T) *store.Store {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "d.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.UpsertTenants(json.RawMessage(`{"id":"t1","name":"T1","kind":"customer"}`)); err != nil {
		t.Fatal(err)
	}
	return db
}

func dep783(t *testing.T, name string) dependentResourceDef {
	for _, d := range dependentResourceDefs() {
		if d.Name == name {
			return d
		}
	}
	t.Fatalf("no dependent %s", name)
	return dependentResourceDef{}
}

func offeringItems783(n int) string {
	var items []string
	for i := 0; i < n; i++ {
		items = append(items, fmt.Sprintf(`{"name":"oi%d","tenant_id":"t1","edition":"x","application_id":"a","status":1}`, i))
	}
	return `[` + strings.Join(items, ",") + `]`
}

func TestIssue783UsersAreStoredFromBareUUIDs(t *testing.T) {
	db := open783(t)
	var ids []string
	for i := 0; i < 150; i++ {
		ids = append(ids, fmt.Sprintf(`"%08d-8950-4804-8827-c6d78388e5b6"`, i))
	}
	f := &fake783{get: func(string, map[string]string) (json.RawMessage, error) {
		return json.RawMessage(`{"items":[` + strings.Join(ids, ",") + `]}`), nil
	}}
	var ev bytes.Buffer
	res := syncDependentResource(context.Background(), f, db, dep783(t, "users"), "", true, 0, false, true, nil, &ev, 1)
	if res.Err != nil || res.Warn != nil || res.Count != 150 {
		t.Fatalf("users: count=%d err=%v warn=%v events=%s", res.Count, res.Err, res.Warn, ev.String())
	}
	var n int
	if err := db.DB().QueryRow(`SELECT COUNT(*) FROM users WHERE tenants_id='t1'`).Scan(&n); err != nil || n != 150 {
		t.Fatalf("users rows for t1 = %d (%v), want 150", n, err)
	}
	if _, sent := f.calls[0]["limit"]; sent {
		t.Fatalf("users is unpaginated; sent params %v", f.calls[0])
	}
}

func TestIssue783OfferingItemsFullListIsComplete(t *testing.T) {
	db := open783(t)
	f := &fake783{get: func(string, map[string]string) (json.RawMessage, error) {
		return json.RawMessage(`{"items":` + offeringItems783(150) + `,"paging":{},"timestamp":"2026-01-01"}`), nil
	}}
	var ev bytes.Buffer
	res := syncDependentResource(context.Background(), f, db, dep783(t, "offering_items"), "", true, 0, false, true, nil, &ev, 1)
	if res.Err != nil || res.Warn != nil || res.Count != 150 || strings.Contains(ev.String(), "pagination_cursor_missing") {
		t.Fatalf("offering_items: count=%d err=%v warn=%v events=%s", res.Count, res.Err, res.Warn, ev.String())
	}
	if len(f.calls) != 1 || f.calls[0]["edition"] != "*" {
		t.Fatalf("want one request for every edition, got %v", f.calls)
	}
	if _, sent := f.calls[0]["limit"]; sent {
		t.Fatalf("offering_items is unpaginated; sent params %v", f.calls[0])
	}
}

func TestIssue783UnpagedListNamingACursorIsRefused(t *testing.T) {
	db := open783(t)
	f := &fake783{get: func(string, map[string]string) (json.RawMessage, error) {
		return json.RawMessage(`{"items":` + offeringItems783(3) + `,"paging":{"cursors":{"after":"next-page"}}}`), nil
	}}
	var ev bytes.Buffer
	res := syncDependentResource(context.Background(), f, db, dep783(t, "offering_items"), "", true, 0, false, true, nil, &ev, 1)
	if res.Err == nil || !strings.Contains(ev.String(), `"event":"sync_error"`) {
		t.Fatalf("want a failed resource with a sync_error event; err=%v warn=%v events=%s", res.Err, res.Warn, ev.String())
	}
}

func TestIssue783UnpagedListAnyContinuationIsRefused(t *testing.T) {
	for _, body := range []string{
		`{"items":["00000001-8950-4804-8827-c6d78388e5b6"],"next_cursor":"page2"}`,
		`{"items":["00000001-8950-4804-8827-c6d78388e5b6"],"has_more":true,"next":"page2"}`,
		`{"items":["00000001-8950-4804-8827-c6d78388e5b6"],"paging":{"cursors":{"after":"page2"}}}`,
		// An empty cursor in one place never cancels a continuation in another.
		`{"items":["00000001-8950-4804-8827-c6d78388e5b6"],"paging":{"cursors":{}},"cursors":{"after":"page2"}}`,
		`{"items":["00000001-8950-4804-8827-c6d78388e5b6"],"paging":{"cursors":{}},"next_cursor":"page2"}`,
		`{"items":["00000001-8950-4804-8827-c6d78388e5b6"],"paging":{"cursors":{},"hasMore":true}}`,
		`{"items":["00000001-8950-4804-8827-c6d78388e5b6"],"links":{"next":"https://x/next"}}`,
		`{"items":["00000001-8950-4804-8827-c6d78388e5b6"],"paging":{"cursors":{}},"next_url":"/api/2/tenants/t1/users?after=page2"}`,
		`{"items":["00000001-8950-4804-8827-c6d78388e5b6"],"paging":{"cursors":{}},"end_cursor":"page2"}`,
		`{"items":["00000001-8950-4804-8827-c6d78388e5b6"],"paging":{"cursors":{}},"_links":{"next":{"href":"/page2"}}}`,
		`{"items":["00000001-8950-4804-8827-c6d78388e5b6"],"pageInfo":{"hasNextPage":true,"endCursor":"c2"}}`,
		`{"items":["00000001-8950-4804-8827-c6d78388e5b6"],"meta":{"page":{"nextPageToken":"t2"}}}`,
		`{"items":["00000001-8950-4804-8827-c6d78388e5b6"],"paging":{"cursors":{},"links":[{"next_cursor":"page2"}]}}`,
		`{"items":["00000001-8950-4804-8827-c6d78388e5b6"],"a":{"b":{"c":{"d":{"e":{"f":{"g":{"after":"deep"}}}}}}}}`,
		`{"items":["00000001-8950-4804-8827-c6d78388e5b6"],"paging":{"cursors":{}},"next_cursor":"page2","meta":{"n":1e400}}`,
		`{"items":["00000001-8950-4804-8827-c6d78388e5b6"],"paging":{"cursors":{}},"next_cursor":1e-400}`,
		`{"items":["00000001-8950-4804-8827-c6d78388e5b6"],"cursor":-0.0001}`,
	} {
		db := open783(t)
		f := &fake783{get: func(string, map[string]string) (json.RawMessage, error) { return json.RawMessage(body), nil }}
		var ev bytes.Buffer
		res := syncDependentResource(context.Background(), f, db, dep783(t, "users"), "", true, 0, false, true, nil, &ev, 1)
		if res.Err == nil {
			t.Fatalf("%s: a continuation on an unpaginated list was certified; warn=%v events=%s", body, res.Warn, ev.String())
		}
	}
	// A terminal page stays complete: no paging, or an empty cursors object.
	for _, body := range []string{
		`{"items":["00000001-8950-4804-8827-c6d78388e5b6"]}`,
		`{"items":["00000001-8950-4804-8827-c6d78388e5b6"],"paging":{"cursors":{}}}`,
		`{"items":["00000001-8950-4804-8827-c6d78388e5b6"],"paging":{"cursors":{"before":"p0"}},"has_more":false}`,
		`{"items":[{"name":"next","after":"x"}],"timestamp":"2026-01-01"}`,
		`{"items":["00000001-8950-4804-8827-c6d78388e5b6"],"_links":{"self":{"href":"/users"},"prev":{"href":"/p0"}},"next":null,"has_more":false}`,
		`{"items":["00000001-8950-4804-8827-c6d78388e5b6"],"has_more":0,"next_cursor":""}`,
	} {
		db := open783(t)
		f := &fake783{get: func(string, map[string]string) (json.RawMessage, error) { return json.RawMessage(body), nil }}
		res := syncDependentResource(context.Background(), f, db, dep783(t, "users"), "", true, 0, false, true, nil, &bytes.Buffer{}, 1)
		if res.Err != nil || res.Warn != nil {
			t.Fatalf("%s: terminal page refused: err=%v warn=%v", body, res.Err, res.Warn)
		}
	}
}

func TestIssue783EveryFailedParentEmitsSyncError(t *testing.T) {
	for name, c := range map[string]struct{ dep, body string }{
		"malformed page":          {"users", `{"items":["00000001-8950-4804-8827-c6d78388e5b6"],"paging":{"cursors":{"after":null}}}`},
		"has_more without cursor": {"usages", `{"items":[{"application_id":"a","name":"n","edition":"e","value":1}],"has_more":true}`},
	} {
		db := open783(t)
		f := &fake783{get: func(string, map[string]string) (json.RawMessage, error) { return json.RawMessage(c.body), nil }}
		var ev bytes.Buffer
		res := syncDependentResource(context.Background(), f, db, dep783(t, c.dep), "", true, 0, false, true, nil, &ev, 1)
		if res.Err == nil || !strings.Contains(ev.String(), `"event":"sync_error"`) {
			t.Fatalf("%s: want a failure with sync_error; err=%v warn=%v events=%s", name, res.Err, res.Warn, ev.String())
		}
	}
}

func TestIssue783FailedDependentNamesItsReason(t *testing.T) {
	db := open783(t)
	// Items the store cannot key: the resource fails, and says why.
	f := &fake783{get: func(string, map[string]string) (json.RawMessage, error) {
		return json.RawMessage(`{"items":[1,2]}`), nil
	}}
	var ev bytes.Buffer
	res := syncDependentResource(context.Background(), f, db, dep783(t, "users"), "", true, 0, false, true, nil, &ev, 1)
	if res.Err == nil {
		t.Fatalf("want users to fail on unkeyable items; events=%s", ev.String())
	}
	if !strings.Contains(ev.String(), `"event":"sync_error"`) {
		t.Fatalf("failed users resource emitted no sync_error: %s", ev.String())
	}
}

func TestIssue783ActivitiesTimeoutRetriesWithSmallerPage(t *testing.T) {
	db := open783(t)
	f := &fake783{get: func(_ string, params map[string]string) (json.RawMessage, error) {
		if params["limit"] != "25" {
			return nil, fmt.Errorf("GET /api/task_manager/v2/activities: %w", context.DeadlineExceeded)
		}
		return json.RawMessage(`{"items":[{"id":"a1","tenant_id":"t1"}],"cursors":{}}`), nil
	}}
	var ev bytes.Buffer
	res := syncResource(context.Background(), f, db, "task-manager-v2-activities", "", true, 0, false, false, nil, &ev)
	if res.Err != nil || res.Count != 1 {
		t.Fatalf("activities: count=%d err=%v events=%s", res.Count, res.Err, ev.String())
	}
	if got := strings.Count(ev.String(), "page_timeout_retry"); got != 2 {
		t.Fatalf("want 2 shrink retries (100->50->25), got %d: %s", got, ev.String())
	}

	// A timeout that persists down to the floor still fails the resource.
	f2 := &fake783{get: func(string, map[string]string) (json.RawMessage, error) {
		return nil, fmt.Errorf("GET: %w", context.DeadlineExceeded)
	}}
	res = syncResource(context.Background(), f2, db, "task-manager-v2-activities", "", true, 0, false, false, nil, &bytes.Buffer{})
	if res.Err == nil || len(f2.calls) != 5 { // 100, 50, 25, 12, 10
		t.Fatalf("want failure after 5 attempts; err=%v calls=%d", res.Err, len(f2.calls))
	}

	// A page that answers only at the floor of 10 completes.
	f3 := &fake783{get: func(_ string, params map[string]string) (json.RawMessage, error) {
		if params["limit"] != "10" {
			return nil, fmt.Errorf("GET: %w", context.DeadlineExceeded)
		}
		return json.RawMessage(`{"items":[{"id":"a1","tenant_id":"t1"}],"cursors":{}}`), nil
	}}
	if res = syncResource(context.Background(), f3, db, "task-manager-v2-activities", "", true, 0, false, false, nil, &bytes.Buffer{}); res.Err != nil {
		t.Fatalf("floor of 10 never tried: %v", res.Err)
	}
	// A cancelled context never retries.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok := acronisActivitiesShrink(ctx, "task-manager-v2-activities", context.DeadlineExceeded, 100); ok {
		t.Fatal("cancelled context must not retry")
	}

	// Other resources never retry on a timeout here.
	if _, ok := acronisActivitiesShrink(context.Background(), "task-manager", context.DeadlineExceeded, 100); ok {
		t.Fatal("task-manager must not shrink")
	}
}

func TestIssue783RollupGateReadsOnlyWhatItNeeds(t *testing.T) {
	db := open783(t)
	if err := acronisRequireCompleteMirror(db, "task-manager"); err == nil {
		t.Fatal("no sync recorded: rollup must refuse")
	}
	// The reporter's run: everything clean except users and activities
	// (failed) and offering_items (warned).
	if err := acronisSetMirrorState(db, false); err != nil {
		t.Fatal(err)
	}
	if err := acronisSetMirrorState(db, false, "tenants", "agent-manager", "task-manager", "clients", "usages"); err != nil {
		t.Fatal(err)
	}
	for _, needs := range [][]string{{"task-manager"}, {}, {"usages"}} {
		if err := acronisRequireCompleteMirror(db, needs...); err != nil {
			t.Fatalf("needs %v: %v", needs, err)
		}
	}
	err := acronisRequireCompleteMirror(db, "task-manager", "users", "offering_items")
	if err == nil || !strings.Contains(err.Error(), "users, offering_items") {
		t.Fatalf("want refusal naming users, offering_items; got %v", err)
	}
	// A binary that predates the per-resource record resets only the state row
	// (UPDATE complete=0) when its sync starts, then rewrites the tables. The
	// record left behind must not vouch for them.
	if _, err := db.DB().Exec(`INSERT INTO acronis_mirror_state(id,complete) VALUES(1,0) ON CONFLICT(id) DO UPDATE SET complete=excluded.complete`); err != nil {
		t.Fatal(err)
	}
	if err := acronisRequireCompleteMirror(db, "task-manager"); err == nil {
		t.Fatal("a stale per-resource record outlived an older binary's sync")
	}
	if err := acronisSetMirrorState(db, false, "tenants", "agent-manager", "task-manager"); err != nil {
		t.Fatal(err)
	}
	// The next sync clears the record before it writes anything.
	if err := acronisSetMirrorState(db, false); err != nil {
		t.Fatal(err)
	}
	if err := acronisRequireCompleteMirror(db, "task-manager"); err == nil {
		t.Fatal("cleared record must refuse")
	}
	// A wholly clean run satisfies every rollup.
	if err := acronisSetMirrorState(db, true, "tenants"); err != nil {
		t.Fatal(err)
	}
	if err := acronisRequireCompleteMirror(db, "users", "offering_items"); err != nil {
		t.Fatalf("complete mirror: %v", err)
	}
}

// usages drift compares stored snapshots, so a failed current usages sync must
// not block it; usages snapshot reads current usages, so it must.
func TestIssue783DriftReadsSnapshotsNotCurrentUsages(t *testing.T) {
	db := newNovelTestStore(t)
	seedTenant(t, db, "t1", "Acme Corp", "customer", "")
	mustExec(t, db, `INSERT INTO usages(id, tenants_id, data) VALUES(?,?,?)`, "u1", "t1", `{"name":"backup_storage","value":10}`)
	_, _ = captureUsageSnapshot(db, "2026-05-01")
	mustExec(t, db, `UPDATE usages SET data=? WHERE id=?`, `{"name":"backup_storage","value":25}`, "u1")
	_, _ = captureUsageSnapshot(db, "2026-05-28")
	// The last full sync: everything clean except usages.
	if err := acronisSetMirrorState(db, false); err != nil {
		t.Fatal(err)
	}
	if err := acronisSetMirrorState(db, false, "tenants", "agent-manager", "task-manager"); err != nil {
		t.Fatal(err)
	}
	drift := newNovelUsagesDriftCmd(&rootFlags{asJSON: true})
	drift.SetOut(&bytes.Buffer{})
	drift.SetArgs([]string{"--db", dbPathOf(t, db), "--from", "2026-05-01", "--to", "2026-05-28"})
	if err := drift.Execute(); err != nil {
		t.Fatalf("drift refused on stored snapshots: %v", err)
	}
	snap := newNovelUsagesSnapshotCmd(&rootFlags{asJSON: true})
	snap.SetOut(&bytes.Buffer{})
	snap.SetErr(&bytes.Buffer{})
	snap.SetArgs([]string{"--db", dbPathOf(t, db)})
	if err := snap.Execute(); err == nil || !strings.Contains(err.Error(), "usages") {
		t.Fatalf("snapshot must refuse an unclean usages sync, got %v", err)
	}
}

// One response is the whole list for an unpaginated dependent, so a page cap
// never makes it incomplete.
func TestIssue783UnpagedListIsCompleteUnderPageCap(t *testing.T) {
	db := open783(t)
	f := &fake783{get: func(string, map[string]string) (json.RawMessage, error) {
		return json.RawMessage(`{"items":["00000001-8950-4804-8827-c6d78388e5b6"]}`), nil
	}}
	var ev bytes.Buffer
	res := syncDependentResource(context.Background(), f, db, dep783(t, "users"), "", true, 1, false, true, nil, &ev, 1)
	if res.Err != nil || res.Warn != nil || strings.Contains(ev.String(), "max_pages_cap") {
		t.Fatalf("--max-pages 1 marked a whole unpaginated list incomplete: err=%v warn=%v events=%s", res.Err, res.Warn, ev.String())
	}
}
