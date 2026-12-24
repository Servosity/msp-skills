// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"halopsa-pp-cli/internal/cliutil/testenv"
	"halopsa-pp-cli/internal/store"
)

type haloReviewPages struct {
	pages    []string
	requests []map[string]string
}

func (p *haloReviewPages) RateLimit() float64 { return 0 }
func (p *haloReviewPages) Get(_ context.Context, _ string, params map[string]string) (json.RawMessage, error) {
	p.requests = append(p.requests, params)
	if len(p.requests) > len(p.pages) {
		return nil, fmt.Errorf("unexpected request %d", len(p.requests))
	}
	return json.RawMessage(p.pages[len(p.requests)-1]), nil
}

func (p *haloReviewPages) GetWithHeaders(ctx context.Context, path string, params, headers map[string]string) (json.RawMessage, error) {
	return p.Get(ctx, path, params)
}

func TestHaloPruningRequiresCompleteEnumeration(t *testing.T) {
	for _, tc := range []struct {
		name, resource        string
		pages                 []string
		pin                   string
		limit, stored, cached int
		complete              bool
	}{
		// A list that ends short is read once more from page one (issue #795),
		// so its one row is written twice. It is still incomplete.
		{"empty contradicts total", "dashboard-links", []string{`{"items":[{"id":1}],"record_count":3}`, `{"items":[],"record_count":3}`, `{"items":[{"id":1}],"record_count":3}`, `{"items":[],"record_count":3}`}, "", 0, 2, 2, false},
		{"total missing from terminal page", "dashboard-links", []string{`{"items":[{"id":1}],"record_count":3}`, `{"items":[]}`, `{"items":[{"id":1}],"record_count":3}`, `{"items":[]}`}, "", 0, 2, 2, false},
		{"explicit end contradicts total", "dashboard-links", []string{`{"items":[{"id":1}],"record_count":3,"has_more":false}`}, "", 0, 1, 2, false},
		// The catch-up finds the row that was added. A count does not prove that
		// cached row 99 is gone, so it stays.
		{"catch-up does not prune", "dashboard-links", []string{`{"items":[{"id":1}],"record_count":2}`, `{"items":[],"record_count":2}`, `{"items":[{"id":2},{"id":1}],"record_count":2}`}, "", 0, 3, 3, true},
		{"overlap with complete coverage", "dashboard-links", []string{`{"items":[{"id":1},{"id":2}],"record_count":3}`, `{"items":[{"id":2},{"id":3}],"record_count":3}`}, "", 0, 4, 3, true},
		{"late nested total", "dashboard-links", []string{`{"items":[{"id":1}],"has_more":true}`, `{"items":[{"id":2}],"has_more":false,"meta":{"total":3}}`}, "", 0, 2, 3, false},
		{"mixed shapes without total", "dashboard-links", []string{`{"items":[{"id":1},4,"bad",null,["invalid"]]}`}, "", 0, 1, 2, false},
		{"explicit more on short page", "dashboard-links", []string{`{"items":[{"id":1}],"has_more":true}`, `{"items":[{"id":2}],"has_more":false}`}, "", 0, 2, 2, true},
		{"pinned cap", "dashboard-links", []string{`{"items":[{"id":1}]}`}, "5", 1, 1, 2, false},
		{"pinned empty first page", "dashboard-links", []string{`{"items":[]}`}, "1", 1, 0, 1, false},
		{"genuinely empty", "dashboard-links", []string{`{"items":[],"record_count":0}`}, "", 0, 0, 0, true},
		{"singleton", "clients-me", []string{`{"id":8,"name":"me"}`}, "", 0, 1, 1, true},
		{"singleton fallback ID", "clients-me", []string{`{"name":"me"}`}, "", 0, 1, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := newSyncHintTestStore(t)
			if err := db.Upsert(tc.resource, "99", json.RawMessage(`{"id":99}`)); err != nil {
				t.Fatal(err)
			}
			params := &syncUserParams{}
			if tc.pin != "" {
				params.flatGlobal = map[string]string{"page_no": tc.pin}
			}
			api := &haloReviewPages{pages: tc.pages}
			result := syncResource(context.Background(), api, db, tc.resource, "", true, tc.limit, false, true, params, nil)
			if (result.Err != nil && !result.IntegrityFailure) || result.Count != tc.stored || (result.Warn == nil && result.Err == nil) != tc.complete || len(api.requests) != len(tc.pages) {
				t.Fatalf("result=%+v requests=%v", result, api.requests)
			}
			count, err := db.Count(tc.resource)
			if err != nil || count != tc.cached {
				t.Fatalf("cache count=%d want=%d err=%v", count, tc.cached, err)
			}
			_, at, cached, err := db.GetSyncState(tc.resource)
			if err != nil || at.IsZero() == tc.complete || cached != tc.cached {
				t.Fatalf("watermark=%v complete=%v count=%d want=%d err=%v", at, tc.complete, cached, tc.cached, err)
			}
		})
	}
}

