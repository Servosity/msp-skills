// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"proofpoint-pp-cli/internal/store"
	"slices"
	"strings"
	"time"

	"sync"
	"testing"
)

func TestLegacySyncResourceRoutes(t *testing.T) {
	defaults := defaultSyncResources()
	for _, tc := range []struct {
		resource, path string
		byDefault      bool
	}{
		{"people", "/people/vap", false},
		{"people-top-clickers", "/people/top-clickers", false},
		{"siem", "/siem/all", false},
		{"siem-messages-blocked", "/siem/messages/blocked", true},
		{"siem-messages-delivered", "/siem/messages/delivered", true},
		{"forensics", "/forensics", false},
	} {
		path, err := syncResourcePath(tc.resource)
		if err != nil || path != tc.path {
			t.Errorf("%s route = %q, %v; want %q", tc.resource, path, err, tc.path)
		}
		if got := slices.Contains(defaults, tc.resource); got != tc.byDefault {
			t.Errorf("%s in default sync = %v; want %v", tc.resource, got, tc.byDefault)
		}
	}
}

func TestSyncSendsRequestsToLegacyFeeds(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("XDG_DATA_HOME", home)
	t.Setenv("XDG_CACHE_HOME", home)
	var mu sync.Mutex
	requests := make(map[string][]string)
	end := time.Now().UTC().Truncate(time.Minute).Format(time.RFC3339)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests[r.URL.Path] = append(requests[r.URL.Path], r.URL.RawQuery)
		mu.Unlock()
		if r.Method != http.MethodGet {
			t.Errorf("%s used %s", r.URL.Path, r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/siem/messages/blocked":
			fmt.Fprintf(w, `{"queryEndTime":%q,"messagesBlocked":[{"GUID":"blocked"}]}`, end)
		case "/siem/messages/delivered":
			fmt.Fprintf(w, `{"queryEndTime":%q,"messagesDelivered":[{"GUID":"delivered"}]}`, end)
		case "/forensics":
			if r.URL.Query().Get("threatId") != "sample" {
				t.Error("missing threatId")
			}
			fmt.Fprint(w, `{"reports":[]}`)
		case "/siem/all", "/siem/issues":
			fmt.Fprint(w, `{"queryEndTime":"2026-10-01T12:00:00Z","clicksBlocked":[{"GUID":"message-one","id":"click-one"},{"GUID":"message-one","id":"click-two"}],"clicksPermitted":[],"messagesBlocked":[{"GUID":"message-one"}],"messagesDelivered":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("PROOFPOINT_BASE_URL", server.URL)
	t.Setenv("PROOFPOINT_SERVICE_PRINCIPAL", "local-fixture")
	t.Setenv("PROOFPOINT_API_SECRET", "local-fixture-secret")
	dbPath := filepath.Join(t.TempDir(), "data.db")
	run := func(args ...string) {
		t.Helper()
		cmd := RootCmd()
		args = append([]string{"sync", "--concurrency", "1", "--db", dbPath}, args...)
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("sync failed: %v", err)
		}

	}
	run()
	run()
	for _, path := range []string{"/siem/messages/blocked", "/siem/messages/delivered"} {
		if len(requests[path]) != 2 {
			t.Fatalf("default sync requests %v; missing %s", requests, path)
		}
		next, err := url.ParseQuery(requests[path][1])
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(next.Get("interval"), "/") || next.Has("sinceSeconds") {
			t.Fatalf("incremental window: %v", next)
		}
		v, err := url.ParseQuery(requests[path][0])
		if err != nil || v.Get("sinceSeconds") != "3600" || v.Get("format") != "json" {
			t.Fatalf("%s query = %s", path, requests[path][0])
		}
	}
	if len(requests["/siem/all"]) != 0 || len(requests["/forensics"]) != 0 {
		t.Fatalf("unexpected default feed: %v", requests)
	}
	db, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	// A legacy writer used GUID even for a click with its own id.
	if err := db.Upsert("siem", "message-one", []byte(`{"GUID":"message-one","id":"click-one"}`)); err != nil {
		t.Fatal(err)
	}
	if err := db.Upsert("siem-issues", "click-one", []byte(`{"GUID":"message-one","id":"click-one"}`)); err != nil {
		t.Fatal(err)
	}
	if err := db.Upsert("siem", "historical", []byte(`{"GUID":"historical","id":"unreplayed-click"}`)); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	run("--full", "--resources", "siem,siem-issues", "--param", "sinceSeconds=600")
	assertSyncedRows(t, dbPath, "siem", "clicksBlocked:click-one", "clicksBlocked:click-two", "messagesBlocked:message-one")
	db, err = store.OpenReadOnly(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.DB().QueryRow("SELECT count(*) FROM resources WHERE resource_type='siem' AND json_extract(data,'$.eventType') IS NOT NULL").Scan(&count); err != nil || count != 3 {
		t.Fatalf("typed events=%d, %v", count, err)
	}
	if count, err := db.Count("siem"); err != nil || count != 4 {
		t.Fatalf("cached rows=%d, %v", count, err)
	}
	if count, err := db.Count("siem-issues"); err != nil || count != 3 {
		t.Fatalf("issues rows=%d, error=%v", count, err)
	}
	db.Close()
	assertSyncedRows(t, dbPath, "siem", "historical")
	run("--resources", "forensics", "--resource-param", "forensics:threatId=sample")
	if len(requests["/forensics"]) != 1 {
		t.Fatal("forensics selector omitted")
	}
	if len(requests["/siem/all"]) != 1 || len(requests["/siem/messages/blocked"]) != 2 {
		t.Fatalf("explicit aggregate sync requests = %v", requests)
	}
	v, err := url.ParseQuery(requests["/siem/all"][0])
	if err != nil || v.Get("sinceSeconds") != "600" || v.Get("format") != "json" {
		t.Fatalf("aggregate feed query = %v", v)
	}
}

func TestAggregateSIEMEnvelopes(t *testing.T) {
	got, err := aggregateSIEMEvents([]byte(`{"messagesBlocked":[],"messagesDelivered":[],"queryEndTime":"now"}`))
	if err != nil || string(got) != "[]" {
		t.Fatalf("empty feed = %s, %v", got, err)
	}
	if _, err := aggregateSIEMEvents([]byte(`{"queryEndTime":"now"}`)); err == nil {
		t.Fatal("missing event arrays accepted")
	}
}

func assertSyncedRows(t *testing.T, path, resource string, ids ...string) {
	t.Helper()
	db, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, id := range ids {
		var count int
		err := db.DB().QueryRow("SELECT count(*) FROM resources WHERE resource_type = ? AND id = ?", resource, id).Scan(&count)
		if err != nil || count != 1 {
			t.Errorf("stored %s/%s count = %d, error %v", resource, id, count, err)
		}
	}
}

func TestSIEMRetentionRounding(t *testing.T) {
	floor := time.Date(2026, 12, 3, 13, 12, 0, 0, time.UTC)
	for _, seconds := range []int{0, 15, 29, 30, 31, 59} {
		now := floor.Add(7*24*time.Hour + time.Duration(seconds)*time.Second)
		first, retry := siemRetentionStarts(now, floor.Add(-24*time.Hour))
		if !first.Equal(floor) || !retry.Equal(floor.Add(time.Minute)) {
			t.Fatalf("at %s, boundary candidates %s and %s", now, first, retry)
		}
	}
	wanted := floor.Add(10 * time.Minute)
	first, retry := siemRetentionStarts(floor.Add(7*24*time.Hour), wanted)
	if !first.Equal(wanted) || !retry.IsZero() {
		t.Fatalf("ordinary window rewritten: %s, %s", first, retry)
	}
}
