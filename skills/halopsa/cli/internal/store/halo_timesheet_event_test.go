// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"testing"
)

func TestTimesheetEventKeys(t *testing.T) {
	for _, resource := range []string{"timesheet-event", "timesheet-event-mine"} {
		for raw, want := range map[string]string{
			`{"id":42}`: "42",
			`{"id":0,"ticket_id":"9007199254740993","action_number":0}`:                                             "action:9007199254740993:0",
			`{"id":"0","ticket_id":101,"action_number":"2"}`:                                                        "action:101:2",
			`{"id":0,"ticket_id":0,"event_type":1,"agent_id":5,"start_date":"2026-12-20T10:00:00","shift_apid":17}`: "event:5:1:0:0:17:2026-12-20T10:00:00",
			`{"id":0,"ticket_id":101,"name":"Same"}`:                                                                "",
			`{"id":0,"agent_id":2,"event_type":1,"name":"Same"}`:                                                    "",
			`{"id":0,"agent_id":2,"event_type":1,"start_date":{},"name":"Same"}`:                                    "",
			`{"id":0,"agent_id":2,"event_type":1,"ticket_id":"bad","start_date":"2026-12-20T11:00:00"}`:             "",
		} {
			obj, err := DecodeJSONObject([]byte(raw))
			if err != nil {
				t.Fatal(err)
			}
			if got := ExtractResourceID(resource, obj); got != want {
				t.Errorf("%s %s got %q want %q", resource, raw, got, want)
			}
		}
	}
}

func TestTimesheetEventUpgrade(t *testing.T) {
	const resource = "timesheet-event"
	const raw = `{"id":0,"ticket_id":42,"action_number":1,"timetaken":2}`
	for _, version := range []int{14, 15} {
		path := filepath.Join(t.TempDir(), "db")
		db, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"0", "old name"} {
			if err := db.Upsert(resource, id, json.RawMessage(raw)); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := db.DB().Exec(`INSERT INTO sync_state(resource_type,last_cursor,last_synced_at,last_attempt_complete,total_count,scope_key)
   VALUES('timesheet-event','legacy','2026-12-01T00:00:00Z',1,2,'query:demo'),
   ('timesheet-event-mine','{"explicit_since":true,"since":"2024-01-01"}',NULL,0,0,'query:other')`); err != nil {
			t.Fatal(err)
		}
		if _, err := db.DB().Exec("PRAGMA user_version=" + strconv.Itoa(version)); err != nil {
			t.Fatal(err)
		}
		db.Close()
		db, err = Open(path)
		if err != nil {
			t.Fatal(err)
		}
		state, err := db.ReadHaloSyncState(resource)
		if err != nil || state.Count != 1 || state.Scope != "query:demo" || state.Cursor != "" || state.Complete || !state.Watermark.IsZero() {
			t.Fatalf("state=%+v err=%v", state, err)
		}
		mine, err := db.ReadHaloSyncState("timesheet-event-mine")
		if err != nil || mine.Cursor == "" {
			t.Fatalf("lost explicit window %+v %v", mine, err)
		}
		var ids []string
		_, _, _, err = db.UpsertBatchWithStorageIDs(resource, []json.RawMessage{[]byte(`{"id":0,"ticket_id":99,"action_number":1}`), []byte(raw), []byte(raw)}, &ids)
		if !errors.Is(err, ErrDuplicateTimesheetEvent) || len(ids) != 0 {
			t.Fatalf("collision: committed %v, err %v", ids, err)
		}
		got, err := db.ListIDs(resource)
		if err != nil || len(got) != 1 || got[0] != "action:42:1" {
			t.Fatalf("version %d ids %q err %v", version, got, err)
		}
		var indexed int
		if err := db.DB().QueryRow("SELECT count(*) FROM resources_fts WHERE resource_type=? AND id=?", resource, got[0]).Scan(&indexed); err != nil || indexed != 1 {
			t.Fatalf("index count %d, err %v", indexed, err)
		}
		db.Close()
	}
}

func TestTimesheetEventUpgradeOccupiedKeys(t *testing.T) {
	const resource = "timesheet-event"
	for _, version := range []int{14, 15} {
		path := filepath.Join(t.TempDir(), "db")
		db, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range []struct{ id, raw string }{
			{"0", `{"id":0,"ticket_id":42,"action_number":1}`},
			{"action:42:1", `{"id":0,"ticket_id":99,"action_number":1}`},
			{"action:99:1", `{"id":0,"subject":"unknown"}`},
		} {
			if err := db.Upsert(resource, row.id, json.RawMessage(row.raw)); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := db.DB().Exec("PRAGMA user_version=" + strconv.Itoa(version)); err != nil {
			t.Fatal(err)
		}
		db.Close()
		db, err = Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if n, err := db.Count(resource); err != nil || n != 3 {
			t.Fatalf("expected all three legacy events, got %d, err %v", n, err)
		}
		for _, id := range []string{"action:42:1", "action:99:1"} {
			data, err := db.Get(resource, id)
			if err != nil {
				t.Fatal(err)
			}
			obj, err := DecodeJSONObject(data)
			if err != nil || timesheetEventID(obj) != id {
				t.Fatalf("key %s contains %s", id, data)
			}
		}
		db.Close()
	}
}
