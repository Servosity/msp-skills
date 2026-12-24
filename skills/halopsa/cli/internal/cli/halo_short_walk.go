// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"fmt"

	"halopsa-pp-cli/internal/store"
)

// Reading a list that changes while it is read (issue #795).
//
// Halo lists tickets and actions newest first and numbers its pages by
// position. A row created during the walk pushes the others down: some rows are
// read twice and none is skipped, but the new row sits on a page that was
// already read. It belongs to the next sync, whose window opens when this walk
// started. So such a walk has read everything once it reaches the end of the
// list with as many distinct rows as the list held at the start.
//
// That holds only while new rows at the top explain every repeat: the repeats
// are then the first rows of a page, one for each row the total grew by. If they
// are anything else, a row changed its place, and the walk must read as many
// distinct rows as the list holds at the end.
//
// One pair of changes leaves no trace in the pages and is not seen: between the
// same two requests, a row is deleted from the pages already read, or moves up
// into them, and another row is added below. Rows are added below only when they
// are backdated.
//
// A deletion pulls rows up, and one can move onto a page that was already read.
// That shows as a total that falls. New rows can make up the count of such a
// walk, so it proves nothing, and the list is read again from page one.

// observePage records the size of the list as this page reports it.
func (window *haloCursorWindow) observePage(data json.RawMessage, rows int) {
	total := declaredTotalCount(data)
	reported, ok := envelopeReportedTotal(data)
	total = max(total, reported)
	// Page one describes the whole list, whatever an unfinished run was told.
	if window.Expected == 0 || (window.Rows == 0 && ok) {
		window.Expected = total
	}
	window.pageStart, window.scattered = len(window.distinct), false
	// A page with rows lies inside the list, so a total that ends before this
	// page is not the size of the list. Some endpoints report the page's count.
	if total > window.Rows {
		window.Dropped = window.Dropped || total < window.LastTotal
		window.LastTotal = total
	}
	window.Rows += rows
}

// checkRepeats runs after a page's rows were observed.
func (window *haloCursorWindow) checkRepeats() {
	explained := max(window.pageStart, window.Rows-window.grew())
	window.Moved = window.Moved || window.scattered || len(window.distinct) != explained
}

// moreRows reports that the list continues after the rows read so far.
func (window *haloCursorWindow) moreRows() bool { return window.Rows < window.LastTotal }

// onlyRepeats reports a page without a new row that ends the walk: the whole
// list was covered, or new rows do not explain the repeats.
func (window *haloCursorWindow) onlyRepeats() bool {
	return window.LastTotal > 0 && len(window.distinct) == window.pageStart && (window.Moved || !window.moreRows())
}

// required is the number of distinct rows that proves a complete walk.
func (window *haloCursorWindow) required() int {
	if window.Moved {
		return max(window.Expected, window.LastTotal)
	}
	return window.Expected
}

// short reports a walk that has not proven that it read every row.
func (window *haloCursorWindow) short() bool {
	return len(window.distinct) < window.required() || window.Dropped
}

// grew is the number of rows created since the walk started.
func (window *haloCursorWindow) grew() int {
	return max(0, window.LastTotal-window.Expected)
}

// endedShort reports a walk that ended without its proof and must start over.
// Three ends keep their own rule, and the next run retries that page: an empty
// first page, a page that is not JSON, and an explicit has_more=false on a page
// with rows. The last two give way once the total has fallen.
func (window *haloCursorWindow) endedShort(outcome partitionOutcome, retryPage bool) bool {
	ended := outcome.complete || outcome.reason == "contradictory_pagination" || outcome.reason == "stuck_page"
	return ended && window.short() && (!retryPage || window.Dropped) && window.Rows > 0
}

// startOver is the same request window with nothing read and no known total.
func (window haloCursorWindow) startOver() haloCursorWindow {
	w := window.restart()
	w.Expected = 0
	w.distinct = make(map[[2]string]struct{})
	w.pending = make(map[string][]string)
	return w
}

// saveStartOver replaces the window and its saved checkpoint with an unread
// page one.
func (window *haloCursorWindow) saveStartOver(db *store.Store, resource, scope, previous string, count int) (string, error) {
	next := window.startOver()
	checkpoint := next.checkpoint("")
	if err := db.SaveHaloSyncCheckpoint(store.HaloSyncCheckpoint{Resource: resource, Scope: scope,
		Previous: previous, Cursor: checkpoint, Count: count, ResetCoverage: true}); err != nil {
		return previous, fmt.Errorf("restarting the %s walk: %w", resource, err)
	}
	*window = next
	return checkpoint, nil
}