func TestHaloCheckpointBindsCursorToSinceWindow(t *testing.T) {
	for _, second := range []string{"2026-10-01", "2026-11-01"} {
		db := newSyncHintTestStore(t)
		run := func(since, page string) string {
			t.Helper()
			api := &haloReviewPages{pages: []string{page}}
			r := syncResource(context.Background(), api, db, "appointment", since, false, 1, false, false, &syncUserParams{}, nil)
			if r.Err != nil || r.Warn != nil || len(api.requests) != 1 {
				t.Fatalf("%+v %v", r, api.requests)
			}
			return api.requests[0]["page_no"]
		}
		first := run("2026-10-01", `{"items":[{"id":1}],"record_count":2}`)
		next := run(second, `{"items":[{"id":2}],"has_more":false}`)
		want := "2"
		if second != "2026-10-01" {
			want = "1"
		}
		if first != "1" || next != want {
			t.Fatalf("since %q: pages %q then %q, want 1 then %s", second, first, next, want)
		}
	}
}

func TestHaloEnvelopeAndForbiddenSummary(t *testing.T) {
	items, _, _ := extractPageItems(json.RawMessage(`{"items":[],"data":{"rows":[{"id":55}]}}`), "page_no")
	if len(items) != 1 || string(items[0]) != `{"id":55}` {
		t.Fatalf("lost nested rows: %s", items)
	}
	for _, raw := range []string{`{"ok":null}`, `{"success":"false"}`} {
		if responseDeclaresFailure(json.RawMessage(raw)) {
			t.Fatalf("invalid failure signal: %s", raw)
		}
	}
	if !responseDeclaresFailure(json.RawMessage(`{"success":null,"ok":false}`)) {
		t.Fatal("ignored explicit failure")
	}
	db := newSyncHintTestStore(t)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	out := &syncOutcomes{}
	out.note(db, syncResult{Resource: "actions", ForbiddenKey: "actions"}, false)
	if !strings.Contains(out.summaryJSON(), `"forbidden_mark_failures":["actions"]`) {
		t.Fatalf("missing persistence warning: %s", out.summaryJSON())
	}
}

func TestHaloStrictSyncSummaryStreams(t *testing.T) {
	home := testenv.Isolate(t)
	t.Setenv("HALOPSA_BASE_URL", "http://127.0.0.1:1")
	cmd := RootCmd()
	var out, events bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&events)
	cmd.SetArgs([]string{"sync", "--resources", "nonexistent-fixture-resource", "--strict", "--json", "--no-learn", "--db", filepath.Join(home, "sync.db")})
	err := cmd.Execute()
	var summary struct {
		Errored int `json:"errored"`
	}
	if err == nil || json.Unmarshal(out.Bytes(), &summary) != nil || summary.Errored != 1 || !strings.Contains(events.String(), `"event":"sync_summary"`) {
		t.Fatalf("strict failure summary=%q events=%.300s err=%v", out.String(), events.String(), err)
	}
}

