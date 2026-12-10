// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"pipedrive-pp-cli/internal/cliutil/testenv"
	"pipedrive-pp-cli/internal/store"
	"runtime"
	"sync/atomic"
	"testing"
)

// Build the shipping CLI before isolating its configuration and data directories.
func compiledSync(t *testing.T, server *httptest.Server) (string, func(bool, ...string)) {
	t.Helper()
	home := t.TempDir()
	binary := filepath.Join(home, "pipedrive-cli")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	testenv.Isolate(t)
	t.Setenv("PIPEDRIVE_BASE_URL", server.URL)
	t.Setenv("PIPEDRIVE_API_KEY", "fixture")
	dbPath := filepath.Join(home, "sync.db")
	return dbPath, func(success bool, args ...string) {
		t.Helper()
		args = append([]string{"sync", "--strict", "--concurrency", "1", "--db", dbPath}, args...)
		output, err := exec.Command(binary, args...).CombinedOutput()
		if (err == nil) != success {
			t.Fatalf("%v: %v\n%s", args, err, output)
		}
	}
}

func syncAttempt(t *testing.T, path, resource string) (complete bool, watermark string) {
	t.Helper()
	db, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	err = db.DB().QueryRow("SELECT last_attempt_complete,last_synced_at FROM sync_state WHERE resource_type=?", resource).Scan(&complete, &watermark)
	if err != nil {
		t.Fatal(err)
	}
	return complete, watermark
}

func TestCompiledOffsetCompleteness(t *testing.T) {
	var mode atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// Each parent owns its own start sequence and composite child IDs.
		rows := "[]"
		more := false
		start := r.URL.Query().Get("start")
		if r.URL.Path == "/deals" {
			switch start {
			case "0":
				more = true
				if mode.Load() != 1 {
					rows = `[{"id":41}]`
				}
			case "38":
				rows = `[{"id":79}]`
			default:
				t.Errorf("unexpected deals start %q", start)
			}
		} else if start != "" {
			switch start {
			case "0":
				more = true
				rows = `[{"id":1200}]`
				if mode.Load() == 2 && r.URL.Path == "/deals/41/files" {
					rows = "[]"
				}
			case "38":
				rows = `[{"id":1238}]`
			default:
				t.Errorf("unexpected %s start %q", r.URL.Path, start)
			}
		}
		next := ""
		if more {
			next = `,"next_start":38`
		}
		fmt.Fprintf(w, `{"success":true,"data":%s,"additional_data":{"pagination":{"more_items_in_collection":%t%s}}}`, rows, more, next)
	}))
	defer server.Close()
	path, run := compiledSync(t, server)
	args := []string{"--full", "--resources", "deals"}
	run(true, args...)
	for _, resource := range []string{"deals_files", "deals_flow", "deals_mail_messages", "participants"} {
		for _, parent := range []string{"41", "79"} {
			assertSyncedRows(t, path, resource, "1200\x00"+parent, "1238\x00"+parent)
		}
	}
	for _, tc := range []struct {
		mode     int32
		resource string
	}{{1, "deals"}, {2, "deals_files"}} {
		mode.Store(tc.mode)
		_, before := syncAttempt(t, path, tc.resource)
		run(false, args...)
		complete, after := syncAttempt(t, path, tc.resource)
		if complete || after > before {
			t.Fatalf("%s incomplete attempt advanced %s to %s or marked complete=%v", tc.resource, before, after, complete)
		}
		assertSyncedRows(t, path, "deals", "41", "79")
		assertSyncedRows(t, path, "deals_files", "1200\x0041", "1238\x0041", "1200\x0079", "1238\x0079")
	}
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
