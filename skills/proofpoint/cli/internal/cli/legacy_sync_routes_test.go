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
			fmt.Fprint(w, `{"messagesBlocked":[]}`)
		case "/siem/messages/delivered":
			fmt.Fprint(w, `{"messagesDelivered":[]}`)
		case "/siem/all":
			fmt.Fprint(w, `{"queryEndTime":"2026-10-01T12:00:00Z","clicksBlocked":[{"GUID":"click-one"}],"clicksPermitted":[],"messagesBlocked":[{"GUID":"message-one"}],"messagesDelivered":[]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("PROOFPOINT_BASE_URL", server.URL)
	t.Setenv("PROOFPOINT_SERVICE_PRINCIPAL", "local-fixture")
	t.Setenv("PROOFPOINT_API_SECRET", "local-fixture-secret")
	run := func(args ...string) string {
		dbPath := filepath.Join(t.TempDir(), "data.db")
		t.Helper()
		cmd := RootCmd()
		args = append([]string{"sync", "--concurrency", "1", "--db", dbPath}, args...)
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("sync failed: %v", err)
		}
		return dbPath
	}
	run("--param", "sinceSeconds=300")
	for _, path := range []string{"/siem/messages/blocked", "/siem/messages/delivered"} {
		if len(requests[path]) != 1 {
			t.Fatalf("default sync requests %v; missing %s", requests, path)
		}
		v, err := url.ParseQuery(requests[path][0])
		if err != nil || v.Get("sinceSeconds") != "300" || v.Get("format") != "json" {
			t.Fatalf("%s query = %s", path, requests[path][0])
		}
	}
	if len(requests["/siem/all"]) != 0 || len(requests["/forensics"]) != 0 {
		t.Fatalf("unexpected default feed: %v", requests)
	}
	dbPath := run("--resources", "siem", "--param", "sinceSeconds=600")
	assertSyncedRows(t, dbPath, "siem", "click-one", "message-one")
	if len(requests["/siem/all"]) != 1 || len(requests["/siem/messages/blocked"]) != 1 {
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