func TestHaloStrictSyncDistinctStorageCoverage(t *testing.T) {
	for _, capped := range []bool{false, true} {
		t.Run(fmt.Sprintf("capped=%t", capped), func(t *testing.T) {
			resource, endpoint := "dashboard-links", "/DashboardLinks"
			if capped {
				// Appointment also has a since filter. Its old watermark must not
				// change the unfiltered result window of the resumed full walk.
				resource, endpoint = "appointment", "/Appointment"
			}
			home := testenv.Isolate(t)
			path := filepath.Join(home, "sync.db")
			var mu sync.Mutex
			var pages []string
			repair := false
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				if req.Method != http.MethodGet || req.URL.Path != endpoint || req.URL.Query().Get("start_date") != "" {
					http.NotFound(w, req)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				page := req.URL.Query().Get("page_no")
				pages = append(pages, page)
				switch page {
				case "1":
					io.WriteString(w, `{"record_count":3,"items":[{"id":1},{"id":2}]}`)
				case "2":
					if repair {
						io.WriteString(w, `{"record_count":3,"items":[{"id":3}]}`)
					} else {
						io.WriteString(w, `{"record_count":3,"items":[{"id":2}]}`)
					}
				default:
					http.Error(w, "unexpected page", http.StatusBadRequest)
				}
			}))
			defer server.Close()
			t.Setenv("HALOPSA_BASE_URL", server.URL)
			t.Setenv("HALOPSA_TOKEN", "local-coverage-fixture")
			t.Setenv("HALOPSA_TENANT", "")
			t.Setenv("HALOPSA_DOMAIN", "")

			oldWatermark := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
			db, err := store.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := db.Upsert(resource, "99", json.RawMessage(`{"id":99}`)); err != nil {
				t.Fatal(err)
			}
			cfg, err := (&rootFlags{}).newClient()
			if err != nil {
				t.Fatal(err)
			}
			scope := haloRequestScope(resource, &syncUserParams{}, cfg)
			if _, _, _, err = db.BindSyncScope(resource, scope); err != nil {
				t.Fatal(err)
			}
			if err = db.SaveSyncStateAtInScope(resource, scope, "", 1, oldWatermark); err != nil {
				t.Fatal(err)
			}
			if err = db.Close(); err != nil {
				t.Fatal(err)
			}

			run := func(expectFailure bool, opts ...string) {
				t.Helper()
				cmd := RootCmd()
				var out, events bytes.Buffer
				cmd.SetOut(&out)
				cmd.SetErr(&events)
				args := []string{"sync", "--strict", "--json", "--no-learn", "--no-cache", "--resources", resource, "--db", path}
				cmd.SetArgs(append(args, opts...))
				err := cmd.Execute()
				var summary struct {
					Success int
					Errored int
				}
				if json.Unmarshal(out.Bytes(), &summary) != nil || (err != nil) != expectFailure || (summary.Errored == 1) != expectFailure || (summary.Success == 1) == expectFailure {
					t.Fatalf("summary=%s err=%v events=%.1200s", out.Bytes(), err, events.Bytes())
				}
			}
			state := func(complete bool, count, wantProofPages int) string {
				t.Helper()
				db, err := store.Open(path)
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				cursor, watermark, stored, err := db.GetSyncState(resource)
				if err != nil || stored != count || (!complete && !watermark.Equal(oldWatermark)) || (complete && !watermark.After(oldWatermark)) {
					t.Fatalf("cursor=%q watermark=%v rows=%d err=%v", cursor, watermark, stored, err)
				}
				var ready bool
				if err := db.DB().QueryRow("SELECT last_attempt_complete FROM sync_state WHERE resource_type=?", resource).Scan(&ready); err != nil || ready != complete {
					t.Fatalf("complete=%t err=%v", ready, err)
				}
				if old, err := db.Get(resource, "99"); err != nil || len(old) == 0 {
					t.Fatalf("old row=%s err=%v", old, err)
				}
				actual, err := db.Count(resource)
				if err != nil || actual != count {
					t.Fatalf("cache=%d want=%d err=%v", actual, count, err)
				}
				var proofPages int
				if err := db.DB().QueryRow("SELECT count(*) FROM halo_sync_coverage WHERE resource=?", resource).Scan(&proofPages); err != nil || proofPages != wantProofPages {
					t.Fatalf("proof pages=%d complete=%v err=%v", proofPages, complete, err)
				}
				return cursor
			}
			if capped {
				run(false, "--full", "--max-pages", "1")
				if cursor := state(false, 3, 1); resumeHaloCursor(cursor, "").Token != "2" {
					t.Fatalf("expected page two resume, got %q", cursor)
				}
				run(true)
			} else {
				run(true, "--full")
			}
			// Page two repeated a known row and the list ended short. A row can
			// have moved to page one, so the retry starts there with no coverage
			// (issue #795). Retrying page two alone is how 0.2.27 got stuck.
			if w, ok := readHaloCursor(state(false, 3, 0)); !ok || w.Token != "" || w.Pages != 0 {
				t.Fatalf("expected page one retry, got %+v", w)
			}
			mu.Lock()
			repair = true
			mu.Unlock()
			run(false)
			if cursor := state(true, 4, 0); cursor != "" {
				t.Fatalf("completed cursor=%q", cursor)
			}
			mu.Lock()
			defer mu.Unlock()
			// One walk and one catch-up fail, then the repaired list is read once.
			want := []string{"1", "2", "1", "2", "1", "2"}
			if capped {
				want = append([]string{"1", "2"}, want...)
			}
			if !reflect.DeepEqual(pages, want) {
				t.Fatalf("requests=%v", pages)
			}
		})
	}
}

func TestHaloCoverageUsesCommittedCompositeKeys(t *testing.T) {
	db := newSyncHintTestStore(t)
	api := &haloReviewPages{pages: []string{
		`{"record_count":2,"actions":[{"id":1,"ticket_id":100}]}`,
		`{"record_count":2,"actions":[{"id":1,"ticket_id":101}]}`,
	}}
	result := syncResource(context.Background(), api, db, "actions", "", false, 0, false, false, &syncUserParams{}, nil)
	count, err := db.Count("actions")
	if result.Err != nil || result.Warn != nil || err != nil || count != 2 || len(api.requests) != 2 {
		t.Fatalf("result=%+v rows=%d err=%v requests=%v", result, count, err, api.requests)
	}
}

