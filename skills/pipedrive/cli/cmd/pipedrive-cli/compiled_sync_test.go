// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package main

import (
	"encoding/json"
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
	"sync"
	"sync/atomic"
	"testing"
	"time"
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

func TestCompiledOffsetQueryWindow(t *testing.T) {
	type request struct {
		offset int
		since  string
	}
	for _, scenario := range []string{"same", "changed", "omitted", "failed-full"} {
		t.Run(scenario, func(t *testing.T) {
			old := os.Getenv("PIPEDRIVE_TEST_RELEASE_CLI")
			var mu sync.Mutex
			var calls []request
			var firstSince string
			var legacy, broken atomic.Bool
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/leads" {
					t.Error(r.URL.Path)
				}
				w.Header().Set("Content-Type", "application/json")
				offset, _ := strconv.Atoi(r.URL.Query().Get("start"))
				since := r.URL.Query().Get("updated_since")
				mu.Lock()
				calls = append(calls, request{offset, since})
				if firstSince == "" && since != "" {
					firstSince = since
				}
				fixed := firstSince
				mu.Unlock()
				if broken.Load() {
					http.Error(w, "fixture first page unavailable", 400)
					return
				}
				// IDs 101..200 are eligible at the first seven-day cutoff and age
				// out as soon as that cutoff moves. IDs 201..301 remain eligible.
				low := 1
				if since != "" {
					low = 101
					if since > fixed {
						low = 201
					}
				}
				ids := []map[string]int{}
				for i := low + offset; i <= 301 && len(ids) < 100; i++ {
					id := i
					if legacy.Load() && i == 1 {
						id = 9001
					}
					ids = append(ids, map[string]int{"id": id})
				}
				json.NewEncoder(w).Encode(map[string]any{"data": ids})
			}))
			defer server.Close()
			path, run := compiledSync(t, server)
			wire := func() []request {
				mu.Lock()
				defer mu.Unlock()
				got := calls
				calls = nil
				return got
			}
			cursor := func() (resume string, complete bool) {
				t.Helper()
				db, err := store.OpenReadOnly(path)
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				if err := db.DB().QueryRow("SELECT last_cursor,last_attempt_complete FROM sync_state WHERE resource_type='leads'").Scan(&resume, &complete); err != nil {
					t.Fatal(err)
				}
				return
			}
			checkRows := func(first, last int) {
				t.Helper()
				db, err := store.OpenReadOnly(path)
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				var count int
				if err := db.DB().QueryRow("SELECT count(*) FROM resources WHERE resource_type='leads' AND CAST(id AS INTEGER) BETWEEN ? AND ?", first, last).Scan(&count); err != nil || count != last-first+1 {
					t.Fatalf("IDs %d..%d: count %d, error %v", first, last, count, err)
				}
			}
			args := []string{"--resources", "leads"}
			if old != "" {
				legacy.Store(true)
				cmd := exec.Command(old, "sync", "--resources", "leads", "--db", path, "--max-pages", "1", "--strict")
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("legacy seed: %v %s", err, out)
				}
			} else if scenario == "failed-full" {
				// Keep the replay regression in the ordinary suite as well. The
				// release-binary path above additionally exercises schema migration.
				legacy.Store(true)
				run(true, append(args, "--max-pages", "1")...)
				db, err := store.Open(path)
				if err != nil {
					t.Fatal(err)
				}
				_, err = db.DB().Exec("UPDATE sync_state SET last_cursor='100',last_synced_at='2026-01-01T00:00:00Z' WHERE resource_type='leads'")
				db.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
			wire()
			legacy.Store(false)
			if scenario == "failed-full" {
				db, err := store.OpenReadOnly(path)
				if err != nil {
					t.Fatal(err)
				}
				var legacyCursor, watermark string
				err = db.DB().QueryRow("SELECT last_cursor,last_synced_at FROM sync_state WHERE resource_type='leads'").Scan(&legacyCursor, &watermark)
				db.Close()
				if err != nil || legacyCursor != "100" || watermark == "" {
					t.Fatalf("legacy seed cursor=%q watermark=%q error=%v", legacyCursor, watermark, err)
				}
				broken.Store(true)
				run(false, append(args, "--full")...)
				if got := wire(); len(got) != 1 || got[0] != (request{0, ""}) {
					t.Fatal("failed full request", got)
				}
				checkpoint, complete := cursor()
				_, after := syncAttempt(t, path, "leads")
				if complete || checkpoint == "" || after != watermark {
					t.Fatalf("lost initial replay intent: cursor=%s old=%s new=%s", checkpoint, watermark, after)
				}
				checkRows(2, 100)
				assertSyncedRows(t, path, "leads", "9001")
				broken.Store(false)
				run(true, args...)
				got := wire()
				if len(got) != 4 || got[0] != (request{0, ""}) || got[3] != (request{300, ""}) {
					t.Fatal("wrong recovery window", got)
				}
				checkRows(1, 301)
				assertSyncedRows(t, path, "leads", "9001")
			} else {
				capSeven := []string{"--resources", "leads", "--since", "7d", "--max-pages", "1"}
				run(true, capSeven...)
				got := wire()
				if len(got) != 1 || got[0].offset != 0 || got[0].since == "" {
					t.Fatal("first relative window", got)
				}
				saved := got[0].since
				checkRows(101, 200)
				checkpoint, complete := cursor()
				if complete || checkpoint == "" {
					t.Fatal("missing capped checkpoint", checkpoint, complete)
				}
				switch scenario {
				case "same":
					// Ensure re-resolving the relative flag would change its wire value.
					time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
					run(true, capSeven...)
					got = wire()
					if len(got) != 1 || got[0] != (request{100, saved}) {
						t.Fatal("moved relative window", got, saved)
					}
					if _, complete = cursor(); complete {
						t.Fatal("full intermediate page completed the walk")
					}
					run(true, capSeven...)
					got = wire()
					if len(got) != 1 || got[0] != (request{200, saved}) {
						t.Fatal("third page left original window", got)
					}
					checkRows(101, 301)
				case "changed":
					run(true, append(args, "--since", "2d")...)
					got = wire()
					if len(got) != 2 || got[0].offset != 0 || got[0].since <= saved || got[1] != (request{100, got[0].since}) {
						t.Fatal("changed selection did not restart", got)
					}
					checkRows(201, 301)
				case "omitted":
					run(true, args...)
					got = wire()
					if len(got) != 4 || got[0] != (request{0, ""}) || got[3] != (request{300, ""}) {
						t.Fatal("plain sync inherited filtered checkpoint", got)
					}
					checkRows(1, 301)
				}
			}
			if checkpoint, complete := cursor(); !complete || checkpoint != "" {
				t.Fatalf("final completion=%v cursor=%s", complete, checkpoint)
			}
		})
	}
}

