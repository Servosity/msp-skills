// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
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
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Build the shipping CLI before isolating its configuration and data directories.
type syncOutput struct{ stdout, stderr []byte }

func compiledSync(t *testing.T, server *httptest.Server) (string, func(bool, ...string) syncOutput) {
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
	return dbPath, func(success bool, args ...string) syncOutput {
		t.Helper()
		args = append([]string{"sync", "--strict", "--concurrency", "1", "--rate-limit", "0", "--db", dbPath}, args...)
		cmd := exec.Command(binary, args...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		output, err := cmd.Output()
		if (err == nil) != success {
			t.Fatalf("%v: %v\n%s\n%s", args, err, output, stderr.Bytes())
		}
		return syncOutput{output, stderr.Bytes()}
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

func TestCompiledRetentionRecovery(t *testing.T) {
	const resource = "siem-messages-blocked"
	anchor := time.Now().UTC().Truncate(time.Minute)
	expired := anchor.Add(-8 * 24 * time.Hour)
	eventBase := anchor.Add(-7*24*time.Hour + 5*time.Minute)
	type window struct{ start, end time.Time }
	var mu sync.Mutex
	var windows []window
	var failAt atomic.Int32
	var includeLate atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/siem/messages/blocked" {
			t.Error(r.URL.Path)
		}
		rows := []map[string]string{}
		end := anchor
		if r.URL.Query().Get("sinceSeconds") != "" {
			rows = append(rows, map[string]string{"GUID": "history"})
		} else {
			parts := strings.Split(r.URL.Query().Get("interval"), "/")
			if len(parts) != 2 {
				http.Error(w, "invalid interval", 400)
				return
			}
			start, err := time.Parse(time.RFC3339, parts[0])
			if err != nil {
				t.Error(err)
			}
			stop, err := time.Parse(time.RFC3339, parts[1])
			if err != nil {
				t.Error(err)
			}
			end = stop.Truncate(time.Minute)
			if start.Before(time.Now().UTC().Round(time.Minute).Add(-7 * 24 * time.Hour)) {
				http.Error(w, "outside retention", 400)
				return
			}
			if stop.Sub(start) > time.Hour {
				t.Errorf("invalid retained window %v", parts)
				http.Error(w, "outside retention", 400)
				return
			}
			mu.Lock()
			windows = append(windows, window{start, end})
			n := len(windows)
			mu.Unlock()
			if int(failAt.Load()) == n {
				http.Error(w, "unknown field in last 7 days report", 400)
				return
			}
			for i := 0; i < 168; i++ {
				event := eventBase.Add(time.Duration(i) * time.Hour)
				if event.After(start) && !event.After(end) {
					rows = append(rows, map[string]string{"GUID": fmt.Sprintf("retained-%03d", i)})
				}
			}
			if includeLate.Load() {
				rows = append(rows, map[string]string{"GUID": "recent"})
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"queryEndTime": end, "messagesBlocked": rows})
	}))
	defer server.Close()
	path, run := compiledSync(t, server)
	args := []string{"--resources", resource, "--json"}
	resetCheckpoint := func(at time.Time) {
		t.Helper()
		db, err := store.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err = db.DB().Exec("UPDATE sync_state SET last_synced_at=? WHERE resource_type=?", at.Format(time.RFC3339), resource); err != nil {
			t.Fatal(err)
		}
	}
	history := func() []window { mu.Lock(); defer mu.Unlock(); return slices.Clone(windows) }
	run(true, args...)
	resetCheckpoint(expired)
	output := run(false, args...).stdout
	var summary struct {
		Warned, Errored int
		Gaps            map[string]struct{ Start, End time.Time } `json:"retention_gaps"`
	}
	if err := json.Unmarshal(output, &summary); err != nil {
		t.Fatalf("machine summary: %s (%v)", output, err)
	}
	covered := history()
	if len(covered) < 168 {
		t.Fatal("retained history not traversed", len(covered))
	}
	gap := summary.Gaps[resource]
	if !gap.Start.Equal(expired) || !gap.End.Equal(covered[0].start) || summary.Warned != 1 || summary.Errored != 0 {
		t.Fatalf("unreported retention gap: %s", output)
	}
	for i, w := range covered {
		if i > 0 && w.start.After(covered[i-1].end) {
			t.Fatalf("gap between %+v and %+v", covered[i-1], w)
		}
	}
	complete, watermark := syncAttempt(t, path, resource)
	if !complete || watermark != covered[len(covered)-1].end.Format(time.RFC3339) {
		t.Fatalf("retained watermark %s, complete=%v", watermark, complete)
	}
	includeLate.Store(true)
	run(true, args...)
	ids := storedIDs(t, path, "SELECT id FROM resources ORDER BY id")
	want := []string{"history", "recent"}
	for i := 0; i < 168; i++ {
		want = append(want, fmt.Sprintf("retained-%03d", i))
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("replayed rows %v", ids)
	}
	// Interrupt a later catch-up after one successful slice. The unrelated
	// HTTP 400 must survive, and retry starts at the saved slice boundary.
	prior := anchor.Add(-150 * time.Minute)
	resetCheckpoint(prior)
	before := len(history())
	failAt.Store(int32(before + 2))
	run(false, args...)
	failed := history()
	complete, watermark = syncAttempt(t, path, resource)
	if complete || watermark != prior.Format(time.RFC3339) || len(failed) != before+2 {
		t.Fatalf("unrelated error lost or advanced: complete=%v, at=%s, windows=%d", complete, watermark, len(failed)-before)
	}
	failAt.Store(0)
	run(true, args...)
	retried := history()
	if !retried[len(failed)].start.Equal(failed[before].end.Add(-time.Minute)) {
		t.Fatalf("resumed at %s after %s", retried[len(failed)].start, failed[before].end)
	}
	if ids = storedIDs(t, path, "SELECT id FROM resources ORDER BY id"); !slices.Equal(ids, want) {
		t.Fatalf("duplicate or missing rows after retry: %v", ids)
	}
}

