// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"halopsa-pp-cli/internal/store"
)

type haloEventList struct {
	body, since, end string
}

func (l *haloEventList) RateLimit() float64 { return 0 }
func (l *haloEventList) Get(_ context.Context, _ string, params map[string]string) (json.RawMessage, error) {
	l.since, l.end = params["start_date"], params["end_date"]
	return json.RawMessage(l.body), nil
}
func (l *haloEventList) GetWithHeaders(ctx context.Context, path string, params, _ map[string]string) (json.RawMessage, error) {
	return l.Get(ctx, path, params)
}

func TestTimesheetEventSync(t *testing.T) {
	const resource = "timesheet-event"
	db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const ticket = `{"id":0,"agent_id":5,"ticket_id":101,"action_number":1,"event_type":0,"start_date":"2026-10-01T08:00:00","timetaken":1}`
	const edited = `{"id":0,"agent_id":5,"ticket_id":101,"action_number":1,"event_type":0,"start_date":"2026-10-01T09:00:00","timetaken":2}`
	list := &haloEventList{body: "[" + ticket + `,{"id":0,"ticket_id":101,"action_number":2},
 {"id":0,"agent_id":5,"event_type":1,"break_type":1,"start_date":"2026-10-01T12:00:00"},
 {"id":0,"agent_id":5,"event_type":1,"break_type":2,"start_date":"2026-10-01T12:00:00"},
 {"id":0,"agent_id":5,"event_type":2,"holiday_id":11,"start_date":"2026-10-01T12:00:00"}]`}
	run := func(full bool, since string) syncResult {
		return syncResource(context.Background(), list, db, resource, since, full, 0, false, true, &syncUserParams{}, io.Discard)
	}
	check := func(full bool, since string, count int, expected time.Time) {
		t.Helper()
		r := run(full, since)
		n, err := db.Count(resource)
		if err != nil || r.Err != nil || r.Warn != nil || n != count {
			t.Fatalf("stored %d want %d result %+v err %v", n, count, r, err)
		}
		end, err := time.Parse(time.RFC3339, list.end)
		if err != nil || time.Since(end).Abs() > time.Minute {
			t.Fatalf("end_date=%q want current time", list.end)
		}
		got, err := time.Parse(time.RFC3339, list.since)
		if err != nil || got.Sub(expected).Abs() > time.Minute {
			t.Fatalf("start_date=%q want near %s", list.since, expected)
		}
	}
	check(false, "", 5, time.Now().UTC().AddDate(-1, 0, 0))
	state, err := db.ReadHaloSyncState(resource)
	if err != nil {
		t.Fatal(err)
	}
	checkEditedAction := func() {
		t.Helper()
		raw, err := db.Get(resource, "action:101:1")
		if err != nil {
			t.Fatal(err)
		}
		var event struct {
			Start string  `json:"start_date"`
			Hours float64 `json:"timetaken"`
		}
		if err := json.Unmarshal(raw, &event); err != nil {
			t.Fatal(err)
		}
		if event.Start != "2026-10-01T09:00:00" || event.Hours != 2 {
			t.Fatalf("expected the edited action in the cache, got %s", raw)
		}
	}
	list.body = "[" + edited + `,{"id":0,"ticket_id":102,"action_number":1}]`
	check(false, "", 6, state.Watermark.AddDate(0, 0, -30))
	checkEditedAction()
	state, err = db.ReadHaloSyncState(resource)
	if err != nil {
		t.Fatal(err)
	}
	list.body = "[" + ticket + "," + edited + "]"
	if r := run(false, ""); !r.IntegrityFailure || r.Err == nil || !strings.Contains(r.Err.Error(), "duplicate") {
		t.Fatalf("collision: %+v", r)
	}
	after, err := db.ReadHaloSyncState(resource)
	if err != nil || after.Complete || !after.Watermark.Equal(state.Watermark) {
		t.Fatalf("failed sync moved checkpoint: %+v %v", after, err)
	}
	checkEditedAction()
	list.body = "[" + edited + "]"
	check(false, "", 6, state.Watermark.AddDate(0, 0, -30))
	check(true, "", 6, time.Now().UTC().AddDate(-1, 0, 0))
	check(false, "2024-01-01T00:00:00Z", 6, time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
}

func TestTimesheetEventRetryAndHistoricalEnd(t *testing.T) {
	const resource = "timesheet-event"
	db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	list := &haloEventList{body: `[{"id":0,"ticket_id":101,"action_number":2}]`}
	params := &syncUserParams{}
	scope := haloRequestScope(resource, params, list)
	window := haloCursorWindow{Since: "2023-01-01T00:00:00Z", StartedAt: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)}.restart()
	if err := db.SaveHaloSyncCheckpoint(store.HaloSyncCheckpoint{Resource: resource, Scope: scope, Cursor: window.checkpoint(""), Start: &store.HaloSyncState{}}); err != nil {
		t.Fatal(err)
	}
	check := func(full bool, want string) {
		t.Helper()
		r := syncResource(context.Background(), list, db, resource, "", full, 0, false, false, params, io.Discard)
		if r.Err != nil || list.since != want {
			t.Fatalf("start=%q want=%q result %+v", list.since, want, r)
		}
	}
	// A first retry can legitimately return no events. Even years later,
	// the next run must cover the entire interval from that empty result.
	list.body = "[]"
	check(false, window.Since)
	if list.end != window.StartedAt.Format(time.RFC3339) {
		t.Fatalf("retry changed end date to %q", list.end)
	}
	list.body = `[{"id":0,"ticket_id":101,"action_number":2}]`
	check(false, window.StartedAt.Add(-syncWatermarkOverlap).AddDate(0, 0, -30).Format(time.RFC3339))
	params.flatGlobal = map[string]string{"end_date": "2021-10-10"}
	check(true, "2020-10-10T00:00:00Z")
	check(false, "2020-10-10T00:00:00Z")
	params.flatGlobal["start_date"] = "2020-01-01"
	check(false, "2020-01-01")
	if list.end != "2021-10-10" {
		t.Fatalf("overrode requested end date: %q", list.end)
	}
}