func TestCompiledOffsetPrefixRewind(t *testing.T) {
	for _, scenario := range []string{"empty-cache", "retained-history", "legacy-window", "during-fetch"} {
		t.Run(scenario, func(t *testing.T) {
			var history, fail atomic.Bool
			history.Store(true)
			type page struct {
				start int
				since string
			}
			requests := make(chan page, 20)
			// The final response can race an independent SQLite cache edit.
			var removeDuringFetch atomic.Pointer[store.Store]
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				start, err := strconv.Atoi(r.URL.Query().Get("start"))
				if err != nil || r.URL.Path != "/leads" {
					t.Errorf("unexpected request %v", r.URL)
				}
				requests <- page{start, r.URL.Query().Get("updated_since")}
				if fail.Load() {
					http.Error(w, "unavailable", 400)
					return
				}
				if db := removeDuringFetch.Swap(nil); db != nil {
					if _, err := db.DB().Exec("DELETE FROM resources WHERE resource_type='leads' AND id='27'"); err != nil {
						t.Error(err)
					}
				}
				var rows []map[string]int
				if history.Load() {
					rows = append(rows, map[string]int{"id": 9001})
				} else {
					for id := start + 1; id <= 301 && len(rows) < 100; id++ {
						rows = append(rows, map[string]int{"id": id})
					}
				}
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(map[string]any{"data": rows})
			}))
			defer server.Close()
			path, run := compiledSync(t, server)
			args := []string{"--resources", "leads", "--since", "7d"}
			capArgs := append(args, "--max-pages", "1")
			run(true, args...)
			<-requests
			_, lastSuccess := syncAttempt(t, path, "leads")
			history.Store(false)
			run(true, capArgs...)
			window := <-requests
			if window.start != 0 || window.since == "" {
				t.Fatal(window)
			}
			wantPages := func(starts ...int) {
				t.Helper()
				if len(requests) != len(starts) {
					t.Fatalf("got %d requests, want offsets %v", len(requests), starts)
				}
				for _, start := range starts {
					if got := <-requests; got != (page{start, window.since}) {
						t.Fatalf("got page %+v, want %d in window %s", got, start, window.since)
					}
				}
			}
			db, err := store.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			switch scenario {
			case "empty-cache":
				_, err = db.DB().Exec("DELETE FROM resources WHERE resource_type='leads'")
			case "retained-history":
				// The row count stays identical even though one prefix ID is gone.
				_, err = db.DB().Exec("UPDATE resources SET id='9002' WHERE resource_type='leads' AND id='27'")
			case "legacy-window":
				// Published window checkpoints predate the cache-removal counter.
				_, err = db.DB().Exec(`UPDATE sync_state SET last_cursor='offset-window:' ||
					json_remove(substr(last_cursor, length('offset-window:')+1), '$.cache_removals')
					WHERE resource_type='leads'`)
			case "during-fetch":
				removeDuringFetch.Store(db)
				run(false, args...)
				wantPages(100, 200, 300)
			}
			if err != nil {
				t.Fatal(err)
			}
			// A failed rewind must retain the original window and last success.
			time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
			fail.Store(true)
			run(false, args...)
			wantPages(0)
			if complete, watermark := syncAttempt(t, path, "leads"); complete || watermark != lastSuccess {
				t.Fatalf("failed rewind completion=%v watermark=%s want %s", complete, watermark, lastSuccess)
			}
			fail.Store(false)
			run(true, capArgs...)
			wantPages(0)
			run(true, capArgs...)
			wantPages(100)
			run(true, args...)
			wantPages(200, 300)
			var count int
			err = db.DB().QueryRow("SELECT count(*) FROM resources WHERE resource_type='leads' AND CAST(id AS INTEGER) BETWEEN 1 AND 301").Scan(&count)
			if err != nil || count != 301 {
				t.Fatalf("restored %d of 301 IDs, error %v", count, err)
			}
			if scenario != "empty-cache" {
				assertSyncedRows(t, path, "leads", "9001")
			}
			if complete, _ := syncAttempt(t, path, "leads"); !complete {
				t.Fatal("restored prefix did not complete")
			}
		})
	}
}

func TestCompiledFullOffsetWalkPrunesStaleLeads(t *testing.T) {
	var reduced atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/leads" || r.URL.Query().Get("start") != "0" {
			t.Errorf("unexpected request %v", r.URL)
		}
		rows := `[{"id":1},{"id":2},{"id":3},{"id":4}]`
		if reduced.Load() {
			rows = `[{"id":2}]`
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"data":%s,"additional_data":{"pagination":{"start":0,"more_items_in_collection":false}}}`, rows)
	}))
	defer server.Close()

	path, run := compiledSync(t, server)
	args := []string{"--full", "--resources", "leads"}
	run(true, args...)
	assertSyncedRows(t, path, "leads", "1", "2", "3", "4")
	reduced.Store(true)
	run(true, args...)

	db, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var remaining int
	if err := db.DB().QueryRow("SELECT count(*) FROM resources WHERE resource_type='leads'").Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 1 {
		t.Fatalf("full sync retained %d leads, want only lead 2", remaining)
	}
	assertSyncedRows(t, path, "leads", "2")
	if complete, _ := syncAttempt(t, path, "leads"); !complete {
		t.Fatal("full sync did not complete after pruning its stale rows")
	}
}
