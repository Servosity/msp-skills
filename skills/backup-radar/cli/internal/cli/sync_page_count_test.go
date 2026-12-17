// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"

	"backup-radar-pp-cli/internal/cliutil/testenv"
	"backup-radar-pp-cli/internal/store"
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
			if _, _, err := db.UpsertBatch("devices", []json.RawMessage{json.RawMessage(`{"br_device_id":"old","device_id":"old"}`)}); err != nil {
				t.Fatal(err)
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				if r.URL.Path != "/v3/clients/devices" || q.Get("page_size") != "100" {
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
					rows = append(rows, map[string]string{"br_device_id": id, "device_id": id})
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"total_count": total, "data": rows, "next_cursor": next})
			}))
			defer srv.Close()
			t.Setenv("BACKUP_RADAR_BASE_URL", srv.URL+"/v3")
			t.Setenv("BACKUP_RADAR_API_KEY", "fixture-key")
			t.Setenv("BACKUP_RADAR_V2_API_KEY", "")
			_, err = runRadarCmd(t, "", "sync", "--resources", "devices", "--full", "--max-pages", strconv.Itoa(tc.cap), "--db", dbPath)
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
