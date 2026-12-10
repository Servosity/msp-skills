// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"fmt"

	"levelio-pp-cli/internal/store"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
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
		cursor := r.URL.Query().Get("starting_after")
		cursors = append(cursors, cursor)
		if r.Method != "GET" || r.URL.Path != "/v2/devices" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}

		if broken {
			fmt.Fprint(w, `{"data":[],"has_more":true}`)
			return
		}
		if cursor == "" {
			fmt.Fprint(w, `{"data":[{"id":"device-a"},{"id":"device-b"}],"has_more":true}`)
			return
		}
		fmt.Fprint(w, `{"data":[{"id":"device-c"}],"has_more":false}`)

	}))
	defer server.Close()
	t.Setenv("LEVELIO_BASE_URL", server.URL)
	t.Setenv("LEVEL_API_TOKEN", "local-fixture")
	run := func() error {
		cmd := RootCmd()
		cmd.SetArgs([]string{"sync", "--full", "--strict", "--resources", "devices", "--db", path})
		return cmd.Execute()
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cursors, []string{"", "device-b"}) {
		t.Fatalf("page requests %v", cursors)
	}
	db, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want int) {
		t.Helper()
		var complete int
		if err := db.DB().QueryRow("SELECT last_attempt_complete FROM sync_state WHERE resource_type='devices'").Scan(&complete); err != nil || complete != want {
			t.Fatalf("completion=%d, error=%v", complete, err)
		}
	}
	check(1)
	if n, err := db.Count("devices"); err != nil || n != 3 {
		t.Fatalf("stored %d, error=%v", n, err)
	}
	broken = true
	if err := run(); err == nil {
		t.Fatal("accepted an invalid continuation")
	}
	check(0)
	if n, err := db.Count("devices"); err != nil || n != 3 {
		t.Fatalf("incomplete walk lost prior rows: %d, %v", n, err)
	}
	db.Close()

}
