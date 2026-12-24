// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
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
	// answer edits a response before it is sent; html replaces one with a page
	// that is not JSON.
	answer func(page int, body map[string]any)
	html   int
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
	if l.html == len(l.pages) {
		return json.RawMessage("<html>try again</html>"), nil
	}
	from := min((page-1)*size, len(l.rows))
	to := min(from+size, len(l.rows))
	actions := []map[string]int{}
	for _, id := range l.rows[from:to] {
		// Ten actions per ticket, numbered from one inside each ticket.
		actions = append(actions, map[string]int{"id": id%10 + 1, "ticket_id": id/10 + 1})
	}
	body := map[string]any{"page_no": page, "page_size": size, "record_count": len(l.rows) + l.extra, "actions": actions}
	if l.answer != nil {
		l.answer(page, body)
	}
	return json.Marshal(body)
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

// missingHaloActions lists the rows of a walk's first page request that the
// server still has and the cache lacks. A row created later belongs to the next
// sync.
func missingHaloActions(t *testing.T, db *store.Store, api *haloLiveList, atStart []int) []int {
	t.Helper()
	var missing []int
	for _, id := range api.rows {
		if !slices.Contains(atStart, id) {
			continue
		}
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

// syncHaloToEnd runs a plain sync that must succeed with every row that existed
// at its start.
func syncHaloToEnd(t *testing.T, db *store.Store, api *haloLiveList, maxPages int) string {
	t.Helper()
	atStart := slices.Clone(api.rows)
	r, events := syncHaloActions(db, api, maxPages)
	if r.Err != nil || r.Warn != nil {
		t.Fatalf("result=%+v pages=%v events=%s", r, api.pages, events)
	}
	if missing := missingHaloActions(t, db, api, atStart); len(missing) != 0 {
		t.Fatalf("rows %v were never stored; pages=%v", missing, api.pages)
	}
	cursor, watermark, _, err := db.GetSyncState("actions")
	if err != nil || cursor != "" || watermark.IsZero() {
		t.Fatalf("cursor=%q watermark=%v err=%v", cursor, watermark, err)
	}
	return events
}

func requireHaloRetryFromPageOne(t *testing.T, db *store.Store) {
	t.Helper()
	w, ok := readHaloCursor(db.GetSyncCursor("actions"))
	if !ok || w.Token != "" || w.Pages != 0 || w.Expected != 0 || w.Rows != 0 || w.Dropped || w.StartedAt.IsZero() {
		t.Fatalf("checkpoint=%+v", w)
	}
}

// at returns a change that runs ahead of the given request.
func at(request int, change func(l *haloLiveList)) func(*haloLiveList, int, int) {
	return func(l *haloLiveList, n, _ int) {
		if n == request {
			change(l)
		}
	}
}

func insertHaloRows(from, n int) func(l *haloLiveList) {
	return func(l *haloLiveList) {
		for id := from; id < from+n; id++ {
			l.insert(id)
		}
	}
}

// Rows created during the walk do not fail it, and cost no extra request.
func TestHaloWalkCompletesWhenRowsAreAdded(t *testing.T) {
	for _, tc := range []struct {
		name   string
		rows   int
		before func(l *haloLiveList, request, page int)
		pages  string
	}{
		{"one row", 250, at(2, insertHaloRows(2000, 1)), "[1 2 3]"},
		// Page 3 exists only because of the new row, and repeats a known one.
		{"one row after a full last page", 200, at(3, insertHaloRows(2000, 1)), "[1 2 3]"},
		{"a row before every request", 250, func(l *haloLiveList, request, _ int) { l.insert(2000 + request) }, "[1 2 3]"},
		// Page 3 repeats page 2 in part and page 1 in part: nothing on it is new.
		{"a burst wider than a page", 250, at(3, insertHaloRows(2000, 140)), "[1 2 3 4]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, api := newSyncHintTestStore(t), newHaloLiveList(tc.rows)
			api.before = tc.before
			events := syncHaloToEnd(t, db, api, 0)
			if got := fmt.Sprint(api.pages); got != tc.pages {
				t.Fatalf("pages=%s, want %s", got, tc.pages)
			}
			if strings.Contains(events, "upserted_exceeds_stored_rows") || strings.Contains(events, "list_changed_during_sync") {
				t.Fatalf("a list that grew was reported as a problem: %s", events)
			}
			// The next sync brings in the new rows.
			api.before = nil
			syncHaloToEnd(t, db, api, 0)
			if n, err := db.Count("actions"); err != nil || n != len(api.rows) {
				t.Fatalf("stored %d of %d rows, err=%v", n, len(api.rows), err)
			}
		})
	}
}

// A deletion moves later rows up, onto a page that may have been read.
func TestHaloWalkRereadsWhenRowsAreDeleted(t *testing.T) {
	remove := func(id int) func(l *haloLiveList) { return func(l *haloLiveList) { l.remove(id) } }
	both := func(a, b func(*haloLiveList, int, int)) func(*haloLiveList, int, int) {
		return func(l *haloLiveList, n, page int) { a(l, n, page); b(l, n, page) }
	}
	appendRow := func(l *haloLiveList) { l.rows = append(l.rows, 2000) }
	noTotalOn := func(page int) func(int, map[string]any) {
		return func(n int, body map[string]any) {
			if n == page {
				delete(body, "record_count")
			}
		}
	}
	for _, tc := range []struct {
		name   string
		rows   int
		before func(l *haloLiveList, request, page int)
		answer func(page int, body map[string]any)
		pages  string
	}{
		{"a row already read", 250, at(2, remove(250)), nil, "[1 2 3 1 2 3]"},
		{"a row not read yet", 250, at(2, remove(5)), nil, "[1 2 3 1 2 3]"},
		{"then rows are added", 250, both(at(2, remove(250)), at(3, insertHaloRows(2000, 2))), nil, "[1 2 3 1 2 3]"},
		// A row at the end of the list makes up the count.
		{"then a row is added at the end", 250, both(at(2, remove(250)), at(3, appendRow)), nil, "[1 2 3 1 2 3]"},
		// Row 1 moves to page 3 after page 3 was read, and page 4 is empty.
		{"before an empty last page", 301, both(at(4, remove(301)), at(5, insertHaloRows(2000, 1))), nil, "[1 2 3 4 1 2 3 4]"},
		{"before an empty last page without a total", 301, both(at(4, remove(301)), at(5, insertHaloRows(2000, 1))), noTotalOn(4), "[1 2 3 4 1 2 3 4]"},
		// Same, but a row added in the middle of the list made up the count.
		{"before an empty last page after a row was added below", 300, both(at(2, func(l *haloLiveList) { l.rows = slices.Insert(l.rows, 150, 2000) }), at(4, remove(300))), noTotalOn(4), "[1 2 3 4 1 2 3 4]"},
		{"on a page without a total", 250, both(at(2, remove(250)), at(3, insertHaloRows(2000, 1))), noTotalOn(2), "[1 2 3 4 1 2 3]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, api := newSyncHintTestStore(t), newHaloLiveList(tc.rows)
			api.before, api.answer = tc.before, tc.answer
			events := syncHaloToEnd(t, db, api, 0)
			if got := fmt.Sprint(api.pages); got != tc.pages {
				t.Fatalf("pages=%s, want %s", got, tc.pages)
			}
			if !strings.Contains(events, "list_changed_during_sync") {
				t.Fatalf("events=%s", events)
			}
		})
	}
}

