// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"pipedrive-pp-cli/internal/cliutil/testenv"
	"pipedrive-pp-cli/internal/store"
	"runtime"
	"strconv"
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
		args = append([]string{"sync", "--strict", "--concurrency", "1", "--rate-limit", "0", "--db", dbPath}, args...)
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
		// Some child endpoints omit pagination altogether. An initial short
		// response remains a valid complete walk for that parent.
		if mode.Load() == 5 && r.URL.Path == "/deals/41/files" {
			fmt.Fprintf(w, `{"success":true,"data":[{"id":1200}]}`)
			return
		}
		if mode.Load() == 4 && start == "38" && r.URL.Path == "/deals/41/files" {
			fmt.Fprintf(w, `{"success":true,"data":%s}`, rows)
			return
		}
		echo := ""
		if start != "" {
			offset, err := strconv.Atoi(start)
			if err != nil {
				t.Error(err)
			}
			if mode.Load() == 3 && start == "38" && r.URL.Path == "/deals" {
				offset = 0
				rows = `[{"id":41}]`
			}
			echo = fmt.Sprintf(`,"start":%d`, offset)
		}
		next := ""
		if more {
			next = `,"next_start":38`
		}
		fmt.Fprintf(w, `{"success":true,"data":%s,"additional_data":{"pagination":{"more_items_in_collection":%t%s%s}}}`, rows, more, next, echo)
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
	}{{3, "deals"}, {4, "deals_files"}, {1, "deals"}, {2, "deals_files"}} {
		mode.Store(tc.mode)
		_, before := syncAttempt(t, path, tc.resource)
		run(false, args...)
		complete, after := syncAttempt(t, path, tc.resource)
		if complete || after != before {
			t.Fatalf("%s incomplete attempt advanced %s to %s or marked complete=%v", tc.resource, before, after, complete)
		}
		assertSyncedRows(t, path, "deals", "41", "79")
		assertSyncedRows(t, path, "deals_files", "1200\x0041", "1238\x0041", "1200\x0079", "1238\x0079")
	}
	mode.Store(5)
	run(true, args...)
	for _, resource := range []string{"deals", "deals_files"} {
		complete, _ := syncAttempt(t, path, resource)
		if !complete {
			t.Fatal("genuine completed walk marked incomplete", resource)
		}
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

// Resumed walks keep their paging contract even across separate CLI processes.
func TestCompiledResumedOffsetMetadata(t *testing.T) {
	var vendor atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/activities" {
			t.Errorf("unexpected route %s", r.URL.Path)
		}
		switch r.URL.Query().Get("start") {
		case "0":
			if vendor.Load() {
				fmt.Fprint(w, `{"data":[{"id":1}],"additional_data":{"pagination":{"start":0,"more_items_in_collection":true,"next_start":38}}}`)
				return
			}
			fmt.Fprint(w, `{"data":[`)
			for i := 1; i <= 100; i++ {
				if i > 1 {
					fmt.Fprint(w, ",")
				}
				fmt.Fprintf(w, `{"id":%d}`, i)
			}
			fmt.Fprint(w, "]}")
		case "100", "38":
			fmt.Fprint(w, `{"data":[{"id":101}]}`)
		default:
			t.Errorf("unexpected offset %v", r.URL.Query())
		}
	}))
	defer server.Close()
	path, run := compiledSync(t, server)
	args := []string{"--resources", "activities"}
	run(true, append(args, "--max-pages", "1")...)
	run(true, args...)
	assertSyncedRows(t, path, "activities", "1", "100", "101")
	_, previous := syncAttempt(t, path, "activities")
	vendor.Store(true)
	run(true, append(args, "--max-pages", "1")...)
	run(false, args...)
	complete, current := syncAttempt(t, path, "activities")
	if complete || current != previous {
		t.Fatalf("resumed vendor walk: complete=%v, watermark %s (was %s)", complete, current, previous)
	}
}

func TestCompiledReleaseOffsetUpgrade(t *testing.T) {
	for _, tc := range []struct{ key, resource string }{{"PIPEDRIVE_TEST_RELEASE_CLI", "activities"}, {"PIPEDRIVE_TEST_PREVIOUS_CLI", "activities"}, {"PIPEDRIVE_TEST_RELEASE_CLI", "leads"}} {
		t.Run(tc.key+"-"+tc.resource, func(t *testing.T) {
			key, resource := tc.key, tc.resource
			old := os.Getenv(key)
			if old == "" {
				t.Skip("set " + key + " to the baseline CLI for cross-version verification")
			}
			var seed atomic.Bool
			seed.Store(true)
			var replayHead atomic.Bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path != "/"+resource {
					t.Error(r.URL.Path)
				}
				if !seed.Load() && r.URL.Query().Has("updated_since") {
					t.Error("replayed offset inherited a partial watermark")
					fmt.Fprint(w, `{"data":[]}`)
					return
				}
				offset := r.URL.Query().Get("start")
				switch offset {
				case "", "0":
					if !seed.Load() {
						replayHead.Store(true)
					}
					fmt.Fprint(w, `{"data":[`)
					for i := 1; i <= 100; i++ {
						if i > 1 {
							fmt.Fprint(w, ",")
						}
						fmt.Fprintf(w, `{"id":%d}`, i)
					}
					fmt.Fprint(w, "]}")
				case "100":
					fmt.Fprint(w, `{"data":[{"id":101}]}`)
				default:
					t.Errorf("unexpected offset %q", offset)
				}
			}))
			defer server.Close()
			path, run := compiledSync(t, server)
			args := []string{"--resources", resource}
			legacy := append([]string{"sync", "--strict", "--max-pages", "1", "--db", path}, args...)
			if out, err := exec.Command(old, legacy...).CombinedOutput(); err != nil {
				t.Fatalf("seeding released DB: %v\n%s", err, out)
			}
			db, err := store.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			var cursor string
			err = db.DB().QueryRow("SELECT last_cursor FROM sync_state WHERE resource_type=?", resource).Scan(&cursor)
			db.Close()
			if err != nil || cursor != "100" {
				t.Fatalf("baseline saved %q, error %v", cursor, err)
			}
			seed.Store(false)
			run(true, append(args, "--max-pages", "1")...)
			run(true, args...)
			if !replayHead.Load() {
				t.Fatal("ambiguous legacy cursor bypassed the first page")
			}
			assertSyncedRows(t, path, resource, "1", "100", "101")
			complete, _ := syncAttempt(t, path, resource)
			if !complete {
				t.Fatal("metadata-free upgrade incomplete")
			}
		})
	}
}
