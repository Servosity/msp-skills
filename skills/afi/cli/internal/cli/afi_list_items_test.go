// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"afi-pp-cli/internal/store"
)

func TestAfiListAndSyncOmittedItems(t *testing.T) {
	withTempLearnHome(t)
	pages := map[string]string{"": `{"next_page_token":"B"}`, "B": `{"items":[{"id":"kept"}],"next_page_token":"C"}`, "C": `{}`}
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := r.URL.Query().Get("page_token")
		calls = append(calls, token)
		page, ok := pages[token]
		if r.URL.Path != "/api/v1/applications/me/installations" || !ok {
			t.Errorf("unexpected request %s", r.URL)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, page)
	}))
	defer srv.Close()
	t.Setenv("AFI_BASE_URL", srv.URL)
	t.Setenv("AFI_API_KEY", "")
	out, _, err := runRootArgs(t, "applications", "--all", "--no-cache", "--data-source", "live", "--json")
	var result struct{ Results []struct{ ID string } }
	if err != nil || json.Unmarshal([]byte(out), &result) != nil || len(result.Results) != 1 || result.Results[0].ID != "kept" || len(calls) != 3 {
		t.Fatalf("list: %v, %q, calls %v", err, out, calls)
	}
	dbPath := filepath.Join(t.TempDir(), "mirror.db")
	_, _, err = runRootArgs(t, "sync", "--resources", "applications", "--full", "--max-pages", "0", "--db", dbPath, "--no-cache")
	if err != nil || len(calls) != 6 {
		t.Fatalf("sync: %v, calls %v", err, calls)
	}
	db, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if n, err := db.Count("applications"); err != nil || n != 1 {
		t.Fatalf("sync stored %d: %v", n, err)
	}
	for _, malformed := range []string{`{"message":"error"}`, `{"items":{}}`, `{"next_page_token":17}`, `null`} {
		pages[""] = malformed
		if _, _, err := runRootArgs(t, "applications", "--all", "--no-cache", "--data-source", "live", "--json"); err == nil {
			t.Errorf("accepted %s", malformed)
		}
	}
}