// Reproduce a populated 0.2.30 cache whose successful sync covered only a week.
func TestTimesheetEventBackfillAfterUpgrade(t *testing.T) {
	const resource = "timesheet-event"
	db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const recent = `{"id":0,"ticket_id":5,"action_number":1}`
	const older = `{"id":0,"ticket_id":5,"action_number":2}`
	params := &syncUserParams{}
	list := &haloEventList{body: "[" + recent + "]"}
	run := func() syncResult {
		return syncResource(context.Background(), list, db, resource, "", false, 0, false, false, params, io.Discard)
	}
	if r := run(); r.Err != nil {
		t.Fatal(r.Err)
	}
	state, err := db.ReadHaloSyncState(resource)
	if err != nil {
		t.Fatal(err)
	}
	oldScope := syncCheckpointScope(resource, false, params, nil, syncActivePathContext())
	if err := db.SaveHaloSyncCheckpoint(store.HaloSyncCheckpoint{Resource: resource, Scope: oldScope, Start: &state, Count: 1, Watermark: time.Now()}); err != nil {
		t.Fatal(err)
	}
	list.body = "[" + recent + "," + recent + "]"
	if r := run(); r.Err == nil {
		t.Fatal("expected a failed first backfill")
	}
	start, end := list.since, list.end
	from, err := time.Parse(time.RFC3339, start)
	if err != nil || from.Sub(time.Now().UTC().AddDate(-1, 0, 0)).Abs() > time.Minute || end == "" {
		t.Fatalf("expected a year on upgrade, got %q through %q", start, end)
	}
	list.body = "[" + older + "]"
	if r := run(); r.Err != nil || list.since != start || list.end != end {
		t.Fatalf("retry %q through %q: %v", list.since, list.end, r.Err)
	}
	if n, err := db.Count(resource); err != nil || n != 2 {
		t.Fatalf("expected both rows, got %d: %v", n, err)
	}
	if r := run(); r.Err != nil {
		t.Fatal(r.Err)
	}
	from, err = time.Parse(time.RFC3339, list.since)
	if err != nil || time.Since(from.AddDate(0, 0, 30)).Abs() > time.Minute || list.end == "" {
		t.Fatalf("expected incremental window after recovery, got %q through %q", list.since, list.end)
	}
}

