// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"

	"apple-business-pp-cli/internal/cliutil/testenv"
	"apple-business-pp-cli/internal/store"
)

func TestSyncDeclaredTotalCheckpoint(t *testing.T) {
	for _, tc := range []struct {
		name      string
		total     any
		duplicate bool
		cap       int
		done      int
	}{
		{"stable", 200, false, 0, 1}, {"stable-at-cap", 200, false, 2, 1},
		{"live-token-at-cap", 200, false, 1, 0}, {"changed", 199, false, 0, 0},
		{"duplicate", 200, true, 0, 0}, {"fractional", 199.75, false, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			testenv.Isolate(t)
			dbPath := filepath.Join(t.TempDir(), "mirror.db")
			db, err := store.Open(dbPath)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if _, _, err := db.UpsertBatch("devices", []json.RawMessage{json.RawMessage(`{"id":"old","type":"orgDevices"}`)}); err != nil {
				t.Fatal(err)
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				if r.URL.Path != "/v1/orgDevices" || q.Get("limit") != "100" {
					t.Errorf("unexpected request %s", r.URL)
				}
				var next any = "next"
				var total any = 200
				start := 0
				if c := q.Get("cursor"); c != "" {
					if c != "next" {
						t.Errorf("unexpected cursor %q", c)
					}
					next, total, start = nil, tc.total, 100
					if tc.duplicate {
						start--
					}
				}
				var rows []map[string]string
				for i := start; i < start+100; i++ {
					id := "dev-" + strconv.Itoa(i)
					rows = append(rows, map[string]string{"id": id, "type": "orgDevices"})
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"data": rows, "links": map[string]any{}, "meta": map[string]any{"paging": map[string]any{"total": total, "nextCursor": next, "limit": 100}}})
			}))
			defer srv.Close()
			t.Setenv("APPLE_BUSINESS_BASE_URL", srv.URL+"/v1")
			t.Setenv("APPLE_BUSINESS_ACCESS_TOKEN", "fixture-key")

			_, _, err = runRootArgs(t, "sync", "--resources", "devices", "--full", "--max-pages", strconv.Itoa(tc.cap), "--db", dbPath)
			var done int
			if qerr := db.DB().QueryRow("SELECT last_attempt_complete FROM sync_state WHERE resource_type='devices'").Scan(&done); qerr != nil || done != tc.done {
				t.Fatalf("checkpoint %d, want %d: %v (sync %v)", done, tc.done, qerr, err)
			}
			if tc.done == 1 && err != nil {
				t.Fatal(err)
			}
			if _, err := db.Get("devices", "old"); err != nil {
				t.Fatalf("count-based walk removed an existing device: %v", err)
			}
		})
	}
}
