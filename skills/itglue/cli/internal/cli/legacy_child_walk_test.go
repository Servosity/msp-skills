// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"encoding/json"
	"fmt"
	"itglue-pp-cli/internal/store"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestLegacyChildWalkSelection(t *testing.T) {
	// Executing the root command installs the fixture's credential scope.
	// Restore the previous scope before another in-process command runs.
	hash, legacy, label := currentDefaultDBScope()
	suppressed := currentDefaultDBClaimSuppressed()
	t.Cleanup(func() {
		defaultDBScopeState.Lock()
		defer defaultDBScopeState.Unlock()
		defaultDBScopeState.hash = hash
		defaultDBScopeState.legacyHash = legacy
		defaultDBScopeState.label = label
		defaultDBScopeState.claimSuppressed = suppressed
	})
	home := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(key, home)
	}
	path := filepath.Join(home, "data.db")
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, parent := range []string{"organizations"} {
		if _, _, _, err := db.UpsertBatchDetailed(parent, []json.RawMessage{json.RawMessage(`{"id":"fixture"}`)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"/organizations/fixture/relationships/configurations": false, "/organizations/fixture/relationships/contacts": false, "/organizations/fixture/relationships/documents": false}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != "GET" {
			t.Errorf("unexpected %s", r.Method)
		}
		if _, ok := want[r.URL.Path]; ok {
			want[r.URL.Path] = true
			fmt.Fprint(w, `{"data":[{"id":"event-1"}]}`)
			return
		}
		if r.URL.Path == "/relationships" {
			t.Error("unexpected flat relationships request")
		}
		fmt.Fprint(w, `{"data":[]}`)
	}))
	defer server.Close()
	t.Setenv("ITGLUE_BASE_URL", server.URL)
	t.Setenv("ITGLUE_API_KEY", "local-fixture")
	cmd := RootCmd()
	cmd.SetArgs([]string{"sync", "--concurrency", "1", "--resources", "relationships", "--db", path})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	for route, hit := range want {
		if !hit {
			t.Errorf("missing GET %s", route)
		}
	}
}