func TestTimesheetEventUpgradeExplicitRetry(t *testing.T) {
	const resource = "timesheet-event"
	db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	params := &syncUserParams{}
	oldScope := syncCheckpointScope(resource, false, params, nil, syncActivePathContext())
	window := haloCursorWindow{Since: "2019-02-01", ExplicitSince: true, StartedAt: time.Now().UTC().AddDate(0, 0, -2)}.restart()
	if err := db.SaveHaloSyncCheckpoint(store.HaloSyncCheckpoint{Resource: resource, Scope: oldScope, Start: &store.HaloSyncState{}, Cursor: window.checkpoint("")}); err != nil {
		t.Fatal(err)
	}
	list := &haloEventList{body: "[]"}
	r := syncResource(context.Background(), list, db, resource, "", false, 0, false, false, params, io.Discard)
	if r.Err != nil || list.since != window.Since || list.end == "" {
		t.Fatalf("expected bounded retry from explicit date, got %q through %q: %v", list.since, list.end, r.Err)
	}
}

func TestTimesheetEventUpgradeOverrides(t *testing.T) {
	const resource = "timesheet-event"
	for _, tc := range []string{"since", "start_date", "blank", "latest-only", "latest-manual"} {
		t.Run(tc, func(t *testing.T) {
			db, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			params := &syncUserParams{}
			oldScope := syncCheckpointScope(resource, false, params, nil, syncActivePathContext())
			old := haloCursorWindow{Since: "2019-02-01", ExplicitSince: true, StartedAt: time.Now().UTC()}.restart()
			state := store.HaloSyncCheckpoint{Resource: resource, Scope: oldScope, Start: &store.HaloSyncState{}, Watermark: time.Now()}
			if tc == "latest-manual" {
				params.flatGlobal = map[string]string{"start_date": old.Since}
				state.Scope = haloRequestScope(resource, params, &haloEventList{}) + ":manual"
				old.StartedAt = old.StartedAt.AddDate(0, 0, -2)
				state.Cursor = old.checkpoint("")
				state.Watermark = time.Time{}
			}
			if tc == "latest-only" {
				state.Cursor = old.checkpoint("")
			}
			if err := db.SaveHaloSyncCheckpoint(state); err != nil {
				t.Fatal(err)
			}
			list := &haloEventList{body: "[]"}
			run := func(since string, latest bool) {
				t.Helper()
				r := syncResource(context.Background(), list, db, resource, since, false, 0, latest, false, params, io.Discard)
				if r.Err != nil || list.end == "" {
					t.Fatalf("missing bounded request: %+v end %q", r, list.end)
				}
			}
			recent := time.Now().UTC().AddDate(0, 0, -3).Format(time.RFC3339)
			switch tc {
			case "since", "start_date":
				if tc == "since" {
					run(recent, false)
				} else {
					params.flatGlobal = map[string]string{"start_date": recent}
					run("", false)
					params.flatGlobal = nil
				}
				if list.since != recent {
					t.Fatalf("ignored explicit start: %q", list.since)
				}
			case "latest-manual":
				run("", true)
				end, err := time.Parse(time.RFC3339, list.end)
				if err != nil || time.Since(end).Abs() > time.Minute || list.since != old.Since {
					t.Fatalf("latest-only reused a stale window: %q through %q", list.since, list.end)
				}
				params.flatGlobal = nil
			case "blank":
				params.flatGlobal = map[string]string{"start_date": "", "end_date": ""}
			}
			run("", tc == "latest-only")
			from, err := time.Parse(time.RFC3339, list.since)
			if err != nil || from.Sub(time.Now().UTC().AddDate(-1, 0, 0)).Abs() > time.Minute {
				t.Fatalf("missing year after upgrade: %q", list.since)
			}
		})
	}
}
