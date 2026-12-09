// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"rootly-pp-cli/internal/store"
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
	for _, parent := range []string{"alerts", "incidents"} {
		if _, _, _, err := db.UpsertBatchDetailed(parent, []json.RawMessage{json.RawMessage(`{"id":"fixture"}`)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"/v1/alerts/fixture/events": 0, "/v1/incidents/fixture/events": 0}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != "GET" {
			t.Errorf("unexpected %s", r.Method)
		}
		if _, ok := want[r.URL.Path]; ok {
			want[r.URL.Path]++
			if r.URL.Query().Get("page[number]") == "" {
				fmt.Fprint(w, `{"data":[{"id":"event-0"}],"links":{"next":"?page%5Bnumber%5D=2"}}`)
				return
			}
			if r.URL.Query().Get("page[number]") != "2" {
				t.Errorf("unexpected page %s", r.URL)
			}
			fmt.Fprint(w, `{"data":[{"id":"event-1"}]}`)
			return
		}

		fmt.Fprint(w, `{"data":[]}`)
	}))
	defer server.Close()
	t.Setenv("ROOTLY_BASE_URL", server.URL)
	t.Setenv("ROOTLY_API_KEY", "local-fixture")
	cmd := RootCmd()
	cmd.SetArgs([]string{"sync", "--concurrency", "1", "--resources", "alerts,incidents", "--db", path})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	for route, hit := range want {
		if hit != 2 {
			t.Errorf("expected two event pages from %s, got %d", route, hit)
		}
	}
}
