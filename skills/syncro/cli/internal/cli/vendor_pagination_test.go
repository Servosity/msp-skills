// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"syncro-pp-cli/internal/store"
	"testing"
)

func TestVendorPagination(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(key, home)
	}
	path := filepath.Join(home, "data.db")
	var cursors []string
	broken := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		cursor := r.URL.Query().Get("page")
		cursors = append(cursors, cursor)
		if r.Method != "GET" || r.URL.Path != "/contacts" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}

		if broken {
			fmt.Fprint(w, `{"contacts":[],"meta":{"page":2,"total_pages":2}}`)
			return
		}
		if cursor == "" {
			fmt.Fprint(w, `{"contacts":[{"id":1}],"meta":{"page":1,"total_pages":2}}`)
			return
		}
		var contacts []map[string]int
		for i := 2; i <= 51; i++ {
			contacts = append(contacts, map[string]int{"id": i})
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"contacts": contacts, "meta": map[string]int{"page": 2, "total_pages": 2}}); err != nil {
			t.Error(err)
		}

	}))
	defer server.Close()
	t.Setenv("SYNCRO_BASE_URL", server.URL)
	t.Setenv("SYNCRO_API_KEY", "local-fixture")
	run := func() error {
		cmd := RootCmd()
		cmd.SetArgs([]string{"sync", "--full", "--strict", "--resources", "contacts", "--db", path})
		return cmd.Execute()
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cursors, []string{"", "2"}) {
		t.Fatalf("page requests %v", cursors)
	}
	db, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want int) {
		t.Helper()
		var complete int
		if err := db.DB().QueryRow("SELECT last_attempt_complete FROM sync_state WHERE resource_type='contacts'").Scan(&complete); err != nil || complete != want {
			t.Fatalf("completion=%d, error=%v", complete, err)
		}
	}
	check(1)
	if n, err := db.Count("contacts"); err != nil || n != 51 {
		t.Fatalf("stored %d, error=%v", n, err)
	}
	broken = true
	if err := run(); err == nil {
		t.Fatal("accepted an invalid continuation")
	}
	check(0)
	if n, err := db.Count("contacts"); err != nil || n != 51 {
		t.Fatalf("incomplete walk lost prior rows: %d, %v", n, err)
	}
	db.Close()
	for name, want := range map[string]int{"contacts": 50, "contracts": 50, "leads": 25} {
		if got := determinePaginationDefaults(name).limit; got != want {
			t.Errorf("%s page size=%d", name, got)
		}
	}
}
