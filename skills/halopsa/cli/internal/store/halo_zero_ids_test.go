// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Halo numbers these rows within a parent and can start at 0. Every row has to
// be stored under its own number, with or without a name (#803).
func TestZeroIDWithinAParentIsStored(t *testing.T) {
	for resource, rows := range map[string][]string{
		"lookup":          {`{"lookupid":1,"id":0,"name":""}`, `{"lookupid":2,"id":0}`, `{"lookupid":2,"id":-1,"name":""}`, `{"lookupid":3,"id":0,"name":"None"}`},
		"asset-type-info": {`{"typeinfo_id":1,"id":0,"field_name":"a"}`, `{"typeinfo_id":2,"id":0,"field_name":"a"}`},
		"workflowstep":    {`{"fdid":1,"step_id":0,"name":"Input"}`, `{"fdid":2,"step_id":0,"name":""}`},
		"actions":         {`{"ticket_id":1,"id":0}`, `{"ticket_id":2,"id":0}`},
	} {
		keys, failures := storedKeys(t, resource, rows)
		if failures != 0 || len(keys) != len(rows) {
			t.Errorf("%s: %d of %d rows stored, %d without a key", resource, len(keys), len(rows), failures)
		}
	}
	// A rename must update the row and not add a second one.
	before, _ := storedKeys(t, "lookup", []string{`{"lookupid":3,"id":0,"name":"None"}`})
	after, _ := storedKeys(t, "lookup", []string{`{"lookupid":3,"id":0,"name":"Unset"}`})
	for key := range before {
		if !after[key] {
			t.Errorf("a renamed row changed its key from %q", key)
		}
	}
	// Without the parent, 0 says nothing about which row this is.
	if _, failures := storedKeys(t, "lookup", []string{`{"id":0,"name":""}`}); failures != 1 {
		t.Error("a row without its parent was given a key")
	}
}

