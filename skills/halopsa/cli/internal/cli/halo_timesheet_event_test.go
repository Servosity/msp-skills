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
	body, since string
}

func (l *haloEventList) RateLimit() float64 { return 0 }
func (l *haloEventList) Get(_ context.Context, _ string, params map[string]string) (json.RawMessage, error) {
	l.since = params["start_date"]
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
	list.body = `[{"id":0,"ticket_id":101,"action_number":2}]`
	check(false, window.StartedAt.Add(-syncWatermarkOverlap).AddDate(0, 0, -30).Format(time.RFC3339))
	params.flatGlobal = map[string]string{"end_date": "2021-10-10"}
	check(true, "2020-10-10T00:00:00Z")
	check(false, "2020-10-10T00:00:00Z")
	params.flatGlobal["start_date"] = "2020-01-01"
	check(false, "2020-01-01")
}
