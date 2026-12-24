// Copyright 2026 Servosity Inc. and msp-skills contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"fmt"

	"halopsa-pp-cli/internal/store"
)

// maxHaloWalkRestarts bounds the requests one run spends on a list whose total
// it cannot reach.
const maxHaloWalkRestarts = 3

// haloShortWalk handles a list that ends before its reported total (issue
// #795). Halo lists tickets and actions newest first and numbers its pages by
// position, so a row created during the walk raises record_count but lands on a
// page that was already read. The saved position is then past the last page,
// and resuming there can never find the row.
//
// The answer is always to read from page one again. A catch-up keeps the rows
// this run has read, so it can stop as soon as the total is covered. Those rows
// are never saved as a resume point: once a row can have been deleted unseen,
// a count that includes it can hide a missing one.
type haloShortWalk struct {
	resumed     bool // the walk continues at a page saved by an earlier run
	carried     bool // coverage or the expected total comes from an earlier run
	blind       bool // a page with rows had no total, so a deletion could go unseen
	catchingUp  bool
	explicitEnd bool // the API itself said that nothing follows a page with rows
	rows        int  // rows read since the last restart
	written     int  // rows written before the last restart
	requests    int  // requests in this run
	restarts    int
}

func newHaloShortWalk(window *haloCursorWindow) haloShortWalk {
	if window.LastTotal == 0 {
		window.LastTotal = window.Expected
	}
	return haloShortWalk{resumed: window.Pages > 0, carried: window.Pages > 0 || window.Expected > 0}
}

// observePage records what a page says about the list. A page past the end may
// report no total, or zero; neither describes the list.
func (s *haloShortWalk) observePage(window *haloCursorWindow, data json.RawMessage, rows int) {
	s.requests++
	total, ok := envelopeReportedTotal(data)
	if rows == 0 && total == 0 {
		return
	}
	if !ok {
		s.blind = true
		return
	}
	window.Dropped = window.Dropped || total < window.LastTotal
	window.LastTotal = total
}

// knownRowsEndWalk reports whether a page of rows that were all read before
// ends the walk. A catch-up expects such pages until it has read as many rows
// as the list holds.
func (s *haloShortWalk) knownRowsEndWalk(expected int) bool {
	return !s.catchingUp || s.rows >= expected
}

// endedShort reports a list that ended without proving that every row was read.
// An explicit has_more=false on a page with rows keeps its own rule: that page
// is retried by the next run.
func (s *haloShortWalk) endedShort(outcome partitionOutcome, window *haloCursorWindow) bool {
	if s.explicitEnd || (s.rows == 0 && !s.resumed && s.restarts == 0) {
		return false
	}
	short := len(window.distinct) < window.Expected || window.Dropped
	return short && (outcome.complete || outcome.reason == "contradictory_pagination" || outcome.reason == "stuck_page")
}

// restart moves the walk back to page one and reports whether it did. The saved
// checkpoint is an unread page one either way.
func (s *haloShortWalk) restart(db *store.Store, window *haloCursorWindow, resource, scope, previous string, count, maxPages int) (string, bool, error) {
	fresh := s.carried || s.blind || window.Dropped
	if s.restarts >= maxHaloWalkRestarts || (maxPages > 0 && s.requests >= maxPages) || (s.catchingUp && !fresh) {
		return previous, false, nil
	}
	next := window.startOver()
	checkpoint := next.checkpoint("")
	if err := db.SaveHaloSyncCheckpoint(store.HaloSyncCheckpoint{Resource: resource, Scope: scope,
		Previous: previous, Cursor: checkpoint, Count: count, ResetCoverage: true}); err != nil {
		return previous, false, fmt.Errorf("restarting the %s walk: %w", resource, err)
	}
	if fresh {
		*window = next
	}
	*s = haloShortWalk{catchingUp: !fresh, written: count, requests: s.requests, restarts: s.restarts + 1}
	return checkpoint, true, nil
}

// startOver is the same request window with nothing read and no known total.
func (window *haloCursorWindow) startOver() haloCursorWindow {
	w := window.restart()
	w.Expected = 0
	w.distinct = make(map[[2]string]struct{})
	w.pending = make(map[string][]string)
	return w
}
