// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"proofpoint-pp-cli/internal/cliutil/testenv"
	"proofpoint-pp-cli/internal/store"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Build the shipping CLI before isolating its configuration and data directories.
func compiledSync(t *testing.T, server *httptest.Server) (string, func(bool, ...string)) {
	t.Helper()
	home := t.TempDir()
	binary := filepath.Join(home, "proofpoint-cli")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	testenv.Isolate(t)
	t.Setenv("PROOFPOINT_BASE_URL", server.URL)
	t.Setenv("PROOFPOINT_SERVICE_PRINCIPAL", "fixture")
	t.Setenv("PROOFPOINT_API_SECRET", "fixture")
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

func storedIDs(t *testing.T, path, query string, args ...any) []string {
	t.Helper()
	db, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.DB().Query(query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return ids
}

func TestCompiledSIEMWindowsAndEmptyCollections(t *testing.T) {
	var phase atomic.Int32
	firstEnd := time.Now().UTC().Truncate(time.Minute).Add(-2 * time.Minute)
	keys := []string{"clicksBlocked", "clicksPermitted", "messagesBlocked", "messagesDelivered"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		end := firstEnd
		if phase.Load() > 0 {
			end = end.Add(time.Minute)
		}
		q := r.URL.Query()
		start := end.Add(-time.Hour)
		if phase.Load() == 0 || strings.Contains(r.URL.Path, "clicks") {
			if q.Get("sinceSeconds") != "3600" {
				t.Errorf("%s fresh window %v", r.URL.Path, q)
			}
		} else {
			interval := strings.Split(q.Get("interval"), "/")
			if len(interval) != 2 || q.Has("sinceSeconds") {
				t.Errorf("incremental window %v", q)
				http.Error(w, "invalid interval", 400)
				return
			}
			var err error
			start, err = time.Parse(time.RFC3339, interval[0])
			if err != nil {
				t.Error(err)
			}
			stop, err := time.Parse(time.RFC3339, interval[1])
			if err != nil || stop.Sub(start) > time.Hour || stop.Sub(start) < 30*time.Second {
				t.Errorf("invalid bounds %v", interval)
			}
			prior := firstEnd
			if phase.Load() > 1 {
				prior = end
			}
			if start.After(prior) {
				t.Errorf("gap after %s before %s", prior, start)
			}
		}
		data := map[string]any{"queryEndTime": end.Format(time.RFC3339)}
		for _, key := range keys {
			data[key] = []any{}
		}
		if phase.Load() < 2 && r.URL.Path == "/siem/messages/blocked" {
			events := []map[string]string{}
			for _, ev := range []struct {
				offset time.Duration
				id     string
			}{{-5 * time.Second, "older"}, {10 * time.Second, "gap"}, {48 * time.Second, "newer"}} {
				when := firstEnd.Add(ev.offset)
				if when.After(start) && !when.After(end) {
					events = append(events, map[string]string{"GUID": ev.id})
				}
			}
			data["messagesBlocked"] = events
		}
		if phase.Load() == 3 {
			delete(data, "queryEndTime")
		}
		if phase.Load() == 4 {
			data["queryEndTime"] = "invalid"
		}
		if err := json.NewEncoder(w).Encode(data); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	path, run := compiledSync(t, server)
	for i := int32(0); i <= 4; i++ {
		phase.Store(i)
		run(i < 3)
		for _, res := range []string{"siem-messages-blocked", "siem-messages-delivered"} {
			complete, at := syncAttempt(t, path, res)
			expected := firstEnd
			if i > 0 {
				expected = expected.Add(time.Minute)
			}
			if complete != (i < 3) || at != expected.Format(time.RFC3339) {
				t.Fatalf("%s phase %d complete=%v time=%s want %s", res, i, complete, at, expected)
			}
		}
		ids := storedIDs(t, path, "SELECT id FROM resources ORDER BY id")
		want := []string{"older"}
		if i > 0 {
			want = []string{"gap", "newer", "older"}
		}
		if !slices.Equal(ids, want) {
			t.Fatalf("phase %d stored %v, want %v", i, ids, want)
		}
	}
	phase.Store(2)
	run(true, "--resources", "siem-clicks-blocked,siem-clicks-permitted")
	if ids := storedIDs(t, path, "SELECT id FROM resources WHERE resource_type LIKE 'siem-clicks-%'"); len(ids) > 0 {
		t.Fatal("empty click feeds stored", ids)
	}
}

func TestCompiledSIEMBaselineReplay(t *testing.T) {
	baseline := os.Getenv("PROOFPOINT_TEST_BASELINE_CLI")
	if baseline == "" {
		t.Skip("set PROOFPOINT_TEST_BASELINE_CLI to the CLI built from 892ce31fa2 to exercise cross-version migration")
	}
	var baselineRun atomic.Bool
	baselineRun.Store(true)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/siem/all" {
			t.Errorf("unexpected route %s", r.URL.Path)
		}
		clicks := []map[string]string{{"id": "click-1", "GUID": "same"}, {"id": "click-2", "GUID": "same"}}
		if baselineRun.Load() {
			clicks = append(clicks, map[string]string{"id": "history", "GUID": "old"})
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"queryEndTime": time.Now().UTC().Truncate(time.Minute), "clicksBlocked": clicks, "clicksPermitted": []any{}, "messagesBlocked": []any{}, "messagesDelivered": []any{}})
	}))
	defer server.Close()
	path, run := compiledSync(t, server)
	args := []string{"--full", "--resources", "siem", "--param", "format=json", "--param", "sinceSeconds=600"}
	cmd := exec.Command(baseline, append([]string{"sync", "--db", path}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("baseline seed: %v\n%s", err, out)
	}
	queries := []string{"SELECT id FROM resources WHERE resource_type='siem' ORDER BY id", "SELECT id FROM siem ORDER BY id", "SELECT id FROM resources_fts WHERE resource_type='siem' ORDER BY id"}
	baselineRun.Store(false)
	for i := 0; i < 3; i++ {
		want := []string{"click-1", "click-2", "history"}
		if i > 0 {
			run(true, args...)
			want = []string{"clicksBlocked:click-1", "clicksBlocked:click-2", "history"}
		}
		for _, query := range queries {
			if ids := storedIDs(t, path, query); !slices.Equal(ids, want) {
				t.Fatalf("run %d %s = %v, want %v", i, query, ids, want)
			}
		}
	}
}

