// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"halopsa-pp-cli/internal/store"
)

// haloLiveList serves a list that changes while it is being read. Rows are
// newest first and has_more is absent, as Halo answers /Tickets and /Actions
// (issue #795).
type haloLiveList struct {
	rows  []int
	pages []int
	extra int // rows the total counts but no page returns
	// before runs ahead of each request with its number (from 1) and page.
	before func(l *haloLiveList, request, page int)
}

func newHaloLiveList(n int) *haloLiveList {
	l := &haloLiveList{}
	for id := n; id > 0; id-- {
		l.rows = append(l.rows, id)
	}
	return l
}

func (l *haloLiveList) insert(id int) { l.rows = append([]int{id}, l.rows...) }

func (l *haloLiveList) remove(id int) {
	var kept []int
	for _, row := range l.rows {
		if row != id {
			kept = append(kept, row)
		}
	}
	l.rows = kept
}

func (l *haloLiveList) RateLimit() float64 { return 0 }

func (l *haloLiveList) Get(_ context.Context, _ string, params map[string]string) (json.RawMessage, error) {
	page, err := strconv.Atoi(params["page_no"])
	if err != nil {
		return nil, fmt.Errorf("page_no %q: %w", params["page_no"], err)
	}
	size, err := strconv.Atoi(params["page_size"])
	if err != nil {
		return nil, fmt.Errorf("page_size %q: %w", params["page_size"], err)
	}
	l.pages = append(l.pages, page)
	if len(l.pages) > 200 {
		return nil, fmt.Errorf("unbounded walk")
	}
	if l.before != nil {
		l.before(l, len(l.pages), page)
	}
	from := min((page-1)*size, len(l.rows))
	to := min(from+size, len(l.rows))
	actions := []map[string]int{}
	for _, id := range l.rows[from:to] {
		// Ten actions per ticket, numbered from one inside each ticket.
		actions = append(actions, map[string]int{"id": id%10 + 1, "ticket_id": id/10 + 1})
	}
	return json.Marshal(map[string]any{"page_no": page, "page_size": size, "record_count": len(l.rows) + l.extra, "actions": actions})
}

func (l *haloLiveList) GetWithHeaders(ctx context.Context, path string, params, headers map[string]string) (json.RawMessage, error) {
	return l.Get(ctx, path, params)
}

func syncHaloActions(db *store.Store, api *haloLiveList, maxPages int) (syncResult, string) {
	var events bytes.Buffer
	api.pages = nil
	r := syncResource(context.Background(), api, db, "actions", "", false, maxPages, false, false, &syncUserParams{}, &events)
	return r, events.String()
}

// missingHaloActions lists the rows the server still has and the cache lacks.
func missingHaloActions(t *testing.T, db *store.Store, api *haloLiveList) []int {
	t.Helper()
	var missing []int
	for _, id := range api.rows {
		var n int
		if err := db.DB().QueryRow(`SELECT count(*) FROM resources WHERE resource_type='actions'
			AND json_extract(data,'$.ticket_id')=? AND json_extract(data,'$.id')=?`, id/10+1, id%10+1).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 0 {
			missing = append(missing, id)
		}
	}
	return missing
}

func requireHaloWalkComplete(t *testing.T, db *store.Store, api *haloLiveList, r syncResult, events string) {
	t.Helper()
	if r.Err != nil || r.Warn != nil {
		t.Fatalf("result=%+v pages=%v events=%s", r, api.pages, events)
	}
	if missing := missingHaloActions(t, db, api); len(missing) != 0 {
		t.Fatalf("rows %v were never stored; pages=%v", missing, api.pages)
	}
	cursor, watermark, _, err := db.GetSyncState("actions")
	if err != nil || cursor != "" || watermark.IsZero() {
		t.Fatalf("cursor=%q watermark=%v err=%v", cursor, watermark, err)
	}
}

func TestHaloShortWalkCatchesUpOnRowsAddedMidWalk(t *testing.T) {
	for _, tc := range []struct {
		name     string
		rows     int
		before   func(l *haloLiveList, request, page int)
		requests int
	}{
		// Page 4 is empty: the walk ends past the last page.
		{"one row", 250, func(l *haloLiveList, request, _ int) {
			if request == 2 {
				l.insert(2000)
			}
		}, 5},
		// Page 3 exists only because of the new row, and repeats a known one.
		{"one row after a full last page", 200, func(l *haloLiveList, request, _ int) {
			if request == 3 {
				l.insert(2000)
			}
		}, 4},
		// Every page of the walk moves, and so does the catch-up.
		{"a row before every request", 250, func(l *haloLiveList, request, _ int) { l.insert(2000 + request) }, 5},
		// More than one page arrives between two requests, so a middle page
		// repeats rows that were already read.
		{"a burst wider than a page", 250, func(l *haloLiveList, request, _ int) {
			if request == 3 {
				for id := 2000; id < 2150; id++ {
					l.insert(id)
				}
			}
		}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, api := newSyncHintTestStore(t), newHaloLiveList(tc.rows)
			api.before = tc.before
			r, events := syncHaloActions(db, api, 0)
			requireHaloWalkComplete(t, db, api, r, events)
			if tc.requests != 0 && len(api.pages) != tc.requests {
				t.Fatalf("pages=%v, want %d requests", api.pages, tc.requests)
			}
			if strings.Contains(events, "upserted_exceeds_stored_rows") {
				t.Fatalf("reread rows were reported as an id collision: %s", events)
			}
			// The next run starts over at page one.
			api.before = nil
			r, events = syncHaloActions(db, api, 0)
			requireHaloWalkComplete(t, db, api, r, events)
			if api.pages[0] != 1 {
				t.Fatalf("next run pages=%v", api.pages)
			}
		})
	}
}

