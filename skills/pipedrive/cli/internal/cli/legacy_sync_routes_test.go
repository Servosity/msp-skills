// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"fmt"
	"net/http"
	"net/http/httptest"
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
		{"filters", "/filters", false},
		{"filters-helpers", "/filters/helpers", true},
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

func TestLegacyIncrementalFilters(t *testing.T) {
	for _, tc := range []struct{ resource, param string }{
		{"notes", "start_date"},
	} {
		if got := syncResourceSinceParam(tc.resource); got != tc.param {
			t.Errorf("%s incremental filter = %q; want %q", tc.resource, got, tc.param)
		}
	}
}

func TestDealsSyncUsesVendorStartOffsets(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("XDG_DATA_HOME", home)
	t.Setenv("XDG_CACHE_HOME", home)
	var offsets []string
	var mu sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/deals" {
			fmt.Fprint(w, `{"success":true,"data":[]}`)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		start := r.URL.Query().Get("start")
		offsets = append(offsets, start)
		if r.Method != http.MethodGet || r.URL.Query().Get("limit") != "100" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		switch start {
		case "0":
			fmt.Fprint(w, `{"success":true,"data":[{"id":31}],"additional_data":{"pagination":{"more_items_in_collection":true,"next_start":27}}}`)
		case "27":
			fmt.Fprint(w, `{"success":true,"data":[{"id":32}],"additional_data":{"pagination":{"more_items_in_collection":false}}}`)
		default:
			t.Errorf("unexpected start %q", start)
			fmt.Fprint(w, `{"success":true,"data":[]}`)
		}
	}))
	defer server.Close()
	t.Setenv("PIPEDRIVE_API_KEY", "local-fixture-token")
	t.Setenv("PIPEDRIVE_BASE_URL", server.URL)
	cmd := RootCmd()
	cmd.SetArgs([]string{"sync", "--resources", "deals", "--concurrency", "1", "--db", filepath.Join(home, "test.db")})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(offsets, []string{"0", "27"}) {
		t.Fatalf("requested offsets = %v", offsets)
	}
}
