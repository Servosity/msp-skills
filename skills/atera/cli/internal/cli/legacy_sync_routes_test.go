// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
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
		{"devices", "/devices/tcpdevices", true},
		{"devices-genericdevices", "/devices/genericdevices", true},
		{"tickets", "/tickets", true},
		{"tickets-lastmodified", "/tickets/lastmodified", true},
		{"tickets-statusmodified", "/tickets/statusmodified", true},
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
		fmt.Fprint(w, `{"items":[],"totalPages":1,"page":1}`)
	}))
	defer server.Close()
	t.Setenv("ATERA_BASE_URL", server.URL)
	t.Setenv("ATERA_API_KEY", "local-fixture-token")
	run := func(args ...string) {
		t.Helper()
		cmd := RootCmd()
		args = append([]string{"sync", "--concurrency", "1", "--db", filepath.Join(t.TempDir(), "data.db")}, args...)
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("sync failed: %v", err)
		}
	}
	run("--resource-param", "tickets:customerId=37", "--resource-param", "tickets:itemsInPage=10")
	for _, path := range []string{"/agents", "/tickets", "/tickets/lastmodified", "/tickets/statusmodified", "/devices/tcpdevices", "/devices/genericdevices"} {
		if len(requests[path]) == 0 {
			t.Errorf("default sync did not GET %s; requests %v", path, requests)
		}
	}
	if qs := requests["/tickets"]; len(qs) > 0 {
		v, err := url.ParseQuery(qs[0])
		if err != nil || v.Get("customerId") != "37" || v.Get("itemsInPage") != "10" {
			t.Fatalf("ticket filters and page size: %q", qs)
		}
	}
	for _, path := range []string{"/tickets/lastmodified", "/tickets/statusmodified"} {
		for _, q := range requests[path] {
			v, _ := url.ParseQuery(q)
			if v.Get("itemsInPage") != "100" {
				t.Errorf("%s page size = %s", path, q)
			}
			if v.Has("customerId") {
				t.Errorf("%s inherited the ticket list filter: %s", path, q)
			}
		}
	}
}
