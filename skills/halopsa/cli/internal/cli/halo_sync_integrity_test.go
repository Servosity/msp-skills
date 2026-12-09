// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"path/filepath"

	"context"
	"encoding/json"
	"fmt"
	"halopsa-pp-cli/internal/cliutil/testenv"
	"strings"
	"testing"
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
		{"empty contradicts total", "dashboard-links", []string{`{"items":[{"id":1}],"record_count":3}`, `{"items":[],"record_count":3}`}, "", 0, 1, 2, false},
		{"total missing from terminal page", "dashboard-links", []string{`{"items":[{"id":1}],"record_count":3}`, `{"items":[]}`}, "", 0, 1, 2, false},
		{"explicit end contradicts total", "dashboard-links", []string{`{"items":[{"id":1}],"record_count":3,"has_more":false}`}, "", 0, 1, 2, false},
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
			if result.Err != nil || result.Count != tc.stored || (result.Warn == nil) != tc.complete || len(api.requests) != len(tc.pages) {
				t.Fatalf("result=%+v requests=%v", result, api.requests)
			}
			count, err := db.Count(tc.resource)
			if err != nil || count != tc.cached {
				t.Fatalf("cache count=%d want=%d err=%v", count, tc.cached, err)
			}
			_, at, _, err := db.GetSyncState(tc.resource)
			if err != nil || at.IsZero() == tc.complete {
				t.Fatalf("watermark=%v complete=%v err=%v", at, tc.complete, err)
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