func TestUpgradeKeepsOneCopyOfAZeroIDRow(t *testing.T) {
	type row struct{ resource, id, data, updated string }
	const older, newer = "2026-12-01 00:00:00", "2026-12-20 00:00:00"
	path := filepath.Join(t.TempDir(), "data.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []row{
		// Stored by 0.2.26 and again by 0.2.27 or 0.2.28.
		{"team", "0", `{"id":0,"name":"Unassigned","v":"old"}`, older},
		{"team", "Unassigned", `{"id":0,"name":"Unassigned","v":"new"}`, newer},
		{"lookup", "0\x001", `{"lookupid":1,"id":0,"name":"None","value2":"old"}`, older},
		{"lookup", "None\x001", `{"lookupid":1,"id":0,"name":"None","value2":"new"}`, newer},
		// One copy only, under the old key.
		{"status", "0", `{"id":0,"name":"Solo"}`, older},
		{"lookup", "Solo\x002", `{"lookupid":2,"id":0,"name":"Solo"}`, newer},
		// 0.2.28's copy is the older one here.
		{"lookup", "Gone\x003", `{"lookupid":3,"id":0,"name":"Gone","value2":"old"}`, older},
		{"lookup", "0\x003", `{"lookupid":3,"id":0,"name":"Now","value2":"new"}`, newer},
		// Renamed between two 0.2.28 syncs: the last name wins.
		{"lookup", "A\x004", `{"lookupid":4,"id":0,"name":"A","value2":"old"}`, older},
		{"lookup", "B\x004", `{"lookupid":4,"id":0,"name":"B","value2":"new"}`, newer},
		// Written in the same second: the later one wins.
		{"lookup", "C\x005", `{"lookupid":5,"id":0,"name":"C","value2":"old"}`, newer},
		{"lookup", "D\x005", `{"lookupid":5,"id":0,"name":"D","value2":"new"}`, newer},
		// The name of the row with id 0 is the id of another row.
		{"site", "0", `{"id":0,"name":"1","v":"zero"}`, newer},
		{"site", "1", `{"id":1,"name":"Main","v":"one"}`, older},
		// Not valid JSON.
		{"status", "9", `{`, older},
		// No key is known for this one, so the only copy stays.
		{"timesheet-event", "0", `{"id":0,"subject":"x"}`, older},
		// Must not change.
		{"team", "7", `{"id":7,"name":"Desk"}`, older},
		{"lookup", "5\x001", `{"lookupid":1,"id":5,"name":"Five"}`, older},
		{"timesheet", "0\x003\x002026-12-01", `{"id":0,"agent_id":3,"date":"2026-12-01T00:00:00"}`, older},
		{"integration-error", "42", `{"id":42,"error":"x","v":"kept"}`, older},
		// 0.2.26 stored the page of errors as one record.
		{"integration-error", "integration-error", `{"page_no":1,"record_count":2,"errors":[{"id":1},{"id":2}]}`, older},
	} {
		if _, err := s.DB().Exec(`INSERT INTO resources (resource_type, id, data, synced_at, updated_at) VALUES (?, ?, ?, ?, ?)`, r.resource, r.id, r.data, r.updated, r.updated); err != nil {
			t.Fatal(err)
		}
		if _, err := s.DB().Exec(`INSERT INTO resources_fts (rowid, id, resource_type, content) VALUES (?, ?, ?, ?)`, ftsRowID(r.resource, r.id), r.id, r.resource, searchableResourceContent(json.RawMessage(r.data))); err != nil {
			t.Fatal(err)
		}
		if r.resource == "lookup" {
			if _, err := s.DB().Exec(`INSERT INTO lookup (id, data, lookupid) VALUES (?, ?, json_extract(?, '$.lookupid'))`, r.id, r.data, r.data); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := s.DB().Exec(`INSERT INTO sync_state (resource_type, last_cursor) VALUES ('integration-error', 'x'), ('team', 'y')`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`PRAGMA user_version = 14`); err != nil {
		t.Fatal(err)
	}
	s.Close()

	want := []string{
		"integration-error 42 kept", "lookup 0|1 new", "lookup 0|2 ", "lookup 0|3 new", "lookup 0|4 new", "lookup 0|5 new", "lookup 5|1 ",
		"site 0 zero", "site 1 one", "status 9 ", "status Solo ", "team 7 ", "team Unassigned new",
		"timesheet 0|3|2026-12-01 ", "timesheet-event 0 ",
	}
	list := func(s *Store, query string) (got []string) {
		t.Helper()
		rows, err := s.DB().Query(query)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				t.Fatal(err)
			}
			got = append(got, strings.ReplaceAll(v, "\x00", "|"))
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		slices.Sort(got)
		return got
	}
	for open := 1; open <= 2; open++ {
		s, err = Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := list(s, `SELECT resource_type || ' ' || id || ' ' || CASE WHEN json_valid(data) THEN coalesce(json_extract(data, '$.v'), json_extract(data, '$.value2'), '') ELSE '' END FROM resources`); !slices.Equal(got, want) {
			t.Errorf("open %d: rows\n got %q\nwant %q", open, got, want)
		}
		if got := list(s, `SELECT id || ' ' || coalesce(json_extract(data, '$.value2'), '') FROM lookup`); !slices.Equal(got, []string{"0|1 new", "0|2 ", "0|3 new", "0|4 new", "0|5 new", "5|1 "}) {
			t.Errorf("open %d: lookup table %q", open, got)
		}
		if got := list(s, `SELECT resource_type || ' ' || id FROM resources_fts`); len(got) != len(want) || slices.Contains(got, "team 0") || !slices.Contains(got, "lookup 0|1") || slices.Contains(got, "lookup A|4") {
			t.Errorf("open %d: search index %q", open, got)
		}
		if got := list(s, `SELECT resource_type FROM sync_state`); !slices.Equal(got, []string{"team"}) {
			t.Errorf("open %d: sync state %q", open, got)
		}
		s.Close()
	}
}
