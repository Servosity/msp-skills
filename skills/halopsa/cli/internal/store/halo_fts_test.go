// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.
package store

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestHaloUnchangedSearchContent(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	const kind = "integration-request"
	const initial = `{"id":7,"message":"firstneedle","count":1}`
	const updated = `{"count":2,"message":"firstneedle","id":7}`
	save := func(raw string) {
		t.Helper()
		n, failed, err := s.UpsertBatch(kind, []json.RawMessage{json.RawMessage(raw)})
		if err != nil || n != 1 || failed != 0 {
			t.Fatalf("stored %d failed %d: %v", n, failed, err)
		}
	}
	search := func(term string, want int) {
		t.Helper()
		hits, err := s.Search(term, 10, kind)
		if err != nil || len(hits) != want {
			t.Fatalf("search %q: %d hits, want %d: %v", term, len(hits), want, err)
		}
	}
	save(initial)
	search("firstneedle", 1)

	// Count writes on the same connection. A delete/reinsert can leave
	// identical search results while still adding FTS segments on disk.
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	changes := func() int64 {
		t.Helper()
		var n int64
		if err := tx.QueryRow("SELECT total_changes()").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, raw := range []string{initial, updated} {
		before := changes()
		if err := s.upsertGenericResourceTx(tx, kind, "7", json.RawMessage(raw)); err != nil {
			t.Fatal(err)
		}
		if delta := changes() - before; delta != 1 {
			t.Fatalf("got %d writes, want only the resource upsert", delta)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Get(kind, "7"); err != nil || string(got) != updated {
		t.Fatalf("resource update: %s, %v", got, err)
	}

	// A failed index write in an older run must still be repaired.
	if _, err := s.db.Exec("DELETE FROM resources_fts WHERE rowid = ?", ftsRowID(kind, "7")); err != nil {
		t.Fatal(err)
	}
	search("firstneedle", 0)
	save(updated)
	search("firstneedle", 1)
	save(`{"id":7,"message":"secondneedle","count":3}`)
	search("firstneedle", 0)
	search("secondneedle", 1)
}

func TestHaloStableSearchContent(t *testing.T) {
	for _, input := range []string{
		`{"z":"last","a":{"b":"middle","a":["two","one"]}}`,
		`{"a":{"a":["two","one"],"b":"middle"},"z":"last"}`,
	} {
		if got := searchableResourceContent(json.RawMessage(input)); got != "two one middle last" {
			t.Fatalf("unexpected search order %q", got)
		}
	}
}