// Nothing can have moved once the last row was read.
func TestHaloDeletionAfterTheLastRowNeedsNoReread(t *testing.T) {
	db, api := newSyncHintTestStore(t), newHaloLiveList(200)
	api.before = at(3, func(l *haloLiveList) { l.remove(200) })
	syncHaloToEnd(t, db, api, 4)
	if got := fmt.Sprint(api.pages); got != "[1 2 3]" {
		t.Fatalf("pages=%s", got)
	}
}

// Some endpoints report the rows on the page instead of the list's total.
func TestHaloPageCountIsNotAListTotal(t *testing.T) {
	db, api := newSyncHintTestStore(t), newHaloLiveList(250)
	api.answer = func(_ int, body map[string]any) { body["record_count"] = len(body["actions"].([]map[string]int)) }
	syncHaloToEnd(t, db, api, 0)
	if got := fmt.Sprint(api.pages); got != "[1 2 3]" {
		t.Fatalf("pages=%s", got)
	}
}

// 0.2.27 saved a checkpoint past the last page and could not leave it.
func TestHaloStuckCheckpointRecoversWithoutFull(t *testing.T) {
	db, api := newSyncHintTestStore(t), newHaloLiveList(250)
	if r, events := syncHaloActions(db, api, 2); r.Err != nil || r.Warn != nil {
		t.Fatalf("%+v %s", r, events)
	}
	w, ok := readHaloCursor(db.GetSyncCursor("actions"))
	if !ok || w.Token != "3" || w.Count != 200 {
		t.Fatalf("checkpoint=%+v", w)
	}
	w.Token, w.Expected, w.Rows, w.LastTotal = "9", 251, 0, 0 // as 0.2.27 wrote it
	if _, err := db.DB().Exec("UPDATE sync_state SET last_cursor=? WHERE resource_type='actions'", w.checkpoint(w.Token)); err != nil {
		t.Fatal(err)
	}
	syncHaloToEnd(t, db, api, 0)
	if got := fmt.Sprint(api.pages); got != "[1 2 3]" {
		t.Fatalf("pages=%s", got)
	}
}