func TestCompiledRetentionFirstAcceptedMinute(t *testing.T) {
	type scenario int32
	const (
		seed scenario = iota
		earlier
		later
		unrelated
		expiredTwice
		unsupported
		recoverEdge
	)
	var mode atomic.Int32
	var attempts atomic.Int32
	const formatError = "Unsupported format. Requested interval is within the last 7 days."
	var first, rejectedBoundary atomic.Int64
	anchor := time.Now().UTC().Truncate(time.Minute)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		current := scenario(mode.Load())
		if current == seed {
			json.NewEncoder(w).Encode(map[string]any{"queryEndTime": anchor, "messagesBlocked": []any{}})
			return
		}
		parts := strings.Split(r.URL.Query().Get("interval"), "/")
		if len(parts) != 2 {
			t.Errorf("missing interval %v", r.URL.Query())
			http.Error(w, "invalid", 400)
			return
		}
		start, err := time.Parse(time.RFC3339, parts[0])
		if err != nil {
			t.Error(err)
		}
		end, err := time.Parse(time.RFC3339, parts[1])
		if err != nil {
			t.Error(err)
		}
		n := attempts.Add(1)
		if n == 1 {
			first.Store(start.Unix())
		}
		edge := time.Unix(first.Load(), 0).UTC()
		if current == later {
			edge = edge.Add(time.Minute)
		}
		if current == unsupported && n == 1 {
			rejectedBoundary.Store(start.Unix())
			http.Error(w, formatError, http.StatusBadRequest)
			return
		}
		if current == recoverEdge || current == unsupported {
			edge = time.Unix(rejectedBoundary.Load(), 0).UTC()
		}
		if current == unrelated {
			http.Error(w, "unknown field in last 7 days report", 400)
			return
		}
		if current == expiredTwice || start.Before(edge) {
			http.Error(w, `{"error":"outside retention"}`, 400)
			return
		}
		// Only the first half minute of retained data contains this event.
		eventAt := edge.Add(30 * time.Second)
		rows := []map[string]string{}
		if eventAt.After(start) && !eventAt.After(end) {
			rows = append(rows, map[string]string{"GUID": fmt.Sprintf("edge-%d", current)})
		}
		json.NewEncoder(w).Encode(map[string]any{"queryEndTime": end, "messagesBlocked": rows})
	}))
	defer server.Close()
	path, run := compiledSync(t, server)
	resource := "siem-messages-blocked"
	args := []string{"--resources", resource, "--json"}
	run(true, args...)
	old := anchor.Add(-8 * 24 * time.Hour)
	for _, tc := range []struct {
		mode   scenario
		calls  int32
		stored bool
	}{{earlier, 1, true}, {later, 2, true}, {unrelated, 1, false}, {expiredTwice, 2, false}, {unsupported, 1, false}} {
		mode.Store(int32(tc.mode))
		attempts.Store(0)
		db, err := store.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		_, err = db.DB().Exec("UPDATE sync_state SET last_cursor='',last_synced_at=? WHERE resource_type=?", old.Format(time.RFC3339), resource)
		db.Close()
		if err != nil {
			t.Fatal(err)
		}
		// Run the failed request and its retry within one retention minute.
		// Otherwise the boundary event could genuinely expire between them.
		if tc.mode == unsupported {
			now := time.Now()
			if left := time.Until(now.Truncate(time.Minute).Add(time.Minute)); left < 5*time.Second {
				time.Sleep(left)
			}
		}
		before := time.Now().UTC().Truncate(time.Minute).Add(-7 * 24 * time.Hour)
		result := run(false, append(args, "--max-pages", "1")...)
		out := result.stdout
		at := time.Unix(first.Load(), 0).UTC()
		if attempts.Load() != tc.calls || at.Before(before) || at.After(time.Now().UTC().Truncate(time.Minute).Add(-7*24*time.Hour)) {
			t.Fatalf("case %d: %d requests starting at %s", tc.mode, attempts.Load(), at)
		}
		ids := storedIDs(t, path, "SELECT id FROM resources WHERE resource_type=?", resource)
		if slices.Contains(ids, fmt.Sprintf("edge-%d", tc.mode)) != tc.stored {
			t.Fatalf("case %d: stored %v", tc.mode, ids)
		}
		if tc.stored {
			var summary struct {
				Gaps map[string]struct{ Start, End time.Time } `json:"retention_gaps"`
			}
			if err := json.Unmarshal(out, &summary); err != nil {
				t.Fatal(err, string(out))
			}
			gap := summary.Gaps[resource]
			want := at.Add(time.Duration(tc.calls-1) * time.Minute)
			if !gap.Start.Equal(old) || !gap.End.Equal(want) {
				t.Fatalf("case %d: gap %v, want %s through %s", tc.mode, gap, old, want)
			}
		} else {
			complete, wm := syncAttempt(t, path, resource)
			if complete || wm != old.Format(time.RFC3339) {
				t.Fatalf("unsuccessful request changed the watermark: %v %s", complete, wm)
			}
			if bytes.Contains(result.stderr, []byte("siem_retention_gap")) {
				t.Fatal("unexpected loss report", string(result.stderr))
			}
			if len(storedIDs(t, path, "SELECT resource_type FROM sync_state WHERE last_cursor != ''")) != 0 || bytes.Contains(out, []byte("retention_gaps")) {
				t.Fatalf("rejected interval accepted: %s", out)
			}
		}
		if tc.mode == unsupported {
			if !bytes.Contains(result.stderr, []byte(formatError)) {
				t.Fatalf("missing vendor error: %s", result.stderr)
			}
			mode.Store(int32(recoverEdge))
			attempts.Store(0)
			recovered := run(false, args...)
			var summary struct {
				Warned, Errored int
				Gaps            map[string]struct{ End time.Time } `json:"retention_gaps"`
			}
			if err := json.Unmarshal(recovered.stdout, &summary); err != nil {
				t.Fatal(err)
			}
			if summary.Warned != 1 || summary.Errored != 0 || !summary.Gaps[resource].End.Equal(at) {
				t.Fatalf("recovery summary %s", recovered.stdout)
			}
			complete, _ := syncAttempt(t, path, resource)
			ids = storedIDs(t, path, "SELECT id FROM resources WHERE resource_type=? AND id=?", resource, fmt.Sprintf("edge-%d", recoverEdge))
			if !complete || len(ids) != 1 {
				t.Fatalf("retry lost boundary event: complete=%v stored=%v", complete, ids)
			}
			run(true, args...)
		}
	}
}