func TestHaloAppearanceOnlyCheckpointRestarts(t *testing.T) {
	if w := resumeHaloCursor(`{"token":"8","since":"yesterday","seen":300,"expected":305}`, "yesterday"); w.Token != "" || len(w.distinct) != 0 || w.Expected != 0 {
		t.Fatalf("trusted appearance count: %+v", w)
	}
}

func TestHaloLateTotalAndWatermarkAcrossRetries(t *testing.T) {
	const resource = "dashboard-links"
	db := newSyncHintTestStore(t)
	params := &syncUserParams{}
	run := func(page string, cap int) (syncResult, string) {
		t.Helper()
		api := &haloReviewPages{pages: []string{page}}
		r := syncResource(context.Background(), api, db, resource, "", false, cap, false, false, params, nil)
		if len(api.requests) != 1 {
			t.Fatalf("requests=%v", api.requests)
		}
		return r, api.requests[0]["page_no"]
	}
	if r, page := run(`{"items":[{"id":1}],"has_more":true}`, 1); r.Err != nil || r.Warn != nil || page != "1" {
		t.Fatalf("first page: %+v page=%s", r, page)
	}
	var saved haloCursorWindow
	if err := json.Unmarshal([]byte(db.GetSyncCursor(resource)), &saved); err != nil || saved.StartedAt.IsZero() {
		t.Fatalf("checkpoint missing start: %+v err=%v", saved, err)
	}
	start := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
	saved.StartedAt = start
	if _, err := db.DB().Exec("UPDATE sync_state SET last_cursor=? WHERE resource_type=?", saved.checkpoint(saved.Token), resource); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{`{"items":[{"id":2}],"meta":{"total":3},"has_more":false}`, `{"items":[{"id":2}],"has_more":false}`} {
		r, page := run(raw, 0)
		if r.Err == nil || !r.IntegrityFailure || page != "2" {
			t.Fatalf("under-covered page: %+v page=%s", r, page)
		}
		cursor, watermark, _, err := db.GetSyncState(resource)
		if err != nil || !watermark.IsZero() {
			t.Fatalf("incomplete watermark=%v err=%v", watermark, err)
		}
		w := resumeHaloCursor(cursor, "")
		if w.Token != "2" || w.Expected != 3 || w.Count != 1 || !w.StartedAt.Equal(start) {
			t.Fatalf("retry lost coverage boundary: %+v", w)
		}
	}
	if r, page := run(`{"items":[{"id":2},{"id":3}],"has_more":false}`, 0); r.Err != nil || r.Warn != nil || page != "2" {
		t.Fatalf("repaired page: %+v page=%s", r, page)
	}
	cursor, watermark, count, err := db.GetSyncState(resource)
	if err != nil || count != 3 || cursor != "" || !watermark.Equal(start.Add(-syncWatermarkOverlap)) {
		t.Fatalf("completion cursor=%q watermark=%v count=%d err=%v", cursor, watermark, count, err)
	}
}

func TestHaloLegacyCoverageWithoutStartRewalks(t *testing.T) {
	const resource = "appointment"
	db := newSyncHintTestStore(t)
	params := &syncUserParams{}
	api := &haloReviewPages{pages: []string{`{"items":[{"id":1}],"record_count":2}`}}
	r := syncResource(context.Background(), api, db, resource, "", true, 1, false, true, params, nil)
	if r.Err != nil || r.Warn != nil {
		t.Fatal(r)
	}
	var legacy map[string]json.RawMessage
	if err := json.Unmarshal([]byte(db.GetSyncCursor(resource)), &legacy); err != nil {
		t.Fatal(err)
	}
	delete(legacy, "started_at")
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.DB().Exec("UPDATE sync_state SET last_cursor=?,last_synced_at=? WHERE resource_type=?", string(raw), "2025-01-01T00:00:00Z", resource); err != nil {
		t.Fatal(err)
	}
	api = &haloReviewPages{pages: []string{`{"items":[{"id":1},{"id":2}],"record_count":2}`}}
	r = syncResource(context.Background(), api, db, resource, "", false, 0, false, false, params, nil)
	if r.Err != nil || r.Warn != nil || len(api.requests) != 1 || api.requests[0]["page_no"] != "1" || api.requests[0]["start_date"] != "" {
		t.Fatalf("legacy resume: %+v requests=%v", r, api.requests)
	}
}