func TestHaloUnreachableTotalStopsAndRetriesFromPageOne(t *testing.T) {
	db, api := newSyncHintTestStore(t), newHaloLiveList(250)
	syncHaloToEnd(t, db, api, 0)
	old := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := db.DB().Exec("UPDATE sync_state SET last_synced_at=? WHERE resource_type='actions'", old.Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	api.extra = 1
	for _, tc := range []struct {
		maxPages int
		pages    string
	}{
		{0, "[1 2 3 4 1 2 3 4]"},
		{4, "[1 2 3 4]"}, // the cap leaves no request for a second walk
	} {
		r, events := syncHaloActions(db, api, tc.maxPages)
		if r.Err == nil || !r.IntegrityFailure || !strings.Contains(events, `"reason":"contradictory_pagination"`) || fmt.Sprint(api.pages) != tc.pages {
			t.Fatalf("cap %d: %+v pages=%v events=%s", tc.maxPages, r, api.pages, events)
		}
		requireHaloRetryFromPageOne(t, db)
		if _, watermark, count, err := db.GetSyncState("actions"); err != nil || !watermark.Equal(old) || count != 250 {
			t.Fatalf("watermark=%v count=%d err=%v", watermark, count, err)
		}
	}
	// The cap counts both walks, and a capped second walk resumes as usual.
	if r, events := syncHaloActions(db, api, 6); r.Err != nil || r.Warn != nil || fmt.Sprint(api.pages) != "[1 2 3 4 1 2]" || !strings.Contains(events, "max_pages_cap_hit") {
		t.Fatalf("%+v pages=%v events=%s", r, api.pages, events)
	}
	// Once the total is right again, a plain sync recovers.
	api.extra = 0
	syncHaloToEnd(t, db, api, 0)
}

// An interrupted walk with pages left continues at its saved page.
func TestHaloInterruptedWalkStillResumes(t *testing.T) {
	db, api := newSyncHintTestStore(t), newHaloLiveList(450)
	if r, events := syncHaloActions(db, api, 2); r.Err != nil || r.Warn != nil {
		t.Fatalf("%+v %s", r, events)
	}
	// Rows created during the pause belong to the next walk.
	atStart := slices.Clone(api.rows)
	insertHaloRows(2000, 140)(api)
	r, events := syncHaloActions(db, api, 0)
	if missing := missingHaloActions(t, db, api, atStart); r.Err != nil || r.Warn != nil || len(missing) != 0 || fmt.Sprint(api.pages) != "[3 4 5 6]" {
		t.Fatalf("%+v pages=%v missing=%v events=%s", r, api.pages, missing, events)
	}
}

// Rows deleted during the pause moved others onto the pages already read. The
// drop is remembered even if rows added later make up the count.
func TestHaloResumedWalkRereadsAfterDeletion(t *testing.T) {
	for _, tc := range []struct {
		name  string
		first func(l *haloLiveList, request, page int)
		pause func(l *haloLiveList)
		later func(l *haloLiveList, request, page int)
	}{
		{"during the pause", nil, func(l *haloLiveList) { l.remove(450) },
			at(2, func(l *haloLiveList) { l.rows = append(l.rows, 2000) })},
		{"before the pause", at(2, func(l *haloLiveList) { l.remove(450) }),
			func(l *haloLiveList) { l.rows = append(l.rows, 2000) }, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, api := newSyncHintTestStore(t), newHaloLiveList(450)
			api.before = tc.first
			if r, events := syncHaloActions(db, api, 2); r.Err != nil || r.Warn != nil {
				t.Fatalf("%+v %s", r, events)
			}
			tc.pause(api)
			api.before = tc.later
			syncHaloToEnd(t, db, api, 0)
			if got := fmt.Sprint(api.pages); got != "[3 4 5 1 2 3 4 5]" {
				t.Fatalf("pages=%s", got)
			}
		})
	}
}

