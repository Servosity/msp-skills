// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"pandadoc-pp-cli/internal/store"
	"path/filepath"
	"testing"
)

func TestLegacyChildWalkSelection(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(key, home)
	}
	path := filepath.Join(home, "data.db")
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, parent := range []string{"documents"} {
		if _, _, _, err := db.UpsertBatchDetailed(parent, []json.RawMessage{json.RawMessage(`{"id":"fixture"}`)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"/public/beta/documents/fixture/ai-metadata": false, "/public/v2/documents/fixture/audit-trail": false}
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

		fmt.Fprint(w, `{"data":[]}`)
	}))
	defer server.Close()
	t.Setenv("PANDADOC_BASE_URL", server.URL)
	t.Setenv("PANDADOC_API_KEY", "local-fixture")
	cmd := RootCmd()
	cmd.SetArgs([]string{"sync", "--concurrency", "1", "--resources", "public", "--db", path})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	for route, hit := range want {
		if !hit {
			t.Errorf("missing GET %s", route)
		}
	}
}