func TestHaloShortWalkRereadsAfterRowsAreDeleted(t *testing.T) {
	for _, tc := range []struct {
		name   string
		before func(l *haloLiveList, request, page int)
	}{
		// Row 400 moves up into page 1 after page 1 was read.
		{"a row already read", func(l *haloLiveList, request, _ int) {
			if request == 2 {
				l.remove(500)
			}
		}},
		{"a row not read yet", func(l *haloLiveList, request, _ int) {
			if request == 2 {
				l.remove(5)
			}
		}},
		// The new row would make up the count for the skipped one.
		{"then a row is added", func(l *haloLiveList, request, _ int) {
			if request == 2 {
				l.remove(500)
			}
			if request == 4 {
				l.insert(2000)
				l.insert(2001)
			}
		}},
		{"during the catch-up", func(l *haloLiveList, request, page int) {
			if request == 2 {
				l.insert(2000)
			}
			if request > 3 && page == 1 && len(l.rows) == 501 {
				l.remove(499)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, api := newSyncHintTestStore(t), newHaloLiveList(500)
			api.before = tc.before
			r, events := syncHaloActions(db, api, 0)
			requireHaloWalkComplete(t, db, api, r, events)
		})
	}
}

// 0.2.27 saved a checkpoint past the last page and could not leave it.
func TestHaloStuckCheckpointRecoversWithoutFull(t *testing.T) {
	db, api := newSyncHintTestStore(t), newHaloLiveList(250)
	if r, events := syncHaloActions(db, api, 2); r.Err != nil || r.Warn != nil {
		t.Fatalf("%+v %s", r, events)
	}
	raw := db.GetSyncCursor("actions")
	w, ok := readHaloCursor(raw)
	if !ok || w.Token != "3" || w.Count != 200 {
		t.Fatalf("checkpoint=%+v", w)
	}
	w.Token, w.Expected = "9", 251
	if _, err := db.DB().Exec("UPDATE sync_state SET last_cursor=? WHERE resource_type='actions'", w.checkpoint(w.Token)); err != nil {
		t.Fatal(err)
	}
	api.insert(2000)
	r, events := syncHaloActions(db, api, 0)
	requireHaloWalkComplete(t, db, api, r, events)
	if got := fmt.Sprint(api.pages); got != "[9 1 2 3]" {
		t.Fatalf("pages=%s", got)
	}
}

func TestHaloUnreachableTotalStopsAndRetriesFromPageOne(t *testing.T) {
	db, api := newSyncHintTestStore(t), newHaloLiveList(250)
	r, events := syncHaloActions(db, api, 0)
	requireHaloWalkComplete(t, db, api, r, events)
	old := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := db.DB().Exec("UPDATE sync_state SET last_synced_at=? WHERE resource_type='actions'", old.Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	api.extra = 1
	for run := range 2 {
		r, events = syncHaloActions(db, api, 0)
		if r.Err == nil || !r.IntegrityFailure || !strings.Contains(events, `"reason":"contradictory_pagination"`) {
			t.Fatalf("run %d: %+v events=%s", run, r, events)
		}
		// One walk and one catch-up, each ending on an empty fourth page.
		if got := fmt.Sprint(api.pages); got != "[1 2 3 4 1 2 3 4]" {
			t.Fatalf("run %d pages=%s", run, got)
		}
		cursor, watermark, count, err := db.GetSyncState("actions")
		w, ok := readHaloCursor(cursor)
		if err != nil || !ok || w.Token != "" || w.Pages != 0 || w.Expected != 0 || !watermark.Equal(old) || count != 250 {
			t.Fatalf("run %d checkpoint=%+v watermark=%v count=%d err=%v", run, w, watermark, count, err)
		}
	}
	// Once the total is right again, a plain sync recovers.
	api.extra = 0
	r, events = syncHaloActions(db, api, 0)
	requireHaloWalkComplete(t, db, api, r, events)
}

func TestHaloShortWalkKeepsPageCapAndPin(t *testing.T) {
	db, api := newSyncHintTestStore(t), newHaloLiveList(250)
	api.extra = 1
	r, _ := syncHaloActions(db, api, 4)
	if r.Err == nil || fmt.Sprint(api.pages) != "[1 2 3 4]" {
		t.Fatalf("capped: %+v pages=%v", r, api.pages)
	}
	if w, ok := readHaloCursor(db.GetSyncCursor("actions")); !ok || w.Token != "" || w.Pages != 0 {
		t.Fatalf("capped checkpoint=%+v", w)
	}
	db, api = newSyncHintTestStore(t), newHaloLiveList(250)
	pin := &syncUserParams{flatGlobal: map[string]string{"page_no": "9"}}
	r = syncResource(context.Background(), api, db, "actions", "", false, 0, false, false, pin, nil)
	if r.Err == nil || fmt.Sprint(api.pages) != "[9]" {
		t.Fatalf("pinned: %+v pages=%v", r, api.pages)
	}
}

// An interrupted walk with pages left continues at its saved page.
func TestHaloInterruptedWalkStillResumes(t *testing.T) {
	db, api := newSyncHintTestStore(t), newHaloLiveList(450)
	if r, events := syncHaloActions(db, api, 2); r.Err != nil || r.Warn != nil {
		t.Fatalf("%+v %s", r, events)
	}
	r, events := syncHaloActions(db, api, 0)
	requireHaloWalkComplete(t, db, api, r, events)
	if got := fmt.Sprint(api.pages); got != "[3 4 5]" {
		t.Fatalf("resumed pages=%s", got)
	}
}