// A server that marks the end of the list got stuck the same way.
func TestHaloWalkWithHasMoreCompletesWhenRowsAreAdded(t *testing.T) {
	db, api := newSyncHintTestStore(t), newHaloLiveList(250)
	api.answer = func(page int, body map[string]any) { body["has_more"] = page < 3 }
	api.before = at(2, insertHaloRows(2000, 1))
	syncHaloToEnd(t, db, api, 0)
	// The marked end does not hide a deletion, whether or not a row added at
	// the end of the list makes up the count.
	for _, change := range []func(l *haloLiveList){func(*haloLiveList) {}, func(l *haloLiveList) { l.rows = append(l.rows, 2001) }} {
		db, api = newSyncHintTestStore(t), newHaloLiveList(250)
		api.answer = func(page int, body map[string]any) { body["has_more"] = page < 3 }
		api.before = func(l *haloLiveList, request, _ int) {
			if request == 2 {
				l.remove(250)
			}
			if request == 3 {
				change(l)
			}
		}
		syncHaloToEnd(t, db, api, 0)
		if got := fmt.Sprint(api.pages); got != "[1 2 3 1 2 3]" {
			t.Fatalf("pages=%s", got)
		}
	}
}

// The same holds when the walk was interrupted after the row changed its place.
func TestHaloResumedWalkRereadsWhenARowChangedPlace(t *testing.T) {
	db, api := newSyncHintTestStore(t), newHaloLiveList(350)
	api.before = at(2, func(l *haloLiveList) {
		l.remove(5)
		l.insert(5)
	})
	if r, events := syncHaloActions(db, api, 2); r.Err != nil || r.Warn != nil {
		t.Fatalf("%+v %s", r, events)
	}
	api.rows, api.before = append(api.rows, 2000), nil
	if events := syncHaloToEnd(t, db, api, 0); strings.Contains(events, "upserted_exceeds_stored_rows") {
		t.Fatalf("rows read twice were reported as colliding ids: %s", events)
	}
}

// A marked end after a burst wider than a page left no page to resume at.
func TestHaloWalkWithHasMoreSurvivesABurst(t *testing.T) {
	db, api := newSyncHintTestStore(t), newHaloLiveList(250)
	api.answer = func(page int, body map[string]any) { body["has_more"] = page*100 < len(api.rows) }
	api.before = at(2, insertHaloRows(2000, 101))
	syncHaloToEnd(t, db, api, 0)
}

// An endpoint can repeat a row on every page and still list every row.
func TestHaloRepeatedRowsInAStaticListComplete(t *testing.T) {
	db, api := newSyncHintTestStore(t), newHaloLiveList(500)
	list := slices.Clone(api.rows)
	for i := 100; i < len(list); i += 50 {
		list = slices.Insert(list, i, list[0])
	}
	api.answer = func(page int, body map[string]any) {
		rows := []map[string]int{}
		for _, id := range list[min((page-1)*50, len(list)):min(page*50, len(list))] {
			rows = append(rows, map[string]int{"id": id%10 + 1, "ticket_id": id/10 + 1})
		}
		body["actions"] = rows
	}
	if events := syncHaloToEnd(t, db, api, 0); strings.Contains(events, "list_changed_during_sync") {
		t.Fatalf("pages=%v events=%s", api.pages, events)
	}
}

