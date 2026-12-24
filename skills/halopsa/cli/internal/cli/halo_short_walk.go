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
// started. So a walk has read everything once it reaches the end of the list
// with as many distinct rows as the list held at the start.
//
// A deletion pulls rows up, and one can move onto a page that was already read.
// That shows as a total that falls. New rows can make up the count of such a
// walk, so it proves nothing, and the list is read again from page one.

// observePage records the size of the list as this page reports it.
func (window *haloCursorWindow) observePage(data json.RawMessage, rows int) {
	total := declaredTotalCount(data)
	if reported, ok := envelopeReportedTotal(data); ok {
		total = max(total, reported)
	}
	if window.Expected == 0 {
		window.Expected = total
	}
	if rows == 0 {
		// The list ended before the position its last total promised.
		window.Dropped = window.Dropped || window.Rows < window.LastTotal
		return
	}
	// A page with rows lies inside the list, so a total that ends before this
	// page is not the size of the list. Some endpoints report the page's count.
	if total > window.Rows {
		window.Dropped = window.Dropped || total < window.LastTotal
		window.LastTotal = total
	}
	window.Rows += rows
}

// moreRows reports that the list continues after the rows read so far.
func (window *haloCursorWindow) moreRows() bool { return window.Rows < window.LastTotal }

// short reports a walk that has not proven that it read every row.
func (window *haloCursorWindow) short() bool {
	return len(window.distinct) < window.Expected || window.Dropped
}

// grew is the number of rows created since the walk started. At least that many
// rows were read twice.
func (window *haloCursorWindow) grew() int {
	return max(0, window.LastTotal-window.Expected)
}

// endedShort reports a walk that ended without its proof and must start over.
// Two ends keep their own rule, and the next run retries that page: an empty
// first page, and an explicit has_more=false on a page with rows when the total
// did not fall.
func (window *haloCursorWindow) endedShort(outcome partitionOutcome, explicitEnd bool) bool {
	ended := outcome.complete || outcome.reason == "contradictory_pagination" || outcome.reason == "stuck_page"
	return ended && window.short() && (!explicitEnd || window.Dropped) && window.Rows > 0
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