func TestHaloFirstPageRetryThroughCLI(t *testing.T) {
	for _, legacy := range []bool{true, false} {
		t.Run(fmt.Sprintf("legacy=%t", legacy), func(t *testing.T) {
			home := testenv.Isolate(t)
			resource, path := "dashboard-links", "/DashboardLinks"
			if legacy {
				resource, path = "appointment", "/Appointment"
			}
			dbPath := filepath.Join(home, "sync.db")
			type response struct {
				status int
				body   string
			}
			var mu sync.Mutex
			var next response
			var requests []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				requests = append(requests, r.URL.RequestURI())
				if r.URL.Path != path || r.URL.Query().Get("page_no") != "1" || r.URL.Query().Has("start_date") {
					http.Error(w, "wrong retry window", http.StatusBadRequest)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(next.status)
				io.WriteString(w, next.body)
			}))
			defer srv.Close()
			t.Setenv("HALOPSA_BASE_URL", srv.URL)
			t.Setenv("HALOPSA_TOKEN", "local-first-page-fixture")
			t.Setenv("HALOPSA_TENANT", "")
			t.Setenv("HALOPSA_DOMAIN", "")
			run := func(status int, body string, success bool, flags ...string) {
				t.Helper()
				mu.Lock()
				next = response{status, body}
				requests = nil
				mu.Unlock()
				cmd := RootCmd()
				var out, events bytes.Buffer
				cmd.SetOut(&out)
				cmd.SetErr(&events)
				cmd.SetArgs(append([]string{"sync", "--strict", "--json", "--no-cache", "--no-learn", "--db", dbPath, "--resources", resource}, flags...))
				err := cmd.Execute()
				var summary struct{ Success int }
				mu.Lock()
				defer mu.Unlock()
				if (err == nil) != success || json.Unmarshal(out.Bytes(), &summary) != nil || (summary.Success == 1) != success || len(requests) != 1 || strings.Contains(requests[0], "start_date=") {
					t.Fatalf("requests=%v err=%v summary=%s events=%.800s", requests, err, out.Bytes(), events.Bytes())
				}
			}
			run(200, `{"items":[{"id":99}],"record_count":1}`, true, "--full")
			db, err := store.Open(dbPath)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			old := time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC)
			if _, err := db.DB().Exec("UPDATE sync_state SET last_synced_at=? WHERE resource_type=?", old.Format(time.RFC3339), resource); err != nil {
				t.Fatal(err)
			}
			if legacy {
				run(200, `{"items":[{"id":1}],"record_count":3}`, true, "--full", "--max-pages", "1")
				var cp map[string]json.RawMessage
				if err := json.Unmarshal([]byte(db.GetSyncCursor(resource)), &cp); err != nil {
					t.Fatal(err)
				}
				delete(cp, "started_at")
				raw, err := json.Marshal(cp)
				if err != nil {
					t.Fatal(err)
				}
				if _, err = db.DB().Exec("UPDATE sync_state SET last_cursor=? WHERE resource_type=?", string(raw), resource); err != nil {
					t.Fatal(err)
				}
				run(400, `{"error":"retry this page"}`, false)
			} else {
				run(200, `{"items":[{"id":1},{"id":2}],"meta":{"total":3},"has_more":false}`, false, "--full")
			}
			pending := func() haloCursorWindow {
				t.Helper()
				raw, at, _, err := db.GetSyncState(resource)
				w, ok := readHaloCursor(raw)
				if err != nil || !ok || !at.Equal(old) || w.Token != "" || w.Pages != 0 || w.Count != 0 || w.Expected != 3 || w.StartedAt.IsZero() || !w.UnfilteredFull || w.Since != "" {
					t.Fatalf("pending=%+v watermark=%v err=%v", w, at, err)
				}
				var ready bool
				var proofs int
				if err := db.DB().QueryRow("SELECT last_attempt_complete,(SELECT count(*) FROM halo_sync_coverage WHERE resource=?) FROM sync_state WHERE resource_type=?", resource, resource).Scan(&ready, &proofs); err != nil || ready || proofs != 0 {
					t.Fatalf("ready=%v proofs=%d err=%v", ready, proofs, err)
				}
				if v, err := db.Get(resource, "99"); err != nil || len(v) == 0 {
					t.Fatalf("retained row=%s err=%v", v, err)
				}
				return w
			}
			first := pending()
			for _, flags := range [][]string{nil, {"--full"}} {
				run(200, `{"items":[{"id":1},{"id":2}],"has_more":false}`, false, flags...)
				w := pending()
				if w.Walk != first.Walk || !w.StartedAt.Equal(first.StartedAt) {
					t.Fatalf("changed first-page window: %+v -> %+v", first, w)
				}
			}
			run(200, `{"items":[{"id":1},{"id":2},{"id":3}],"has_more":false}`, true)
			cursor, at, count, err := db.GetSyncState(resource)
			if err != nil || cursor != "" || !at.Equal(first.StartedAt.Add(-syncWatermarkOverlap).Truncate(time.Second)) || count != 4 {
				t.Fatalf("completed cursor=%q watermark=%v count=%d err=%v", cursor, at, count, err)
			}
			for _, id := range []string{"1", "2", "3", "99"} {
				if v, err := db.Get(resource, id); err != nil || len(v) == 0 {
					t.Fatalf("id=%s row=%s err=%v", id, v, err)
				}
			}
		})
	}
}

