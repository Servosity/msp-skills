// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"atera-pp-cli/internal/store"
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
		switch r.URL.Path {
		case "/customers":
			fmt.Fprint(w, `{"items":[{"CustomerID":37}]}`)
			return
		case "/agents/customer/37":
			if r.URL.Query().Get("page") == "2" {
				fmt.Fprint(w, `{"items":[{"AgentID":73}],"nextLink":null}`)
			} else {
				fmt.Fprint(w, `{"items":[{"AgentID":71}],"nextLink":"/agents/customer/37?page=2"}`)
			}
			return
		case "/contracts/customer/37":
			fmt.Fprint(w, `{"items":[{"ContractID":72}]}`)
			return
		}
		if r.URL.Path == "/tickets" {
			if r.URL.Query().Get("page") == "2" {
				fmt.Fprint(w, `{"items":[{"TicketID":302}],"page":2,"itemsInPage":10,"totalPages":2,"nextLink":null}`)
			} else {
				fmt.Fprint(w, `{"items":[{"TicketID":301}],"page":1,"itemsInPage":10,"totalPages":2,"nextLink":"/tickets?page=2"}`)
			}
			return
		}
		fmt.Fprint(w, `{"items":[],"totalPages":1,"page":1}`)
	}))
	defer server.Close()
	t.Setenv("ATERA_BASE_URL", server.URL)
	t.Setenv("ATERA_API_KEY", "local-fixture-token")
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
	if qs := requests["/tickets"]; len(qs) != 2 {
		t.Fatalf("ticket requests = %v", qs)
	} else {
		v, _ := url.ParseQuery(qs[1])
		if v.Get("page") != "2" || v.Get("customerId") != "37" {
			t.Fatalf("ticket continuation = %s", qs[1])
		}
	}
	assertSyncedRows(t, dbPath, "tickets", "301", "302")
	for _, path := range []string{"/tickets/lastmodified", "/tickets/statusmodified"} {
		for _, q := range requests[path] {
			v, _ := url.ParseQuery(q)
			if v.Get("itemsInPage") != "50" {
				t.Errorf("%s page size = %s", path, q)
			}
			if v.Has("customerId") {
				t.Errorf("%s inherited the ticket list filter: %s", path, q)
			}
		}
	}
	requests = make(map[string][]string)
	run("--resources", "customers")
	for path, count := range map[string]int{"/agents/customer/37": 2, "/contracts/customer/37": 1} {
		if len(requests[path]) != count {
			t.Fatalf("customer walk %s: %v", path, requests)
		}
	}
	assertSyncedRows(t, dbPath, "agents", "71", "73")
	requests = make(map[string][]string)
	run("--resources", "agents", "--resource-param", "agents:itemsInPage=20")
	if len(requests["/agents"]) != 1 || len(requests["/agents/customer/37"]) != 2 || len(requests["/contracts/customer/37"]) != 0 {
		t.Fatalf("agents selector: %v", requests)
	}
	for _, q := range requests["/agents/customer/37"] {
		v, _ := url.ParseQuery(q)
		if v.Get("itemsInPage") != "20" {
			t.Fatalf("agent child page size: %s", q)
		}
	}

	assertSyncedRows(t, dbPath, "contracts", "72")
	db, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Upsert("tickets-lastmodified", "41", []byte(`{"TicketID":41}`)); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	run("--full", "--resources", "tickets-lastmodified")
	assertSyncedRows(t, dbPath, "tickets-lastmodified", "41")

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