// Only new rows at the top explain rows that are read twice. When a row changes
// its place instead, a row added elsewhere can make up the count, so every row
// that the total counts must be read.
func TestHaloWalkRereadsWhenRowsChangePlace(t *testing.T) {
	move := func(id, to int) func(l *haloLiveList) {
		return func(l *haloLiveList) {
			l.remove(id)
			l.rows = slices.Insert(l.rows, to, id)
		}
	}
	appendRow := func(l *haloLiveList) { l.rows = append(l.rows, 2000) }
	then := func(a, b func(*haloLiveList)) func(*haloLiveList) { return func(l *haloLiveList) { a(l); b(l) } }
	both := func(a, b func(*haloLiveList, int, int)) func(*haloLiveList, int, int) {
		return func(l *haloLiveList, n, page int) { a(l, n, page); b(l, n, page) }
	}
	for _, tc := range []struct {
		name   string
		before func(l *haloLiveList, request, page int)
		answer func(page int, body map[string]any)
	}{
		{"down the list, then a row is added", both(at(2, move(250, 230)), at(3, appendRow)), nil},
		{"down the list as a row is added", at(2, then(move(250, 230), appendRow)), nil},
		{"onto the next page as a row is added", at(2, then(move(250, 150), appendRow)), nil},
		{"to the top, then a row is added", both(at(2, move(5, 0)), at(3, appendRow)), nil},
		{"to the top after a burst", at(2, then(insertHaloRows(2000, 101), move(5, 0))), nil},
		{"a new row leaves on a page without a total", both(at(2, insertHaloRows(2000, 101)),
			both(at(3, func(l *haloLiveList) { l.remove(2000) }), at(4, insertHaloRows(3000, 1)))),
			func(page int, body map[string]any) {
				if page == 3 {
					delete(body, "record_count")
				}
			}},
		{"during a burst wider than a page, then a row is added", both(at(3, then(insertHaloRows(3000, 140), move(5, 0))), at(4, appendRow)), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, api := newSyncHintTestStore(t), newHaloLiveList(250)
			api.before, api.answer = tc.before, tc.answer
			if events := syncHaloToEnd(t, db, api, 0); !strings.Contains(events, "list_changed_during_sync") {
				t.Fatalf("pages=%v events=%s", api.pages, events)
			}
		})
	}
}

// A list whose new rows come last still completes in one walk.
func TestHaloWalkOldestFirstCompletesWhenRowsAreAdded(t *testing.T) {
	db, api := newSyncHintTestStore(t), newHaloLiveList(250)
	api.before = at(2, func(l *haloLiveList) { l.rows = append(l.rows, 2000) })
	syncHaloToEnd(t, db, api, 0)
	if got := fmt.Sprint(api.pages); got != "[1 2 3]" {
		t.Fatalf("pages=%s", got)
	}
}

// A server that alternates between two full pages never repeats one in a row.
func TestHaloAlternatingPagesStop(t *testing.T) {
	for _, tc := range []struct {
		total int
		ok    bool
	}{{250, false}, {200, true}} {
		db, api := newSyncHintTestStore(t), newHaloLiveList(200)
		full := map[int]any{}
		api.answer = func(page int, body map[string]any) {
			if page <= 2 {
				full[page] = body["actions"]
			}
			body["actions"], body["record_count"] = full[2-page%2], tc.total
		}
		if r, _ := syncHaloActions(db, api, 0); (r.Err == nil && r.Warn == nil) != tc.ok || len(api.pages) > 6 {
			t.Fatalf("total %d: %+v pages=%v", tc.total, r, api.pages)
		}
	}
}

// A page that is not JSON says nothing about the list. The next run retries it.
func TestHaloNonJSONPageKeepsItsPlace(t *testing.T) {
	db, api := newSyncHintTestStore(t), newHaloLiveList(450)
	api.html = 3
	if r, _ := syncHaloActions(db, api, 0); r.Err == nil || fmt.Sprint(api.pages) != "[1 2 3]" {
		t.Fatalf("%+v pages=%v", r, api.pages)
	}
	api.html = 0
	syncHaloToEnd(t, db, api, 0)
	if got := fmt.Sprint(api.pages); got != "[3 4 5]" {
		t.Fatalf("pages=%s", got)
	}
}

// Page one decides the size of the list, whatever an unfinished run was told.
func TestHaloEmptiedListIsNotStuck(t *testing.T) {
	db, api := newSyncHintTestStore(t), newHaloLiveList(0)
	api.extra = 5
	if r, _ := syncHaloActions(db, api, 0); r.Err == nil {
		t.Fatalf("%+v", r)
	}
	api.extra = 0
	syncHaloToEnd(t, db, api, 0)
}