func TestHaloFirstPageBoundWithEmptyCache(t *testing.T) {
	db := newSyncHintTestStore(t)
	for _, page := range []string{`{"items":[],"meta":{"total":3},"has_more":false}`, `{"items":[],"has_more":false}`} {
		api := &haloReviewPages{pages: []string{page}}
		r := syncResource(context.Background(), api, db, "dashboard-links", "", false, 0, false, false, &syncUserParams{}, nil)
		w, ok := readHaloCursor(db.GetSyncCursor("dashboard-links"))
		if !r.IntegrityFailure || !ok || w.Expected != 3 || w.Count != 0 || w.Pages != 0 || w.Token != "" {
			t.Fatalf("result=%+v checkpoint=%+v", r, w)
		}
	}
}

func TestHaloCacheLossRestartsAutomaticIncrementalWithoutDate(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		t.Run(fmt.Sprintf("explicit=%t", explicit), func(t *testing.T) {
			const resource = "appointment"
			db := newSyncHintTestStore(t)
			params := &syncUserParams{}
			api := &haloReviewPages{pages: []string{`{"items":[{"id":99}],"record_count":1}`}}
			if r := syncResource(context.Background(), api, db, resource, "", true, 0, false, true, params, nil); r.Err != nil || r.Warn != nil {
				t.Fatal(r)
			}
			const date = "2025-05-01T00:00:00Z"
			if _, err := db.DB().Exec("UPDATE sync_state SET last_synced_at=? WHERE resource_type=?", date, resource); err != nil {
				t.Fatal(err)
			}
			since := ""
			if explicit {
				since = date
			}
			api = &haloReviewPages{pages: []string{`{"items":[{"id":10}],"record_count":2}`}}
			r := syncResource(context.Background(), api, db, resource, since, false, 1, false, false, params, nil)
			if r.Err != nil || r.Warn != nil || len(api.requests) != 1 || api.requests[0]["start_date"] == "" {
				t.Fatalf("capped request=%v result=%+v", api.requests, r)
			}
			if _, err := db.DB().Exec("DELETE FROM resources WHERE resource_type=?", resource); err != nil {
				t.Fatal(err)
			}
			api = &haloReviewPages{pages: []string{`{"items":[{"id":10},{"id":11},{"id":99}],"record_count":3}`}}
			r = syncResource(context.Background(), api, db, resource, "", false, 0, false, false, params, nil)
			if r.Err != nil || r.Warn != nil || len(api.requests) != 1 || api.requests[0]["page_no"] != "1" || (api.requests[0]["start_date"] != "") != explicit {
				t.Fatalf("rebuild request=%v result=%+v", api.requests, r)
			}
			if row, err := db.Get(resource, "99"); err != nil || len(row) == 0 {
				t.Fatalf("historical row=%s err=%v", row, err)
			}
		})
	}
}