func TestCompiledSIEMCatchesUpAcrossBoundedWindows(t *testing.T) {
	// Simulate a cache whose last successful daily run ended over two hours ago.
	first := time.Now().UTC().Truncate(time.Minute).Add(-135 * time.Minute)
	var lastEnd atomic.Int64
	lastEnd.Store(first.Unix())
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		end := first
		if requests.Add(1) > 1 {
			bounds := strings.Split(r.URL.Query().Get("interval"), "/")
			if len(bounds) != 2 {
				http.Error(w, "missing interval", 400)
				return
			}
			start, err := time.Parse(time.RFC3339, bounds[0])
			if err != nil {
				t.Error(err)
			}
			stop, err := time.Parse(time.RFC3339, bounds[1])
			if err != nil {
				t.Error(err)
			}
			end = stop.Truncate(time.Minute)
			previous := time.Unix(lastEnd.Load(), 0).UTC()
			if end.Before(previous) || start.After(previous) || stop.Sub(start) > time.Hour {
				t.Errorf("gap or invalid interval after %s: %v", previous, bounds)
			}
		}
		lastEnd.Store(end.Unix())
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"queryEndTime": end, "messagesBlocked": []any{}, "messagesDelivered": []any{}, "clicksBlocked": []any{}, "clicksPermitted": []any{}})
	}))
	defer server.Close()
	path, run := compiledSync(t, server)
	args := []string{"--resources", "siem-messages-blocked"}
	run(true, args...)
	run(true, args...)
	if requests.Load() != 4 {
		t.Fatalf("got %d requests including the seed, want 4", requests.Load())
	}
	previous := time.Unix(lastEnd.Load(), 0).UTC()
	ok, watermark := syncAttempt(t, path, "siem-messages-blocked")
	if !ok || watermark != previous.Format(time.RFC3339) {
		t.Fatalf("final checkpoint complete=%v time=%s, want %s", ok, watermark, previous)
	}
	if ids := storedIDs(t, path, "SELECT id FROM resources"); len(ids) != 0 {
		t.Fatalf("empty historical intervals stored rows: %v", ids)
	}
}
