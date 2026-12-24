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

// haloShortWalk decides what to do when a list ends before its reported total
// (issue #795). Halo lists tickets and actions newest first and numbers its
// pages by position, so a row created during the walk raises record_count but
// lands on a page that was already read. The saved position is then past the
// last page, and resuming there can never find the row.
type haloShortWalk struct {
	resumed    bool // part of the coverage comes from an earlier run
	catchingUp bool // rereading from page one, keeping this run's coverage
	dropped    bool // the total fell, so a row may have moved to a page already read
	lastTotal  int
	rows       int // rows read since the last restart
	written    int // rows written before the last restart
	restarts   int
}

// observe records one page. The total on an empty page is ignored: past the end
// it does not reliably describe the list.
func (s *haloShortWalk) observe(data json.RawMessage, rows int) {
	total, ok := envelopeReportedTotal(data)
	if !ok || rows == 0 {
		return
	}
	s.dropped = s.dropped || total < s.lastTotal
	s.lastTotal = total
}

// catchUpEnded reports a page of known rows as the end of a catch-up only once
// as many rows as the list holds were read again. Rows that are already known
// are expected before that.
func (s *haloShortWalk) catchUpEnded(expected int) bool {
	return !s.catchingUp || s.rows >= expected
}

// restart moves the walk back to page one and reports whether it did. When only
// new rows can be missing, it keeps the rows this run already read, so the walk
// can stop as soon as the total is covered. When a row was deleted, or the
// coverage is from an earlier run, a count of old rows could hide a missing one,
// so the walk starts again with nothing covered and takes its total afresh.
func (s *haloShortWalk) restart(db *store.Store, window *haloCursorWindow, resource, scope, previous, firstPage string, count int) (cursor, checkpoint string, ok bool, err error) {
	fresh := s.resumed || s.dropped
	if s.restarts >= maxHaloWalkRestarts || (!fresh && (s.catchingUp || s.rows == 0)) {
		return "", previous, false, nil
	}
	if fresh {
		*window = window.startOver()
		checkpoint = window.checkpoint("")
		err = db.SaveHaloSyncCheckpoint(store.HaloSyncCheckpoint{Resource: resource, Scope: scope,
			Previous: previous, Cursor: checkpoint, Count: count, ResetCoverage: true})
	} else {
		cursor = firstPage
		checkpoint, err = window.savePage(db, resource, scope, previous, firstPage, count)
	}
	if err != nil {
		return "", previous, false, fmt.Errorf("restarting the %s walk: %w", resource, err)
	}
	*s = haloShortWalk{catchingUp: !fresh, written: count, restarts: s.restarts + 1}
	if !fresh {
		s.lastTotal = window.Expected
	}
	return cursor, checkpoint, true, nil
}

// startOver is the same request window with no coverage and no expected total.
func (window *haloCursorWindow) startOver() haloCursorWindow {
	w := window.restart()
	w.Expected = 0
	w.distinct = make(map[[2]string]struct{})
	w.pending = make(map[string][]string)
	return w
}