func TestHaloScopeBindsEffectiveResultFilters(t *testing.T) {
	const resource = "dashboard-links"
	unchanged := &syncUserParams{flatGlobal: map[string]string{"userid": "", "page_size": "100", "pageinate": "true"}}
	if got := syncCheckpointScope(resource, false, unchanged, nil, nil); got != syncCheckpointScope(resource, false, nil, nil, nil) || !strings.HasPrefix(got, "query:") {
		t.Fatalf("unchanged wire query unexpectedly scoped to %q", got)
	}
	db := newSyncHintTestStore(t)
	if err := db.Upsert(resource, "99", json.RawMessage(`{"id":99}`)); err != nil {
		t.Fatal(err)
	}
	run := func(p *syncUserParams, raw string, wantOK bool) string {
		t.Helper()
		api := &haloReviewPages{pages: []string{raw}}
		r := syncResource(context.Background(), api, db, resource, "", true, 0, false, true, p, nil)
		if len(api.requests) != 1 || api.requests[0]["page_no"] != "1" || (r.Err == nil && r.Warn == nil) != wantOK {
			t.Fatalf("requests=%v result=%+v", api.requests, r)
		}
		if row, err := db.Get(resource, "99"); err != nil || len(row) == 0 {
			t.Fatalf("lost unrelated row, err=%v", err)
		}
		return db.GetSyncCursor(resource)
	}
	p7 := &syncUserParams{flatGlobal: map[string]string{"userid": "7"}}
	first := run(&syncUserParams{}, `{"items":[{"id":1},{"id":2}],"meta":{"total":3},"has_more":false}`, false)
	run(p7, `{"items":[{"id":7}],"meta":{"total":1},"has_more":false}`, true)
	second := run(p7, `{"items":[{"id":7}],"meta":{"total":2},"has_more":false}`, false)
	if first == second {
		t.Fatal("reused the previous query's window")
	}
	equiv := &syncUserParams{flatGlobal: map[string]string{"userid": "ignored"}, trueGlobal: map[string]string{"userid": "overridden"}, perResource: map[string]map[string]string{resource: {"userid": "7"}, "appointment": {"userid": "8"}}}
	if retry := run(equiv, `{"items":[{"id":7}],"has_more":false}`, false); retry != second {
		t.Fatalf("changed compatible checkpoint: %s -> %s", second, retry)
	}
	run(equiv, `{"items":[{"id":7},{"id":8}],"has_more":false}`, true)
	for _, id := range []string{"1", "2", "7", "8", "99"} {
		if row, err := db.Get(resource, id); err != nil || len(row) == 0 {
			t.Fatalf("lost %s: %v", id, err)
		}
	}
}

func TestHaloOlderCheckpointsRequireScopeSelection(t *testing.T) {
	const date = "2025-12-01T00:00:00Z"
	for _, tc := range []struct {
		name, resource, scope, cursor, selectedDate string
		complete                                    bool
	}{
		{"completed filtered list", "appointment", "template:domain=halopsa.com", "", "", true},
		{"filtered page", "dashboard-links", "", `{"started_at":"2026-12-01T00:00:00Z","token":"2","walk":"unproven","pages":1,"count":1,"expected":5}`, "", false},
		{"date with unknown origin", "appointment", "", `{"started_at":"2026-12-01T00:00:00Z","token":"2","since":"2025-12-01T00:00:00Z","walk":"unproven","pages":1,"count":1,"expected":5}`, date, false},
		{"released page token", "dashboard-links", "", "2", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := newSyncHintTestStore(t)
			if err := db.Upsert(tc.resource, "99", json.RawMessage(`{"id":99}`)); err != nil {
				t.Fatal(err)
			}
			if _, err := db.DB().Exec(`INSERT INTO sync_state(resource_type, scope_key, last_cursor, last_synced_at, total_count,last_attempt_complete) VALUES(?,?,?,?,1,?)`, tc.resource, tc.scope, tc.cursor, date, tc.complete); err != nil {
				t.Fatal(err)
			}
			prior, err := db.ReadHaloSyncState(tc.resource)
			if err != nil {
				t.Fatal(err)
			}
			api := &haloReviewPages{}
			var events bytes.Buffer
			r := syncResource(context.Background(), api, db, tc.resource, "", false, 0, false, false, nil, &events)
			got, err := db.ReadHaloSyncState(tc.resource)
			if err != nil || got != prior || len(api.requests) != 0 || !r.IntegrityFailure || r.Err == nil || !strings.Contains(r.Err.Error(), "--full") || !strings.Contains(r.Err.Error(), tc.selectedDate) {
				t.Fatalf("ambiguous retry: result=%+v state=%+v requests=%v err=%v", r, got, api.requests, err)
			}
			api.pages = []string{`{"items":[{"id":7}],"has_more":false}`}
			r = syncResource(context.Background(), api, db, tc.resource, tc.selectedDate, tc.selectedDate == "", 0, false, true, nil, &events)
			if r.Err != nil || r.Warn != nil || len(api.requests) != 1 || api.requests[0]["page_no"] != "1" || api.requests[0]["start_date"] != tc.selectedDate {
				t.Fatalf("selected walk: %+v requests=%v", r, api.requests)
			}
			got, err = db.ReadHaloSyncState(tc.resource)
			if err != nil || !got.Complete || got.Cursor != "" || legacyHaloScope(got, got.Scope) || got.Count != 2 {
				t.Fatalf("completed state: %+v err=%v", got, err)
			}
			if row, err := db.Get(tc.resource, "99"); err != nil || len(row) == 0 {
				t.Fatalf("lost retained row: %s %v", row, err)
			}
			// The old reader cannot rebind a state that another walk completed.
			err = db.SaveHaloSyncCheckpoint(store.HaloSyncCheckpoint{Resource: tc.resource, Scope: "stale", Start: &prior, Cursor: "stale"})
			after, readErr := db.ReadHaloSyncState(tc.resource)
			if err == nil || readErr != nil || after != got {
				t.Fatalf("stale rebind: err=%v after=%+v readErr=%v", err, after, readErr)
			}
		})
	}
}

type haloEndpointPages struct {
	haloReviewPages
	base, tenant string
}

func (p *haloEndpointPages) RequestBaseURL() string { return p.base }
func (p *haloEndpointPages) CurrentTemplateVars() map[string]string {
	return map[string]string{"tenant": p.tenant}
}

func TestHaloScopeUsesEffectiveEndpoint(t *testing.T) {
	const resource = "appointment"
	for _, tc := range []struct {
		name, a, b, oldTenant, newTenant string
		equal                            bool
	}{
		{"DNS case", "https://{tenant}", "https://{tenant}:443", "LOCALHOST", "localhost", true},
		{"case-sensitive path", "https://example.test/{tenant}", "https://example.test/{tenant}", "ACME", "acme", false},
		{"opaque ID", "https://example.test", "https://example.test", "ACME", "acme", false},
		{"overridden base URL", "https://a.example.test", "https://b.example.test", "ACME", "ACME", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			left := haloRequestScope(resource, nil, &haloEndpointPages{base: tc.a, tenant: tc.oldTenant})
			right := haloRequestScope(resource, nil, &haloEndpointPages{base: tc.b, tenant: tc.newTenant})
			if got := haloAmbiguousTenant(left, right); got != (tc.name == "opaque ID") {
				t.Fatalf("ambiguous tenant=%v", got)
			}
			if (left == right) != tc.equal {
				t.Fatalf("scope equality=%v want=%v", left == right, tc.equal)
			}
			prior := store.HaloSyncState{Exists: true, Scope: "template:tenant=" + tc.oldTenant, Cursor: "2"}
			if !legacyHaloScope(prior, right) {
				t.Fatal("inferred the historical route from an unbound tenant")
			}
		})
	}
}

func TestHaloArchiveMigrationNamesTargetedSync(t *testing.T) {
	e := newHaloLegacyScopeError("appointment", "start_date", store.HaloSyncState{Cursor: `{"token":"2","pages":1,"walk":"legacy","since":"2026-12-01T00:00:00Z"}`})
	flags := &rootFlags{
		configPath: "config file", homePath: "test-home", runProfileName: "nightly",
		clientProfileName: "reader", caCert: "operator's CA.pem", tlsServerName: "halo.example",
	}
	got := e.recovery(flags, "O'Brien/cache.db")
	start := "halopsa-cli sync --resources appointment --param start_date=2026-12-01T00:00:00Z --db "
	posix := start + `'O'"'"'Brien/cache.db' --home test-home --config 'config file' --profile nightly --client-profile reader --ca-cert 'operator'"'"'s CA.pem' --tls-server-name halo.example`
	powerShell := start + `'O''Brien/cache.db' --home test-home --config 'config file' --profile nightly --client-profile reader --ca-cert 'operator''s CA.pem' --tls-server-name halo.example`
	if !strings.HasSuffix(got, "\nPOSIX shell:\n"+posix+"\nPowerShell:\n"+powerShell) {
		t.Fatalf("recovery=%s", got)
	}
}

func TestHaloArchiveRecoveryCommandsOnSeparateLines(t *testing.T) {
	testenv.Isolate(t)
	t.Chdir(t.TempDir())
	t.Setenv("HALOPSA_BASE_URL", "http://127.0.0.1:1")
	t.Setenv("HALOPSA_TOKEN", "local-archive-fixture")
	const path = "O'Brien archive.db"
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	// An ambiguous checkpoint for the first archive resource stops before HTTP.
	_, err = db.DB().Exec("INSERT INTO sync_state(resource_type, last_cursor) VALUES('actions', '2')")
	closeErr := db.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("seed legacy checkpoint: insert=%v close=%v", err, closeErr)
	}

	cmd := RootCmd()
	cmd.SetArgs([]string{"workflow", "archive", "--db", path})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	err = cmd.Execute()
	if err == nil {
		t.Fatal("archive accepted an ambiguous checkpoint")
	}
	want := []string{
		"POSIX shell:",
		`halopsa-cli sync --resources actions --full --db 'O'"'"'Brien archive.db'`,
		"PowerShell:",
		`halopsa-cli sync --resources actions --full --db 'O''Brien archive.db'`,
		"Then rerun the original workflow archive command.",
	}
	if !strings.HasSuffix(err.Error(), "\n"+strings.Join(want, "\n")) {
		t.Fatalf("unexpected archive recovery instructions:\n%s", err)
	}
}
